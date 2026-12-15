package targetkey

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTargetRefKeyAndParse(t *testing.T) {
	local := Local("claude-code")
	assert.True(t, local.IsLocal())
	assert.Equal(t, "claude-code", local.Key())
	assert.Equal(t, local, Parse("claude-code"))

	remote := Remote("h_abc123", "claude-code")
	assert.False(t, remote.IsLocal())
	assert.Equal(t, "remote:h_abc123:claude-code", remote.Key())
	assert.Equal(t, remote, Parse("remote:h_abc123:claude-code"))

	// Agent names containing colons are preserved after the hostId separator.
	custom := Remote("h_abc123", "my:agent")
	assert.Equal(t, "remote:h_abc123:my:agent", custom.Key())
	assert.Equal(t, custom, Parse("remote:h_abc123:my:agent"))

	// Explicit remote:local:<agent> normalizes to local.
	assert.True(t, Parse("remote:local:codex").IsLocal())
	assert.Equal(t, "codex", Parse("remote:local:codex").Key())

	assert.True(t, Remote("h_1", "Claude-Code").EqualFold(Remote("h_1", "claude-code")))
	assert.False(t, Remote("h_1", "claude-code").EqualFold(Remote("h_2", "claude-code")))
}
