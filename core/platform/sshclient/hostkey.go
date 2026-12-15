package sshclient

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// HostKeyUntrustedError is returned when connecting to a host whose SSH public
// key is neither in ~/.ssh/known_hosts nor previously trusted via TOFU.
type HostKeyUntrustedError struct {
	Host        string
	Fingerprint string
	KeyType     string
}

func (e *HostKeyUntrustedError) Error() string {
	return fmt.Sprintf("untrusted ssh host key for %s (%s %s)", e.Host, e.KeyType, e.Fingerprint)
}

// HostKeyMismatchError is returned when the server presented a different host
// key than the previously trusted fingerprint or ~/.ssh/known_hosts entry.
type HostKeyMismatchError struct {
	Host        string
	Expected    string
	Actual      string
	KeyType     string
}

func (e *HostKeyMismatchError) Error() string {
	return fmt.Sprintf("ssh host key mismatch for %s: expected %s, got %s", e.Host, e.Expected, e.Actual)
}

// buildHostKeyCallback constructs a strict TOFU + known_hosts verifier.
// It never blindly ignores unknown or mismatched host keys.
func buildHostKeyCallback(trustedFingerprint string, knownHostsPath string, onObserved func(fingerprint, keyType string)) ssh.HostKeyCallback {
	trustedFingerprint = strings.TrimSpace(trustedFingerprint)
	var khCallback ssh.HostKeyCallback
	if knownHostsPath == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			knownHostsPath = filepath.Join(home, ".ssh", "known_hosts")
		}
	}
	if knownHostsPath != "" {
		if _, err := os.Stat(knownHostsPath); err == nil {
			if cb, cbErr := knownhosts.New(knownHostsPath); cbErr == nil {
				khCallback = cb
			}
		}
	}

	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		fp := ssh.FingerprintSHA256(key)
		kt := key.Type()
		if onObserved != nil {
			onObserved(fp, kt)
		}
		if trustedFingerprint != "" {
			if fp == trustedFingerprint {
				return nil
			}
			return &HostKeyMismatchError{
				Host:     hostname,
				Expected: trustedFingerprint,
				Actual:   fp,
				KeyType:  kt,
			}
		}
		if khCallback != nil {
			err := khCallback(hostname, remote, key)
			if err == nil {
				return nil
			}
			var keyErr *knownhosts.KeyError
			if errors.As(err, &keyErr) && len(keyErr.Want) > 0 {
				expected := ""
				if keyErr.Want[0].Key != nil {
					expected = ssh.FingerprintSHA256(keyErr.Want[0].Key)
				}
				return &HostKeyMismatchError{
					Host:     hostname,
					Expected: expected,
					Actual:   fp,
					KeyType:  kt,
				}
			}
		}
		return &HostKeyUntrustedError{
			Host:        hostname,
			Fingerprint: fp,
			KeyType:     kt,
		}
	}
}
