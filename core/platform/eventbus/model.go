package eventbus

import backupdomain "github.com/shinerio/skillflow/core/backup/domain"

type EventType string

const (
	EventBackupStarted      EventType = "backup.started"
	EventBackupProgress     EventType = "backup.progress"
	EventBackupCompleted    EventType = "backup.completed"
	EventBackupFailed       EventType = "backup.failed"
	EventSkillsUpdated      EventType = "skills.updated"
	EventSkillsUpdateFailed EventType = "skills.update_failed"
	EventStarSyncProgress   EventType = "star.sync.progress"
	EventStarSyncDone       EventType = "star.sync.done"

	EventGitSyncStarted   EventType = "git.sync.started"
	EventGitSyncCompleted EventType = "git.sync.completed"
	EventGitSyncFailed    EventType = "git.sync.failed"
	EventGitConflict      EventType = "git.conflict"

	EventAppUpdateAvailable         EventType = "app.update.available"
	EventAppUpdateDownloadDone      EventType = "app.update.download.done"
	EventAppUpdateDownloadFail      EventType = "app.update.download.fail"
	EventAppWindowVisibilityChanged EventType = "app.window.visibility.changed"

	EventMemoryContentChanged EventType = "memory:content:changed"
	EventMemoryPushCompleted  EventType = "memory:push:completed"
	EventMemoryStatusChanged  EventType = "memory:status:changed"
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

type AppWindowVisibilityPayload struct {
	Visible bool `json:"visible"`
}
