package domain

import (
	"path"
	"strings"
)

// FilePolicy determines which relative paths inside a persona directory are
// included in two-way sync, excluded as runtime noise, or encrypted via the
// master password vault when mirrored into SkillFlow's synced storage.
type FilePolicy struct {
	Include   []string
	Exclude   []string
	Encrypted []string
}

func DefaultPolicy(platform Platform) FilePolicy {
	commonExclude := []string{
		".DS_Store",
		"**/.DS_Store",
		"Thumbs.db",
		"**/Thumbs.db",
		".git",
		".git/**",
		"node_modules",
		"node_modules/**",
		"*.db",
		"*.db-*",
		"*.sqlite",
		"*.sqlite*",
		"*.log",
		".env",
		".env.*",
	}

	switch platform {
	case PlatformOrca:
		return FilePolicy{
			Include: []string{
				"SOUL.md",
				"MEMORY.md",
				"memory/**",
				"skills/**",
				"import/**",
				".orca/bot-tools.json",
			},
			Exclude: append(commonExclude,
				"bot.json",
				"AGENTS.md",
				"CLAUDE.md",
				".agents/**",
				".claude/**",
			),
			Encrypted: []string{
				".orca/bot-tools.json",
			},
		}
	case PlatformOpenClaw:
		return FilePolicy{
			Include: []string{
				"AGENTS.md",
				"SOUL.md",
				"USER.md",
				"IDENTITY.md",
				"TOOLS.md",
				"HEARTBEAT.md",
				"MEMORY.md",
				"memory/**",
				"skills/**",
				"rules/**",
			},
			Exclude: append(commonExclude,
				"BOOTSTRAP.md",
			),
			Encrypted: nil,
		}
	case PlatformHermes:
		return FilePolicy{
			Include: []string{
				"SOUL.md",
				"AGENTS.md",
				"memories/**",
				"skills/**",
				"config.yaml",
			},
			Exclude: append(commonExclude,
				"auth.json",
				"sessions/**",
				"logs/**",
				"cron/**",
				"skills/.hub/**",
			),
			Encrypted: []string{
				"config.yaml",
			},
		}
	default:
		return FilePolicy{
			Include: []string{
				"*.md",
				"bot.json",
				"memory/**",
				"memories/**",
				"skills/**",
				"rules/**",
			},
			Exclude:   commonExclude,
			Encrypted: nil,
		}
	}
}

func EffectivePolicy(platform Platform, custom *SyncRules) FilePolicy {
	policy := DefaultPolicy(platform)
	if custom == nil {
		return policy
	}
	if len(custom.Include) > 0 {
		policy.Include = append([]string(nil), custom.Include...)
	}
	if len(custom.Exclude) > 0 {
		policy.Exclude = append(policy.Exclude, custom.Exclude...)
	}
	if len(custom.Encrypted) > 0 {
		policy.Encrypted = append([]string(nil), custom.Encrypted...)
	}
	return policy
}

func (p FilePolicy) ShouldInclude(rel string) bool {
	cleaned, err := CleanRelPath(rel)
	if err != nil {
		return false
	}
	for _, pat := range p.Exclude {
		if matchRelPattern(pat, cleaned) {
			return false
		}
	}
	if len(p.Include) == 0 {
		return true
	}
	for _, pat := range p.Include {
		if matchRelPattern(pat, cleaned) {
			return true
		}
	}
	return false
}

func (p FilePolicy) IsEncrypted(rel string) bool {
	cleaned, err := CleanRelPath(rel)
	if err != nil {
		return false
	}
	for _, pat := range p.Encrypted {
		if matchRelPattern(pat, cleaned) {
			return true
		}
	}
	return false
}

// matchRelPattern matches simple forward-slash glob patterns supporting:
// - exact path: ".orca/bot-tools.json"
// - prefix recursive glob: "skills/**" or "memory/**"
// - suffix wildcard in any directory: "**/.DS_Store"
// - basename or single-segment path.Match: "*.md", "*.log", ".env.*"
func matchRelPattern(pattern, rel string) bool {
	pat := strings.TrimSpace(strings.ReplaceAll(pattern, "\\", "/"))
	if pat == "" {
		return false
	}
	if pat == rel {
		return true
	}
	if strings.HasSuffix(pat, "/**") {
		prefix := strings.TrimSuffix(pat, "/**")
		return rel == prefix || strings.HasPrefix(rel, prefix+"/")
	}
	if strings.HasPrefix(pat, "**/") {
		sub := strings.TrimPrefix(pat, "**/")
		if ok, _ := path.Match(sub, path.Base(rel)); ok {
			return true
		}
		if ok, _ := path.Match(sub, rel); ok {
			return true
		}
		return false
	}
	if !strings.Contains(pat, "/") {
		if ok, _ := path.Match(pat, rel); ok {
			return true
		}
		// Only match basename for exclusion-like globs when rel has multiple segments
		// if pattern starts with "*" or "." (e.g., "*.log", ".DS_Store", ".env.*").
		if strings.HasPrefix(pat, "*") || strings.HasPrefix(pat, ".") {
			if ok, _ := path.Match(pat, path.Base(rel)); ok {
				return true
			}
		}
		return false
	}
	ok, _ := path.Match(pat, rel)
	return ok
}
