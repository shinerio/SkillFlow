package domain_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltinAgentNamesAreStable(t *testing.T) {
	assert.Equal(t, []string{"claude-code", "opencode", "codex", "antigravity", "openclaw", "copilot", "pi", "deepseek-harness"}, domain.BuiltinAgentNames())
}

func TestDefaultProfileUsesExpectedDirectories(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	claude := domain.DefaultProfile("claude-code")
	require.True(t, claude.Enabled)
	assert.False(t, claude.Custom)
	assert.Equal(t, filepath.Join(home, ".claude", "skills"), claude.PushDir)
	assert.Equal(t, []string{
		filepath.Join(home, ".claude", "skills"),
		filepath.Join(home, ".claude", "plugins", "marketplaces"),
	}, claude.ScanDirs)

	codex := domain.DefaultProfile("codex")
	assert.Equal(t, filepath.Join(home, ".agents", "skills"), codex.PushDir)
	assert.Equal(t, []string{filepath.Join(home, ".agents", "skills")}, codex.ScanDirs)
	assert.Equal(t, filepath.Join(home, ".codex", "config.toml"), codex.MCPConfigPath)

	assert.Equal(t, filepath.Join(home, ".claude.json"), claude.MCPConfigPath)
	assert.Equal(t, filepath.Join(home, ".gemini", "config", "mcp_config.json"), domain.DefaultProfile("antigravity").MCPConfigPath)
	assert.Equal(t, filepath.Join(home, ".config", "opencode", "opencode.json"), domain.DefaultProfile("opencode").MCPConfigPath)
	assert.Equal(t, filepath.Join(home, ".copilot", "mcp-config.json"), domain.DefaultProfile("copilot").MCPConfigPath)
	assert.Equal(t, filepath.Join(home, ".openclaw", "openclaw.json"), domain.DefaultProfile("openclaw").MCPConfigPath)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "mcp.json"), domain.DefaultProfile("pi").MCPConfigPath)
	assert.Empty(t, domain.DefaultProfile("deepseek-harness").MCPConfigPath)

	assert.Equal(t, filepath.Join(home, ".claude", "settings.json"), claude.HooksConfigPath)
	assert.Equal(t, filepath.Join(home, ".gemini", "config", "hooks.json"), domain.DefaultProfile("antigravity").HooksConfigPath)
	assert.Equal(t, filepath.Join(home, ".codex", "hooks.json"), codex.HooksConfigPath)
	assert.Equal(t, filepath.Join(home, ".config", "opencode", "opencode.json"), domain.DefaultProfile("opencode").HooksConfigPath)
	assert.Equal(t, filepath.Join(home, ".copilot", "hooks", "sf-managed.json"), domain.DefaultProfile("copilot").HooksConfigPath)
	assert.Equal(t, filepath.Join(home, ".openclaw", "openclaw.json"), domain.DefaultProfile("openclaw").HooksConfigPath)
	assert.Empty(t, domain.DefaultProfile("pi").HooksConfigPath)
	assert.Empty(t, domain.DefaultProfile("deepseek-harness").HooksConfigPath)
}

func TestDefaultProfileUsesExpectedDirectoriesForPiAndDeepSeekHarness(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	pi := domain.DefaultProfile("pi")
	require.True(t, pi.Enabled)
	assert.False(t, pi.Custom)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "skills"), pi.PushDir)
	assert.Equal(t, []string{
		filepath.Join(home, ".pi", "agent", "skills"),
		filepath.Join(home, ".agents", "skills"),
	}, pi.ScanDirs)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "AGENTS.md"), pi.MemoryPath)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "rules"), pi.RulesDir)
	assert.Empty(t, pi.AgentsDir)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "mcp.json"), pi.MCPConfigPath)

	dsh := domain.DefaultProfile("deepseek-harness")
	require.True(t, dsh.Enabled)
	assert.False(t, dsh.Custom)
	assert.Equal(t, filepath.Join(home, ".dsh", "skills"), dsh.PushDir)
	assert.Equal(t, []string{
		filepath.Join(home, ".dsh", "skills"),
		filepath.Join(home, ".agents", "skills"),
	}, dsh.ScanDirs)
	assert.Equal(t, filepath.Join(home, ".dsh", "AGENTS.md"), dsh.MemoryPath)
	assert.Equal(t, filepath.Join(home, ".dsh", "rules"), dsh.RulesDir)
	assert.Empty(t, dsh.AgentsDir)
	assert.Empty(t, dsh.MCPConfigPath)
}

func TestDefaultProfileUsesExpectedDirectoriesForCopilot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	builtinDir := filepath.Join(home, ".copilot", "pkg", "universal", "1.0.31", "builtin-skills")
	require.NoError(t, os.MkdirAll(builtinDir, 0o755))

	copilot := domain.DefaultProfile("copilot")
	require.True(t, copilot.Enabled)
	assert.False(t, copilot.Custom)
	assert.Equal(t, filepath.Join(home, ".copilot", "skills"), copilot.PushDir)
	assert.Equal(t, []string{
		filepath.Join(home, ".claude", "skills"),
		filepath.Join(home, ".agents", "skills"),
		builtinDir,
	}, copilot.ScanDirs)
	assert.Equal(t, filepath.Join(home, ".copilot", "copilot-instructions.md"), copilot.MemoryPath)
	assert.Equal(t, filepath.Join(home, ".copilot", "rules"), copilot.RulesDir)
}

func TestDefaultProfileReturnsEmptyForUnknownAgent(t *testing.T) {
	profile := domain.DefaultProfile("unknown")

	assert.Equal(t, "unknown", profile.Name)
	assert.Empty(t, profile.ScanDirs)
	assert.Empty(t, profile.PushDir)
	assert.True(t, profile.Enabled)
	assert.False(t, profile.Custom)
}
