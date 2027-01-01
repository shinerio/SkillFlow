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
	// Include a legacy ./plugins/skillflow-hooks.ts entry to prove it gets cleaned while preserving mcp & user plugins.
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{"mcp":{"demo":{"type":"local"}},"plugin":["./existing-plugin.ts","./plugins/skillflow-hooks.ts"]}`), 0o600))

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
	assert.Contains(t, string(bridgeBytes), "event: async")
	assert.Contains(t, string(bridgeBytes), `evType === "session.idle"`)
	assert.Contains(t, string(bridgeBytes), "ctx?.client?.session?.prompt")
	_, err = os.Stat(filepath.Join(dir, "plugins", "sf-hooks-manifest.json"))
	require.NoError(t, err)

	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	var root map[string]any
	require.NoError(t, json.Unmarshal(raw, &root))
	assert.Contains(t, root, "mcp")
	assert.Equal(t, []any{"./existing-plugin.ts"}, root["plugin"])

	// Clearing desired hooks removes our auto-discovered sidecars while keeping existing opencode.json intact.
	resEmpty, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "opencode",
		Desired:         nil,
		PrevManaged:     res.ManagedSignatures,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Empty(t, resEmpty.ManagedSignatures)
	assert.Len(t, resEmpty.SidecarDeletes, 2)
}

func TestAntigravityNamedHooksSchemaAndCopilotFlatDualOS(t *testing.T) {
	dir := t.TempDir()

	// 1. Antigravity official top-level named-hook schema:
	//    - No outer "hooks" key
	//    - PreToolUse / PostToolUse are grouped ({matcher, hooks[]})
	//    - SessionStart / Stop are flat arrays ([{type, command, timeout}])
	//    - Preserves unmanaged user named hooks (including PreInvocation) verbatim
	agPath := filepath.Join(dir, "antigravity-hooks.json")
	require.NoError(t, os.WriteFile(agPath, []byte(`{
  "user-reminder": {
    "enabled": true,
    "PreInvocation": [
      { "type": "command", "command": "./scripts/remind.sh" }
    ]
  }
}`), 0o600))

	ag := adapters.NewAntigravityHooksAdapter()
	assert.Equal(t, domain.MaturityVerified, ag.Capability().Maturity)
	agRes, err := ag.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: agPath,
		AgentName:  "antigravity",
		Desired: []domain.ResolvedHook{
			{
				Hook: domain.Hook{
					ID:      "secret-guard",
					Name:    "Secret Guard",
					Enabled: true,
					Event:   domain.EventPreToolUse,
					Matcher: domain.HookMatcher{Capabilities: []string{"file_write"}},
					Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: `sh "${HOOK_DIR}/scripts/secret-guard.sh"`, TimeoutSec: 10},
				},
				HookDir: "/app/hooks/secret-guard",
			},
			{
				Hook: domain.Hook{
					ID:      "auto-cross-review",
					Name:    "Auto Cross Review",
					Enabled: true,
					Event:   domain.EventStop,
					Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: `sh "${HOOK_DIR}/scripts/review.sh"`, TimeoutSec: 300},
				},
				HookDir: "/app/hooks/auto-cross-review",
			},
		},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Len(t, agRes.ManagedSignatures, 2)

	rawAG, err := os.ReadFile(agPath)
	require.NoError(t, err)
	var agRoot map[string]any
	require.NoError(t, json.Unmarshal(rawAG, &agRoot))
	assert.NotContains(t, agRoot, "hooks", "Antigravity must NOT wrap entries in top-level hooks key")
	assert.Contains(t, agRoot, "user-reminder", "unmanaged named hook must be preserved")
	sgSpec, ok := agRoot["secret-guard"].(map[string]any)
	require.True(t, ok)
	preArr, ok := sgSpec["PreToolUse"].([]any)
	require.True(t, ok)
	require.Len(t, preArr, 1)
	preGrp := preArr[0].(map[string]any)
	assert.Equal(t, "write_file|write_to_file|edit_file|replace_file_content|multi_replace_file_content", preGrp["matcher"])
	assert.IsType(t, []any{}, preGrp["hooks"], "Antigravity PreToolUse must be grouped")

	revSpec, ok := agRoot["auto-cross-review"].(map[string]any)
	require.True(t, ok)
	stopArr, ok := revSpec["Stop"].([]any)
	require.True(t, ok)
	require.Len(t, stopArr, 1)
	stopObj := stopArr[0].(map[string]any)
	assert.Equal(t, "command", stopObj["type"], "Antigravity Stop must be flat handler array")
	assert.Equal(t, float64(300), stopObj["timeout"])
	assert.NotContains(t, stopObj, "hooks")

	// ReadHooks reads both unmanaged and managed hooks accurately.
	observedAG, err := ag.ReadHooks(agPath)
	require.NoError(t, err)
	assert.Len(t, observedAG, 3)

	// Removing managed hooks leaves only user-reminder.
	agEmpty, err := ag.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      agPath,
		AgentName:       "antigravity",
		Desired:         nil,
		PrevManaged:     agRes.ManagedSignatures,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Empty(t, agEmpty.ManagedSignatures)
	rawAG2, _ := os.ReadFile(agPath)
	var agRoot2 map[string]any
	require.NoError(t, json.Unmarshal(rawAG2, &agRoot2))
	assert.Contains(t, agRoot2, "user-reminder")
	assert.NotContains(t, agRoot2, "secret-guard")
	assert.NotContains(t, agRoot2, "auto-cross-review")

	// Regression checks caught by live Auto Cross-Model Review Loop:
	// (a) Matcher-less grouped PreToolUse hook writes "*" and reconciles idempotently with zero false drift.
	// (b) Untouched user named hooks with empty arrays or unknown future event keys are preserved verbatim.
	// (c) Vault-locked preserved hooks remain verbatim in their original spec (not relocated or force-enabled).
	agRegPath := filepath.Join(dir, "antigravity-regressions.json")
	require.NoError(t, os.WriteFile(agRegPath, []byte(`{
  "disabled-empty": { "enabled": false, "Stop": [] },
  "future-user-hook": { "enabled": true, "FutureEvent": [{ "type": "command", "command": "echo future" }] }
}`), 0o600))
	noMatcherHook := domain.ResolvedHook{
		Hook: domain.Hook{
			ID:      "all-tools-audit",
			Name:    "All Tools Audit",
			Enabled: true,
			Event:   domain.EventPreToolUse,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo audit", TimeoutSec: 5},
		},
	}
	regRes1, err := ag.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      agRegPath,
		AgentName:       "antigravity",
		Desired:         []domain.ResolvedHook{noMatcherHook},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Empty(t, regRes1.Conflicts)
	require.Len(t, regRes1.ManagedSignatures, 1)

	// Re-applying the exact same matcher-less hook must report ZERO conflicts and ZERO changes.
	regRes2, err := ag.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      agRegPath,
		AgentName:       "antigravity",
		Desired:         []domain.ResolvedHook{noMatcherHook},
		PrevManaged:     regRes1.ManagedSignatures,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Empty(t, regRes2.Conflicts, "matcher-less PreToolUse hook must not false-drift on second push")
	assert.False(t, regRes2.HasFileChanges)

	rawReg, _ := os.ReadFile(agRegPath)
	var regRoot map[string]any
	require.NoError(t, json.Unmarshal(rawReg, &regRoot))
	assert.Contains(t, regRoot, "disabled-empty", "empty disabled user named hook must be preserved verbatim")
	assert.Contains(t, regRoot, "future-user-hook", "unknown/future event user named hook must be preserved verbatim")

	// Simulate user disabling all-tools-audit in hooks.json, then locking Vault (PreserveHookIDs).
	regRoot["all-tools-audit"].(map[string]any)["enabled"] = false
	modifiedBytes, _ := json.MarshalIndent(regRoot, "", "  ")
	require.NoError(t, os.WriteFile(agRegPath, modifiedBytes, 0o600))

	regResLocked, err := ag.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      agRegPath,
		AgentName:       "antigravity",
		Desired:         nil,
		PrevManaged:     regRes1.ManagedSignatures,
		PreserveHookIDs: []string{"all-tools-audit"},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Len(t, regResLocked.ManagedSignatures, 1)
	rawRegLocked, _ := os.ReadFile(agRegPath)
	var regRootLocked map[string]any
	require.NoError(t, json.Unmarshal(rawRegLocked, &regRootLocked))
	assert.Equal(t, false, regRootLocked["all-tools-audit"].(map[string]any)["enabled"], "vault-locked preserved hook must keep its original spec and enabled=false untouched")

	// Collision probe: if unmanaged specs occupy both "demo" and "sf-demo", managed hook "demo" must use "sf-demo-2".
	agColPath := filepath.Join(dir, "antigravity-collision.json")
	require.NoError(t, os.WriteFile(agColPath, []byte(`{
  "demo": { "enabled": true, "Stop": [{ "type": "command", "command": "echo user-demo" }] },
  "sf-demo": { "enabled": true, "Stop": [{ "type": "command", "command": "echo user-sf-demo" }] }
}`), 0o600))
	colRes, err := ag.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: agColPath,
		AgentName:  "antigravity",
		Desired: []domain.ResolvedHook{{
			Hook: domain.Hook{
				ID:      "demo",
				Name:    "Managed Demo",
				Enabled: true,
				Event:   domain.EventStop,
				Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo managed-demo"},
			},
		}},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Len(t, colRes.ManagedSignatures, 1)
	rawCol, _ := os.ReadFile(agColPath)
	var colRoot map[string]any
	require.NoError(t, json.Unmarshal(rawCol, &colRoot))
	assert.Contains(t, colRoot, "demo")
	assert.Contains(t, colRoot, "sf-demo")
	assert.Contains(t, colRoot, "sf-demo-2")
	assert.Contains(t, string(rawCol), "echo user-sf-demo", "unmanaged sf-demo spec must not be overwritten")

	// 2. Copilot CLI official version:1 flat schema with dual bash + powershell + timeoutSec.
	copilotPath := filepath.Join(dir, "copilot", "hooks", "sf-managed.json")
	cp := adapters.NewCopilotHooksAdapter()
	assert.Equal(t, domain.MaturityVerified, cp.Capability().Maturity)
	cpRes, err := cp.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: copilotPath,
		AgentName:  "copilot",
		Desired: []domain.ResolvedHook{
			{
				Hook: domain.Hook{
					ID:      "secret-guard",
					Name:    "Secret Guard",
					Enabled: true,
					Event:   domain.EventPreToolUse,
					Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: `sh "${HOOK_DIR}/scripts/secret-guard.sh"`, TimeoutSec: 12},
				},
				HookDir: "/app/hooks/secret-guard",
				Scripts: []string{"secret-guard.sh", "secret-guard.ps1"},
			},
			{
				Hook: domain.Hook{
					ID:      "stop-unsupported",
					Name:    "Stop Hook",
					Enabled: true,
					Event:   domain.EventStop,
					Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo stop"},
				},
			},
		},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Len(t, cpRes.ManagedSignatures, 1)
	require.Len(t, cpRes.Warnings, 1)
	assert.Equal(t, "unsupported_event", cpRes.Warnings[0].Code, "Copilot has sessionEnd, not stop")

	rawCopilot, err := os.ReadFile(copilotPath)
	require.NoError(t, err)
	var cpRoot map[string]any
	require.NoError(t, json.Unmarshal(rawCopilot, &cpRoot))
	assert.Equal(t, float64(1), cpRoot["version"])
	cpHooks := cpRoot["hooks"].(map[string]any)
	cpPre := cpHooks["preToolUse"].([]any)
	require.Len(t, cpPre, 1)
	cpEntry := cpPre[0].(map[string]any)
	assert.Contains(t, cpEntry["bash"], "secret-guard.sh")
	assert.Contains(t, cpEntry["powershell"], "secret-guard.ps1")
	assert.Equal(t, float64(12), cpEntry["timeoutSec"])
	assert.NotContains(t, cpEntry, "hooks", "Copilot preToolUse must be flat")

	// 3. OpenClaw is accurately reported as Unsupported in the Registry.
	reg := adapters.NewRegistry()
	assert.False(t, reg.ForAgent("openclaw", false).Capability().SupportsHooks)
	assert.Equal(t, domain.MaturityUnsupported, reg.ForAgent("openclaw", false).Capability().Maturity)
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

	// 2. Codex timeout change triggers HasFileChanges and does NOT emit fabricated failClosed field.
	codexPath := filepath.Join(dir, "codex.json")
	codex := adapters.NewCodexHooksAdapter()
	assert.Equal(t, domain.MaturityVerified, codex.Capability().Maturity)
	ch := domain.ResolvedHook{
		Hook: domain.Hook{
			ID:      "codex-guard",
			Name:    "Codex Guard",
			Enabled: true,
			Event:   domain.EventPreToolUse,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo guard", TimeoutSec: 10},
		},
	}
	cRes1, err := codex.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      codexPath,
		AgentName:       "codex",
		Desired:         []domain.ResolvedHook{ch},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	ch.Hook.Handler.TimeoutSec = 45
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
	assert.Contains(t, string(rawCodex), `"timeout": 45`)
	assert.NotContains(t, string(rawCodex), `"failClosed"`)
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

func TestClaudePreservesOpaqueAgentHandlerAndHTTPDriftIsolation(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "settings.json")
	// Include an opaque Claude "agent" handler + an unrelated HTTP hook on host b.example/hook.
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
  "hooks": {
    "Stop": [
      { "hooks": [{ "type": "agent", "prompt": "verify everything" }] },
      { "hooks": [{ "type": "http", "url": "https://b.example/hook" }] }
    ]
  }
}`), 0o600))

	ad := adapters.NewClaudeHooksAdapter()
	managedHTTP := domain.ResolvedHook{
		Hook: domain.Hook{
			ID:      "audit-a",
			Name:    "Audit A",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerHTTP, URL: "https://a.example/hook"},
		},
	}
	res1, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "claude-code",
		Desired:         []domain.ResolvedHook{managedHTTP},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	raw1, _ := os.ReadFile(cfgPath)
	assert.Contains(t, string(raw1), `"type": "agent"`, "opaque Claude agent handler must be preserved")
	assert.Contains(t, string(raw1), "https://b.example/hook")
	assert.Contains(t, string(raw1), "https://a.example/hook")

	// Remove managed a.example/hook manually; ForceOverwrite=true must NOT delete unrelated b.example/hook!
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
  "hooks": {
    "Stop": [
      { "hooks": [{ "type": "agent", "prompt": "verify everything" }] },
      { "hooks": [{ "type": "http", "url": "https://b.example/hook" }] }
    ]
  }
}`), 0o600))
	_, err = ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "claude-code",
		Desired:         []domain.ResolvedHook{managedHTTP},
		PrevManaged:     res1.ManagedSignatures,
		ForceOverwrite:  true,
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	raw2, _ := os.ReadFile(cfgPath)
	assert.Contains(t, string(raw2), "https://b.example/hook", "unrelated HTTP host sharing path /hook must NOT be overwritten")
	assert.Contains(t, string(raw2), `"type": "agent"`)
}

func TestOpenCodeBridgeIncludesToolInputArgsAndFailsOnCorruptManifestWhenPreserving(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "opencode.jsonc")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{\n  // JSONC comment supported by OpenCode\n  \"mcp\": {}\n}\n"), 0o600))

	ad := adapters.NewOpenCodeHooksAdapter()
	res, err := ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: cfgPath,
		AgentName:  "opencode",
		Desired: []domain.ResolvedHook{{
			Hook: domain.Hook{
				ID:      "secret-guard",
				Name:    "Secret Guard",
				Enabled: true,
				Event:   domain.EventPreToolUse,
				Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo check"},
			},
		}},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	bridgeBytes, _ := os.ReadFile(filepath.Join(dir, "plugins", "skillflow-hooks.ts"))
	assert.Contains(t, string(bridgeBytes), "tool_input: args")

	// Corrupt manifest while Vault is locked (PreserveHookIDs non-empty) must return an error instead of wiping rules.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins", "sf-hooks-manifest.json"), []byte("{corrupt"), 0o600))
	_, err = ad.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      cfgPath,
		AgentName:       "opencode",
		Desired:         nil,
		PrevManaged:     res.ManagedSignatures,
		PreserveHookIDs: []string{"secret-guard"},
		AllowSecretPush: true,
	})
	require.Error(t, err)
}

func TestAntigravityAndCopilotPreserveUnrecognizedAndFutureEntries(t *testing.T) {
	dir := t.TempDir()

	// 1. Antigravity:
	// (a) user named hook with only non-command handler (target=="") must NOT be deleted when Desired=nil;
	// (b) non-map array items and grouped objects without "hooks" array must be preserved when stripping managed entries;
	// (c) unknown/future event keys must be preserved even when all known-event managed entries are stripped.
	agPath := filepath.Join(dir, "antigravity-preserve.json")
	ag := adapters.NewAntigravityHooksAdapter()

	managedCmd := "echo managed-stop"
	managedSig := domain.ComputeEntrySignature("Stop", "", string(domain.HandlerCommand), managedCmd)

	require.NoError(t, os.WriteFile(agPath, []byte(`{
  "user-http-only": {
    "enabled": true,
    "PreToolUse": [{ "matcher": "*", "hooks": [{ "type": "http", "url": "https://example.com/hook" }] }],
    "Stop": [{ "type": "http", "url": "https://example.com/stop" }]
  },
  "mixed-with-future": {
    "enabled": true,
    "Stop": [
      { "type": "command", "command": "echo managed-stop" },
      "raw-non-map-item",
      { "type": "http", "url": "https://example.com/keep" }
    ],
    "PreToolUse": [
      "non-map-group",
      { "matcher": "Bash", "customOnly": true }
    ],
    "FutureEvent": [{ "type": "http", "url": "https://example.com/future" }]
  }
}`), 0o600))

	agRes, err := ag.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: agPath,
		AgentName:  "antigravity",
		Desired:    nil,
		PrevManaged: []domain.ManagedSignature{{
			HookID:      "managed-stop",
			NativeEvent: "Stop",
			HandlerType: string(domain.HandlerCommand),
			Target:      managedCmd,
			Signature:   managedSig,
		}},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	assert.Empty(t, agRes.ManagedSignatures)

	rawAG, err := os.ReadFile(agPath)
	require.NoError(t, err)
	var agRoot map[string]any
	require.NoError(t, json.Unmarshal(rawAG, &agRoot))

	assert.Contains(t, agRoot, "user-http-only", "user named hook with only non-command handlers must be preserved verbatim")
	mixed, ok := agRoot["mixed-with-future"].(map[string]any)
	require.True(t, ok, "mixed-with-future must not be dropped when FutureEvent or unrecognized entries remain")
	assert.Contains(t, mixed, "FutureEvent", "unknown/future event key must be preserved")
	stopArr, ok := mixed["Stop"].([]any)
	require.True(t, ok)
	require.Len(t, stopArr, 2, "managed command stripped, non-map item and http handler preserved")
	preArr, ok := mixed["PreToolUse"].([]any)
	require.True(t, ok)
	require.Len(t, preArr, 2, "non-map group and grouped object without hooks array preserved")

	// 2. Copilot:
	// Unrecognized handler objects (no bash/powershell/command), non-map items, and non-array event values
	// must be preserved verbatim across ApplyHooks.
	cpPath := filepath.Join(dir, "copilot-preserve.json")
	cp := adapters.NewCopilotHooksAdapter()
	require.NoError(t, os.WriteFile(cpPath, []byte(`{
  "version": 1,
  "hooks": {
    "preToolUse": [
      "non-map-copilot-item",
      { "type": "http", "url": "https://example.com/copilot-http" }
    ],
    "futureCustomEvent": { "custom": true }
  }
}`), 0o600))

	cpRes, err := cp.ApplyHooks(gateway.ApplyRequest{
		ConfigPath: cpPath,
		AgentName:  "copilot",
		Desired: []domain.ResolvedHook{{
			Hook: domain.Hook{
				ID:      "cp-cmd",
				Name:    "CP Cmd",
				Enabled: true,
				Event:   domain.EventPreToolUse,
				Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo cp"},
			},
		}},
		AllowSecretPush: true,
	})
	require.NoError(t, err)
	require.Len(t, cpRes.ManagedSignatures, 1)

	rawCP, err := os.ReadFile(cpPath)
	require.NoError(t, err)
	var cpRoot map[string]any
	require.NoError(t, json.Unmarshal(rawCP, &cpRoot))
	cpHooks := cpRoot["hooks"].(map[string]any)
	assert.Contains(t, cpHooks, "futureCustomEvent", "non-array event value must be preserved verbatim")
	cpPre := cpHooks["preToolUse"].([]any)
	require.Len(t, cpPre, 3, "non-map item, http handler, and new managed command must all be present")
}
