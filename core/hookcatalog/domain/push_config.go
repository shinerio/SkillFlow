package domain

import "time"

type AdapterMaturity string

const (
	MaturityVerified     AdapterMaturity = "verified"
	MaturityExperimental AdapterMaturity = "experimental"
	MaturityUnsupported  AdapterMaturity = "unsupported"
)

type AgentCapability struct {
	AgentKind         string            `json:"agentKind"`
	Maturity          AdapterMaturity   `json:"maturity"`
	SupportsHooks     bool              `json:"supportsHooks"`
	SupportedEvents   []HookEvent       `json:"supportedEvents"`
	SupportedHandlers []HookHandlerType `json:"supportedHandlers"`
	BlockingSemantics string            `json:"blockingSemantics"`
	Notes             string            `json:"notes,omitempty"`
}

func (c AgentCapability) SupportsEvent(ev HookEvent) bool {
	for _, item := range c.SupportedEvents {
		if item == ev {
			return true
		}
	}
	return false
}

func (c AgentCapability) SupportsHandler(ht HookHandlerType) bool {
	for _, item := range c.SupportedHandlers {
		if item == ht {
			return true
		}
	}
	return false
}

// ManagedSignature identifies one native hook entry written or adopted by SkillFlow.
type ManagedSignature struct {
	HookID      string `json:"hookId"`
	NativeEvent string `json:"nativeEvent"`
	Matcher     string `json:"matcher,omitempty"`
	HandlerType string `json:"handlerType"`
	Target      string `json:"target"`
	Signature   string `json:"signature"`
}

type CompatibilityWarning struct {
	HookID   string `json:"hookId,omitempty"`
	HookName string `json:"hookName,omitempty"`
	Code     string `json:"code"` // unsupported_event | unsupported_handler | vault_locked | secret_push_blocked | experimental_adapter
	Message  string `json:"message"`
}

type DriftConflict struct {
	AgentName       string `json:"agentName"`
	HookID          string `json:"hookId"`
	HookName        string `json:"hookName"`
	NativeEvent     string `json:"nativeEvent"`
	ExistingSummary string `json:"existingSummary"`
	Reason          string `json:"reason"`
}

const (
	PushStatusNeverPushed = "neverPushed"
	PushStatusPendingPush = "pendingPush"
	PushStatusSynced      = "synced"
	PushStatusError       = "error"
	PushStatusUnsupported = "unsupported"
)

// LocalTargetPushState is persisted per-agent inside <AppDataDir>/hooks_local.json (never synced).
type LocalTargetPushState struct {
	AutoPush          bool                   `json:"autoPush"`
	AllowSecretPush   *bool                  `json:"allowSecretPush,omitempty"` // nil defaults to true
	SelectedHookIDs   []string               `json:"selectedHookIds,omitempty"`
	ManagedSignatures []ManagedSignature     `json:"managedSignatures,omitempty"`
	LastPushedAt      time.Time              `json:"lastPushedAt,omitempty"`
	LastPushedHash    string                 `json:"lastPushedHash,omitempty"`
	LastError         string                 `json:"lastError,omitempty"`
	Warnings          []CompatibilityWarning `json:"warnings,omitempty"`
}

func (s LocalTargetPushState) SecretPushAllowed() bool {
	if s.AllowSecretPush == nil {
		return true
	}
	return *s.AllowSecretPush
}

type LocalHooksState struct {
	Version int                             `json:"version"`
	Targets map[string]LocalTargetPushState `json:"targets"`
}

func NewEmptyLocalHooksState() *LocalHooksState {
	return &LocalHooksState{
		Version: 1,
		Targets: map[string]LocalTargetPushState{},
	}
}

type ObservedNativeHook struct {
	AgentName      string            `json:"agentName"`
	NativeEvent    string            `json:"nativeEvent"`
	CanonicalEvent HookEvent         `json:"canonicalEvent,omitempty"`
	Matcher        string            `json:"matcher,omitempty"`
	HandlerType    HookHandlerType   `json:"handlerType"`
	Command        string            `json:"command,omitempty"`
	URL            string            `json:"url,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	Prompt         string            `json:"prompt,omitempty"`
	TimeoutSec     int               `json:"timeoutSec,omitempty"`
	FailClosed     bool              `json:"failClosed,omitempty"`
	Signature      string            `json:"signature"`
	IsManaged      bool              `json:"isManaged"`
	ManagedHookID  string            `json:"managedHookId,omitempty"`
}

type DryRunRequest struct {
	HookID      string `json:"hookId"`
	StdinJSON   string `json:"stdinJson"`
	ExecuteHTTP bool   `json:"executeHttp"`
	TimeoutSec  int    `json:"timeoutSec"`
}

type DryRunResult struct {
	ExitCode           int    `json:"exitCode"`
	Stdout             string `json:"stdout"`
	Stderr             string `json:"stderr"`
	DurationMs         int64  `json:"durationMs"`
	Simulated          bool   `json:"simulated"`
	HTTPStatus         int    `json:"httpStatus,omitempty"`
	MaskedSecretsCount int    `json:"maskedSecretsCount,omitempty"`
	Blocked            bool   `json:"blocked"`
	Notes              string `json:"notes,omitempty"`
}
