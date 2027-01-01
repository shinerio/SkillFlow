package domain

import (
	"strings"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/shinerio/skillflow/core/platform/hostfs"
)

// DefaultRemoteAgentProfile generates OS-aware default paths for a built-in
// agent kind on a remote host using remoteHome (or "~" when unknown).
func DefaultRemoteAgentProfile(kind, remoteOS, remoteHome string) RemoteAgentProfile {
	home := strings.TrimSpace(remoteHome)
	if home == "" {
		home = "~"
	}
	join := func(parts ...string) string {
		all := append([]string{home}, parts...)
		return hostfs.JoinForOS(remoteOS, all...)
	}

	profile := RemoteAgentProfile{
		Name:    kind,
		Kind:    kind,
		Enabled: true,
		Custom:  false,
	}

	agentsSkillsDir := join(".agents", "skills")

	switch kind {
	case "claude-code":
		profile.PushDir = join(".claude", "skills")
		profile.ScanDirs = []string{profile.PushDir, join(".claude", "plugins", "marketplaces")}
		profile.MemoryPath = join(".claude", "CLAUDE.md")
		profile.RulesDir = join(".claude", "rules")
		profile.AgentsDir = join(".claude", "agents")
		profile.MCPConfigPath = join(".claude.json")
		profile.HooksConfigPath = join(".claude", "settings.json")
	case "opencode":
		profile.PushDir = join(".config", "opencode", "skills")
		profile.ScanDirs = []string{profile.PushDir, agentsSkillsDir}
		profile.MemoryPath = join(".config", "opencode", "AGENTS.md")
		profile.RulesDir = join(".config", "opencode", "rules")
		profile.AgentsDir = join(".config", "opencode", "agents")
		profile.MCPConfigPath = join(".config", "opencode", "opencode.json")
		profile.HooksConfigPath = join(".config", "opencode", "opencode.json")
	case "codex":
		profile.PushDir = agentsSkillsDir
		profile.ScanDirs = []string{agentsSkillsDir}
		profile.MemoryPath = join(".codex", "AGENTS.md")
		profile.RulesDir = join(".codex", "rules")
		profile.MCPConfigPath = join(".codex", "config.toml")
		profile.HooksConfigPath = join(".codex", "hooks.json")
	case "antigravity":
		profile.PushDir = join(".gemini", "config", "skills")
		profile.ScanDirs = []string{profile.PushDir, join(".gemini", "skills"), agentsSkillsDir}
		profile.MemoryPath = join(".gemini", "GEMINI.md")
		profile.RulesDir = join(".gemini", "config", "rules")
		profile.AgentsDir = join(".gemini", "config", "agents")
		profile.MCPConfigPath = join(".gemini", "config", "mcp_config.json")
		profile.HooksConfigPath = join(".gemini", "config", "hooks.json")
	case "openclaw":
		profile.PushDir = join(".openclaw", "skills")
		profile.ScanDirs = []string{profile.PushDir, join(".openclaw", "workspace", "skills")}
		profile.MemoryPath = join(".openclaw", "workspace", "AGENTS.md")
		profile.RulesDir = join(".openclaw", "workspace", "rules")
		profile.MCPConfigPath = join(".openclaw", "openclaw.json")
		profile.HooksConfigPath = join(".openclaw", "openclaw.json")
	case "copilot":
		profile.PushDir = join(".copilot", "skills")
		profile.ScanDirs = []string{join(".claude", "skills"), agentsSkillsDir}
		profile.MemoryPath = join(".copilot", "copilot-instructions.md")
		profile.RulesDir = join(".copilot", "rules")
		profile.AgentsDir = join(".copilot", "agents")
		profile.MCPConfigPath = join(".copilot", "mcp-config.json")
		profile.HooksConfigPath = join(".copilot", "hooks", "sf-managed.json")
	case "pi":
		profile.PushDir = join(".pi", "agent", "skills")
		profile.ScanDirs = []string{profile.PushDir, agentsSkillsDir}
		profile.MemoryPath = join(".pi", "agent", "AGENTS.md")
		profile.RulesDir = join(".pi", "agent", "rules")
		profile.MCPConfigPath = join(".pi", "agent", "mcp.json")
	case "deepseek-harness":
		profile.PushDir = join(".dsh", "skills")
		profile.ScanDirs = []string{profile.PushDir, agentsSkillsDir}
		profile.MemoryPath = join(".dsh", "AGENTS.md")
		profile.RulesDir = join(".dsh", "rules")
	default:
		profile.Kind = "custom"
		profile.Custom = true
	}

	return profile
}

func BuiltinAgentKinds() []string {
	return agentdomain.BuiltinAgentNames()
}

// DefaultRemotePersonaRoots returns OS-aware default discovery roots for Orca,
// OpenClaw and Hermes on a remote host.
func DefaultRemotePersonaRoots(remoteOS, remoteHome string) PersonaPlatformRoots {
	home := strings.TrimSpace(remoteHome)
	if home == "" {
		home = "~"
	}
	join := func(parts ...string) string {
		all := append([]string{home}, parts...)
		return hostfs.JoinForOS(remoteOS, all...)
	}
	return PersonaPlatformRoots{
		Orca:     join(".orca", "bots"),
		OpenClaw: join(".openclaw", "workspace"),
		Hermes:   join(".hermes"),
	}
}
