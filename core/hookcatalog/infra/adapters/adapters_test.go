package adapters_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/hookcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/hookcatalog/infra/adapters"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaudeSurgicalReconcilePreservesUserHooksAndDetectsDrift(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "settings.json")
	backupDir := filepath.Join(dir, "backups")

	initial := `{
  "theme": "dark",
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          { "type": "command", "command": "echo user-custom-hook" }
        ]
      }
    ]
  }
}`
	require.NoError(t, os.WriteFile(cfgPath, []byte(initial), 0o600))

	ad := adapters.NewClaudeHooksAdapter()
	hook1 := domain.ResolvedHook{
		Hook: domain.Hook{
			ID:      "secret-guard",
			Name:    "Secret Guard",
			Enabled: true,
			Event:   domain.EventPreToolUse,
			Matcher: domain.HookMatcher{Capabilities: []string{"file_write"}},
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: `sh "${HOOK_DIR}/scripts/secret-guard.sh"`},
		},
		HookDir: "/app/hooks/secret-guard",
	}

	res, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		BackupDir:       backupDir,
		AgentName:       "claude-code",
		Desired:         []domain.ResolvedHook{hook1},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Empty(t, res.Conflicts)
	require.Len(t, res.ManagedSignatures, 1)

	// Verify top-level "theme" and user hook preserved alongside managed hook.
	data, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	var root map[string]any
	require.NoError(t, json.Unmarshal(data, &root))
	assert.Equal(t, "dark", root["theme"])

	observed, err := ad.ReadHooks(cfgPath)
	require.NoError(t, err)
	require.Len(t, observed, 2)

	// Simulate user manually editing the managed hook command (drift).
	drifted := `{
  "theme": "dark",
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash", "hooks": [{ "type": "command", "command": "echo user-custom-hook" }] },
      { "matcher": "Write|Edit|MultiEdit", "hooks": [{ "type": "command", "command": "sh \"/app/hooks/secret-guard/scripts/secret-guard.sh\" --strict" }] }
    ]
  }
}`
	require.NoError(t, os.WriteFile(cfgPath, []byte(drifted), 0o600))

	// Reconcile without forceOverwrite detects drift and does NOT duplicate!
	res2, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		BackupDir:       backupDir,
		AgentName:       "claude-code",
		Desired:         []domain.ResolvedHook{hook1},
		PrevManaged:     res.ManagedSignatures,
		ForceOverwrite:  false,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Len(t, res2.Conflicts, 1)
	observed2, err := ad.ReadHooks(cfgPath)
	require.NoError(t, err)
	assert.Len(t, observed2, 2, "must not duplicate drifted hook")

	// Reconcile WITH forceOverwrite replaces drifted entry cleanly.
	res3, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		BackupDir:       backupDir,
		AgentName:       "claude-code",
		Desired:         []domain.ResolvedHook{hook1},
		PrevManaged:     res.ManagedSignatures,
		ForceOverwrite:  true,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Empty(t, res3.Conflicts)
	observed3, err := ad.ReadHooks(cfgPath)
	require.NoError(t, err)
	assert.Len(t, observed3, 2)
}

func TestOpenCodeBridgePluginGenerationAndOpenCodeJSONMerge(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "opencode.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{"mcp":{"demo":{"type":"local"}},"plugin":["./existing-plugin.ts"]}`), 0o600))

	ad := adapters.NewOpenCodeHooksAdapter()
	res, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: cfgPath,
		AgentName:  "opencode",
		Desired: []domain.ResolvedHook{
			{
				Hook: domain.Hook{
					ID:      "shell-guard",
					Name:    "Shell Guard",
					Enabled: true,
					Event:   domain.EventPreToolUse,
					Matcher: domain.HookMatcher{Capabilities: []string{"shell"}},
					Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo check"},
				},
			},
		},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Len(t, res.ManagedSignatures, 1)

	_, err = os.Stat(filepath.Join(dir, "plugins", "skillflow-hooks.ts"))
	require.NoError(t, err)
	bridgeBytes, err := os.ReadFile(filepath.Join(dir, "plugins", "skillflow-hooks.ts"))
	require.NoError(t, err)
	assert.Contains(t, string(bridgeBytes), "600000")
	assert.Contains(t, string(bridgeBytes), "ctx?.client?.session?.prompt")
	_, err = os.Stat(filepath.Join(dir, "plugins", "sf-hooks-manifest.json"))
	require.NoError(t, err)

	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	var root map[string]any
	require.NoError(t, json.Unmarshal(raw, &root))
	assert.Contains(t, root, "mcp")
	plugins, ok := root["plugin"].([]any)
	require.True(t, ok)
	assert.Contains(t, plugins, "./existing-plugin.ts")
	assert.Contains(t, plugins, "./plugins/skillflow-hooks.ts")

	// Clearing desired hooks removes our bridge entry while keeping existing plugin.
	resEmpty, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "opencode",
		Desired:         nil,
		PrevManaged:     res.ManagedSignatures,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Empty(t, resEmpty.ManagedSignatures)
	raw2, _ := os.ReadFile(cfgPath)
	var root2 map[string]any
	require.NoError(t, json.Unmarshal(raw2, &root2))
	assert.Equal(t, []any{"./existing-plugin.ts"}, root2["plugin"])
}

