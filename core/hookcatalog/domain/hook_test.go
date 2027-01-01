package domain_test

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHookValidationAndNormalization(t *testing.T) {
	h := domain.Hook{
		Name:  "My Secret Guard",
		Event: domain.EventPreToolUse,
		Matcher: domain.HookMatcher{
			Capabilities: []string{"file_write", "SHELL", "file_write"},
			Pattern:      "CustomTool",
		},
		Handler: domain.HookHandler{
			Type:    domain.HandlerCommand,
			Command: `sh "${HOOK_DIR}/scripts/check.sh"`,
		},
	}
	domain.NormalizeHook(&h)
	assert.Equal(t, "my-secret-guard", h.ID)
	assert.Equal(t, []string{"file_write", "shell"}, h.Matcher.Capabilities)
	assert.Equal(t, "local:my-secret-guard", h.LogicalKey)
	require.NoError(t, h.Validate())

	// Reject machine-specific user home path in synced command (including forward-slash Windows paths).
	bad := h
	bad.Handler.Command = "/Users/alice/my-script.sh"
	assert.ErrorIs(t, bad.Validate(), domain.ErrInvalidHook)
	badWinSlash := h
	badWinSlash.Handler.Command = "C:/Users/alice/check.ps1"
	assert.ErrorIs(t, badWinSlash.Validate(), domain.ErrInvalidHook)

	// Reject env keys with surrounding whitespace.
	badEnvKey := h
	badEnvKey.Env = map[string]string{"TOKEN ": "abc"}
	assert.ErrorIs(t, badEnvKey.Validate(), domain.ErrInvalidHook)

	// Case-insensitive SecretHeaderKeys stripping in NormalizeHook.
	httpHook := domain.Hook{
		Name:             "HTTP Audit",
		Event:            domain.EventStop,
		Handler:          domain.HookHandler{Type: domain.HandlerHTTP, URL: "https://example.com/hook", Headers: map[string]string{"authorization": "Bearer leaked", "X-Keep": "ok"}},
		SecretHeaderKeys: []string{"Authorization"},
	}
	domain.NormalizeHook(&httpHook)
	assert.NotContains(t, httpHook.Handler.Headers, "authorization")
	assert.Equal(t, "ok", httpHook.Handler.Headers["X-Keep"])

	// Reject invalid regex.
	badRegex := h
	badRegex.Matcher.Pattern = "[unclosed"
	assert.ErrorIs(t, badRegex.Validate(), domain.ErrInvalidHook)
}

func TestExpandCapabilitiesAcrossDialects(t *testing.T) {
	assert.Equal(t, "Bash|Write|Edit|MultiEdit", domain.ExpandCapabilities("claude-code", []string{"shell", "file_write"}, ""))
	assert.Equal(t, "run_command|Custom", domain.ExpandCapabilities("antigravity", []string{"shell"}, "Custom"))
	assert.Equal(t, "shell|bash|mcp__.*", domain.ExpandCapabilities("codex", []string{"shell", "mcp"}, ""))
	assert.Equal(t, "bash|shell|read|grep|glob", domain.ExpandCapabilities("opencode", []string{"shell", "file_read"}, ""))
	assert.Equal(t, "bash|exec|write|edit", domain.ExpandCapabilities("openclaw", []string{"shell", "file_write"}, ""))
}

func TestBuiltinPresetsAreValid(t *testing.T) {
	presets := domain.BuiltinPresets()
	require.GreaterOrEqual(t, len(presets), 5)
	for _, p := range presets {
		h := p.Hook
		domain.NormalizeHook(&h)
		require.NoError(t, h.Validate(), "preset %s should be valid", p.ID)
		assert.NotEmpty(t, p.Scripts, "preset %s should include bundle script", p.ID)
	}
	crossReview, ok := domain.FindPreset("preset-auto-cross-review")
	require.True(t, ok)
	assert.Equal(t, domain.EventStop, crossReview.Hook.Event)
	assert.Equal(t, 300, crossReview.Hook.Handler.TimeoutSec)
	assert.Contains(t, crossReview.Scripts, "auto-cross-review.sh")
	assert.Contains(t, crossReview.Scripts, "auto-cross-review.ps1")
}

func TestGuardPresetsDialectDetectionDoesNotFailOpen(t *testing.T) {
	shPath, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}

	runScript := func(script string, stdin string) (int, string) {
		cmd := exec.Command(shPath, "-c", script)
		cmd.Stdin = strings.NewReader(stdin)
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		err := cmd.Run()
		if err == nil {
			return 0, out.String()
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), out.String()
		}
		t.Fatalf("unexpected exec error: %v", err)
		return -1, ""
	}

	sg, ok := domain.FindPreset("preset-secret-guard")
	require.True(t, ok)
	sgScript := sg.Scripts["secret-guard.sh"]

	// 1. Claude PreToolUse payload containing literal "conversationId" in tool_input + secret -> MUST exit 2 (NOT exit 0!).
	claudeSecretPayload := `{"session_id":"s1","transcript_path":"/tmp/t.jsonl","tool_name":"Write","tool_input":{"content":"if (\"conversationId\") {} const k = \"ghp_1234567890abcdefghij1234\";"}}`
	code, out := runScript(sgScript, claudeSecretPayload)
	assert.Equal(t, 2, code, "Claude payload mentioning conversationId must still exit 2, got out=%s", out)

	// 2. Antigravity PreToolUse payload with top-level conversationId and no session_id/transcript_path -> exits 0 with {"decision":"deny"}.
	agSecretPayload := `{"conversationId":"conv-123","tool_input":{"content":"ghp_1234567890abcdefghij1234"}}`
	code, out = runScript(sgScript, agSecretPayload)
	assert.Equal(t, 0, code)
	assert.Contains(t, out, `"decision":"deny"`)

	// 3. Uncertain/non-JSON payload with secret -> falls back to exit 2.
	code, _ = runScript(sgScript, `not json "conversationId": true ghp_1234567890abcdefghij1234`)
	assert.Equal(t, 2, code)

	dg, ok := domain.FindPreset("preset-dangerous-shell-guard")
	require.True(t, ok)
	dgScript := dg.Scripts["dangerous-shell-guard.sh"]

	// 4. Claude PreToolUse payload containing literal "conversationId" in command + rm -rf / -> MUST exit 2.
	claudeDangerPayload := `{"session_id":"s1","transcript_path":"/tmp/t.jsonl","tool_name":"Bash","tool_input":{"command":"echo conversationId && rm -rf /"}}`
	code, out = runScript(dgScript, claudeDangerPayload)
	assert.Equal(t, 2, code, "Claude dangerous shell payload mentioning conversationId must exit 2, got out=%s", out)

	// 5. Antigravity dangerous shell payload -> exits 0 with {"decision":"deny"}.
	agDangerPayload := `{"conversationId":"conv-123","tool_input":{"command":"rm -rf /"}}`
	code, out = runScript(dgScript, agDangerPayload)
	assert.Equal(t, 0, code)
	assert.Contains(t, out, `"decision":"deny"`)
}
