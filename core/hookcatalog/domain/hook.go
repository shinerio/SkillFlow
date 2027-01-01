package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

type HookEvent string

const (
	EventSessionStart      HookEvent = "session_start"
	EventSessionEnd        HookEvent = "session_end"
	EventUserPromptSubmit  HookEvent = "user_prompt_submit"
	EventPreToolUse        HookEvent = "pre_tool_use"
	EventPostToolUse       HookEvent = "post_tool_use"
	EventPermissionRequest HookEvent = "permission_request"
	EventStop              HookEvent = "stop"
	EventError             HookEvent = "error"
)

func AllHookEvents() []HookEvent {
	return []HookEvent{
		EventSessionStart,
		EventSessionEnd,
		EventUserPromptSubmit,
		EventPreToolUse,
		EventPostToolUse,
		EventPermissionRequest,
		EventStop,
		EventError,
	}
}

func IsValidHookEvent(ev HookEvent) bool {
	for _, item := range AllHookEvents() {
		if item == ev {
			return true
		}
	}
	return false
}

type HookHandlerType string

const (
	HandlerCommand HookHandlerType = "command"
	HandlerHTTP    HookHandlerType = "http"
	HandlerPrompt  HookHandlerType = "prompt"
)

func IsValidHandlerType(t HookHandlerType) bool {
	switch t {
	case HandlerCommand, HandlerHTTP, HandlerPrompt:
		return true
	default:
		return false
	}
}

const (
	CapabilityShell     = "shell"
	CapabilityFileWrite = "file_write"
	CapabilityFileRead  = "file_read"
	CapabilityMCP       = "mcp"
)

func AllCapabilities() []string {
	return []string{CapabilityShell, CapabilityFileWrite, CapabilityFileRead, CapabilityMCP}
}

type HookMatcher struct {
	Capabilities []string `json:"capabilities,omitempty"`
	Pattern      string   `json:"pattern,omitempty"`
}

