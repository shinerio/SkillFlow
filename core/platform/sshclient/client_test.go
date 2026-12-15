package sshclient_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shinerio/skillflow/core/platform/hostfs"
	"github.com/shinerio/skillflow/core/platform/sshclient"
	"github.com/shinerio/skillflow/core/platform/sshclient/sshtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSSHClientTOFUAuthAndHostFS(t *testing.T) {
	ctx := context.Background()
	remoteHome := t.TempDir()
	srv := sshtest.Start(t, remoteHome)

	// 1. First connection without trusted fingerprint must return HostKeyUntrustedError (TOFU).
	_, err := sshclient.Dial(ctx, "h_test", sshclient.DialConfig{
		Host:           srv.Host,
		Port:           srv.Port,
		User:           srv.User,
		AuthMethod:     "vault_password",
		Password:       srv.Password,
		KnownHostsPath: filepath.Join(t.TempDir(), "empty_known_hosts"),
	})
	require.Error(t, err)
	var untrustedErr *sshclient.HostKeyUntrustedError
	require.True(t, errors.As(err, &untrustedErr), "expected HostKeyUntrustedError, got %v", err)
	assert.Equal(t, srv.Fingerprint, untrustedErr.Fingerprint)

	// 2. Wrong fingerprint must return HostKeyMismatchError.
	_, err = sshclient.Dial(ctx, "h_test", sshclient.DialConfig{
		Host:               srv.Host,
		Port:               srv.Port,
		User:               srv.User,
		AuthMethod:         "vault_password",
		Password:           srv.Password,
		TrustedFingerprint: "SHA256:wrongfingerprint",
		KnownHostsPath:     filepath.Join(t.TempDir(), "empty_known_hosts"),
	})
	require.Error(t, err)
	var mismatchErr *sshclient.HostKeyMismatchError
	require.True(t, errors.As(err, &mismatchErr), "expected HostKeyMismatchError, got %v", err)

	// 3. Connect with trusted fingerprint + vault_key PEM.
	pool := sshclient.NewPool(time.Minute)
	defer pool.CloseAll()

	conn, err := pool.Connect(ctx, "h_test", sshclient.DialConfig{
		Host:               srv.Host,
		Port:               srv.Port,
		User:               srv.User,
		AuthMethod:         "vault_key",
		PrivateKeyPEM:      srv.ClientKeyPEM,
		TrustedFingerprint: srv.Fingerprint,
		KnownHostsPath:     filepath.Join(t.TempDir(), "empty_known_hosts"),
	})
	require.NoError(t, err)
	assert.Equal(t, "linux", conn.RemoteOS)
	assert.Equal(t, remoteHome, conn.HomeDir)
	assert.True(t, conn.Alive())

	// 4. Exercise SSHFS file operations, atomic write, dir sync, pull, and hash tree.
	rfs := sshclient.NewSSHFS(conn)
	assert.False(t, rfs.SupportsSymlink())

	remoteFile := rfs.ExpandPath("~/.claude/CLAUDE.md")
	require.NoError(t, rfs.WriteFileAtomic(ctx, remoteFile, []byte("# Hello Remote"), 0644))
	got, err := rfs.ReadFile(ctx, remoteFile)
	require.NoError(t, err)
	assert.Equal(t, "# Hello Remote", string(got))

	// Upload a local skill directory atomically.
	localSkillDir := filepath.Join(t.TempDir(), "my-skill")
	require.NoError(t, os.MkdirAll(filepath.Join(localSkillDir, "scripts"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(localSkillDir, "SKILL.md"), []byte("---\nname: my-skill\n---\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(localSkillDir, "scripts", "run.sh"), []byte("#!/bin/sh\necho hi\n"), 0755))

	remoteSkillDir := rfs.ExpandPath("~/.claude/skills/my-skill")
	require.NoError(t, rfs.SyncLocalDirToRemote(ctx, localSkillDir, remoteSkillDir))

	hashes, err := rfs.HashTree(ctx, remoteSkillDir, []string{"SKILL.md", "scripts/run.sh", "absent.txt"})
	require.NoError(t, err)
	assert.Len(t, hashes, 2)
	assert.Equal(t, hostfs.SHA256Hex([]byte("---\nname: my-skill\n---\n")), hashes["SKILL.md"])

	// Pull back to local temp directory.
	pulledDir := filepath.Join(t.TempDir(), "pulled-skill")
	require.NoError(t, rfs.PullRemoteDirToLocal(ctx, remoteSkillDir, pulledDir))
	pulledSkillMD, err := os.ReadFile(filepath.Join(pulledDir, "SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, "---\nname: my-skill\n---\n", string(pulledSkillMD))

	// RemoveAll cleans up directory cleanly.
	require.NoError(t, rfs.RemoveAll(ctx, remoteSkillDir))
	_, err = rfs.Stat(ctx, remoteSkillDir)
	assert.True(t, hostfs.IsNotExist(err))
}

func TestSSHConfigLookup(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "config")
	content := `
Host prod-*
  User ubuntu
  Port 2222
  IdentityFile ~/.ssh/prod_key
  ProxyJump bastion@10.0.0.1:22

Host prod-gpu-01
  HostName 10.0.1.55
`
	require.NoError(t, os.WriteFile(cfgFile, []byte(content), 0600))

	entry := sshclient.LookupSSHConfigFile(cfgFile, "prod-gpu-01")
	assert.Equal(t, "10.0.1.55", entry.HostName)
	assert.Equal(t, "ubuntu", entry.User)
	assert.Equal(t, 2222, entry.Port)
	assert.Equal(t, "bastion@10.0.0.1:22", entry.ProxyJump)
	assert.Contains(t, entry.IdentityFile, "prod_key")
}
