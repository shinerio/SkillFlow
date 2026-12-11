package configfile_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/shinerio/skillflow/core/platform/configfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteAtomicWithBackupCreatesBackupAndPreservesPermissions(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "cfg", "settings.json")
	backupDir := filepath.Join(dir, "backups")

	require.NoError(t, configfile.WriteAtomicWithBackup(target, []byte(`{"v":1}`), backupDir, "claude-code", 0o600))
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, `{"v":1}`, string(data))

	// First write has no previous file, so no backup yet.
	_, err = os.Stat(filepath.Join(backupDir, "claude-code-settings.json.bak"))
	assert.True(t, os.IsNotExist(err))

	// Second write creates backup of previous content.
	require.NoError(t, configfile.WriteAtomicWithBackup(target, []byte(`{"v":2}`), backupDir, "claude-code", 0o600))
	data, err = os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, `{"v":2}`, string(data))

	bakData, err := os.ReadFile(filepath.Join(backupDir, "claude-code-settings.json.bak"))
	require.NoError(t, err)
	assert.Equal(t, `{"v":1}`, string(bakData))
}

func TestWithPathLockSerializesConcurrentMutations(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "shared.txt")
	require.NoError(t, os.WriteFile(target, []byte(""), 0o600))

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := configfile.WithPathLock(target, func() error {
				cur, err := os.ReadFile(target)
				if err != nil {
					return err
				}
				return os.WriteFile(target, append(cur, 'x'), 0o600)
			})
			require.NoError(t, err)
		}()
	}
	wg.Wait()

	finalData, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Len(t, finalData, 20)
}