func TestOpenClawJSON5ReadAndCopilotDropIn(t *testing.T) {
	dir := t.TempDir()
	openclawPath := filepath.Join(dir, "openclaw.json")
	json5Content := `{
  // comment normalized on write
  "mcp": { "servers": { "demo": { "command": "node" } }, },
  "hooks": { "entries": [] },
}`
	require.NoError(t, os.WriteFile(openclawPath, []byte(json5Content), 0o600))

	oc := adapters.NewOpenClawHooksAdapter()
	res, err := oc.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: openclawPath,
		AgentName:  "openclaw",
		Desired: []domain.ResolvedHook{
			{
				Hook: domain.Hook{
					ID:      "notify",
					Name:    "Notify",
					Enabled: true,
					Event:   domain.EventStop,
					Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo done"},
				},
			},
		},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Len(t, res.ManagedSignatures, 1)

	copilotPath := filepath.Join(dir, "copilot", "hooks", "sf-managed.json")
	cp := adapters.NewCopilotHooksAdapter()
	cpRes, err := cp.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: copilotPath,
		AgentName:  "copilot",
		Desired: []domain.ResolvedHook{
			{
				Hook: domain.Hook{
					ID:      "notify",
					Name:    "Notify",
					Enabled: true,
					Event:   domain.EventStop,
					Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo done"},
				},
			},
		},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Len(t, cpRes.ManagedSignatures, 1)
	rawCopilot, err := os.ReadFile(copilotPath)
	require.NoError(t, err)
	assert.Contains(t, string(rawCopilot), `"version": 1`)
}

func TestAdapterAttributeChangesTriggerReconcile(t *testing.T) {
	dir := t.TempDir()

	// 1. Claude HTTP headers + timeout update triggers HasFileChanges.
	claudePath := filepath.Join(dir, "claude.json")
	claude := adapters.NewClaudeHooksAdapter()
	h1 := domain.ResolvedHook{
		Hook: domain.Hook{
			ID:      "audit-http",
			Name:    "Audit HTTP",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{
				Type:       domain.HandlerHTTP,
				URL:        "https://example.com/hook",
				Headers:    map[string]string{"X-Env": "staging"},
				TimeoutSec: 10,
			},
		},
	}
	res1, err := claude.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      claudePath,
		AgentName:       "claude-code",
		Desired:         []domain.ResolvedHook{h1},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.True(t, res1.HasFileChanges)

	h1Updated := h1
	h1Updated.Hook.Handler.Headers = map[string]string{"X-Env": "prod"}
	h1Updated.Hook.Handler.TimeoutSec = 25
	res2, err := claude.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      claudePath,
		AgentName:       "claude-code",
		Desired:         []domain.ResolvedHook{h1Updated},
		PrevManaged:     res1.ManagedSignatures,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.True(t, res2.HasFileChanges, "updating timeout/headers must be detected as a change")
	assert.NotEqual(t, res1.ManagedSignatures[0].Signature, res2.ManagedSignatures[0].Signature)
	rawClaude, _ := os.ReadFile(claudePath)
	assert.Contains(t, string(rawClaude), `"prod"`)
	assert.Contains(t, string(rawClaude), `"timeout": 25`)

	// 2. Codex failClosed change triggers HasFileChanges.
	codexPath := filepath.Join(dir, "codex.json")
	codex := adapters.NewCodexHooksAdapter()
	ch := domain.ResolvedHook{
		Hook: domain.Hook{
			ID:      "codex-guard",
			Name:    "Codex Guard",
			Enabled: true,
			Event:   domain.EventPreToolUse,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo guard", FailClosed: false},
		},
	}
	cRes1, err := codex.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      codexPath,
		AgentName:       "codex",
		Desired:         []domain.ResolvedHook{ch},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	ch.Hook.Handler.FailClosed = true
	cRes2, err := codex.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      codexPath,
		AgentName:       "codex",
		Desired:         []domain.ResolvedHook{ch},
		PrevManaged:     cRes1.ManagedSignatures,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.True(t, cRes2.HasFileChanges)
	rawCodex, _ := os.ReadFile(codexPath)
	assert.Contains(t, string(rawCodex), `"failClosed": true`)

	// 3. OpenClaw env change triggers HasFileChanges.
	ocPath := filepath.Join(dir, "openclaw.json")
	oc := adapters.NewOpenClawHooksAdapter()
	oh := domain.ResolvedHook{
		Hook: domain.Hook{
			ID:      "oc-env",
			Name:    "OC Env",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{
				Type:    domain.HandlerCommand,
				Command: "echo hi",
			},
			Env: map[string]string{"MODE": "dev"},
		},
	}
	oRes1, err := oc.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      ocPath,
		AgentName:       "openclaw",
		Desired:         []domain.ResolvedHook{oh},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	oh.Hook.Env = map[string]string{"MODE": "prod"}
	oRes2, err := oc.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      ocPath,
		AgentName:       "openclaw",
		Desired:         []domain.ResolvedHook{oh},
		PrevManaged:     oRes1.ManagedSignatures,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.True(t, oRes2.HasFileChanges)
	rawOC, _ := os.ReadFile(ocPath)
	assert.Contains(t, string(rawOC), `"MODE": "prod"`)
}

