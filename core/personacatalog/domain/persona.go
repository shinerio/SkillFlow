package domain

import (
	"errors"
	"path"
	"strings"
	"time"
)

type Platform string

const (
	PlatformOrca     Platform = "orca"
	PlatformOpenClaw Platform = "openclaw"
	PlatformHermes   Platform = "hermes"
	PlatformCustom   Platform = "custom"
)

func ParsePlatform(raw string) Platform {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(PlatformOrca):
		return PlatformOrca
	case string(PlatformOpenClaw):
		return PlatformOpenClaw
	case string(PlatformHermes):
		return PlatformHermes
	default:
		return PlatformCustom
	}
}

type SyncStatus string

const (
	SyncStatusSynced       SyncStatus = "synced"
	SyncStatusLocalAhead   SyncStatus = "local_ahead"
	SyncStatusMirrorAhead  SyncStatus = "mirror_ahead"
	SyncStatusDiverged     SyncStatus = "diverged"
	SyncStatusConflict     SyncStatus = "conflict"
	SyncStatusLockedSecret SyncStatus = "locked_secret"
	SyncStatusUnbound      SyncStatus = "unbound"
)

type ConflictKind string

const (
	ConflictBothModified             ConflictKind = "both_modified"
	ConflictLocalModifiedMirrorDel   ConflictKind = "local_modified_mirror_deleted"
	ConflictMirrorModifiedLocalDel   ConflictKind = "mirror_modified_local_deleted"
)

type FileGroup string

const (
	FileGroupCore   FileGroup = "core"
	FileGroupMemory FileGroup = "memory"
	FileGroupSkills FileGroup = "skills"
	FileGroupSecret FileGroup = "secret"
	FileGroupOther  FileGroup = "other"
)

var (
	ErrPersonaNotFound      = errors.New("persona not found")
	ErrPersonaAlreadyBound  = errors.New("local directory is already managed by a persona")
	ErrInvalidRelPath       = errors.New("invalid relative path")
	ErrFileConflict         = errors.New("file has been modified locally since last sync")
	ErrConflictNotFound     = errors.New("conflict not found")
	ErrPersonaNotBound      = errors.New("persona is not bound to a local directory")
	ErrInvalidLocalPath     = errors.New("invalid local directory path")
	ErrLocalDirMissing      = errors.New("local persona directory does not exist; restore or re-bind it first")
	ErrOrcaBotNotRegistered = errors.New("orca bot is not registered at target path (bot.json not found); create the bot in Orca first")
	ErrSkillNotFound        = errors.New("persona skill not found")
	ErrUnsupportedOperation = errors.New("unsupported operation")
)

type SyncRules struct {
	Include   []string `json:"include,omitempty"`
	Exclude   []string `json:"exclude,omitempty"`
	Encrypted []string `json:"encrypted,omitempty"`
}

