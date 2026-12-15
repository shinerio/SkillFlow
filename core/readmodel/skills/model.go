package skills

import (
	"time"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
)

const (
	InstalledSkillsSnapshotName = "installed_skills"
	AllStarSkillsSnapshotName   = "all_star_skills"
	AgentPresenceSnapshotName   = "agent_presence"
)

type InstalledSkillEntry struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Path          string   `json:"path"`
	Category      string   `json:"category"`
	Source        string   `json:"source"`
	SourceURL     string   `json:"sourceUrl"`
	SourceSubPath string   `json:"sourceSubPath"`
	SourceSHA     string   `json:"sourceSha"`
	LatestSHA     string   `json:"latestSha"`
	Updatable    bool     `json:"updatable"`
	Pushed       bool     `json:"pushed"`
	PushedAgents []string `json:"pushedAgents"`
	// InstalledAgents is the managed install state from install records — the
	// source of truth for the My Skills card display (issue #104).
	InstalledAgents []string `json:"installedAgents"`
	// InstalledModes maps agentName -> actual install mode, used by the delete
	// confirmation to count removed links vs kept copies.
	InstalledModes        map[string]string `json:"installedModes"`
	OutdatedRemoteTargets []string          `json:"outdatedRemoteTargets,omitempty"`
	InstalledAt           time.Time         `json:"installedAt"`
	LastUpdateError   string    `json:"lastUpdateError,omitempty"`
	LastUpdateErrorAt time.Time `json:"lastUpdateErrorAt,omitempty"`
}

type StarSkillEntry struct {
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	SubPath      string   `json:"subPath"`
	RepoURL      string   `json:"repoUrl"`
	RepoName     string   `json:"repoName"`
	Source       string   `json:"source"`
	LogicalKey   string   `json:"logicalKey"`
	Installed    bool     `json:"installed"`
	Imported     bool     `json:"imported"`
	Updatable    bool     `json:"updatable"`
	Pushed       bool     `json:"pushed"`
	PushedAgents []string `json:"pushedAgents"`
	// InstalledAgents mirrors the library skill's managed installs (records),
	// used by the starred card "installed to N agents" badge.
	InstalledAgents []string `json:"installedAgents"`
}

type InstalledSkillsInput struct {
	DefaultCategory     string
	RepoScanMaxDepth    int
	AgentProfiles       []agentdomain.AgentProfile
	SnapshotFingerprint string
}

type StarSkillsInput struct {
	RepoScanMaxDepth    int
	AgentProfiles       []agentdomain.AgentProfile
	SnapshotFingerprint string
}
