package daemon

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionStoreSlidingExpiry(t *testing.T) {
	now := time.Now()
	store := NewSessionStore()
	store.now = func() time.Time { return now }
	id, err := store.Create()
	require.NoError(t, err)
	assert.True(t, store.Valid(id))

	now = now.Add(11 * time.Hour)
	assert.True(t, store.Valid(id))
	now = now.Add(13 * time.Hour)
	assert.False(t, store.Valid(id))
}

func TestSessionInvalidateAllExcept(t *testing.T) {
	store := NewSessionStore()
	first, _ := store.Create()
	second, _ := store.Create()
	store.InvalidateAllExcept(first)
	assert.True(t, store.Valid(first))
	assert.False(t, store.Valid(second))
}

func TestLoginLimiter(t *testing.T) {
	now := time.Now()
	limiter := NewLoginLimiter()
	limiter.now = func() time.Time { return now }
	req := httptest.NewRequest("POST", "/api/session", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	for i := 0; i < maxLoginAttempts; i++ {
		assert.True(t, limiter.Allow(clientIP(req)))
	}
	assert.False(t, limiter.Allow(clientIP(req)))
	limiter.Reset(clientIP(req))
	assert.True(t, limiter.Allow(clientIP(req)))
}

func TestSafeRelativePath(t *testing.T) {
	clean, err := safeRelativePath("skills/react/SKILL.md")
	require.NoError(t, err)
	assert.Equal(t, "skills/react/SKILL.md", clean)

	for _, value := range []string{"../escape", "/absolute", "..", "a/../../escape"} {
		_, err := safeRelativePath(value)
		assert.Error(t, err, "value=%s", value)
	}
}