type HookHandler struct {
	Type       HookHandlerType   `json:"type"`
	Command    string            `json:"command,omitempty"`
	URL        string            `json:"url,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Prompt     string            `json:"prompt,omitempty"`
	TimeoutSec int               `json:"timeoutSec,omitempty"`
	FailClosed bool              `json:"failClosed,omitempty"`
}

type AgentHookOverride struct {
	Event   HookEvent    `json:"event,omitempty"`
	Matcher *HookMatcher `json:"matcher,omitempty"`
	Command string       `json:"command,omitempty"`
	Enabled *bool        `json:"enabled,omitempty"`
}

// Hook is the canonical synced definition persisted at <AppDataDir>/hooks/<id>/hook.json.
// Machine-specific absolute paths must not be persisted here; reference bundle scripts
// via ${HOOK_DIR}/scripts/<name>.
type Hook struct {
	ID               string                       `json:"id"`
	Name             string                       `json:"name"`
	Description      string                       `json:"description,omitempty"`
	Category         string                       `json:"category,omitempty"`
	Enabled          bool                         `json:"enabled"`
	Event            HookEvent                    `json:"event"`
	Matcher          HookMatcher                  `json:"matcher,omitempty"`
	Handler          HookHandler                  `json:"handler"`
	Env              map[string]string            `json:"env,omitempty"`
	SecretEnvKeys    []string                     `json:"secretEnvKeys,omitempty"`
	SecretHeaderKeys []string                     `json:"secretHeaderKeys,omitempty"`
	AgentOverrides   map[string]AgentHookOverride `json:"agentOverrides,omitempty"`
	SourceRepoURL    string                       `json:"sourceRepoUrl,omitempty"`
	SourceSubPath    string                       `json:"sourceSubPath,omitempty"`
	LogicalKey       string                       `json:"logicalKey,omitempty"`
	Tags             []string                     `json:"tags,omitempty"`
	CreatedAt        time.Time                    `json:"createdAt"`
	UpdatedAt        time.Time                    `json:"updatedAt"`
}

type HookIndexEntry struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Category  string    `json:"category,omitempty"`
	Enabled   bool      `json:"enabled"`
	Event     HookEvent `json:"event"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type HookIndex struct {
	Version int              `json:"version"`
	Hooks   []HookIndexEntry `json:"hooks"`
}

type HookSecretPayload struct {
	Version int               `json:"version"`
	Env     map[string]string `json:"env,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// ResolvedHook is the runtime-expanded representation passed to AgentHookAdapters.
type ResolvedHook struct {
	Hook          Hook
	HookDir       string // absolute local or remote bundle dir for ${HOOK_DIR} expansion
	SecretEnv     map[string]string
	SecretHeaders map[string]string
	Scripts       []string
}

func (h *Hook) HasSecrets() bool {
	return len(h.SecretEnvKeys) > 0 || len(h.SecretHeaderKeys) > 0
}

func (rh ResolvedHook) HasSecrets() bool {
	return rh.Hook.HasSecrets() || len(rh.SecretEnv) > 0 || len(rh.SecretHeaders) > 0
}

// EffectiveForAgent resolves per-agent overrides, checking explicit agent name keys
// first and falling back to agent kind / dialect keys.
func (h *Hook) EffectiveForAgent(agentKeys ...string) (HookEvent, HookMatcher, HookHandler, bool) {
	ev := h.Event
	matcher := HookMatcher{
		Capabilities: append([]string(nil), h.Matcher.Capabilities...),
		Pattern:      h.Matcher.Pattern,
	}
	handler := h.Handler
	if len(h.Handler.Headers) > 0 {
		handler.Headers = make(map[string]string, len(h.Handler.Headers))
		for k, v := range h.Handler.Headers {
			handler.Headers[k] = v
		}
	}
	enabled := h.Enabled

	for _, rawKey := range agentKeys {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		if key == "" {
			continue
		}
		if ov, ok := h.AgentOverrides[key]; ok {
			if ov.Enabled != nil {
				enabled = *ov.Enabled
			}
			if ov.Event != "" && IsValidHookEvent(ov.Event) {
				ev = ov.Event
			}
			if ov.Matcher != nil {
				matcher = HookMatcher{
					Capabilities: append([]string(nil), ov.Matcher.Capabilities...),
					Pattern:      ov.Matcher.Pattern,
				}
			}
			if strings.TrimSpace(ov.Command) != "" {
				handler.Command = strings.TrimSpace(ov.Command)
			}
			break
		}
	}
	return ev, matcher, handler, enabled
}

var (
	hookIDRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	envKeyRe      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	nonSlugRe     = regexp.MustCompile(`[^a-z0-9_-]+`)
	homeAbsPathRe = regexp.MustCompile(`(?i)(^|[\s"'=])(/Users/[^/\s]+|/home/[^/\s]+|[A-Z]:[/\\]Users[/\\][^/\\\s]+)`)
)

func IsValidEnvKey(key string) bool {
	return envKeyRe.MatchString(key)
}

func ContainsMachineHomePath(raw string) bool {
	return homeAbsPathRe.MatchString(raw)
}

func SanitizeHookID(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "-")
	s = nonSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-_")
	if len(s) > 64 {
		s = strings.Trim(s[:64], "-_")
	}
	if s == "" || !hookIDRe.MatchString(s) {
		return ""
	}
	return s
}

func ValidateScriptName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("%w: script name is required", ErrInvalidScriptName)
	}
	if strings.Contains(trimmed, "/") || strings.Contains(trimmed, "\\") || strings.Contains(trimmed, "..") {
		return fmt.Errorf("%w: script name must be a plain file name", ErrInvalidScriptName)
	}
	if trimmed == "." || trimmed == ".." {
		return fmt.Errorf("%w: invalid script name", ErrInvalidScriptName)
	}
	return nil
}

func NormalizeHook(h *Hook) {
	if h == nil {
		return
	}
	h.Name = strings.TrimSpace(h.Name)
	h.ID = SanitizeHookID(h.ID)
	if h.ID == "" && h.Name != "" {
		h.ID = SanitizeHookID(h.Name)
	}
	h.Description = strings.TrimSpace(h.Description)
	h.Category = strings.TrimSpace(h.Category)
	if h.Category == "" {
		h.Category = "General"
	}
	h.Event = HookEvent(strings.TrimSpace(string(h.Event)))
	h.Matcher.Pattern = strings.TrimSpace(h.Matcher.Pattern)
	h.Matcher.Capabilities = normalizeStringSlice(h.Matcher.Capabilities, true)
	h.Handler.Type = HookHandlerType(strings.ToLower(strings.TrimSpace(string(h.Handler.Type))))
	if h.Handler.Type == "" {
		h.Handler.Type = HandlerCommand
	}
	h.Handler.Command = strings.TrimSpace(h.Handler.Command)
	h.Handler.URL = strings.TrimSpace(h.Handler.URL)
	h.Handler.Prompt = strings.TrimSpace(h.Handler.Prompt)
	if h.Handler.TimeoutSec < 0 {
		h.Handler.TimeoutSec = 0
	}
	h.SecretEnvKeys = normalizeStringSlice(h.SecretEnvKeys, false)
	h.SecretHeaderKeys = normalizeStringSlice(h.SecretHeaderKeys, false)

	// Never allow secret keys to also persist in plaintext Env or Headers inside synced hook.json.
	// HTTP header names are case-insensitive; env keys remain case-sensitive.
	if len(h.Env) > 0 && len(h.SecretEnvKeys) > 0 {
		for _, sk := range h.SecretEnvKeys {
			delete(h.Env, sk)
		}
	}
	if len(h.Handler.Headers) > 0 && len(h.SecretHeaderKeys) > 0 {
		for hk := range h.Handler.Headers {
			for _, sk := range h.SecretHeaderKeys {
				if strings.EqualFold(hk, sk) {
					delete(h.Handler.Headers, hk)
					break
				}
			}
		}
	}
	if h.Handler.Type != HandlerHTTP {
		h.Handler.Headers = nil
		h.SecretHeaderKeys = nil
	}

	h.Tags = normalizeStringSlice(h.Tags, true)
	if len(h.AgentOverrides) > 0 {
		normalized := make(map[string]AgentHookOverride, len(h.AgentOverrides))
		for k, v := range h.AgentOverrides {
			key := strings.ToLower(strings.TrimSpace(k))
			if key == "" {
				continue
			}
			if v.Matcher != nil {
				v.Matcher = &HookMatcher{
					Capabilities: normalizeStringSlice(v.Matcher.Capabilities, true),
					Pattern:      strings.TrimSpace(v.Matcher.Pattern),
				}
			}
			v.Command = strings.TrimSpace(v.Command)
			normalized[key] = v
		}
		h.AgentOverrides = normalized
	}
	if h.LogicalKey == "" {
		if h.SourceRepoURL != "" {
			h.LogicalKey = BuildGitLogicalKey(h.SourceRepoURL, h.SourceSubPath)
		} else if h.ID != "" {
			h.LogicalKey = "local:" + h.ID
		}
	}
}

