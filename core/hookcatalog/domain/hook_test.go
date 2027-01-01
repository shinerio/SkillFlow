package domain_test

import (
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

	// Reject machine-specific user home path in synced command.
	bad := h
	bad.Handler.Command = "/Users/alice/my-script.sh"
	assert.ErrorIs(t, bad.Validate(), domain.ErrInvalidHook)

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
