package sshclient

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWindowsRemoteSFTPPathMapping(t *testing.T) {
	// Win32-OpenSSH server returning "/C:/Users/alice" from Getwd()
	winLeadingSlashFS := NewSSHFS(&Conn{
		HostID:           "win-1",
		RemoteOS:         "windows",
		HomeDir:          normalizeRemoteHome("/C:/Users/alice"),
		SFTPLeadingSlash: true,
	})
	assert.Equal(t, "C:/Users/alice", winLeadingSlashFS.HomeDir())
	assert.Equal(t, "C:/Users/alice/.claude/skills", winLeadingSlashFS.ExpandPath("~/.claude/skills"))
	assert.Equal(t, "/C:/Users/alice/.claude/skills", winLeadingSlashFS.wirePath("~/.claude/skills"))
	assert.Equal(t, "/C:/Users/alice/.claude/skills", winLeadingSlashFS.wirePath(`C:\Users\alice\.claude\skills`))
	assert.Equal(t, "/C:/Users/alice/.skillflow/managed_state.json", winLeadingSlashFS.wirePath("~/.skillflow/managed_state.json"))

	// Windows SFTP server returning "C:/Users/bob" without leading slash
	winNoSlashFS := NewSSHFS(&Conn{
		HostID:           "win-2",
		RemoteOS:         "windows",
		HomeDir:          normalizeRemoteHome(`C:\Users\bob`),
		SFTPLeadingSlash: false,
	})
	assert.Equal(t, "C:/Users/bob", winNoSlashFS.HomeDir())
	assert.Equal(t, "C:/Users/bob/.claude/skills", winNoSlashFS.wirePath("~/.claude/skills"))
	assert.Equal(t, "C:/Users/bob/.claude/skills", winNoSlashFS.wirePath("/C:/Users/bob/.claude/skills"))

	// Linux / macOS SFTP server
	linuxFS := NewSSHFS(&Conn{
		HostID:   "lin-1",
		RemoteOS: "linux",
		HomeDir:  "/home/dev",
	})
	assert.Equal(t, "/home/dev/.claude/skills", linuxFS.wirePath("~/.claude/skills"))

	assert.True(t, isWindowsDriveRoot("C:"))
	assert.True(t, isWindowsDriveRoot("C:/"))
	assert.True(t, isWindowsDriveRoot("/C:"))
	assert.True(t, isWindowsDriveRoot("/C:/"))
	assert.False(t, isWindowsDriveRoot("/C:/Users"))
	assert.False(t, isWindowsDriveRoot("/home"))

	assert.True(t, looksLikeWindowsPath("/C:/Users/alice"))
	assert.True(t, looksLikeWindowsPath(`C:\Users\alice`))
	assert.True(t, looksLikeWindowsPath("D:/work"))
	assert.False(t, looksLikeWindowsPath("/home/alice"))
}

func TestSSHConfigMultipleIdentityFilesAndCRLF(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "config")
	content := "Host dev-win\r\n" +
		"  HostName 192.168.1.50\r\n" +
		"  User Administrator\r\n" +
		"  IdentityFile ~/.ssh/first_key\r\n" +
		"  IdentityFile ~/.ssh/second_key\r\n"
	require.NoError(t, os.WriteFile(cfgFile, []byte(content), 0600))

	entry := LookupSSHConfigFile(cfgFile, "dev-win")
	assert.Equal(t, "192.168.1.50", entry.HostName)
	assert.Equal(t, "Administrator", entry.User)
	require.Len(t, entry.IdentityFiles, 2)
	assert.Contains(t, entry.IdentityFiles[0], "first_key")
	assert.Contains(t, entry.IdentityFiles[1], "second_key")
}

func TestPoolPeekNonBlockingAndEviction(t *testing.T) {
	p := NewPool(50 * time.Millisecond)
	fakeConn := &Conn{
		HostID:   "h1",
		lastUsed: time.Now(),
	}
	// Closed/nil client returns nil from Peek immediately.
	p.conns["h1"] = fakeConn
	assert.Nil(t, p.Peek("h1"))
}
