package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	hookapp "github.com/shinerio/skillflow/core/hookcatalog/app"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/hookcatalog/infra/adapters"
	hookdiscovery "github.com/shinerio/skillflow/core/hookcatalog/infra/discovery"
	hookrepo "github.com/shinerio/skillflow/core/hookcatalog/infra/repository"
	"github.com/shinerio/skillflow/core/platform/vault"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServiceVaultSecretsAdoptAndDryRun(t *testing.T) {
	root := t.TempDir()
	vm := vault.NewManager(root)
	require.NoError(t, vm.Initialize("master-pass-123"))

	repo := hookrepo.NewFilesystemRepository(root, vm)
	svc := hookapp.NewService(repo, adapters.NewRegistry(), filepath.Join(root, "backups")).WithMinDryRunInterval(0)

	// 1. Import Secret Guard preset & dry-run it.
	summary, err := svc.ImportPreset("preset-secret-guard", false)
	require.NoError(t, err)
	assert.Equal(t, "secret-guard", summary.ID)
	assert.Equal(t, 2, summary.ScriptCount)

	drBlocked, err := svc.DryRunHook(context.Background(), domain.DryRunRequest{
		HookID:    "secret-guard",
		StdinJSON: `{"tool_name":"Write","tool_input":{"content":"token=AKIA1234567890ABCDEF"}}`,
	})
	require.NoError(t, err)
	assert.Equal(t, 2, drBlocked.ExitCode)
	assert.True(t, drBlocked.Blocked)

	drSafe, err := svc.DryRunHook(context.Background(), domain.DryRunRequest{
		HookID:    "secret-guard",
		StdinJSON: `{"tool_name":"Write","tool_input":{"content":"hello world"}}`,
	})
	require.NoError(t, err)
	assert.Equal(t, 0, drSafe.ExitCode)
	assert.False(t, drSafe.Blocked)

	// 2. Save hook with Vault-encrypted secret env & verify secret masking on dry-run.
	_, err = svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "secret-echo",
			Name:    "Secret Echo",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: `echo "leaked=$MY_API_KEY"`},
		},
		SecretEnv:     map[string]string{"MY_API_KEY": "super-secret-token-xyz"},
		UpdateSecrets: true,
	})
	require.NoError(t, err)

	drMasked, err := svc.DryRunHook(context.Background(), domain.DryRunRequest{HookID: "secret-echo"})
	require.NoError(t, err)
	assert.NotContains(t, drMasked.Stdout, "super-secret-token-xyz")
	assert.Contains(t, drMasked.Stdout, "[REDACTED]")
	assert.Equal(t, 1, drMasked.MaskedSecretsCount)

	// 3. Locking vault skips secret hook on push without blocking non-secret hook.
	claudePath := filepath.Join(root, "claude-settings.json")
	targets := []hookapp.AgentTarget{{Name: "claude-code", HooksConfigPath: claudePath, Enabled: true}}
	require.NoError(t, svc.SaveTargetConfig("claude-code", false, true, []string{"secret-guard", "secret-echo"}, targets))

	vm.Lock()
	pushRes, err := svc.PushTarget("claude-code", false, targets)
	require.NoError(t, err)
	assert.True(t, pushRes.Success)
	assert.Equal(t, 1, pushRes.ManagedCount)
	require.NotEmpty(t, pushRes.Warnings)
	assert.Equal(t, "vault_locked", pushRes.Warnings[0].Code)

	// 4. Closed-loop Adopt: unmanaged hook in agent config gets adopted and replaced cleanly with zero duplication.
	adoptPath := filepath.Join(root, "adopt-settings.json")
	require.NoError(t, os.WriteFile(adoptPath, []byte(`{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash", "hooks": [{ "type": "command", "command": "echo existing-guard" }] }
    ]
  }
}`), 0o600))
	adoptTargets := []hookapp.AgentTarget{{Name: "claude-code", HooksConfigPath: adoptPath, Enabled: true}}
	scanned, err := svc.ScanAllAgents(adoptTargets)
	require.NoError(t, err)
	require.Len(t, scanned, 1)

	adoptRes, err := svc.AdoptAgentHooks([]hookapp.AdoptHookItem{{
		AgentName: "claude-code",
		Signature: scanned[0].Signature,
		Name:      "Adopted Guard",
	}}, adoptTargets)
	require.NoError(t, err)
	assert.Equal(t, 1, adoptRes.Imported)

	// Reconciling right after adopt must NOT duplicate the adopted entry
	// (claude-code already had secret-guard selected from step 3, so total is 2 unique managed hooks).
	afterAdoptPush, err := svc.PushTarget("claude-code", false, adoptTargets)
	require.NoError(t, err)
	assert.True(t, afterAdoptPush.Success)
	preview, err := svc.GetAgentPreview(adoptTargets[0])
	require.NoError(t, err)
	assert.Len(t, preview.Hooks, 2)
	for _, h := range preview.Hooks {
		assert.True(t, h.IsManaged)
	}
}

