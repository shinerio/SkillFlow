package domain

import (
	"os"
	"path/filepath"
	"strings"
)

// InstallTarget describes the directory an agent persona markdown file is
// installed into for a given AI coding agent. Only agents that natively
// accept markdown agent definitions are listed by default.
type InstallTarget struct {
	AgentName string `json:"agentName"`
	Dir       string `json:"dir"`
}

// InstallTargetConfig is the configured install target for an agent profile,
// projected from the application config. AgentsDir is the directory markdown
// persona files are installed into; Enabled controls whether the agent is
// offered as an install target.
type InstallTargetConfig struct {
	AgentName  string `json:"agentName"`
	AgentsDir  string `json:"agentsDir"`
	Enabled    bool   `json:"enabled"`
}

// SupportedInstallAgentNames lists the built-in agents that accept markdown
// agent definition files. Codex and OpenClaw are excluded by default because
// their agent formats require conversion from markdown, but users can still
// configure an AgentsDir for them manually.
func SupportedInstallAgentNames() []string {
	return []string{"claude-code", "antigravity", "opencode", "copilot"}
}

// DefaultInstallTargets returns the default agents-directory install targets
// for every supported markdown-agent tool. Used as a fallback when the
// application config has no AgentsDir configured for a built-in agent.
func DefaultInstallTargets() []InstallTarget {
	home, _ := os.UserHomeDir()
	targets := []InstallTarget{
		{AgentName: "claude-code", Dir: filepath.Join(home, ".claude", "agents")},
		{AgentName: "antigravity", Dir: filepath.Join(home, ".gemini", "config", "agents")},
		{AgentName: "opencode", Dir: filepath.Join(home, ".config", "opencode", "agents")},
		{AgentName: "copilot", Dir: filepath.Join(home, ".copilot", "agents")},
	}
	return targets
}

// ResolveInstallTargets projects the configured agent profiles into concrete
// install targets. An agent becomes a target when it is enabled and has a
// non-empty AgentsDir. Built-in agents whose AgentsDir is empty fall back to
// their default directory so existing installs keep working after upgrade.
// agentNames, when non-empty, filters the result to the requested agents.
func ResolveInstallTargets(configs []InstallTargetConfig, agentNames []string) []InstallTarget {
	want := len(agentNames) == 0
	wanted := map[string]struct{}{}
	if !want {
		for _, name := range agentNames {
			wanted[strings.ToLower(strings.TrimSpace(name))] = struct{}{}
		}
	}
	defaults := make(map[string]string, 4)
	for _, t := range DefaultInstallTargets() {
		defaults[strings.ToLower(t.AgentName)] = t.Dir
	}
	targets := make([]InstallTarget, 0, len(configs))
	for _, cfg := range configs {
		name := strings.TrimSpace(cfg.AgentName)
		if name == "" {
			continue
		}
		if !cfg.Enabled {
			continue
		}
		if !want {
			if _, ok := wanted[strings.ToLower(name)]; !ok {
				continue
			}
		}
		dir := strings.TrimSpace(cfg.AgentsDir)
		if dir == "" {
			if d, ok := defaults[strings.ToLower(name)]; ok {
				dir = d
			} else {
				continue // custom agent without a configured directory cannot be a target
			}
		}
		targets = append(targets, InstallTarget{AgentName: name, Dir: dir})
	}
	return targets
}

// FindInstallTargets filters the default install targets down to the given
// agent names. Unknown names are ignored; an empty result means none of the
// requested agents support markdown agent files. Retained for fallback and
// compatibility.
func FindInstallTargets(agentNames []string) []InstallTarget {
	if len(agentNames) == 0 {
		return nil
	}
	wanted := make(map[string]struct{}, len(agentNames))
	for _, name := range agentNames {
		wanted[name] = struct{}{}
	}
	targets := make([]InstallTarget, 0, len(agentNames))
	for _, target := range DefaultInstallTargets() {
		if _, ok := wanted[target.AgentName]; ok {
			targets = append(targets, target)
		}
	}
	return targets
}

// InstallFileName returns the target file name for a subagent slug.
func InstallFileName(name string) string {
	return name + ".md"
}
