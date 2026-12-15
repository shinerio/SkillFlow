package hostfs

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPathHelpers(t *testing.T) {
	assert.Equal(t, "/home/ubuntu/.claude/skills", ExpandPathForOS("linux", "/home/ubuntu", "~/.claude/skills"))
	assert.Equal(t, "/home/ubuntu", ExpandPathForOS("linux", "/home/ubuntu", "~"))
	assert.Equal(t, "C:/Users/dev/.claude/skills", ExpandPathForOS("windows", `C:\Users\dev`, `~\.claude\skills`))
	assert.Equal(t, "/home/ubuntu/.claude/skills/foo", JoinForOS("linux", "/home/ubuntu/.claude/skills", "foo"))
}

func TestLocalFSBasicOperations(t *testing.T) {
	ctx := context.Background()
	fsys := NewLocalFS()
	tmp := t.TempDir()

	filePath := filepath.Join(tmp, "sub", "hello.txt")
	require.NoError(t, fsys.WriteFileAtomic(ctx, filePath, []byte("hello world"), 0644))

	data, err := fsys.ReadFile(ctx, filePath)
	require.NoError(t, err)
	assert.Equal(t, "hello world", string(data))

	fi, err := fsys.Stat(ctx, filePath)
	require.NoError(t, err)
	assert.False(t, fi.IsDir)
	assert.Equal(t, "hello.txt", fi.Name)

	hashes, err := fsys.HashTree(ctx, tmp, []string{"sub/hello.txt", "missing.txt"})
	require.NoError(t, err)
	assert.Len(t, hashes, 1)
	assert.Equal(t, SHA256Hex([]byte("hello world")), hashes["sub/hello.txt"])

	dst := filepath.Join(tmp, "copy")
	require.NoError(t, fsys.SyncLocalDirToRemote(ctx, filepath.Join(tmp, "sub"), dst))
	copied, err := os.ReadFile(filepath.Join(dst, "hello.txt"))
	require.NoError(t, err)
	assert.Equal(t, "hello world", string(copied))
}
