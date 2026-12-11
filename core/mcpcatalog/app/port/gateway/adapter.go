package gateway

import "github.com/shinerio/skillflow/core/mcpcatalog/domain"

type ApplyOperation string

const (
	// ApplyOperationUpsert adds or updates Desired entries while preserving all other entries (both managed and unmanaged).
	ApplyOperationUpsert ApplyOperation = "upsert"
	// ApplyOperationReconcile adds or updates Desired entries, removes PrevManaged entries not in Desired (unless in PreserveManaged), and preserves unmanaged entries.
	ApplyOperationReconcile ApplyOperation = "reconcile"
	// ApplyOperationTakeover replaces the entire MCP servers collection in the target config with Desired.
	ApplyOperationTakeover ApplyOperation = "takeover"
)

type ApplyRequest struct {
	ConfigPath      string
	BackupDir       string
	AgentName       string
	Operation       ApplyOperation
	Desired         []domain.ResolvedMCPServer
	PrevManaged     []string
	PreserveManaged []string
	ForceOverwrite  []string
	ForceAll        bool
	DryRun          bool
}

type ApplyResult struct {
	ManagedServers []string
	Conflicts      []string
	Warnings       []string
}

type AgentConfigAdapter interface {
	ReadServers(configPath string) ([]domain.ObservedAgentServer, error)
	ApplyServers(req ApplyRequest) (*ApplyResult, error)
	RemoveServer(configPath, backupDir, agentName, serverName string) (bool, error)
}

type AdapterRegistry interface {
	ForAgent(agentName string, custom bool) AgentConfigAdapter
}
