package eventbus

import backupdomain "github.com/shinerio/skillflow/core/backup/domain"

type EventType string

const (
	EventBackupProgress     EventType = "backup.progress"
	EventBackupCompleted    EventType = "backup.completed"
	EventBackupFailed       EventType = "backup.failed"
	EventSkillsUpdated      EventType = "skills.updated"
	EventSkillsUpdateFailed EventType = "skills.update_failed"
	EventStarSyncProgress   EventType = "star.sync.progress"
	EventStarSyncDone       EventType = "star.sync.done"

	EventGitSyncCompleted EventType = "git.sync.completed"
	EventGitSyncFailed    EventType = "git.sync.failed"
	EventGitConflict      EventType = "git.conflict"

	EventAppUpdateAvailable    EventType = "app.update.available"
	EventAppUpdateDownloadDone EventType = "app.update.download.done"
	EventAppUpdateDownloadFail EventType = "app.update.download.fail"

	EventMemoryContentChanged EventType = "memory:content:changed"

	EventRemoteHostStatusChanged EventType = "remote.host.status_changed"
	EventRemoteOpProgress        EventType = "remote.op.progress"
	EventRemoteOpCompleted       EventType = "remote.op.completed"
)

type Event struct {
	Type    EventType `json:"type"`
	Payload any       `json:"payload"`
}

type BackupProgressPayload struct {
	FilesTotal    int    `json:"filesTotal"`
	FilesUploaded int    `json:"filesUploaded"`
	CurrentFile   string `json:"currentFile"`
}

type BackupCompletedPayload struct {
	Files       []backupdomain.RemoteFile `json:"files"`
	CompletedAt string                    `json:"completedAt,omitempty"`
}

// SkillsUpdatedPayload is emitted per skill after a forced update succeeds.
// Frontend aggregates (debounced) into a single "auto-updated N skills" strip.
type SkillsUpdatedPayload struct {
	SkillID            string `json:"skillId"`
	SkillName          string `json:"skillName"`
	Trigger            string `json:"trigger"`
	LocalEditsBackedUp bool   `json:"localEditsBackedUp,omitempty"`
}

// SkillsUpdateFailedPayload is emitted per skill when a forced update fails.
// Frontend dedupes by skill+reason until the state changes.
type SkillsUpdateFailedPayload struct {
	SkillID   string `json:"skillId"`
	SkillName string `json:"skillName"`
	Reason    string `json:"reason"`
	Trigger   string `json:"trigger"`
}

type StarSyncProgressPayload struct {
	RepoURL   string `json:"repoUrl"`
	RepoName  string `json:"repoName"`
	SyncError string `json:"syncError,omitempty"`
}

type GitConflictPayload struct {
	Message string   `json:"message"`
	Files   []string `json:"files,omitempty"`
}

type RemoteHostStatusChangedPayload struct {
	HostID      string `json:"hostId"`
	State       string `json:"state"`
	LatencyMs   int64  `json:"latencyMs,omitempty"`
	Error       string `json:"error,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

type RemoteOpProgressPayload struct {
	JobID       string `json:"jobId"`
	HostID      string `json:"hostId"`
	Resource    string `json:"resource"` // skill | memory | subagent | mcp | persona
	TargetKey   string `json:"targetKey"`
	Completed   int    `json:"completed"`
	Total       int    `json:"total"`
	CurrentItem string `json:"currentItem,omitempty"`
}

type RemoteOpCompletedPayload struct {
	JobID     string `json:"jobId"`
	HostID    string `json:"hostId"`
	Resource  string `json:"resource"`
	Succeeded int    `json:"succeeded"`
	Failed    int    `json:"failed"`
}
