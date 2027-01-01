package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/config"
	hookapp "github.com/shinerio/skillflow/core/hookcatalog/app"
	hookdomain "github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppHooksEndToEndFlow(t *testing.T) {
	dataDir := t.TempDir()
	claudeHooksPath := filepath.Join(t.TempDir(), "settings.json")
	openCodePath := filepath.Join(t.TempDir(), "opencode.json")

	cfgSvc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	for i := range cfg.Agents {
		switch cfg.Agents[i].Name {
		case "claude-code":
			cfg.Agents[i].HooksConfigPath = claudeHooksPath
			cfg.Agents[i].Enabled = true
		case "opencode":
			cfg.Agents[i].HooksConfigPath = openCodePath
			cfg.Agents[i].Enabled = true
		default:
			cfg.Agents[i].Enabled = false
		}
	}
	require.NoError(t, cfgSvc.Save(cfg))

	app := NewApp()
	app.config = cfgSvc

	// Presets + Import
	presets := app.ListHookPresets()
	require.GreaterOrEqual(t, len(presets), 4)
	imported, err := app.ImportHookPreset("preset-dangerous-shell-guard", false)
	require.NoError(t, err)
	assert.Equal(t, "dangerous-shell-guard", imported.ID)

	// Dry-run preset catches rm -rf /
	dr, err := app.DryRunHook(hookdomain.DryRunRequest{
		HookID:    "dangerous-shell-guard",
		StdinJSON: `{"tool_name":"Bash","tool_input":{"command":"rm -rf /"}}`,
	})
	require.NoError(t, err)
	assert.Equal(t, 2, dr.ExitCode)
	assert.True(t, dr.Blocked)

	// Configure target and push to claude-code & opencode
	require.NoError(t, app.SaveHookTargetConfig("claude-code", false, true, []string{"dangerous-shell-guard"}))
	pushRes, err := app.PushHooksTarget("claude-code", false)
	require.NoError(t, err)
	assert.True(t, pushRes.Success)
	assert.Equal(t, 1, pushRes.ManagedCount)

	require.NoError(t, app.SetHookTargets("dangerous-shell-guard", []string{"claude-code", "opencode"}))
	ocRes, err := app.PushHooksTarget("opencode", false)
	require.NoError(t, err)
	assert.True(t, ocRes.Success)
	_, statErr := os.Stat(filepath.Join(filepath.Dir(openCodePath), "plugins", "skillflow-hooks.ts"))
	require.NoError(t, statErr)

	// Preview & ListHookPushTargets
	preview, err := app.GetAgentHooksPreview("claude-code")
	require.NoError(t, err)
	assert.True(t, preview.FileExists)
	assert.Len(t, preview.Hooks, 1)

	targets, err := app.ListHookPushTargets()
	require.NoError(t, err)
	assert.NotEmpty(t, targets)

	// Save custom hook & verify script CRUD
	_, err = app.SaveHook(hookapp.SaveHookCommand{
		Hook: hookdomain.Hook{
			ID:      "custom-check",
			Name:    "Custom Check",
			Enabled: true,
			Event:   hookdomain.EventStop,
			Handler: hookdomain.HookHandler{Type: hookdomain.HandlerCommand, Command: `sh "${HOOK_DIR}/scripts/run.sh"`},
		},
	})
	require.NoError(t, err)
	require.NoError(t, app.SaveHookScript("custom-check", "run.sh", "#!/bin/sh\necho ok\n"))
	content, err := app.ReadHookScript("custom-check", "run.sh")
	require.NoError(t, err)
	assert.Contains(t, content, "echo ok")
	require.NoError(t, app.DeleteHookScript("custom-check", "run.sh"))

	// Toggle enabled and delete hook with removeFromAgents
	_, err = app.SetHookEnabled("dangerous-shell-guard", false)
	require.NoError(t, err)
	detailDisabled, err := app.GetHookDetail("dangerous-shell-guard")
	require.NoError(t, err)
	assert.False(t, detailDisabled.Hook.Enabled)

	require.NoError(t, app.DeleteHook("dangerous-shell-guard", true))
	previewAfterDel, err := app.GetAgentHooksPreview("claude-code")
	require.NoError(t, err)
	assert.Empty(t, previewAfterDel.Hooks)

	// Scan & Adopt an unmanaged hook through App
	require.NoError(t, os.WriteFile(claudeHooksPath, []byte(`{
  "hooks": {
    "Stop": [{ "hooks": [{ "type": "command", "command": "echo adopted-via-app" }] }]
  }
}`), 0o600))
	scanned, err := app.ScanAllAgentHooks()
	require.NoError(t, err)
	require.Len(t, scanned, 1)
	adoptRes, err := app.AdoptAgentHooks([]hookapp.AdoptHookItem{{
		AgentName: "claude-code",
		Signature: scanned[0].Signature,
		Name:      "App Adopted Hook",
	}})
	require.NoError(t, err)
	assert.Equal(t, 1, adoptRes.Imported)

	// Direct PushHookToTarget & RemoveHookFromTarget through App
	pushOne, err := app.PushHookToTarget("custom-check", "claude-code", false)
	require.NoError(t, err)
	assert.True(t, pushOne.Success)
	assert.GreaterOrEqual(t, pushOne.ManagedCount, 1)

	remOne, err := app.RemoveHookFromTarget("custom-check", "claude-code", false)
	require.NoError(t, err)
	assert.True(t, remOne.Success)
	previewAfterRem, err := app.GetAgentHooksPreview("claude-code")
	require.NoError(t, err)
	for _, h := range previewAfterRem.Hooks {
		assert.NotEqual(t, "custom-check", h.ManagedHookID)
	}
}
