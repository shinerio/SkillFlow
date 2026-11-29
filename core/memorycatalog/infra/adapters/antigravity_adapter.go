package adapters

import (
	"os"
	"path/filepath"
	"strings"

	gatewayport "github.com/shinerio/skillflow/core/memorycatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/memorycatalog/domain"
)

// AntigravityAdapter implements AgentMemoryPusher for Antigravity (App and CLI).
// Both surfaces share ~/.gemini/config, so one profile covers them.
type AntigravityAdapter struct{ *baseAdapter }

// NewAntigravityAdapter returns a new AntigravityAdapter.
func NewAntigravityAdapter() *AntigravityAdapter {
	return &AntigravityAdapter{&baseAdapter{}}
}

// PushModuleMemory writes a rule module with the frontmatter Antigravity
// requires. Files in ~/.gemini/config/rules without a valid `trigger` key are
// silently ignored, so managed modules must carry it explicitly.
func (a *AntigravityAdapter) PushModuleMemory(module *domain.ModuleMemory, agentRulesDir string) error {
	if err := os.MkdirAll(agentRulesDir, 0o755); err != nil {
		return err
	}

	targetPath := filepath.Join(agentRulesDir, sfPrefix+module.Name+".md")
	content := withAntigravityRuleTrigger(module.Content, module.Name)
	return os.WriteFile(targetPath, []byte(content), 0o644)
}

// BuildRulesIndex returns an empty index because Antigravity auto-discovers
// rules in ~/.gemini/config/rules and injects them into the agent context.
func (a *AntigravityAdapter) BuildRulesIndex(_ []*domain.ModuleMemory, _ string) gatewayport.RulesIndex {
	return gatewayport.RulesIndex{}
}

// withAntigravityRuleTrigger ensures the rule content starts with a valid
// `trigger` frontmatter key. Existing frontmatter is preserved and only
// patched when the key is missing.
func withAntigravityRuleTrigger(content, moduleName string) string {
	body := strings.TrimPrefix(content, "\xef\xbb\xbf")
	lines := strings.Split(body, "\n")
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) != "---" {
				continue
			}
			for _, line := range lines[1:i] {
				if strings.HasPrefix(strings.TrimSpace(line), "trigger:") {
					return body
				}
			}
			patched := append([]string{"trigger: always_on"}, lines[i:]...)
			lines = append(lines[:i], patched...)
			return strings.Join(lines, "\n")
		}
	}

	header := "---\ntrigger: always_on\ndescription: \"SkillFlow managed module: " + moduleName + "\"\n---\n\n"
	return header + body
}
