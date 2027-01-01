package domain

import (
	"errors"
	"strings"
	"time"
)

type AuthMethod string

const (
	AuthSSHAgent      AuthMethod = "ssh_agent"
	AuthSSHConfig     AuthMethod = "ssh_config"
	AuthLocalKeyFile  AuthMethod = "local_key_file"
	AuthVaultKey      AuthMethod = "vault_key"
	AuthVaultPassword AuthMethod = "vault_password"
)

func NormalizeAuthMethod(raw string) AuthMethod {
	switch AuthMethod(strings.ToLower(strings.TrimSpace(raw))) {
	case AuthSSHAgent:
		return AuthSSHAgent
	case AuthSSHConfig:
		return AuthSSHConfig
	case AuthLocalKeyFile:
		return AuthLocalKeyFile
	case AuthVaultKey:
		return AuthVaultKey
	case AuthVaultPassword:
		return AuthVaultPassword
	default:
		return AuthSSHAgent
	}
}

type ConnectionState string

const (
	StateDisconnected ConnectionState = "disconnected"
	StateConnecting   ConnectionState = "connecting"
	StateConnected    ConnectionState = "connected"
	StateVaultLocked  ConnectionState = "vault_locked"
	StateHostKeyCheck ConnectionState = "host_key_untrusted"
	StateAuthFailed   ConnectionState = "auth_failed"
	StateUnreachable  ConnectionState = "unreachable"
)

var (
	ErrHostNotFound        = errors.New("remote host not found")
	ErrInvalidHostConfig   = errors.New("invalid remote host configuration")
	ErrHostOffline         = errors.New("remote host is not connected")
	ErrAgentNotFoundOnHost = errors.New("agent not found on remote host")
	ErrRevisionConflict    = errors.New("remote managed state revision conflict")
)

const RemoteManagedStateSchemaVersion = 1

// RemoteHost is the cross-device synced topology for one SSH-managed remote host.
// Stored in <AppDataDir>/hosts/hosts.json. Never stores plaintext secrets or
// controller-local filesystem paths.
type RemoteHost struct {
	ID              string                 `json:"id"`
	Name            string                 `json:"name"`
	Tags            []string               `json:"tags,omitempty"`
	Enabled         bool                   `json:"enabled"`
	SSH             SSHConfig              `json:"ssh"`
	RemoteOS        string                 `json:"remoteOs"`
	RemoteHome      string                 `json:"remoteHome"`
	AutoSyncOnline  bool                   `json:"autoSyncOnline"`
	Agents          []RemoteAgentProfile   `json:"agents"`
	PersonaRoots    PersonaPlatformRoots   `json:"personaRoots"`
	PersonaBindings []RemotePersonaBinding `json:"personaBindings,omitempty"`
	CreatedAt       time.Time              `json:"createdAt"`
	UpdatedAt       time.Time              `json:"updatedAt"`
}

type SSHConfig struct {
	Host              string     `json:"host"`
	Port              int        `json:"port"`
	User              string     `json:"user"`
	AuthMethod        AuthMethod `json:"authMethod"`
	SSHConfigAlias    string     `json:"sshConfigAlias,omitempty"`
	ProxyJump         string     `json:"proxyJump,omitempty"`
	ConnectTimeoutSec int        `json:"connectTimeoutSec"`
}

type RemoteAgentProfile struct {
	Name          string   `json:"name"`
	Kind          string   `json:"kind"` // builtin agent kind or "custom"
	ScanDirs      []string `json:"scanDirs"`
	PushDir       string   `json:"pushDir"`
	MemoryPath    string   `json:"memoryPath"`
	RulesDir      string   `json:"rulesDir"`
	AgentsDir       string   `json:"agentsDir"`
	MCPConfigPath   string   `json:"mcpConfigPath"`
	HooksConfigPath string   `json:"hooksConfigPath,omitempty"`
	Enabled         bool     `json:"enabled"`
	Custom        bool     `json:"custom"`
}

type PersonaPlatformRoots struct {
	Orca     string `json:"orca,omitempty"`
	OpenClaw string `json:"openclaw,omitempty"`
	Hermes   string `json:"hermes,omitempty"`
}

