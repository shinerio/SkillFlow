package domain

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/shinerio/skillflow/core/platform/json5util"
)

type ParsedCandidate struct {
	Server  MCPServer
	Secrets ServerSecrets
}

var secretWordTokens = map[string]struct{}{
	"TOKEN":         {},
	"TOKENS":        {},
	"SECRET":        {},
	"SECRETS":       {},
	"KEY":           {},
	"APIKEY":        {},
	"PASSWORD":      {},
	"PASSWD":        {},
	"PWD":           {},
	"CREDENTIAL":    {},
	"CREDENTIALS":   {},
	"AUTH":          {},
	"AUTHORIZATION": {},
	"OAUTH":         {},
	"BEARER":        {},
	"COOKIE":        {},
	"SESSION":       {},
	"PAT":           {},
	"PRIVATE":       {},
}

var secretValuePrefixes = []string{
	"bearer ",
	"basic ",
	"ghp_",
	"gho_",
	"github_pat_",
	"sk-",
	"xoxb-",
	"xoxp-",
	"glpat-",
	"aiza",
}

// IsLikelySecretKey detects whether an environment variable or HTTP header should default to local-only secret storage.
func IsLikelySecretKey(key, value string) bool {
	trimmedKey := strings.TrimSpace(key)
	if trimmedKey == "" {
		return false
	}
	for _, word := range splitIdentifierWords(trimmedKey) {
		if _, ok := secretWordTokens[word]; ok {
			return true
		}
	}
	lowerVal := strings.ToLower(strings.TrimSpace(value))
	for _, prefix := range secretValuePrefixes {
		if strings.HasPrefix(lowerVal, prefix) {
			return true
		}
	}
	return false
}

func splitIdentifierWords(s string) []string {
	var words []string
	var cur strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			if i > 0 && r >= 'A' && r <= 'Z' && rs[i-1] >= 'a' && rs[i-1] <= 'z' && cur.Len() > 0 {
				words = append(words, strings.ToUpper(cur.String()))
				cur.Reset()
			}
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			words = append(words, strings.ToUpper(cur.String()))
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		words = append(words, strings.ToUpper(cur.String()))
	}
	return words
}

// IsPlaceholderSecretValue recognizes common README template placeholders so they do not falsely mark a secret as configured.
func IsPlaceholderSecretValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	lower := strings.ToLower(trimmed)
	for _, prefix := range []string{"bearer ", "basic ", "token "} {
		if strings.HasPrefix(lower, prefix) {
			trimmed = strings.TrimSpace(trimmed[len(prefix):])
			break
		}
	}
	if trimmed == "" {
		return true
	}
	if (strings.HasPrefix(trimmed, "<") && strings.HasSuffix(trimmed, ">")) ||
		(strings.HasPrefix(trimmed, "${") && strings.HasSuffix(trimmed, "}")) ||
		(strings.HasPrefix(trimmed, "{env:") && strings.HasSuffix(trimmed, "}")) {
		return true
	}
	upper := strings.ToUpper(trimmed)
	placeholders := []string{
		"YOUR_",
		"REPLACE_",
		"INSERT_",
		"CHANGE_ME",
		"CHANGEME",
		"TODO",
		"XXX",
	}
	for _, p := range placeholders {
		if strings.HasPrefix(upper, p) || upper == p {
			return true
		}
	}
	return false
}