func (h *Hook) Validate() error {
	if h == nil {
		return fmt.Errorf("%w: hook is nil", ErrInvalidHook)
	}
	if strings.TrimSpace(h.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidHook)
	}
	if !hookIDRe.MatchString(h.ID) {
		return fmt.Errorf("%w: invalid hook id %q", ErrInvalidHook, h.ID)
	}
	if !IsValidHookEvent(h.Event) {
		return fmt.Errorf("%w: unsupported event %q", ErrInvalidHook, h.Event)
	}
	if !IsValidHandlerType(h.Handler.Type) {
		return fmt.Errorf("%w: unsupported handler type %q", ErrInvalidHook, h.Handler.Type)
	}
	if h.Matcher.Pattern != "" {
		if _, err := regexp.Compile(h.Matcher.Pattern); err != nil {
			return fmt.Errorf("%w: invalid matcher regex %q: %v", ErrInvalidHook, h.Matcher.Pattern, err)
		}
	}
	switch h.Handler.Type {
	case HandlerCommand:
		if strings.TrimSpace(h.Handler.Command) == "" {
			return fmt.Errorf("%w: command is required for command handler", ErrInvalidHook)
		}
	case HandlerHTTP:
		parsed, err := url.Parse(strings.TrimSpace(h.Handler.URL))
		if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return fmt.Errorf("%w: valid http(s) url is required for http handler", ErrInvalidHook)
		}
	case HandlerPrompt:
		if strings.TrimSpace(h.Handler.Prompt) == "" {
			return fmt.Errorf("%w: prompt text is required for prompt handler", ErrInvalidHook)
		}
	}
	// Validate Env and SecretEnvKeys names to prevent shell injection.
	for k, v := range h.Env {
		if !IsValidEnvKey(k) {
			return fmt.Errorf("%w: invalid env key %q (must match ^[A-Za-z_][A-Za-z0-9_]*$)", ErrInvalidHook, k)
		}
		if homeAbsPathRe.MatchString(v) {
			return fmt.Errorf("%w: env %q contains machine-specific user home path; use ${HOOK_DIR} instead", ErrInvalidHook, k)
		}
	}
	for _, k := range h.SecretEnvKeys {
		if !IsValidEnvKey(k) {
			return fmt.Errorf("%w: invalid secret env key %q (must match ^[A-Za-z_][A-Za-z0-9_]*$)", ErrInvalidHook, k)
		}
	}
	// Path Persistence Rule guard: reject machine-specific user home paths in synced definition.
	if homeAbsPathRe.MatchString(h.Handler.Command) {
		return fmt.Errorf("%w: command contains machine-specific user home path; use ${HOOK_DIR} instead", ErrInvalidHook)
	}
	for k, v := range h.Handler.Headers {
		if homeAbsPathRe.MatchString(v) {
			return fmt.Errorf("%w: header %q contains machine-specific user home path", ErrInvalidHook, k)
		}
	}
	for ag, ov := range h.AgentOverrides {
		if ov.Event != "" && !IsValidHookEvent(ov.Event) {
			return fmt.Errorf("%w: agent override %q has invalid event %q", ErrInvalidHook, ag, ov.Event)
		}
		if ov.Matcher != nil && ov.Matcher.Pattern != "" {
			if _, err := regexp.Compile(ov.Matcher.Pattern); err != nil {
				return fmt.Errorf("%w: agent override %q has invalid matcher regex %q: %v", ErrInvalidHook, ag, ov.Matcher.Pattern, err)
			}
		}
		if homeAbsPathRe.MatchString(ov.Command) {
			return fmt.Errorf("%w: agent override %q command contains machine-specific user home path; use ${HOOK_DIR} instead", ErrInvalidHook, ag)
		}
	}
	return nil
}

