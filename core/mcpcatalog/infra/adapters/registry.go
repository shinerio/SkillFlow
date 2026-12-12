package adapters

import (
	"strings"

	"github.com/shinerio/skillflow/core/mcpcatalog/app/port/gateway"
)

type Registry struct {
	claude      gateway.AgentConfigAdapter
	antigravity gateway.AgentConfigAdapter
	codex       gateway.AgentConfigAdapter
	opencode    gateway.AgentConfigAdapter
	copilot     gateway.AgentConfigAdapter
	openclaw    gateway.AgentConfigAdapter
	pi          gateway.AgentConfigAdapter
	standard    gateway.AgentConfigAdapter
}

func NewRegistry() *Registry {
	return &Registry{
		claude:      NewClaudeAdapter(),
		antigravity: NewAntigravityAdapter(),
		codex:       NewCodexTOMLAdapter(),
		opencode:    NewOpenCodeAdapter(),
		copilot:     NewCopilotAdapter(),
		openclaw:    NewOpenClawAdapter(),
		pi:          NewPiAdapter(),
		standard:    NewStandardJSONAdapter(),
	}
}

func (r *Registry) ForAgent(agentName string, custom bool) gateway.AgentConfigAdapter {
	if custom {
		return r.standard
	}
	switch strings.ToLower(strings.TrimSpace(agentName)) {
	case "claude-code":
		return r.claude
	case "antigravity":
		return r.antigravity
	case "codex":
		return r.codex
	case "opencode":
		return r.opencode
	case "copilot":
		return r.copilot
	case "openclaw":
		return r.openclaw
	case "pi":
		return r.pi
	default:
		return r.standard
	}
}
