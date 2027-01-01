package gateway

import "github.com/shinerio/skillflow/core/hookcatalog/domain"

type ApplyRequest struct {
	ConfigPath      string
	BackupDir       string
	AgentName       string
	TargetOS        string // runtime.GOOS locally or rfs.RemoteOS() remotely
	Desired         []domain.ResolvedHook
	PrevManaged     []domain.ManagedSignature
	PreserveHookIDs []string // Hook IDs skipped (e.g. vault_locked) whose existing managed entries must stay untouched
	ForceOverwrite  bool
	DryRun          bool
	AllowSecretPush bool
}

type ApplyResult struct {
	ManagedSignatures []domain.ManagedSignature
	Conflicts         []domain.DriftConflict
	Warnings          []domain.CompatibilityWarning
	HasFileChanges    bool
	SidecarFiles      map[string][]byte // Auxiliary files to write relative to config dir
	SidecarDeletes    []string          // Auxiliary files to remove relative to config dir
}

type AgentHookAdapter interface {
	Dialect() string
	Capability() domain.AgentCapability
	ReadHooks(configPath string) ([]domain.ObservedNativeHook, error)
	ApplyHooks(req ApplyRequest) (*ApplyResult, error)
}

type AdapterRegistry interface {
	ForAgent(agentKind string, custom bool) AgentHookAdapter
	ListCapabilities() []domain.AgentCapability
}