type RemotePersonaBinding struct {
	PersonaID  string `json:"personaId"`
	RemotePath string `json:"remotePath"`
	HostBotID  string `json:"hostBotId,omitempty"`
	AutoSync   bool   `json:"autoSync"`
}

// HostSecretBundle is encrypted with core/platform/vault into hosts/hosts_secrets.sfenc.
type HostSecretBundle struct {
	Version int                   `json:"version"`
	Hosts   map[string]HostSecret `json:"hosts"`
}

type HostSecret struct {
	Password      string `json:"password,omitempty"`
	PrivateKeyPEM string `json:"privateKeyPem,omitempty"`
	Passphrase    string `json:"passphrase,omitempty"`
}

// LocalHostOverrides is stored in hosts/hosts_local.json (never synced).
type LocalHostOverrides struct {
	Hosts map[string]LocalHostOverride `json:"hosts"`
}

type LocalHostOverride struct {
	LocalKeyPath       string    `json:"localKeyPath,omitempty"`
	HostKeyFingerprint string    `json:"hostKeyFingerprint,omitempty"`
	LastConnectedAt    time.Time `json:"lastConnectedAt,omitempty"`
	LastLatencyMs      int64     `json:"lastLatencyMs,omitempty"`
	Hidden             bool      `json:"hidden,omitempty"`
}

// RemoteManagedState is the single source of truth persisted on the remote host
// at <remoteHome>/.skillflow/managed_state.json. It never stores plaintext secrets.
type RemoteManagedState struct {
	SchemaVersion    int                                      `json:"schemaVersion"`
	Revision         int64                                    `json:"revision"`
	UpdatedAt        time.Time                                `json:"updatedAt"`
	UpdatedBy        string                                   `json:"updatedBy,omitempty"`
	SkillInstalls    map[string]map[string]RemoteSkillInstall `json:"skillInstalls,omitempty"`
	MemoryStates     map[string]RemoteMemoryState             `json:"memoryStates,omitempty"`
	SubagentInstalls map[string][]string                      `json:"subagentInstalls,omitempty"`
	MCPStates        map[string]RemoteMCPState                `json:"mcpStates,omitempty"`
	HookStates       map[string]RemoteHookState               `json:"hookStates,omitempty"`
	PersonaStates    map[string]RemotePersonaSyncState        `json:"personaStates,omitempty"`
}

func NewEmptyManagedState() *RemoteManagedState {
	return &RemoteManagedState{
		SchemaVersion:    RemoteManagedStateSchemaVersion,
		SkillInstalls:    map[string]map[string]RemoteSkillInstall{},
		MemoryStates:     map[string]RemoteMemoryState{},
		SubagentInstalls: map[string][]string{},
		MCPStates:        map[string]RemoteMCPState{},
		HookStates:       map[string]RemoteHookState{},
		PersonaStates:    map[string]RemotePersonaSyncState{},
	}
}

func (s *RemoteManagedState) EnsureMaps() {
	if s.SchemaVersion == 0 {
		s.SchemaVersion = RemoteManagedStateSchemaVersion
	}
	if s.SkillInstalls == nil {
		s.SkillInstalls = map[string]map[string]RemoteSkillInstall{}
	}
	if s.MemoryStates == nil {
		s.MemoryStates = map[string]RemoteMemoryState{}
	}
	if s.SubagentInstalls == nil {
		s.SubagentInstalls = map[string][]string{}
	}
	if s.MCPStates == nil {
		s.MCPStates = map[string]RemoteMCPState{}
	}
	if s.HookStates == nil {
		s.HookStates = map[string]RemoteHookState{}
	}
	if s.PersonaStates == nil {
		s.PersonaStates = map[string]RemotePersonaSyncState{}
	}
}

type RemoteSkillInstall struct {
	Mode        string    `json:"mode"` // always "copy" for SSH hosts
	SkillName   string    `json:"skillName"`
	ContentHash string    `json:"contentHash,omitempty"`
	InstalledAt time.Time `json:"installedAt"`
}

type RemoteMemoryState struct {
	Mode           string    `json:"mode"` // "merge" | "takeover"
	AutoPush       bool      `json:"autoPush"`
	LastPushedAt   time.Time `json:"lastPushedAt,omitempty"`
	LastPushedHash string    `json:"lastPushedHash,omitempty"`
}