func TestRepoScannerDiscoversBundleAndCollectionFiles(t *testing.T) {
	repoDir := t.TempDir()
	bundleDir := filepath.Join(repoDir, "bundles", "audit-hook")
	require.NoError(t, os.MkdirAll(filepath.Join(bundleDir, "scripts"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "hook.json"), []byte(`{
  "name": "Audit Hook",
  "event": "post_tool_use",
  "handler": { "type": "command", "command": "sh \"${HOOK_DIR}/scripts/audit.sh\"" }
}`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "scripts", "audit.sh"), []byte("#!/bin/sh\necho ok\n"), 0o755))

	claudeDir := filepath.Join(repoDir, ".claude")
	require.NoError(t, os.MkdirAll(claudeDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(`{
  "hooks": {
    "Stop": [{ "hooks": [{ "type": "command", "command": "echo stopped" }] }]
  }
}`), 0o644))

	scanner := hookdiscovery.NewRepoScanner()
	found, err := scanner.ScanRepo(repoDir, "github.com/acme/hooks", "https://github.com/acme/hooks.git", 5)
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Contains(t, found[0].LogicalKey, "git:github.com/acme/hooks#")
}

func TestServiceVaultLockPreservesPushedSecretHookAndRenameGuard(t *testing.T) {
	root := t.TempDir()
	vm := vault.NewManager(root)
	require.NoError(t, vm.Initialize("master-pass-123"))

	repo := hookrepo.NewFilesystemRepository(root, vm)
	svc := hookapp.NewService(repo, adapters.NewRegistry(), filepath.Join(root, "backups")).WithMinDryRunInterval(0)

	_, err := svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "secret-hook",
			Name:    "Secret Hook",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: `echo "ok"`},
		},
		SecretEnv:     map[string]string{"API_TOKEN": "top-secret-999"},
		UpdateSecrets: true,
	})
	require.NoError(t, err)

	claudePath := filepath.Join(root, "claude-settings.json")
	targets := []hookapp.AgentTarget{{Name: "claude-code", HooksConfigPath: claudePath, Enabled: true}}
	require.NoError(t, svc.SaveTargetConfig("claude-code", false, true, []string{"secret-hook"}, targets))

	// Push while unlocked succeeds and marks target synced.
	pushUnlocked, err := svc.PushTarget("claude-code", false, targets)
	require.NoError(t, err)
	assert.True(t, pushUnlocked.Success)
	assert.Equal(t, 1, pushUnlocked.ManagedCount)

	statuses, err := svc.ListTargetStatuses(targets)
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	assert.Equal(t, domain.PushStatusSynced, statuses[0].Status)

	// Lock vault and push again: existing secret hook must be PRESERVED (not deleted),
	// and target status must NOT stay synced.
	vm.Lock()
	pushLocked, err := svc.PushTarget("claude-code", false, targets)
	require.NoError(t, err)
	assert.True(t, pushLocked.Success)
	require.NotEmpty(t, pushLocked.Warnings)
	assert.Equal(t, "vault_locked", pushLocked.Warnings[0].Code)
	assert.Equal(t, 1, pushLocked.ManagedCount, "already-pushed secret hook must be preserved while vault is locked")

	preview, err := svc.GetAgentPreview(targets[0])
	require.NoError(t, err)
	require.Len(t, preview.Hooks, 1)
	assert.True(t, preview.Hooks[0].IsManaged)

	statusesLocked, err := svc.ListTargetStatuses(targets)
	require.NoError(t, err)
	require.Len(t, statusesLocked, 1)
	assert.Equal(t, domain.PushStatusPendingPush, statusesLocked[0].Status)

	// Renaming a hook with secrets while Vault is locked must fail with ErrVaultLocked
	// and leave the original bundle + secrets.sfenc intact.
	_, err = svc.SaveHook(hookapp.SaveHookCommand{
		OriginalID: "secret-hook",
		Hook: domain.Hook{
			ID:      "secret-hook-renamed",
			Name:    "Secret Hook Renamed",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: `echo "ok"`},
		},
	})
	require.ErrorIs(t, err, domain.ErrVaultLocked)

	require.NoError(t, vm.Unlock("master-pass-123"))
	detail, err := svc.GetHookDetail("secret-hook")
	require.NoError(t, err)
	assert.Equal(t, "top-secret-999", detail.SecretEnv["API_TOKEN"])
}

