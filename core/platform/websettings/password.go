// Package websettings stores the headless server's web access token as a
// one-way hash. Only the server build persists or verifies hashes; the desktop
// builds do not call these helpers.
package websettings

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	// PBKDF2Iterations exceeds the common 600k recommendation while staying
	// within a few hundred milliseconds on typical server hardware.
	PBKDF2Iterations = 600_000
	saltBytes        = 16
	keyBytes         = 32
	hashPrefix       = "pbkdf2-sha256"
	MinTokenLength   = 8
	MaxTokenLength   = 128
)

// ValidateToken enforces the web access token policy. Printable characters
// (including spaces) are allowed; no character-class requirement is imposed.
func ValidateToken(token string) error {
	length := len([]rune(token))
	if length < MinTokenLength || length > MaxTokenLength {
		return fmt.Errorf("access token must be %d-%d characters", MinTokenLength, MaxTokenLength)
	}
	for _, r := range token {
		if r < 0x20 || r == 0x7f {
			return errors.New("access token must contain printable characters only")
		}
	}
	return nil
}

// HashToken derives a salted PBKDF2-HMAC-SHA256 hash in the format
// pbkdf2-sha256$<iterations>$<salt-b64>$<dk-b64>.
func HashToken(token string) (string, error) {
	if err := ValidateToken(token); err != nil {
		return "", err
	}
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, token, salt, PBKDF2Iterations, keyBytes)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s$%d$%s$%s", hashPrefix, PBKDF2Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk)), nil
}

// VerifyToken checks a token against a stored hash in constant time. Invalid
// or unsupported hash formats are rejected without leaking details to callers.
func VerifyToken(storedHash, token string) bool {
	if storedHash == "" || token == "" {
		return false
	}
	parts := strings.Split(storedHash, "$")
	if len(parts) != 4 || parts[0] != hashPrefix {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 1 || iterations > 10_000_000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(want) != keyBytes {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, token, salt, iterations, keyBytes)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}
