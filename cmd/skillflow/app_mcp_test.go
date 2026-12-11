package main

import (
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/config"
	mcpapp "github.com/shinerio/skillflow/core/mcpcatalog/app"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppMCPEndToEndGateAutoSyncAndAgentPreview(t *testing.T) {
	dataDir := t.TempDir()
	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	codexConfigPath := filepath.Join(dataDir, "agents", "codex", "config.toml")
	claudeConfigPath := filepath.Join(dataDir, "agents", ".claude.json")
	cfg.Agents = []config.AgentConfig{
		{
			Name:          "codex",
			MCPConfigPath: codexConfigPath,
			Enabled:       true,
		},
		{
			Name:          "claude-code",
			MCPConfigPath: claudeConfigPath,
			Enabled:       true,
		},
	}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc

	// Enable autoPush on codex
	require.NoError(t, app.SaveMCPPushConfig("codex", "merge", true))

	// 1. Parse snippet with placeholder secret -> batch save -> not ready yet, so auto-sync skips it
	candidates, err := app.ParseMCPJSONSnippet(`{
		"mcpServers": {
			"github": {
				"command": "npx",
				"args": ["-y", "@modelcontextprotocol/server-github"],
				"env": { "GITHUB_PERSONAL_ACCESS_TOKEN": "<YOUR_TOKEN>" }
			}
		}
	}`)
	require.NoError(t, err)
	require.Len(t, candidates, 1)

	saved, err := app.SaveMCPServer(mcpapp.SaveServerCommand{
		Name:       candidates[0].Detail.Name,
		Enabled:    true,
		Transport:  candidates[0].Detail.Transport,
		Command:    candidates[0].Detail.Command,
		Args:       candidates[0].Detail.Args,
		EnvEntries: candidates[0].Detail.EnvEntries,
	})
	require.NoError(t, err)
	assert.False(t, saved.ReadyToPush)
	assert.Empty(t, saved.PushedAgents)

	// Manual push to claude-code must be rejected due to missing local secret
	_, err = app.PushMCPServers(mcpapp.PushCommand{
		ServerNames: []string{"github"},
		AgentNames:  []string{"claude-code"},
		Mode:        "merge",
	})
	require.Error(t, err)

	// 2. Configure local secret -> auto-sync immediately writes to codex!
	detail, err := app.GetMCPServerDetail("github")
	require.NoError(t, err)
	require.Len(t, detail.EnvEntries, 1)
	detail.EnvEntries[0].Value = "ghp_configured_local_secret"

	saved, err = app.SaveMCPServer(mcpapp.SaveServerCommand{
		OriginalName: detail.OriginalName,
		Name:         detail.Name,
		Enabled:      true,
		Transport:    detail.Transport,
		Command:      detail.Command,
		Args:         detail.Args,
		EnvEntries:   detail.EnvEntries,
	})
	require.NoError(t, err)
	assert.True(t, saved.ReadyToPush)
	assert.Equal(t, []string{"codex"}, saved.PushedAgents)

	// 3. Distribute via single-card dialog to both codex and claude-code
	distRes, err := app.UpdateMCPServerAgents("github", []string{"codex", "claude-code"}, false)
	require.NoError(t, err)
	assert.Empty(t, distRes.Conflicts)

	preview, err := app.GetAgentMCPPreview("claude-code")
	require.NoError(t, err)
	assert.True(t, preview.FileExists)
	require.Len(t, preview.Servers, 1)
	assert.True(t, preview.Servers[0].Managed)
	assert.True(t, preview.Servers[0].InLibrary)

	// 4. Remove from claude-code via agent preview
	require.NoError(t, app.RemoveAgentMCPServer("claude-code", "github"))
	previewAfter, err := app.GetAgentMCPPreview("claude-code")
	require.NoError(t, err)
	assert.Empty(t, previewAfter.Servers)
}
