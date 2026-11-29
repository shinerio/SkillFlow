package daemon

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// SessionCookieName is the HttpOnly cookie carrying the web session ID.
	SessionCookieName = "skillflow_session"
	sessionTTL        = 12 * time.Hour
	loginWindow       = time.Minute
	maxLoginAttempts  = 10
)

// SessionStore holds in-memory web sessions. Restarting the server invalidates
// every session, which is acceptable for a single-operator tool.
type SessionStore struct {
	mu       sync.Mutex
	sessions map[string]time.Time
	now      func() time.Time
}

func NewSessionStore() *SessionStore {
	return &SessionStore{sessions: map[string]time.Time{}, now: time.Now}
}

func (s *SessionStore) Create() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	id := hex.EncodeToString(buf)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[id] = s.now().Add(sessionTTL)
	return id, nil
}

// Valid reports whether a session ID is active and slides its expiry.
func (s *SessionStore) Valid(id string) bool {
	if id == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	expiresAt, ok := s.sessions[id]
	if !ok {
		return false
	}
	now := s.now()
	if !now.Before(expiresAt) {
		delete(s.sessions, id)
		return false
	}
	s.sessions[id] = now.Add(sessionTTL)
	return true
}

func (s *SessionStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
}

// InvalidateAllExcept removes every session other than keepID. It is called
// after a password change so the operator's current browser stays signed in.
func (s *SessionStore) InvalidateAllExcept(keepID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.sessions {
		if id != keepID {
			delete(s.sessions, id)
		}
	}
}

// LoginLimiter caps failed login attempts per client IP. A successful login
// clears the client's history.
type LoginLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
	now      func() time.Time
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{attempts: map[string][]time.Time{}, now: time.Now}
}

func (l *LoginLimiter) Allow(remoteHost string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	recent := l.attempts[remoteHost][:0]
	for _, at := range l.attempts[remoteHost] {
		if now.Sub(at) < loginWindow {
			recent = append(recent, at)
		}
	}
	if len(recent) >= maxLoginAttempts {
		l.attempts[remoteHost] = recent
		return false
	}
	l.attempts[remoteHost] = append(recent, now)
	return true
}

func (l *LoginLimiter) Reset(remoteHost string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, remoteHost)
}

// clientIP strips the port from r.RemoteAddr. Reverse proxies are expected to
// set RemoteAddr correctly; X-Forwarded-For is deliberately ignored.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