type RemoteMCPState struct {
	Mode           string    `json:"mode"` // "merge" | "takeover"
	AutoPush       bool      `json:"autoPush"`
	ManagedServers []string  `json:"managedServers,omitempty"`
	LastPushedAt   time.Time `json:"lastPushedAt,omitempty"`
	LastPushedHash string    `json:"lastPushedHash,omitempty"`
}

type RemoteHookSignature struct {
	HookID      string `json:"hookId"`
	NativeEvent string `json:"nativeEvent"`
	Matcher     string `json:"matcher,omitempty"`
	HandlerType string `json:"handlerType"`
	Target      string `json:"target"`
	Signature   string `json:"signature"`
}

type RemoteHookWarning struct {
	HookID   string `json:"hookId,omitempty"`
	HookName string `json:"hookName,omitempty"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

type RemoteHookState struct {
	AutoPush          bool                  `json:"autoPush"`
	AllowSecretPush   *bool                 `json:"allowSecretPush,omitempty"`
	SelectedHookIDs   []string              `json:"selectedHookIds,omitempty"`
	ManagedSignatures []RemoteHookSignature `json:"managedSignatures,omitempty"`
	LastPushedAt      time.Time             `json:"lastPushedAt,omitempty"`
	LastPushedHash    string                `json:"lastPushedHash,omitempty"`
	LastError         string                `json:"lastError,omitempty"`
	Warnings          []RemoteHookWarning   `json:"warnings,omitempty"`
}

func (s RemoteHookState) SecretPushAllowed() bool {
	if s.AllowSecretPush == nil {
		return true
	}
	return *s.AllowSecretPush
}

type PersonaFileBaseRecord struct {
	Hash      string    `json:"hash"`
	Encrypted bool      `json:"encrypted,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type PersonaConflictRecord struct {
	RelPath    string    `json:"relPath"`
	Kind       string    `json:"kind"`
	Encrypted  bool      `json:"encrypted,omitempty"`
	DetectedAt time.Time `json:"detectedAt"`
}

type RemotePersonaSyncState struct {
	PersonaID     string                           `json:"personaId"`
	RemotePath    string                           `json:"remotePath"`
	LastSyncedAt  time.Time                        `json:"lastSyncedAt,omitempty"`
	LastSyncError string                           `json:"lastSyncError,omitempty"`
	Files         map[string]PersonaFileBaseRecord `json:"files,omitempty"`
	Conflicts     map[string]PersonaConflictRecord `json:"conflicts,omitempty"`
}

// RemoteHostCacheSnapshot is stored locally at <AppDataDir>/cache/remote_hosts/<hostId>.json.
type RemoteHostCacheSnapshot struct {
	HostID   string              `json:"hostId"`
	CachedAt time.Time           `json:"cachedAt"`
	State    *RemoteManagedState `json:"state,omitempty"`
}

// PersonaStateKey builds a stable key for one persona bound to a remote path.
func PersonaStateKey(personaID, remotePath string) string {
	return strings.TrimSpace(personaID) + "@" + strings.TrimSpace(strings.ReplaceAll(remotePath, "\\", "/"))
}

// --- Frontend / Application DTOs ---

type RemoteHostSummary struct {
	ID                  string          `json:"id"`
	Name                string          `json:"name"`
	Tags                []string        `json:"tags"`
	Enabled             bool            `json:"enabled"`
	Hidden              bool            `json:"hidden"`
	EndpointLabel       string          `json:"endpointLabel"`
	AuthMethod          AuthMethod      `json:"authMethod"`
	RemoteOS            string          `json:"remoteOs"`
	RemoteHome          string          `json:"remoteHome"`
	AutoSyncOnline      bool            `json:"autoSyncOnline"`
	State               ConnectionState `json:"state"`
	LatencyMs           int64           `json:"latencyMs,omitempty"`
	LastConnectedAt     string          `json:"lastConnectedAt,omitempty"`
	LastSyncedStateAt   string          `json:"lastSyncedStateAt,omitempty"`
	LastError           string          `json:"lastError,omitempty"`
	PendingFingerprint  string          `json:"pendingFingerprint,omitempty"`
	HostKeyFingerprint  string          `json:"hostKeyFingerprint,omitempty"`
	AgentCount          int             `json:"agentCount"`
	EnabledAgentCount   int             `json:"enabledAgentCount"`
	PersonaBindingCount int             `json:"personaBindingCount"`
	OutdatedSkillCount  int             `json:"outdatedSkillCount"`
}

