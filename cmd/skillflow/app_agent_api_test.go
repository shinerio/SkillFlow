package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetEnabledAgentsReturnsEnabledAgents(t *testing.T) {
	app, _, _ := newImportTestApp(t)

	agents, err := app.GetEnabledAgents()
	require.NoError(t, err)
	require.NotEmpty(t, agents)

	enabledNames := make([]string, 0, len(agents))
	for _, agent := range agents {
		assert.True(t, agent.Enabled)
		enabledNames = append(enabledNames, agent.Name)
	}
	assert.Contains(t, enabledNames, "codex")
}

func TestGetAgentMemoryPreviewReturnsAgentPreview(t *testing.T) {
	dataDir := t.TempDir()
	memoryPath := filepath.Join(dataDir, "codex", "AGENTS.md")
	rulesDir := filepath.Join(dataDir, "codex", "rules")
	require.NoError(t, os.MkdirAll(rulesDir, 0o755))
	require.NoError(t, os.WriteFile(memoryPath, []byte("main memory"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(rulesDir, "sf-style.md"), []byte("style"), 0o644))

	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{{
		Name:       "codex",
		ScanDirs:   []string{filepath.Join(dataDir, "skills")},
		PushDir:    filepath.Join(dataDir, "skills"),
		MemoryPath: memoryPath,
		RulesDir:   rulesDir,
		Enabled:    true,
	}}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc

	preview, err := app.GetAgentMemoryPreview("codex")
	require.NoError(t, err)
	require.NotNil(t, preview)
	assert.Equal(t, "codex", preview.AgentName)
	assert.Equal(t, memoryPath, preview.MemoryPath)
	assert.Equal(t, rulesDir, preview.RulesDir)
	assert.True(t, preview.MainExists)
	assert.Equal(t, "main memory", preview.MainContent)
	require.Len(t, preview.Rules, 1)
	assert.Equal(t, "sf-style.md", preview.Rules[0].Name)
	assert.True(t, preview.Rules[0].Managed)
}

func TestAgentSubagentsPreviewImportAndRemove(t *testing.T) {
	dataDir := t.TempDir()
	agentsDir := filepath.Join(dataDir, "claude", "agents")
	require.NoError(t, os.MkdirAll(agentsDir, 0o755))
	agentFile := filepath.Join(agentsDir, "reviewer.md")
	require.NoError(t, os.WriteFile(agentFile, []byte("---\nname: Code Reviewer\ndescription: Reviews pull requests\n---\n\n# Reviewer\n"), 0o644))

	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{{
		Name:      "claude-code",
		ScanDirs:  []string{filepath.Join(dataDir, "skills")},
		PushDir:   filepath.Join(dataDir, "skills"),
		AgentsDir: agentsDir,
		Enabled:   true,
	}}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc

	preview, err := app.GetAgentSubagentsPreview("claude-code")
	require.NoError(t, err)
	require.NotNil(t, preview)
	assert.Equal(t, "claude-code", preview.AgentName)
	assert.Equal(t, agentsDir, preview.AgentsDir)
	assert.True(t, preview.DirExists)
	require.Len(t, preview.Subagents, 1)
	assert.Equal(t, "reviewer", preview.Subagents[0].Name)
	assert.Equal(t, "Code Reviewer", preview.Subagents[0].DisplayName)
	assert.True(t, preview.Subagents[0].Importable)
	assert.False(t, preview.Subagents[0].InLibrary)

	importedName, err := app.ImportAgentSubagent("claude-code", agentFile)
	require.NoError(t, err)
	assert.Equal(t, "reviewer", importedName)

	previewAfterImport, err := app.GetAgentSubagentsPreview("claude-code")
	require.NoError(t, err)
	require.Len(t, previewAfterImport.Subagents, 1)
	assert.True(t, previewAfterImport.Subagents[0].InLibrary)

	require.NoError(t, app.RemoveAgentSubagent("claude-code", agentFile))
	previewAfterRemove, err := app.GetAgentSubagentsPreview("claude-code")
	require.NoError(t, err)
	assert.Empty(t, previewAfterRemove.Subagents)
}
