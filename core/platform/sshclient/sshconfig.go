package sshclient

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// SSHConfigEntry holds resolved values from ~/.ssh/config for a given alias.
type SSHConfigEntry struct {
	HostName      string
	User          string
	Port          int
	IdentityFile  string
	IdentityFiles []string
	ProxyJump     string
}

// LookupSSHConfig resolves a host alias against ~/.ssh/config (if present).
func LookupSSHConfig(alias string) SSHConfigEntry {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return SSHConfigEntry{}
	}
	return LookupSSHConfigFile(filepath.Join(home, ".ssh", "config"), alias)
}

// LookupSSHConfigFile parses an OpenSSH config file and merges matching Host blocks
// according to OpenSSH first-match-wins semantics.
func LookupSSHConfigFile(configPath, alias string) SSHConfigEntry {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return SSHConfigEntry{}
	}
	f, err := os.Open(configPath)
	if err != nil {
		return SSHConfigEntry{}
	}
	defer f.Close()

	var result SSHConfigEntry
	active := false
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
			if line == "" {
				continue
			}
		}
		key, val := splitSSHConfigDirective(line)
		if key == "" {
			continue
		}
		lowerKey := strings.ToLower(key)
		if lowerKey == "host" {
			active = matchSSHHostPatterns(alias, strings.Fields(val))
			continue
		}
		if lowerKey == "match" {
			active = false
			continue
		}
		if !active {
			continue
		}
		switch lowerKey {
		case "hostname":
			if result.HostName == "" {
				result.HostName = val
			}
		case "user":
			if result.User == "" {
				result.User = val
			}
		case "port":
			if result.Port == 0 {
				if p, convErr := strconv.Atoi(val); convErr == nil && p > 0 {
					result.Port = p
				}
			}
		case "identityfile":
			expanded := expandLocalTilde(strings.Trim(val, `"'`))
			if expanded != "" {
				if result.IdentityFile == "" {
					result.IdentityFile = expanded
				}
				result.IdentityFiles = append(result.IdentityFiles, expanded)
			}
		case "proxyjump":
			if result.ProxyJump == "" && !strings.EqualFold(val, "none") {
				result.ProxyJump = val
			}
		}
	}
	return result
}

func splitSSHConfigDirective(line string) (string, string) {
	for i, r := range line {
		if r == ' ' || r == '\t' || r == '=' {
			key := strings.TrimSpace(line[:i])
			val := strings.TrimSpace(strings.TrimLeft(line[i:], " \t="))
			return key, val
		}
	}
	return "", ""
}

func matchSSHHostPatterns(target string, patterns []string) bool {
	matched := false
	for _, pat := range patterns {
		neg := false
		if strings.HasPrefix(pat, "!") {
			neg = true
			pat = pat[1:]
		}
		ok := wildcardMatch(pat, target)
		if ok {
			if neg {
				return false
			}
			matched = true
		}
	}
	return matched
}

func wildcardMatch(pattern, s string) bool {
	if pattern == "*" {
		return true
	}
	ok, err := path.Match(pattern, s)
	if err != nil {
		return pattern == s
	}
	return ok
}

func expandLocalTilde(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