type RemoteHostDetail struct {
	RemoteHostSummary
	SSH             SSHConfig              `json:"ssh"`
	LocalKeyPath    string                 `json:"localKeyPath,omitempty"`
	HasVaultSecret  bool                   `json:"hasVaultSecret"`
	Agents          []RemoteAgentProfile   `json:"agents"`
	PersonaRoots    PersonaPlatformRoots   `json:"personaRoots"`
	PersonaBindings []RemotePersonaBinding `json:"personaBindings"`
}

type SecretUpdate struct {
	Password      string `json:"password,omitempty"`
	PrivateKeyPEM string `json:"privateKeyPem,omitempty"`
	Passphrase    string `json:"passphrase,omitempty"`
	Clear         bool   `json:"clear,omitempty"`
}

type SaveRemoteHostCommand struct {
	ID                 string                `json:"id,omitempty"`
	Name               string                `json:"name"`
	Tags               []string              `json:"tags,omitempty"`
	Enabled            bool                  `json:"enabled"`
	AutoSyncOnline     bool                  `json:"autoSyncOnline"`
	SSH                SSHConfig             `json:"ssh"`
	LocalKeyPath       string                `json:"localKeyPath,omitempty"`
	TrustedFingerprint string                `json:"trustedFingerprint,omitempty"`
	SecretUpdate       *SecretUpdate         `json:"secretUpdate,omitempty"`
	Agents             []RemoteAgentProfile  `json:"agents,omitempty"`
	PersonaRoots       *PersonaPlatformRoots `json:"personaRoots,omitempty"`
}

type TestHostConnectionCommand struct {
	HostID             string        `json:"hostId,omitempty"`
	SSH                SSHConfig     `json:"ssh"`
	LocalKeyPath       string        `json:"localKeyPath,omitempty"`
	TrustedFingerprint string        `json:"trustedFingerprint,omitempty"`
	SecretUpdate       *SecretUpdate `json:"secretUpdate,omitempty"`
}

type HostConnectionTestResult struct {
	OK                 bool   `json:"ok"`
	NeedsHostKeyTrust  bool   `json:"needsHostKeyTrust,omitempty"`
	HostKeyMismatch    bool   `json:"hostKeyMismatch,omitempty"`
	VaultLocked        bool   `json:"vaultLocked,omitempty"`
	Fingerprint        string `json:"fingerprint,omitempty"`
	ExpectedFingerprint string `json:"expectedFingerprint,omitempty"`
	KeyType            string `json:"keyType,omitempty"`
	RemoteOS           string `json:"remoteOs,omitempty"`
	RemoteHome         string `json:"remoteHome,omitempty"`
	LatencyMs          int64  `json:"latencyMs,omitempty"`
	Error              string `json:"error,omitempty"`
}

type DiscoveredRemoteAgent struct {
	Kind              string   `json:"kind"`
	Name              string   `json:"name"`
	ScanDirs          []string `json:"scanDirs"`
	PushDir           string   `json:"pushDir"`
	MemoryPath        string   `json:"memoryPath"`
	RulesDir          string   `json:"rulesDir"`
	AgentsDir         string   `json:"agentsDir"`
	MCPConfigPath     string   `json:"mcpConfigPath"`
	HooksConfigPath   string   `json:"hooksConfigPath,omitempty"`
	ExistsOnHost      bool     `json:"existsOnHost"`
	AlreadyConfigured bool     `json:"alreadyConfigured"`
}

type BatchTargetOpResult struct {
	TargetKey    string `json:"targetKey"`
	HostID       string `json:"hostId"`
	AgentName    string `json:"agentName"`
	OK           bool   `json:"ok"`
	ErrorCode    string `json:"errorCode,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}
