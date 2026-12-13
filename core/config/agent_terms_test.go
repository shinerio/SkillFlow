package config_test

import (
	"os"
	"path/filepath"
	"testing"

	agentapp "github.com/shinerio/skillflow/core/agentintegration/app"
	"github.com/shinerio/skillflow/core/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultConfigUsesAgentTerminology(t *testing.T) {
	dir := t.TempDir()

	cfg := config.DefaultConfig(dir)

	assert.NotEmpty(t, cfg.Agents)
}

func TestSaveAndLoadConfigWithAgentTerminology(t *testing.T) {
	dir := t.TempDir()
	svc := config.NewService(dir)
	cfg := config.DefaultConfig(dir)
	cfg.SkillInstallMode = "copy"

	require.NoError(t, svc.Save(cfg))

	loaded, err := svc.Load()
	require.NoError(t, err)
	assert.Equal(t, "copy", loaded.SkillInstallMode)

	sharedData, err := os.ReadFile(filepath.Join(dir, "config.json"))
	require.NoError(t, err)
	assert.Contains(t, string(sharedData), `"agents"`)
	assert.NotContains(t, string(sharedData), `"skillStatusVisibility"`)
	assert.NotContains(t, string(sharedData), `"tools"`)

	localData, err := os.ReadFile(filepath.Join(dir, "config_local.json"))
	require.NoError(t, err)
	assert.Contains(t, string(localData), `"agents"`)
	assert.NotContains(t, string(localData), `"autoPushAgents"`)
	assert.NotContains(t, string(localData), `"autoUpdateSkills"`)
	assert.NotContains(t, string(localData), `"tools"`)
	assert.NotContains(t, string(localData), `"autoPushTools"`)
}

func TestConfigAgentsCanBeConsumedDirectlyByAgentIntegration(t *testing.T) {
	dir := t.TempDir()

	cfg := config.DefaultConfig(dir)

	profile, ok := agentapp.FindProfile(cfg.Agents, "codex")
	require.True(t, ok)
	assert.Equal(t, "codex", profile.Name)
	assert.True(t, profile.Enabled)
}

func TestDefaultConfigIncludesCopilotAgentPaths(t *testing.T) {
	dir := t.TempDir()

	cfg := config.DefaultConfig(dir)
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	profile, ok := agentapp.FindProfile(cfg.Agents, "copilot")
	require.True(t, ok)
	assert.Equal(t, "copilot", profile.Name)
	assert.NotEmpty(t, profile.ScanDirs)
	assert.Equal(t, filepath.Join(home, ".copilot", "skills"), profile.PushDir)
	assert.Contains(t, profile.ScanDirs, filepath.Join(home, ".claude", "skills"))
	assert.Contains(t, profile.ScanDirs, filepath.Join(home, ".agents", "skills"))
	assert.NotContains(t, profile.ScanDirs, profile.PushDir)
	assert.Equal(t, filepath.Join(home, ".copilot", "copilot-instructions.md"), profile.MemoryPath)
	assert.Equal(t, filepath.Join(home, ".copilot", "rules"), profile.RulesDir)
}

func TestDefaultConfigIncludesPiAgentPaths(t *testing.T) {
	dir := t.TempDir()

	cfg := config.DefaultConfig(dir)
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	profile, ok := agentapp.FindProfile(cfg.Agents, "pi")
	require.True(t, ok)
	assert.Equal(t, "pi", profile.Name)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "skills"), profile.PushDir)
	assert.Contains(t, profile.ScanDirs, filepath.Join(home, ".pi", "agent", "skills"))
	assert.Contains(t, profile.ScanDirs, filepath.Join(home, ".agents", "skills"))
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "AGENTS.md"), profile.MemoryPath)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "rules"), profile.RulesDir)

	// MCPConfigPath is filled from the built-in defaults during Load's merge.
	svc := config.NewService(dir)
	require.NoError(t, svc.Save(cfg))
	loaded, err := svc.Load()
	require.NoError(t, err)
	profile, ok = agentapp.FindProfile(loaded.Agents, "pi")
	require.True(t, ok)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "mcp.json"), profile.MCPConfigPath)
}

func TestDefaultConfigIncludesDeepSeekHarnessAgentPaths(t *testing.T) {
	dir := t.TempDir()

	cfg := config.DefaultConfig(dir)
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	profile, ok := agentapp.FindProfile(cfg.Agents, "deepseek-harness")
	require.True(t, ok)
	assert.Equal(t, "deepseek-harness", profile.Name)
	assert.Equal(t, filepath.Join(home, ".dsh", "skills"), profile.PushDir)
	assert.Contains(t, profile.ScanDirs, filepath.Join(home, ".dsh", "skills"))
	assert.Contains(t, profile.ScanDirs, filepath.Join(home, ".agents", "skills"))
	assert.Equal(t, filepath.Join(home, ".dsh", "AGENTS.md"), profile.MemoryPath)
	assert.Equal(t, filepath.Join(home, ".dsh", "rules"), profile.RulesDir)

	// DSH has no first-party MCP config file; Load's merge must leave it empty.
	svc := config.NewService(dir)
	require.NoError(t, svc.Save(cfg))
	loaded, err := svc.Load()
	require.NoError(t, err)
	profile, ok = agentapp.FindProfile(loaded.Agents, "deepseek-harness")
	require.True(t, ok)
	assert.Empty(t, profile.MCPConfigPath)
}