// Persona is the cross-device synced metadata stored in personas/<id>/persona.json.
// It must never contain machine-specific absolute paths or plaintext secrets.
type Persona struct {
	ID          string     `json:"id"`
	Platform    Platform   `json:"platform"`
	Slug        string     `json:"slug"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Avatar      string     `json:"avatar,omitempty"`
	Agent       string     `json:"agent,omitempty"`
	SyncRules   *SyncRules `json:"syncRules,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// LocalBinding is stored in personas_local.json (never synced to cloud/Git).
type LocalBinding struct {
	PersonaID     string    `json:"personaId"`
	LocalPath     string    `json:"localPath"`
	HostBotID     string    `json:"hostBotId,omitempty"`
	AutoSync      *bool     `json:"autoSync,omitempty"`
	LastSyncedAt  time.Time `json:"lastSyncedAt,omitempty"`
	LastSyncError string    `json:"lastSyncError,omitempty"`
}

// AutoSyncEnabled reports whether automatic sync is enabled for this local
// binding. Legacy bindings without an explicit autoSync field default to true.
func (b LocalBinding) AutoSyncEnabled() bool {
	if b.AutoSync == nil {
		return true
	}
	return *b.AutoSync
}

type PlatformRoots struct {
	Orca     string `json:"orca"`
	OpenClaw string `json:"openclaw"`
	Hermes   string `json:"hermes"`
}

// LocalState is persisted in personas_local.json (excluded from cloud backup).
type LocalState struct {
	PlatformRoots PlatformRoots           `json:"platformRoots"`
	Bindings      map[string]LocalBinding `json:"bindings"`
}

// FileBaseRecord records the plaintext SHA-256 hash of a managed file at the
// last completed sync point. Stored inside sync_state_local.json (local-only).
type FileBaseRecord struct {
	Hash      string    `json:"hash"`
	Encrypted bool      `json:"encrypted,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// SyncBaseState is stored per persona in personas/<id>/sync_state_local.json.
type SyncBaseState struct {
	Files     map[string]FileBaseRecord `json:"files"`
	Conflicts map[string]ConflictRecord `json:"conflicts,omitempty"`
}

type ConflictRecord struct {
	RelPath   string       `json:"relPath"`
	Kind      ConflictKind `json:"kind"`
	Encrypted bool         `json:"encrypted,omitempty"`
	DetectedAt time.Time   `json:"detectedAt"`
}

type DiscoveredPersona struct {
	Platform           Platform `json:"platform"`
	Slug               string   `json:"slug"`
	Name               string   `json:"name"`
	Agent              string   `json:"agent,omitempty"`
	Avatar             string   `json:"avatar,omitempty"`
	LocalPath          string   `json:"localPath"`
	FileCount          int      `json:"fileCount"`
	SkillCount         int      `json:"skillCount"`
	HasSecrets         bool     `json:"hasSecrets"`
	AlreadyManaged     bool     `json:"alreadyManaged"`
	MatchedPersonaID   string   `json:"matchedPersonaId,omitempty"`
	MatchedPersonaName string   `json:"matchedPersonaName,omitempty"`
}

type PersonaFileEntry struct {
	RelPath    string    `json:"relPath"`
	Group      FileGroup `json:"group"`
	Encrypted  bool      `json:"encrypted"`
	Locked     bool      `json:"locked"`
	InLocal    bool      `json:"inLocal"`
	InMirror   bool      `json:"inMirror"`
	Status     string    `json:"status"` // synced | local_ahead | mirror_ahead | conflict | locked_secret
	Size       int64     `json:"size"`
}

type PersonaSkillEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	RelDir      string `json:"relDir"`
}

type ConflictView struct {
	RelPath       string       `json:"relPath"`
	Kind          ConflictKind `json:"kind"`
	Encrypted     bool         `json:"encrypted"`
	Locked        bool         `json:"locked"`
	LocalExists   bool         `json:"localExists"`
	MirrorExists  bool         `json:"mirrorExists"`
	LocalContent  string       `json:"localContent"`
	MirrorContent string       `json:"mirrorContent"`
}

type PersonaHostBindingView struct {
	HostID        string     `json:"hostId"`
	HostName      string     `json:"hostName"`
	IsLocal       bool       `json:"isLocal"`
	HostState     string     `json:"hostState"`
	TargetPath    string     `json:"targetPath"`
	AutoSync      bool       `json:"autoSync"`
	SyncStatus    SyncStatus `json:"syncStatus"`
	LocalAhead    int        `json:"localAhead"`
	MirrorAhead   int        `json:"mirrorAhead"`
	ConflictCount int        `json:"conflictCount"`
	LockedCount   int        `json:"lockedCount"`
	LastSyncedAt  string     `json:"lastSyncedAt,omitempty"`
	LastSyncError string     `json:"lastSyncError,omitempty"`
}

type PersonaSummary struct {
	ID            string                   `json:"id"`
	Platform      Platform                 `json:"platform"`
	Slug          string                   `json:"slug"`
	Name          string                   `json:"name"`
	Description   string                   `json:"description,omitempty"`
	Avatar        string                   `json:"avatar,omitempty"`
	Agent         string                   `json:"agent,omitempty"`
	Bound         bool                     `json:"bound"`
	AutoSync      bool                     `json:"autoSync"`
	LocalPath     string                   `json:"localPath,omitempty"`
	SyncStatus    SyncStatus               `json:"syncStatus"`
	FileCount     int                      `json:"fileCount"`
	MemoryCount   int                      `json:"memoryCount"`
	SkillCount    int                      `json:"skillCount"`
	SecretCount   int                      `json:"secretCount"`
	ConflictCount int                      `json:"conflictCount"`
	LockedCount   int                      `json:"lockedCount"`
	LocalAhead    int                      `json:"localAhead"`
	MirrorAhead   int                      `json:"mirrorAhead"`
	LastSyncedAt  string                   `json:"lastSyncedAt,omitempty"`
	LastSyncError string                   `json:"lastSyncError,omitempty"`
	UpdatedAt     string                   `json:"updatedAt,omitempty"`
	HostBindings  []PersonaHostBindingView `json:"hostBindings,omitempty"`
}

type PersonaDetail struct {
	PersonaSummary
	Files     []PersonaFileEntry  `json:"files"`
	Skills    []PersonaSkillEntry `json:"skills"`
	Conflicts []ConflictView      `json:"conflicts"`
}

type SyncReport struct {
	PersonaID         string   `json:"personaId"`
	LocalToMirror     []string `json:"localToMirror"`
	MirrorToLocal     []string `json:"mirrorToLocal"`
	DeletedFromMirror []string `json:"deletedFromMirror"`
	DeletedFromLocal  []string `json:"deletedFromLocal"`
	Conflicts         []string `json:"conflicts"`
	LockedSecrets     []string `json:"lockedSecrets"`
}

// CleanRelPath normalizes a persona-relative path to clean forward slashes and
// rejects absolute paths or parent-directory escapes.
func CleanRelPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	trimmed = strings.TrimPrefix(trimmed, "./")
	if trimmed == "" || strings.HasPrefix(trimmed, "/") {
		return "", ErrInvalidRelPath
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", ErrInvalidRelPath
	}
	return cleaned, nil
}

// ClassifyFileGroup groups a normalized relative path for structured UI display.
func ClassifyFileGroup(rel string, encrypted bool) FileGroup {
	if encrypted {
		return FileGroupSecret
	}
	lower := strings.ToLower(rel)
	switch lower {
	case "agents.md", "soul.md", "claude.md", "user.md", "identity.md", "tools.md", "heartbeat.md", "bot.json":
		return FileGroupCore
	case "memory.md":
		return FileGroupMemory
	}
	if strings.HasPrefix(lower, "memory/") || strings.HasPrefix(lower, "memories/") {
		return FileGroupMemory
	}
	if strings.HasPrefix(lower, "skills/") {
		return FileGroupSkills
	}
	return FileGroupOther
}
