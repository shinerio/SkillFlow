package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode"
)

type TransportType string

const (
	TransportStdio TransportType = "stdio"
	TransportHTTP  TransportType = "http"
	TransportSSE   TransportType = "sse"
)

type MCPServer struct {
	Name             string            `json:"name"`
	Description      string            `json:"description,omitempty"`
	Enabled          bool              `json:"enabled"`
	Transport        TransportType     `json:"transport"`
	Command          string            `json:"command,omitempty"`
	Args             []string          `json:"args,omitempty"`
	Env              map[string]string `json:"env,omitempty"`
	SecretEnvKeys    []string          `json:"secretEnvKeys,omitempty"`
	URL              string            `json:"url,omitempty"`
	Headers          map[string]string `json:"headers,omitempty"`
	SecretHeaderKeys []string          `json:"secretHeaderKeys,omitempty"`
	CreatedAt        time.Time         `json:"createdAt"`
	UpdatedAt        time.Time         `json:"updatedAt"`
}

type ServerSecrets struct {
	Env     map[string]string `json:"env,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

func (s ServerSecrets) Clone() ServerSecrets {
	return ServerSecrets{
		Env:     cloneStringMap(s.Env),
		Headers: cloneStringMap(s.Headers),
	}
}

func (s ServerSecrets) IsEmpty() bool {
	return len(s.Env) == 0 && len(s.Headers) == 0
}

type ResolvedMCPServer struct {
	Name      string
	Transport TransportType
	Command   string
	Args      []string
	Env       map[string]string
	URL       string
	Headers   map[string]string
}

func NormalizeTransport(raw string) (TransportType, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "stdio", "local", "command":
		return TransportStdio, nil
	case "http", "streamable-http", "streamable_http", "remote":
		return TransportHTTP, nil
	case "sse":
		return TransportSSE, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidTransport, raw)
	}
}

func ValidateServerName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || len(trimmed) > 128 {
		return ErrInvalidServerName
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) || r == '/' || r == '\\' {
			return ErrInvalidServerName
		}
	}
	return nil
}

// NormalizeAndValidate cleans fields, strips secret keys from persisted plain maps,
// and validates transport-specific invariants.
func (s *MCPServer) NormalizeAndValidate() error {
	if s == nil {
		return ErrInvalidServerName
	}
	s.Name = strings.TrimSpace(s.Name)
	if err := ValidateServerName(s.Name); err != nil {
		return err
	}
	s.Description = strings.TrimSpace(s.Description)

	transport, err := NormalizeTransport(string(s.Transport))
	if err != nil {
		return err
	}
	s.Transport = transport

	s.SecretEnvKeys = normalizeSortedKeys(s.SecretEnvKeys)
	s.SecretHeaderKeys = normalizeSortedKeys(s.SecretHeaderKeys)
	s.Env = cleanNonSecretMap(s.Env, s.SecretEnvKeys)
	s.Headers = cleanNonSecretMap(s.Headers, s.SecretHeaderKeys)

	switch s.Transport {
	case TransportStdio:
		s.Command = strings.TrimSpace(s.Command)
		if s.Command == "" {
			return ErrMissingCommand
		}
		s.Args = cleanArgs(s.Args)
		s.URL = ""
		s.Headers = nil
		s.SecretHeaderKeys = nil
	case TransportHTTP, TransportSSE:
		s.URL = strings.TrimSpace(s.URL)
		parsed, err := url.Parse(s.URL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return ErrMissingURL
		}
		s.Command = ""
		s.Args = nil
		s.Env = nil
		s.SecretEnvKeys = nil
	}
	return nil
}

func (s *MCPServer) Clone() *MCPServer {
	if s == nil {
		return nil
	}
	cp := *s
	if len(s.Args) > 0 {
		cp.Args = append([]string(nil), s.Args...)
	}
	cp.Env = cloneStringMap(s.Env)
	if len(s.SecretEnvKeys) > 0 {
		cp.SecretEnvKeys = append([]string(nil), s.SecretEnvKeys...)
	}
	cp.Headers = cloneStringMap(s.Headers)
	if len(s.SecretHeaderKeys) > 0 {
		cp.SecretHeaderKeys = append([]string(nil), s.SecretHeaderKeys...)
	}
	return &cp
}

func (s *MCPServer) MissingSecrets(local ServerSecrets) []MissingSecretItem {
	if s == nil {
		return nil
	}
	var missing []MissingSecretItem
	for _, key := range s.SecretEnvKeys {
		if strings.TrimSpace(local.Env[key]) == "" {
			missing = append(missing, MissingSecretItem{
				ServerName: s.Name,
				Kind:       SecretKindEnv,
				Key:        key,
			})
		}
	}
	for _, key := range s.SecretHeaderKeys {
		if strings.TrimSpace(local.Headers[key]) == "" {
			missing = append(missing, MissingSecretItem{
				ServerName: s.Name,
				Kind:       SecretKindHeader,
				Key:        key,
			})
		}
	}
	return missing
}

func (s *MCPServer) IsReadyToPush(local ServerSecrets) bool {
	return len(s.MissingSecrets(local)) == 0
}

func (s *MCPServer) Resolve(local ServerSecrets) (ResolvedMCPServer, error) {
	if missing := s.MissingSecrets(local); len(missing) > 0 {
		return ResolvedMCPServer{}, &MissingSecretsError{Items: missing}
	}
	env := cloneStringMap(s.Env)
	if len(s.SecretEnvKeys) > 0 {
		if env == nil {
			env = make(map[string]string, len(s.SecretEnvKeys))
		}
		for _, key := range s.SecretEnvKeys {
			env[key] = local.Env[key]
		}
	}
	headers := cloneStringMap(s.Headers)
	if len(s.SecretHeaderKeys) > 0 {
		if headers == nil {
			headers = make(map[string]string, len(s.SecretHeaderKeys))
		}
		for _, key := range s.SecretHeaderKeys {
			headers[key] = local.Headers[key]
		}
	}
	var args []string
	if len(s.Args) > 0 {
		args = append([]string(nil), s.Args...)
	}
	return ResolvedMCPServer{
		Name:      s.Name,
		Transport: s.Transport,
		Command:   s.Command,
		Args:      args,
		Env:       env,
		URL:       s.URL,
		Headers:   headers,
	}, nil
}

// ComputeResolvedSnapshotHash computes a deterministic SHA-256 digest over a set of resolved servers.
func ComputeResolvedSnapshotHash(servers []ResolvedMCPServer) string {
	sorted := append([]ResolvedMCPServer(nil), servers...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Name < sorted[j].Name
	})
	type canonicalItem struct {
		Name      string            `json:"name"`
		Transport TransportType     `json:"transport"`
		Command   string            `json:"command,omitempty"`
		Args      []string          `json:"args,omitempty"`
		Env       map[string]string `json:"env,omitempty"`
		URL       string            `json:"url,omitempty"`
		Headers   map[string]string `json:"headers,omitempty"`
	}
	items := make([]canonicalItem, 0, len(sorted))
	for _, srv := range sorted {
		items = append(items, canonicalItem{
			Name:      srv.Name,
			Transport: srv.Transport,
			Command:   srv.Command,
			Args:      srv.Args,
			Env:       srv.Env,
			URL:       srv.URL,
			Headers:   srv.Headers,
		})
	}
	raw, _ := json.Marshal(items)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func normalizeSortedKeys(keys []string) []string {
	if len(keys) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(keys))
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		trimmed := strings.TrimSpace(k)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

func cleanNonSecretMap(in map[string]string, secretKeys []string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	secretSet := make(map[string]struct{}, len(secretKeys))
	for _, k := range secretKeys {
		secretSet[k] = struct{}{}
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		trimmedKey := strings.TrimSpace(k)
		if trimmedKey == "" {
			continue
		}
		if _, isSecret := secretSet[trimmedKey]; isSecret {
			continue
		}
		out[trimmedKey] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cleanArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	out := make([]string, 0, len(args))
	for _, a := range args {
		out = append(out, a)
	}
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