func BuildGitLogicalKey(repoSource, subPath string) string {
	src := strings.TrimSpace(repoSource)
	src = strings.TrimPrefix(src, "https://")
	src = strings.TrimPrefix(src, "http://")
	src = strings.TrimSuffix(src, ".git")
	src = strings.Trim(src, "/")
	sp := path.Clean(strings.ReplaceAll(strings.TrimSpace(subPath), "\\", "/"))
	if sp == "." || sp == "/" {
		sp = ""
	}
	sp = strings.TrimPrefix(sp, "/")
	return "git:" + src + "#" + sp
}

func ExpandHookDir(raw, hookDir string) string {
	if raw == "" || hookDir == "" {
		return raw
	}
	out := strings.ReplaceAll(raw, "${HOOK_DIR}", hookDir)
	out = strings.ReplaceAll(out, "$HOOK_DIR", hookDir)
	return out
}

// ComputeEntrySignature computes a deterministic fingerprint over all materialized
// fields of a native hook entry (including timeout, failClosed, headers, and env)
// so any change to non-command attributes is detected by reconciliation.
func ComputeEntrySignature(nativeEvent, matcher, handlerType, target string, extraAttrs ...string) string {
	h := sha256.New()
	_, _ = h.Write([]byte(strings.TrimSpace(nativeEvent)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(matcher)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(handlerType))))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(target)))
	for _, attr := range extraAttrs {
		if attr == "" {
			continue
		}
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(attr))
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}

// CanonicalMapDigest returns a deterministic hash string for a string map (headers/env)
// without exposing plaintext values in signatures or logs.
func CanonicalMapDigest(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		_, _ = h.Write([]byte(k))
		_, _ = h.Write([]byte{'='})
		_, _ = h.Write([]byte(m[k]))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// ExpandCapabilities compiles semantic capabilities + optional raw regex pattern
// into a single agent-specific matcher regex.
func ExpandCapabilities(dialect string, caps []string, pattern string) string {
	capMap := capabilityMappings(strings.ToLower(strings.TrimSpace(dialect)))
	parts := make([]string, 0, len(caps)+1)
	seen := map[string]bool{}
	for _, c := range caps {
		key := strings.ToLower(strings.TrimSpace(c))
		mapped, ok := capMap[key]
		if !ok || mapped == "" {
			continue
		}
		if !seen[mapped] {
			seen[mapped] = true
			parts = append(parts, mapped)
		}
	}
	if p := strings.TrimSpace(pattern); p != "" && !seen[p] {
		parts = append(parts, p)
	}
	return strings.Join(parts, "|")
}

func capabilityMappings(dialect string) map[string]string {
	switch dialect {
	case "antigravity":
		return map[string]string{
			CapabilityShell:     "run_command",
			CapabilityFileWrite: "write_file|write_to_file|edit_file|replace_file_content|multi_replace_file_content",
			CapabilityFileRead:  "read_file|view_file|grep_search|find_by_name",
			CapabilityMCP:       "mcp_.*",
		}
	case "codex":
		return map[string]string{
			CapabilityShell:     "shell|bash",
			CapabilityFileWrite: "fs_write|file_edit",
			CapabilityFileRead:  "fs_read",
			CapabilityMCP:       "mcp__.*",
		}
	case "copilot":
		return map[string]string{
			CapabilityShell:     "shell|bash",
			CapabilityFileWrite: "write|edit",
			CapabilityFileRead:  "read",
			CapabilityMCP:       "mcp__.*",
		}
	case "opencode":
		return map[string]string{
			CapabilityShell:     "bash|shell",
			CapabilityFileWrite: "write|edit",
			CapabilityFileRead:  "read|grep|glob",
			CapabilityMCP:       "mcp_.*",
		}
	case "openclaw":
		return map[string]string{
			CapabilityShell:     "bash|exec",
			CapabilityFileWrite: "write|edit",
			CapabilityFileRead:  "read|search",
			CapabilityMCP:       "mcp_.*",
		}
	default: // claude-code, standard
		return map[string]string{
			CapabilityShell:     "Bash",
			CapabilityFileWrite: "Write|Edit|MultiEdit",
			CapabilityFileRead:  "Read|Grep|Glob",
			CapabilityMCP:       "mcp__.*",
		}
	}
}

func normalizeStringSlice(in []string, lower bool) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		v := strings.TrimSpace(s)
		if lower {
			v = strings.ToLower(v)
		}
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