// SplitObservedIntoServerAndSecrets converts an observed server (from agent config or pasted JSON)
// into a sync-safe MCPServer plus local-only ServerSecrets.
func SplitObservedIntoServerAndSecrets(obs ObservedAgentServer, stripPlaceholders bool) (MCPServer, ServerSecrets, error) {
	srv := MCPServer{
		Name:      strings.TrimSpace(obs.Name),
		Enabled:   true,
		Transport: obs.Transport,
		Command:   obs.Command,
		Args:      append([]string(nil), obs.Args...),
		URL:       obs.URL,
	}
	secrets := ServerSecrets{}

	if len(obs.Env) > 0 {
		srv.Env = make(map[string]string)
		secrets.Env = make(map[string]string)
		for k, v := range obs.Env {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			if IsLikelySecretKey(key, v) {
				srv.SecretEnvKeys = append(srv.SecretEnvKeys, key)
				if !(stripPlaceholders && IsPlaceholderSecretValue(v)) && strings.TrimSpace(v) != "" {
					secrets.Env[key] = v
				}
			} else {
				srv.Env[key] = v
			}
		}
		if len(secrets.Env) == 0 {
			secrets.Env = nil
		}
	}

	if len(obs.Headers) > 0 {
		srv.Headers = make(map[string]string)
		secrets.Headers = make(map[string]string)
		for k, v := range obs.Headers {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			if IsLikelySecretKey(key, v) {
				srv.SecretHeaderKeys = append(srv.SecretHeaderKeys, key)
				if !(stripPlaceholders && IsPlaceholderSecretValue(v)) && strings.TrimSpace(v) != "" {
					secrets.Headers[key] = v
				}
			} else {
				srv.Headers[key] = v
			}
		}
		if len(secrets.Headers) == 0 {
			secrets.Headers = nil
		}
	}

	if err := srv.NormalizeAndValidate(); err != nil {
		return MCPServer{}, ServerSecrets{}, err
	}
	return srv, secrets, nil
}

// ParseJSONSnippet parses pasted MCP JSON/JSON5 snippets in standard, OpenCode, VS Code, or bare-entry forms.
func ParseJSONSnippet(raw string) ([]ParsedCandidate, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("JSON snippet is empty")
	}

	// Support unbraced key-value fragments like `"github": { "command": "npx", ... },`
	if strings.HasPrefix(trimmed, "\"") {
		trimmed = "{" + strings.TrimSuffix(trimmed, ",") + "}"
	}

	normalized, err := json5util.NormalizeToJSON([]byte(trimmed))
	if err != nil {
		return nil, fmt.Errorf("invalid JSON syntax: %w", err)
	}

	var root map[string]any
	if err := json.Unmarshal(normalized, &root); err != nil {
		return nil, fmt.Errorf("parse JSON object: %w", err)
	}
	if len(root) == 0 {
		return nil, fmt.Errorf("no MCP server definitions found in JSON")
	}

	entriesMap, err := extractEntriesMap(root)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(entriesMap))
	for name := range entriesMap {
		names = append(names, name)
	}
	sort.Strings(names)

	candidates := make([]ParsedCandidate, 0, len(names))
	for _, name := range names {
		obs, err := decodeRawServerMap(name, entriesMap[name])
		if err != nil {
			return nil, fmt.Errorf("server %q: %w", name, err)
		}
		srv, secrets, err := SplitObservedIntoServerAndSecrets(obs, true)
		if err != nil {
			return nil, fmt.Errorf("server %q: %w", name, err)
		}
		candidates = append(candidates, ParsedCandidate{
			Server:  srv,
			Secrets: secrets,
		})
	}
	return candidates, nil
}

func extractEntriesMap(root map[string]any) (map[string]map[string]any, error) {
	// 1. {"mcpServers": {...}} or {"servers": {...}}
	for _, wrapperKey := range []string{"mcpServers", "servers"} {
		if sub, ok := root[wrapperKey].(map[string]any); ok {
			return coerceObjectChildren(sub)
		}
	}
	// 2. {"mcp": {"servers": {...}}} (OpenClaw) or {"mcp": {"name": {...}}} (OpenCode)
	if mcpSub, ok := root["mcp"].(map[string]any); ok {
		if nestedServers, ok := mcpSub["servers"].(map[string]any); ok && looksLikeServerMap(nestedServers) {
			return coerceObjectChildren(nestedServers)
		}
		return coerceObjectChildren(mcpSub)
	}
	// 3. Single server object directly: {"command": "npx", ...} or {"url": "https://...", "name": "docs"}
	if looksLikeSingleServerObject(root) {
		name, _ := root["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			name = "new-mcp-server"
		}
		return map[string]map[string]any{name: root}, nil
	}
	// 4. Bare map of named server objects: {"github": {"command": ...}, "docs": {"url": ...}}
	return coerceObjectChildren(root)
}

func looksLikeSingleServerObject(obj map[string]any) bool {
	if _, hasCmd := obj["command"]; hasCmd {
		return true
	}
	if _, hasURL := obj["url"]; hasURL {
		return true
	}
	if _, hasServerURL := obj["serverUrl"]; hasServerURL {
		return true
	}
	return false
}

