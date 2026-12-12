package domain

import "time"

// InstallMode is how a skill is installed into an agent's push directory.
type InstallMode string

const (
	// InstallModeSymlink links PushDir/<name> to the library skill directory.
	InstallModeSymlink InstallMode = "symlink"
	// InstallModeCopy copies the library skill directory into PushDir/<name>.
	InstallModeCopy InstallMode = "copy"
)

// NormalizeInstallMode maps any unknown value to the default (symlink).
func NormalizeInstallMode(mode InstallMode) InstallMode {
	if mode == InstallModeCopy {
		return InstallModeCopy
	}
	return InstallModeSymlink
}

// SkillInstall is the persisted install record for one skill x one agent.
// Records are device-local and never synced through cloud backup.
type SkillInstall struct {
	Mode        InstallMode `json:"mode"`
	InstalledAt time.Time   `json:"installedAt"`
}

// InstallRegistry is the on-disk shape of agent_installs_local.json.
// CutoverDone marks the one-time legacy copy adoption as executed; once set,
// reconciliation never adopts real directories again.
type InstallRegistry struct {
	CutoverDone bool                               `json:"cutoverDone"`
	Installs    map[string]map[string]SkillInstall `json:"installs"`
}

// AgentInstallState is the reconciled install state of one skill for one agent.
// Installed reflects managed installs only (install records / owned links);
// unmanaged same-name content is surfaced separately for overwrite warnings.
type AgentInstallState struct {
	AgentName       string      `json:"agentName"`
	Dir             string      `json:"dir"`
	DirExists       bool        `json:"dirExists"`
	Installed       bool        `json:"installed"`
	Mode            InstallMode `json:"mode,omitempty"`
	UnmanagedExists bool        `json:"unmanagedExists"`
	ForeignLink     bool        `json:"foreignLink"`
}

// InstallResult reports what happened for one agent during an install call.
type InstallResult struct {
	AgentName          string      `json:"agentName"`
	Mode               InstallMode `json:"mode"`
	Downgraded         bool        `json:"downgraded,omitempty"`
	OverwroteUnmanaged bool        `json:"overwroteUnmanaged,omitempty"`
}

// LinkSupport describes whether an agent tool follows symlinked skill
// directories. Values come from the compatibility matrix in
// docs/agents/skill_install_link_compatibility.md.
type LinkSupport int

const (
	// LinkSupportUnknown means unverified: attempt symlink, fall back to copy.
	LinkSupportUnknown LinkSupport = iota
	// LinkSupportFollows means verified to follow symlinks.
	LinkSupportFollows
	// LinkSupportNever means verified not to follow: always install as copy.
	LinkSupportNever
)

// AgentLinkSupport returns the verified link support for a built-in agent.
// Custom agents are unknown and rely on the create-time fallback.
// Evidence lives in docs/agents/skill_install_link_compatibility.md.
func AgentLinkSupport(agentName string) LinkSupport {
	switch agentName {
	case "claude-code":
		// Verified empirically on macOS 2026-12-11 (probe skill discovered
		// through a symlinked skill directory).
		return LinkSupportFollows
	case "opencode":
		// Source-verified: skill-scan.ts stats SymbolicLink entries (v2.x);
		// glob scan uses follow:true (v1.x); root resolved via realPath.
		return LinkSupportFollows
	case "codex":
		// Source-verified: User scope (~/.agents/skills) uses
		// DirectorySymlinkPolicy::Follow; walk follows directory symlinks.
		return LinkSupportFollows
	case "openclaw":
		// Source+docs-verified: managed ~/.openclaw/skills accepts skill
		// directory symlinks unconditionally (containment exempt).
		return LinkSupportFollows
	case "antigravity":
		// Verified empirically on macOS 2026-12-12 (probe skill discovered
		// through a symlinked skill directory in ~/.gemini/config/skills).
		return LinkSupportFollows
	case "pi":
		// Source-verified: skills.ts stats symlink entries and follows them
		// into directories; duplicates are deduped by realpath.
		return LinkSupportFollows
	case "deepseek-harness":
		// Source-verified: fs-local list resolves each child realpath and
		// stats it (follows symlinks), so discover.ts sees symlinked skill
		// directories as type "directory" and reads their SKILL.md.
		return LinkSupportFollows
	default:
		// copilot: closed source, indirect evidence leans follows.
		// Unknown attempts symlink with copy fallback.
		return LinkSupportUnknown
	}
}
