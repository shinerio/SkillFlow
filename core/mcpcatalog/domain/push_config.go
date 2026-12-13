package domain

import (
	"strings"
	"time"
)

type PushMode string

const (
	PushModeMerge    PushMode = "merge"
	PushModeTakeover PushMode = "takeover"
)

func NormalizePushMode(raw string) PushMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(PushModeTakeover):
		return PushModeTakeover
	default:
		return PushModeMerge
	}
}

type AgentPushConfig struct {
	Mode     PushMode `json:"mode"`
	AutoPush bool     `json:"autoPush"`
}

type AgentPushState struct {
	ManagedServers []string  `json:"managedServers,omitempty"`
	LastPushedAt   time.Time `json:"lastPushedAt,omitempty"`
	LastPushedHash string    `json:"lastPushedHash,omitempty"`
}

type SyncStatus string

const (
	SyncStatusSynced         SyncStatus = "synced"
	SyncStatusIdle           SyncStatus = "idle"
	SyncStatusManual         SyncStatus = "manual"
	SyncStatusPendingPush    SyncStatus = "pendingPush"
	SyncStatusPendingSecrets SyncStatus = "pendingSecrets"
	SyncStatusNeverPushed    SyncStatus = "neverPushed"
)

type PushConflict struct {
	AgentName  string `json:"agentName"`
	ServerName string `json:"serverName"`
}

// ObservedAgentServer represents an MCP server entry discovered directly in an agent's config file on disk.
type ObservedAgentServer struct {
	Name      string
	Transport TransportType
	Command   string
	Args      []string
	Env       map[string]string
	URL       string
	Headers   map[string]string
	Enabled   bool
}