func looksLikeServerMap(m map[string]any) bool {
	if len(m) == 0 {
		return false
	}
	for _, v := range m {
		child, ok := v.(map[string]any)
		if !ok {
			return false
		}
		if looksLikeSingleServerObject(child) {
			return true
		}
	}
	return false
}

func coerceObjectChildren(m map[string]any) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(m))
	for k, v := range m {
		if strings.HasPrefix(k, "$") {
			continue
		}
		child, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if looksLikeSingleServerObject(child) {
			out[k] = child
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid MCP server entries found")
	}
	return out, nil
}

// DecodeRawServerObject parses a raw JSON map entry (across Claude/Antigravity/OpenCode/Copilot/OpenClaw dialects)
// into a normalized ObservedAgentServer.
func DecodeRawServerObject(name string, raw map[string]any) (ObservedAgentServer, error) {
	return decodeRawServerMap(name, raw)
}

func decodeRawServerMap(name string, raw map[string]any) (ObservedAgentServer, error) {
	obs := ObservedAgentServer{
		Name:    strings.TrimSpace(name),
		Enabled: true,
	}
	if enabled, ok := raw["enabled"].(bool); ok {
		obs.Enabled = enabled
	}
	if disabled, ok := raw["disabled"].(bool); ok && disabled {
		obs.Enabled = false
	}

	rawType, _ := raw["type"].(string)
	if rawType == "" {
		rawType, _ = raw["transport"].(string)
	}

	// Command may be a string ("npx") or string slice (["npx", "-y", "pkg"] in OpenCode).
	switch cmdVal := raw["command"].(type) {
	case string:
		obs.Command = strings.TrimSpace(cmdVal)
	case []any:
		strs := toStringSlice(cmdVal)
		if len(strs) > 0 {
			obs.Command = strings.TrimSpace(strs[0])
			if len(strs) > 1 {
				obs.Args = append(obs.Args, strs[1:]...)
			}
		}
	}
	if argsRaw, ok := raw["args"].([]any); ok {
		obs.Args = append(obs.Args, toStringSlice(argsRaw)...)
	}

	if u, ok := raw["url"].(string); ok && strings.TrimSpace(u) != "" {
		obs.URL = strings.TrimSpace(u)
	} else if u, ok := raw["serverUrl"].(string); ok && strings.TrimSpace(u) != "" {
		obs.URL = strings.TrimSpace(u)
	}

	// Env may be under "env" or "environment" (OpenCode).
	envMap := toStringMap(raw["env"])
	if len(envMap) == 0 {
		envMap = toStringMap(raw["environment"])
	} else {
		for k, v := range toStringMap(raw["environment"]) {
			if _, exists := envMap[k]; !exists {
				envMap[k] = v
			}
		}
	}
	if len(envMap) > 0 {
		obs.Env = envMap
	}

	headersMap := toStringMap(raw["headers"])
	if len(headersMap) == 0 {
		headersMap = toStringMap(raw["http_headers"])
	}
	if len(headersMap) > 0 {
		obs.Headers = headersMap
	}

	// Resolve transport
	if strings.TrimSpace(rawType) != "" {
		t, err := NormalizeTransport(rawType)
		if err == nil {
			obs.Transport = t
		}
	}
	if obs.Transport == "" {
		switch {
		case obs.URL != "" && obs.Command == "":
			obs.Transport = TransportHTTP
		case obs.Command != "":
			obs.Transport = TransportStdio
		default:
			return ObservedAgentServer{}, fmt.Errorf("entry has neither command nor url")
		}
	}
	return obs, nil
}

func toStringSlice(in []any) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, item := range in {
		switch v := item.(type) {
		case string:
			out = append(out, v)
		default:
			out = append(out, fmt.Sprint(v))
		}
	}
	return out
}

func toStringMap(raw any) map[string]string {
	m, ok := raw.(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		key := strings.TrimSpace(k)
		if key == "" || v == nil {
			continue
		}
		switch val := v.(type) {
		case string:
			out[key] = val
		default:
			out[key] = fmt.Sprint(val)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
