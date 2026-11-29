package websettings

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashAndVerify(t *testing.T) {
	token := "correct horse battery staple"
	hash, err := HashToken(token)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(hash, "pbkdf2-sha256$600000$"))
	assert.NotContains(t, hash, token)
	assert.True(t, VerifyToken(hash, token))
	assert.False(t, VerifyToken(hash, token+"x"))
	assert.False(t, VerifyToken(hash, ""))
}

func TestValidateToken(t *testing.T) {
	_, err := HashToken("short")
	require.Error(t, err)
	_, err = HashToken(strings.Repeat("a", 129))
	require.Error(t, err)
	_, err = HashToken("line\nbreak")
	require.Error(t, err)
	_, err = HashToken("  spaced token  ")
	require.NoError(t, err)
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	for _, hash := range []string{"", "plain", "pbkdf2-sha256$x$c2Fsd$aw", "pbkdf2-sha256$1$!!!$aw"} {
		assert.False(t, VerifyToken(hash, "some token"))
	}
}