func TestServiceAdoptHandlesUnknownEventAndSkipsManaged(t *testing.T) {
	root := t.TempDir()
	vm := vault.NewManager(root)
	repo := hookrepo.NewFilesystemRepository(root, vm)
	svc := hookapp.NewService(repo, adapters.NewRegistry(), filepath.Join(root, "backups"))

	cfgPath := filepath.Join(root, "settings.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash", "hooks": [{ "type": "command", "command": "echo first-hook" }] }
    ],
    "UnknownFutureEvent": [
      { "hooks": [{ "type": "command", "command": "echo unknown-event" }] }
    ]
  }
}`), 0o600))
	targets := []hookapp.AgentTarget{{Name: "claude-code", HooksConfigPath: cfgPath, Enabled: true}}
	scanned, err := svc.ScanAllAgents(targets)
	require.NoError(t, err)
	require.Len(t, scanned, 2)

	var validSig, unknownSig string
	for _, sc := range scanned {
		if sc.NativeEvent == "PreToolUse" {
			validSig = sc.Signature
		} else {
			unknownSig = sc.Signature
		}
	}
	require.NotEmpty(t, validSig)
	require.NotEmpty(t, unknownSig)

	res, err := svc.AdoptAgentHooks([]hookapp.AdoptHookItem{
		{AgentName: "claude-code", Signature: validSig, Name: "Valid Adopted"},
		{AgentName: "claude-code", Signature: unknownSig, Name: "Unknown Event Hook"},
	}, targets)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Imported)
	assert.Equal(t, 1, res.Skipped)
	require.Len(t, res.Errors, 1)
	assert.Contains(t, res.Errors[0], "no canonical HookEvent mapping")

	// Adopting the same valid hook again should skip it because it is already managed.
	res2, err := svc.AdoptAgentHooks([]hookapp.AdoptHookItem{
		{AgentName: "claude-code", Signature: validSig, Name: "Valid Adopted Again"},
	}, targets)
	require.NoError(t, err)
	assert.Equal(t, 0, res2.Imported)
	assert.Equal(t, 1, res2.Skipped)
}

func TestServiceDryRunSinglePassRedactionHTTPPromptAndOutputCap(t *testing.T) {
	root := t.TempDir()
	vm := vault.NewManager(root)
	require.NoError(t, vm.Initialize("master-pass-123"))

	repo := hookrepo.NewFilesystemRepository(root, vm)
	svc := hookapp.NewService(repo, adapters.NewRegistry(), filepath.Join(root, "backups")).WithMinDryRunInterval(0)

	// 1. Single-pass redaction must not corrupt "[REDACTED]" when a secret is "RED" (and masks short secrets < 3 chars).
	redCmd := `echo "val=$TOK1 $TOK2 $TOK3"`
	if runtime.GOOS == "windows" {
		redCmd = `echo val=%TOK1% %TOK2% %TOK3%`
	}
	_, err := svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "red-secret",
			Name:    "Red Secret",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: redCmd},
		},
		SecretEnv:     map[string]string{"TOK1": "alpha-secret", "TOK2": "RED", "TOK3": "xy"},
		UpdateSecrets: true,
	})
	require.NoError(t, err)

	drRed, err := svc.DryRunHook(context.Background(), domain.DryRunRequest{HookID: "red-secret"})
	require.NoError(t, err)
	assert.Equal(t, "val=[REDACTED] [REDACTED] [REDACTED]", strings.TrimSpace(drRed.Stdout))

	// 2. Output cap truncates huge stdout cleanly at 256 KiB (platform-aware).
	hugeCmd := `head -c 350000 /dev/zero | tr '\0' 'a'`
	if runtime.GOOS == "windows" {
		hugeCmd = `powershell -NoProfile -Command "[Console]::Write('a' * 350000)"`
	}
	_, err = svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "huge-output",
			Name:    "Huge Output",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: hugeCmd},
		},
	})
	require.NoError(t, err)
	drHuge, err := svc.DryRunHook(context.Background(), domain.DryRunRequest{HookID: "huge-output"})
	require.NoError(t, err)
	assert.Contains(t, drHuge.Stdout, "...[output truncated]")
	assert.Less(t, len(drHuge.Stdout), 270*1024)

	// 3. HTTP DryRun: validate-only vs live POST without following redirects.
	redirectHits := 0
	targetHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			redirectHits++
			http.Redirect(w, r, "/target", http.StatusFound)
			return
		}
		targetHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	_, err = svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "http-hook",
			Name:    "HTTP Hook",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerHTTP, URL: srv.URL + "/redirect"},
		},
	})
	require.NoError(t, err)

	drVal, err := svc.DryRunHook(context.Background(), domain.DryRunRequest{HookID: "http-hook", ExecuteHTTP: false})
	require.NoError(t, err)
	assert.True(t, drVal.Simulated)
	assert.Equal(t, 0, redirectHits)

	drLive, err := svc.DryRunHook(context.Background(), domain.DryRunRequest{HookID: "http-hook", ExecuteHTTP: true})
	require.NoError(t, err)
	assert.False(t, drLive.Simulated)
	assert.Equal(t, http.StatusFound, drLive.HTTPStatus)
	assert.Equal(t, 1, redirectHits)
	assert.Equal(t, 0, targetHits, "HTTP dry-run must not follow redirects")

	// 4. Prompt DryRun is simulated.
	_, err = svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "prompt-hook",
			Name:    "Prompt Hook",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerPrompt, Prompt: "Check safety"},
		},
	})
	require.NoError(t, err)
	drPrompt, err := svc.DryRunHook(context.Background(), domain.DryRunRequest{HookID: "prompt-hook"})
	require.NoError(t, err)
	assert.True(t, drPrompt.Simulated)
	assert.True(t, strings.Contains(drPrompt.Stdout, "Check safety"))
}

func TestAutoCrossReviewPresetEndToEndLoop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script test runs on Unix")
	}
	root := t.TempDir()
	vm := vault.NewManager(root)
	repo := hookrepo.NewFilesystemRepository(root, vm)
	svc := hookapp.NewService(repo, adapters.NewRegistry(), filepath.Join(root, "backups")).WithMinDryRunInterval(0)

	summary, err := svc.ImportPreset("preset-auto-cross-review", false)
	require.NoError(t, err)
	assert.Equal(t, "auto-cross-review", summary.ID)
	assert.Equal(t, 2, summary.ScriptCount)

	// Prepare a temporary git repo with a substantive uncommitted diff.
	gitDir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = gitDir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, gErr := cmd.CombinedOutput()
		require.NoError(t, gErr, "git %v failed: %s", args, string(out))
	}
	runGit("init")
	require.NoError(t, os.WriteFile(filepath.Join(gitDir, "app.go"), []byte("package main\nfunc main() {}\n"), 0o644))
	runGit("add", "app.go")
	runGit("commit", "-m", "init")
	require.NoError(t, os.WriteFile(filepath.Join(gitDir, "app.go"), []byte(
		"package main\nimport \"fmt\"\nfunc main() {\n\t// substantive change exceeding 100 bytes for review trigger\n\tfmt.Println(\"hello world from cross-model review test\")\n}\n",
	), 0o644))

	skillPath := filepath.Join(root, "SKILL.md")
	require.NoError(t, os.WriteFile(skillPath, []byte("# Custom Review Skill\nAlways check error wrapping.\n"), 0o644))

	stateDir := filepath.Join(root, "review-state")
	promptDump := filepath.Join(root, "captured-prompt.txt")
	scriptPath := filepath.Join(repo.HookDir("auto-cross-review"), "scripts", "auto-cross-review.sh")

	runScript := func(extraEnv map[string]string, sessionID string) (int, string, string) {
		t.Helper()
		cmd := exec.Command("sh", scriptPath)
		env := append([]string{}, os.Environ()...)
		for k, v := range extraEnv {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
		cmd.Stdin = strings.NewReader(fmt.Sprintf(`{"cwd":%q,"session_id":%q}`, gitDir, sessionID))
		var outBuf, errBuf strings.Builder
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		runErr := cmd.Run()
		code := 0
		if runErr != nil {
			if ee, ok := runErr.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				t.Fatalf("unexpected exec error: %v", runErr)
			}
		}
		return code, outBuf.String(), errBuf.String()
	}

	// 1. Recursion guard exits 0 immediately without running reviewer.
	code, _, _ := runScript(map[string]string{
		"SF_IN_REVIEW_HOOK": "1",
		"SF_REVIEW_CMD":     "exit 99",
	}, "sess-rec")
	assert.Equal(t, 0, code)

	// 2. Blocking findings return exit 2, inject SkillFlow SKILL.md into prompt, and stop at max rounds.
	findingsEnv := map[string]string{
		"SF_REVIEW_STATE_DIR":      stateDir,
		"SF_REVIEW_MAX_ROUNDS":     "2",
		"SF_REVIEW_MIN_DIFF_BYTES": "50",
		"SF_REVIEW_SKILL":          skillPath,
		"SF_REVIEW_CMD":            fmt.Sprintf("cat > %q && echo '- app.go: missing error check'", promptDump),
	}
	code1, _, err1 := runScript(findingsEnv, "sess-loop")
	assert.Equal(t, 2, code1)
	assert.Contains(t, err1, "(1/2 via custom)")
	assert.Contains(t, err1, "missing error check")
	captured, readErr := os.ReadFile(promptDump)
	require.NoError(t, readErr)
	assert.Contains(t, string(captured), "Always check error wrapping.")

	code2, _, err2 := runScript(findingsEnv, "sess-loop")
	assert.Equal(t, 2, code2)
	assert.Contains(t, err2, "(2/2 via custom)")

	// Round 3 hits MAX_ROUNDS=2 -> allows stop cleanly (exit 0).
	code3, _, err3 := runScript(findingsEnv, "sess-loop")
	assert.Equal(t, 0, code3)
	assert.Contains(t, err3, "Reached max rounds (2)")

	// 3. LGTM approves and caches diff hash; subsequent run skips reviewer completely.
	lgtmCode, _, _ := runScript(map[string]string{
		"SF_REVIEW_STATE_DIR":      stateDir,
		"SF_REVIEW_MIN_DIFF_BYTES": "50",
		"SF_REVIEW_CMD":            "cat >/dev/null && echo 'LGTM'",
	}, "sess-lgtm")
	assert.Equal(t, 0, lgtmCode)

	cachedCode, _, _ := runScript(map[string]string{
		"SF_REVIEW_STATE_DIR":      stateDir,
		"SF_REVIEW_MIN_DIFF_BYTES": "50",
		"SF_REVIEW_CMD":            "echo 'should not be called'; exit 2",
	}, "sess-lgtm")
	assert.Equal(t, 0, cachedCode, "cached approved diff must exit 0 without re-invoking reviewer")

	// 4. Reviewer CLI/infra failure fails open (exit 0) instead of infinite blocking.
	failCode, _, failErr := runScript(map[string]string{
		"SF_REVIEW_STATE_DIR":      stateDir,
		"SF_REVIEW_MIN_DIFF_BYTES": "50",
		"SF_REVIEW_CMD":            "exit 1",
	}, "sess-failopen")
	assert.Equal(t, 0, failCode)
	assert.Contains(t, failErr, "fail-open")

	// 5. Antigravity Stop contract: exits 0 with valid RFC-8259 camelCase JSON even with quotes, backslashes, and ANSI control chars.
	agCmd := exec.Command("sh", scriptPath)
	agCmd.Env = append(os.Environ(),
		"SF_REVIEW_STATE_DIR="+stateDir,
		"SF_REVIEW_MIN_DIFF_BYTES=50",
		`SF_REVIEW_CMD=cat >/dev/null && printf '\033[31m- C:\\repo\\app.go: "nil" dereference\033[0m\n'`,
	)
	agCmd.Stdin = strings.NewReader(fmt.Sprintf(`{"conversationId":"conv-ag-1","hookEventName":"Stop","cwd":%q}`, gitDir))
	agOut, agErr := agCmd.Output()
	require.NoError(t, agErr, "Antigravity Stop hook must exit 0 with JSON decision=continue")
	var agParsed map[string]string
	require.NoError(t, json.Unmarshal(agOut, &agParsed), "Antigravity stdout must be strictly valid JSON: %s", string(agOut))
	assert.Equal(t, "continue", agParsed["decision"])
	assert.Contains(t, agParsed["reason"], `C:\repo\app.go`)
	assert.Contains(t, agParsed["reason"], `"nil" dereference`)

	// 6. Verify POSIX tr+sed+awk JSON fallback produces strictly valid JSON when jq/node/python3 are unavailable.
	fallbackBin := t.TempDir()
	for _, tool := range []string{"sh", "git", "cat", "sed", "awk", "tr", "wc", "head", "mkdir", "mktemp", "rm", "grep", "shasum", "sha256sum", "cksum"} {
		if p, lookErr := exec.LookPath(tool); lookErr == nil {
			_ = os.Symlink(p, filepath.Join(fallbackBin, tool))
		}
	}
	fbCmd := exec.Command("sh", scriptPath)
	fbCmd.Env = []string{
		"PATH=" + fallbackBin,
		"HOME=" + root,
		"TMPDIR=" + root,
		"SF_REVIEW_STATE_DIR=" + stateDir,
		"SF_REVIEW_MIN_DIFF_BYTES=50",
		`SF_REVIEW_CMD=cat >/dev/null && printf '\033[31m- C:\\win\\path.go: "quoted"\n- second line\033[0m\n'`,
	}
	fbCmd.Stdin = strings.NewReader(fmt.Sprintf(`{"conversationId":"conv-ag-fallback","hookEventName":"Stop","cwd":%q}`, gitDir))
	fbOut, fbErr := fbCmd.Output()
	require.NoError(t, fbErr, "POSIX fallback must exit 0 with valid JSON")
	var fbParsed map[string]string
	require.NoError(t, json.Unmarshal(fbOut, &fbParsed), "POSIX fallback stdout must be strictly valid JSON: %s", string(fbOut))
	assert.Equal(t, "continue", fbParsed["decision"])
	assert.Contains(t, fbParsed["reason"], `C:\win\path.go`)
	assert.Contains(t, fbParsed["reason"], `"quoted"`)
	assert.Contains(t, fbParsed["reason"], "second line")
}

func TestSecretPushPolicyOverridesLockedVaultAndDeleteKeepDetaches(t *testing.T) {
	root := t.TempDir()
	vm := vault.NewManager(root)
	require.NoError(t, vm.Initialize("master-pass-123"))

	repo := hookrepo.NewFilesystemRepository(root, vm)
	svc := hookapp.NewService(repo, adapters.NewRegistry(), filepath.Join(root, "backups"))

	_, err := svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "sec-policy",
			Name:    "Sec Policy",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: `sh "${HOOK_DIR}/scripts/run.sh"`},
		},
		SecretEnv:     map[string]string{"API_KEY": "secret-val"},
		UpdateSecrets: true,
	})
	require.NoError(t, err)
	require.NoError(t, svc.SaveScript("sec-policy", "run.sh", "#!/bin/sh\necho ok\n"))

	claudePath := filepath.Join(root, "settings.json")
	targets := []hookapp.AgentTarget{{Name: "claude-code", HooksConfigPath: claudePath, Enabled: true}}
	require.NoError(t, svc.SaveTargetConfig("claude-code", true, true, []string{"sec-policy"}, targets))
	pushRes, err := svc.PushTarget("claude-code", false, targets)
	require.NoError(t, err)
	assert.Equal(t, 1, pushRes.ManagedCount)

	// Disabling AllowSecrets while Vault is LOCKED must remove the secret hook (policy wins over vault preservation).
	vm.Lock()
	require.NoError(t, svc.SaveTargetConfig("claude-code", false, false, []string{"sec-policy"}, targets))
	optOutRes, err := svc.PushTarget("claude-code", false, targets)
	require.NoError(t, err)
	assert.Equal(t, 0, optOutRes.ManagedCount)
	require.NotEmpty(t, optOutRes.Warnings)
	assert.Equal(t, "secret_push_blocked", optOutRes.Warnings[0].Code)

	// Re-enable and push, then DeleteHook(removeFromAgents=false): entry & script stay on disk and AutoPush does NOT remove them.
	require.NoError(t, vm.Unlock("master-pass-123"))
	require.NoError(t, svc.SaveTargetConfig("claude-code", true, true, []string{"sec-policy"}, targets))
	_, err = svc.PushTarget("claude-code", false, targets)
	require.NoError(t, err)

	require.NoError(t, svc.DeleteHook("sec-policy", false, targets))
	_, err = svc.SyncAutoPushTargets(targets)
	require.NoError(t, err)

	preview, err := svc.GetAgentPreview(targets[0])
	require.NoError(t, err)
	require.Len(t, preview.Hooks, 1, "detached hook must remain in native config even after AutoPush sync")
	assert.False(t, preview.Hooks[0].IsManaged)
	_, statErr := os.Stat(filepath.Join(repo.HookDir("sec-policy"), "scripts", "run.sh"))
	assert.NoError(t, statErr, "retained detached hook script must remain on disk")
}

func TestPushHookToTargetAndRemoveHookFromTarget(t *testing.T) {
	root := t.TempDir()
	vm := vault.NewManager(root)
	repo := hookrepo.NewFilesystemRepository(root, vm)
	svc := hookapp.NewService(repo, adapters.NewRegistry(), filepath.Join(root, "backups")).WithMinDryRunInterval(0)

	_, err := svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "hook-a",
			Name:    "Hook A",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo a"},
		},
	})
	require.NoError(t, err)
	_, err = svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "hook-b",
			Name:    "Hook B",
			Enabled: true,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo b"},
		},
	})
	require.NoError(t, err)
	_, err = svc.SaveHook(hookapp.SaveHookCommand{
		Hook: domain.Hook{
			ID:      "hook-disabled",
			Name:    "Hook Disabled",
			Enabled: false,
			Event:   domain.EventStop,
			Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: "echo disabled"},
		},
	})
	require.NoError(t, err)

	claudePath := filepath.Join(root, "settings.json")
	targets := []hookapp.AgentTarget{
		{Name: "claude-code", HooksConfigPath: claudePath, Enabled: true},
		{Name: "openclaw", HooksConfigPath: "", Enabled: true},
	}

	// Disabled hook cannot be pushed directly and does not mutate target selection.
	_, err = svc.PushHookToTarget("hook-disabled", "claude-code", false, targets)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disabled")

	// Unsupported target rejects push cleanly.
	_, err = svc.PushHookToTarget("hook-a", "openclaw", false, targets)
	require.ErrorIs(t, err, domain.ErrUnsupportedAgent)

	// Push hook-a and hook-b directly without pre-selecting via checkbox.
	resA, err := svc.PushHookToTarget("hook-a", "claude-code", false, targets)
	require.NoError(t, err)
	assert.True(t, resA.Success)
	assert.Equal(t, 1, resA.ManagedCount)

	resB, err := svc.PushHookToTarget("hook-b", "claude-code", false, targets)
	require.NoError(t, err)
	assert.True(t, resB.Success)
	assert.Equal(t, 2, resB.ManagedCount)

	statuses, err := svc.ListTargetStatuses(targets)
	require.NoError(t, err)
	assert.Equal(t, []string{"hook-a", "hook-b"}, statuses[0].PushedHookIDs)
	assert.Equal(t, []string{"hook-a", "hook-b"}, statuses[0].SelectedHookIDs)

	// Remove ONLY hook-a from claude-code; hook-b stays intact in config and managed state.
	remRes, err := svc.RemoveHookFromTarget("hook-a", "claude-code", false, targets)
	require.NoError(t, err)
	assert.True(t, remRes.Success)
	assert.Equal(t, 1, remRes.ManagedCount)

	statuses, err = svc.ListTargetStatuses(targets)
	require.NoError(t, err)
	assert.Equal(t, []string{"hook-b"}, statuses[0].PushedHookIDs)
	assert.Equal(t, []string{"hook-b"}, statuses[0].SelectedHookIDs)

	preview, err := svc.GetAgentPreview(targets[0])
	require.NoError(t, err)
	require.Len(t, preview.Hooks, 1)
	assert.Equal(t, "hook-b", preview.Hooks[0].ManagedHookID)
}