func TestAdapterDoesNotFlagUnrelatedSameMatcherHookAsDrift(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "settings.json")
	ad := adapters.NewClaudeHooksAdapter()

	managedHook := domain.ResolvedHook{
		Hook: domain.Hook{
			ID:      "sf-bash-guard",
			Name:    "SF Bash Guard",
			Enabled: true,
			Event:   domain.EventPreToolUse,
			Matcher: domain.HookMatcher{Capabilities: []string{"shell"}},
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo sf-guard"},
		},
	}
	// Initial push of managed hook.
	res1, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "claude-code",
		Desired:         []domain.ResolvedHook{managedHook},
		AllowSecretPush: true,
	})
	require.NoError(t, err)

	// User deletes the managed hook manually and adds their OWN completely unrelated Bash hook!
	userOnly := `{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash", "hooks": [{ "type": "command", "command": "/usr/local/bin/my-personal-linter --check" }] }
    ]
  }
}`
	require.NoError(t, os.WriteFile(cfgPath, []byte(userOnly), 0o600))

	// Even with ForceOverwrite=true, the unrelated user hook sharing Matcher+HandlerType must NOT be treated as drift or deleted!
	res2, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "claude-code",
		Desired:         []domain.ResolvedHook{managedHook},
		PrevManaged:     res1.ManagedSignatures,
		ForceOverwrite:  true,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Empty(t, res2.Conflicts)

	observed, err := ad.ReadHooks(cfgPath)
	require.NoError(t, err)
	require.Len(t, observed, 2, "unrelated user hook must be preserved alongside re-applied managed hook")
	cmds := []string{observed[0].Command, observed[1].Command}
	assert.Contains(t, cmds, "/usr/local/bin/my-personal-linter --check")
	assert.Contains(t, cmds, "echo sf-guard")
}

func TestAdapterSecretRedactionAllowPolicyAndCustomAgentOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "custom-claude.json")
	ad := adapters.NewClaudeHooksAdapter()

	secretHook := domain.ResolvedHook{
		Hook: domain.Hook{
			ID:      "secret-custom",
			Name:    "Secret Custom",
			Enabled: true,
			Event:   domain.EventPreToolUse,
			Matcher: domain.HookMatcher{Pattern: "Bash"},
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo default"},
			AgentOverrides: map[string]domain.AgentHookOverride{
				"my-custom-claude": {
					Command: "echo custom-override",
				},
			},
		},
		SecretEnv: map[string]string{"SECRET_TOKEN": "super-secret-value-777"},
	}

	// 1. AllowSecretPush=false must skip even when SecretEnvKeys is empty on Hook.
	resBlocked, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "my-custom-claude",
		Desired:         []domain.ResolvedHook{secretHook},
		AllowSecretPush: false,
	})
	require.NoError(t, err)
	assert.Empty(t, resBlocked.ManagedSignatures)
	require.Len(t, resBlocked.Warnings, 1)
	assert.Equal(t, "secret_push_blocked", resBlocked.Warnings[0].Code)

	// 2. AllowSecretPush=true applies custom agent override AND redacts secret from ManagedSignature.Target.
	resAllowed, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "my-custom-claude",
		Desired:         []domain.ResolvedHook{secretHook},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Len(t, resAllowed.ManagedSignatures, 1)
	assert.NotContains(t, resAllowed.ManagedSignatures[0].Target, "super-secret-value-777")
	assert.Contains(t, resAllowed.ManagedSignatures[0].Target, "custom-override")
	raw, _ := os.ReadFile(cfgPath)
	assert.Contains(t, string(raw), "custom-override")
}

func TestOpenCodeClearAllHooksRemovesBothSidecars(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "opencode.json")
	ad := adapters.NewOpenCodeHooksAdapter()

	res, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: cfgPath,
		AgentName:  "opencode",
		Desired: []domain.ResolvedHook{{
			Hook: domain.Hook{
				ID:      "h1",
				Name:    "H1",
				Enabled: true,
				Event:   domain.EventStop,
				Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo done"},
			},
		}},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, res.SidecarFiles)
	assert.Empty(t, res.SidecarDeletes)

	resEmpty, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "opencode",
		Desired:         nil,
		PrevManaged:     res.ManagedSignatures,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Empty(t, resEmpty.SidecarFiles)
	assert.Len(t, resEmpty.SidecarDeletes, 2)

	_, errManifest := os.Stat(filepath.Join(dir, "plugins", "sf-hooks-manifest.json"))
	assert.True(t, os.IsNotExist(errManifest))
	_, errBridge := os.Stat(filepath.Join(dir, "plugins", "skillflow-hooks.ts"))
	assert.True(t, os.IsNotExist(errBridge))
}
