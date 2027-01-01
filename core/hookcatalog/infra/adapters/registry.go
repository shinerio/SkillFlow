package adapters

import (
	"sort"
	"strings"

	"github.com/shinerio/skillflow/core/hookcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
)

type unsupportedHooksAdapter struct {
	kind  string
	notes string
}

func newUnsupportedAdapter(kind, notes string) *unsupportedHooksAdapter {
	return &unsupportedHooksAdapter{kind: kind, notes: notes}
}

func (a *unsupportedHooksAdapter) Dialect() string {
	return a.kind
}

func (a *unsupportedHooksAdapter) Capability() domain.AgentCapability {
	return domain.AgentCapability{
		AgentKind:         a.kind,
		Maturity:          domain.MaturityUnsupported,
		SupportsHooks:     false,
		SupportedEvents:   nil,
		SupportedHandlers: nil,
		BlockingSemantics: "unsupported",
		Notes:             a.notes,
	}
}

func (a *unsupportedHooksAdapter) ReadHooks(string) ([]domain.ObservedNativeHook, error) {
	return nil, nil
}

func (a *unsupportedHooksAdapter) ApplyHooks(gateway.ApplyRequest) (*gateway.ApplyResult, error) {
	return nil, domain.ErrUnsupportedAgent
}

type Registry struct {
	adapters map[string]gateway.AgentHookAdapter
	standard gateway.AgentHookAdapter
}

func NewRegistry() *Registry {
	return &Registry{
		adapters: map[string]gateway.AgentHookAdapter{
			"claude-code":      NewClaudeHooksAdapter(),
			"antigravity":      NewAntigravityHooksAdapter(),
			"codex":            NewCodexHooksAdapter(),
			"copilot":          NewCopilotHooksAdapter(),
			"opencode":         NewOpenCodeHooksAdapter(),
			"openclaw":         newUnsupportedAdapter("openclaw", "OpenClaw internal hooks use Gateway JS/TS bundles (~/.openclaw/hooks/<name>/HOOK.md + handler.ts) for command/gateway events and have no declarative tool-hooks JSON schema."),
			"pi":               newUnsupportedAdapter("pi", "Pi uses TypeScript extensions (~/.pi/agent/extensions/*.ts) and has no declarative global hooks file."),
			"deepseek-harness": newUnsupportedAdapter("deepseek-harness", "DeepSeek Harness has no declarative global hooks file."),
		},
		standard: NewStandardHooksAdapter(),
	}
}

func (r *Registry) ForAgent(agentKind string, custom bool) gateway.AgentHookAdapter {
	if custom {
		return r.standard
	}
	key := strings.ToLower(strings.TrimSpace(agentKind))
	if ad, ok := r.adapters[key]; ok {
		return ad
	}
	return r.standard
}

func (r *Registry) ListCapabilities() []domain.AgentCapability {
	keys := make([]string, 0, len(r.adapters))
	for k := range r.adapters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]domain.AgentCapability, 0, len(keys)+1)
	for _, k := range keys {
		out = append(out, r.adapters[k].Capability())
	}
	out = append(out, r.standard.Capability())
	return out
}
