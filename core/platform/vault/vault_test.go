package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVaultLifecycleAndCrossInstanceDecrypt(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	st := mgr.Status()
	assert.False(t, st.Initialized)
	assert.False(t, st.Unlocked)

	_, err := mgr.Encrypt([]byte("secret"), "test/path")
	assert.ErrorIs(t, err, ErrVaultNotInitialized)

	assert.ErrorIs(t, mgr.Initialize("123"), ErrPasswordTooShort)

	password := "correct-horse-battery-staple"
	require.NoError(t, mgr.Initialize(password))

	st = mgr.Status()
	assert.True(t, st.Initialized)
	assert.True(t, st.Unlocked)

	// Password must never appear in vault.json on disk.
	rawMeta, err := os.ReadFile(mgr.VaultPath())
	require.NoError(t, err)
	assert.False(t, strings.Contains(string(rawMeta), password))

	// Encrypt sensitive JSON payload.
	plaintext := []byte(`{"servers":[{"name":"obsidian","args":["--header","Authorization: Bearer super-secret"]}]}`)
	blob, err := mgr.Encrypt(plaintext, ".orca/bot-tools.json")
	require.NoError(t, err)
	assert.False(t, strings.Contains(string(blob), "super-secret"))

	// Decrypt with matching AAD succeeds; wrong AAD fails.
	got, err := mgr.Decrypt(blob, ".orca/bot-tools.json")
	require.NoError(t, err)
	assert.Equal(t, plaintext, got)

	_, err = mgr.Decrypt(blob, "other/file.json")
	assert.Error(t, err)

	// Locking prevents encrypt/decrypt.
	mgr.Lock()
	assert.True(t, mgr.Status().Initialized)
	assert.False(t, mgr.Status().Unlocked)
	_, err = mgr.Decrypt(blob, ".orca/bot-tools.json")
	assert.ErrorIs(t, err, ErrVaultLocked)

	// Fresh manager (simulating another machine or daemon restart) starts locked.
	mgr2 := NewManager(dir)
	assert.True(t, mgr2.Status().Initialized)
	assert.False(t, mgr2.Status().Unlocked)
	assert.ErrorIs(t, mgr2.Unlock("wrong-password"), ErrInvalidPassword)
	require.NoError(t, mgr2.Unlock(password))
	got2, err := mgr2.Decrypt(blob, ".orca/bot-tools.json")
	require.NoError(t, err)
	assert.Equal(t, plaintext, got2)

	// Changing password re-wraps DEK without breaking existing ciphertexts.
	newPassword := "brand-new-strong-passphrase"
	assert.ErrorIs(t, mgr2.ChangePassword("wrong-old", newPassword), ErrInvalidPassword)
	require.NoError(t, mgr2.ChangePassword(password, newPassword))

	mgr3 := NewManager(dir)
	assert.ErrorIs(t, mgr3.Unlock(password), ErrInvalidPassword)
	require.NoError(t, mgr3.Unlock(newPassword))
	got3, err := mgr3.Decrypt(blob, ".orca/bot-tools.json")
	require.NoError(t, err)
	assert.Equal(t, plaintext, got3)
}

func TestVaultAutoLocksWhenVaultFileReplacedOnDisk(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	password := "same-master-password"

	mgrA := NewManager(dirA)
	require.NoError(t, mgrA.Initialize(password))
	blobFromA, err := mgrA.Encrypt([]byte(`{"secret":"from-a"}`), "persona:1:.orca/bot-tools.json")
	require.NoError(t, err)

	// Device B initializes its own vault locally before pulling Device A's backup.
	mgrB := NewManager(dirB)
	require.NoError(t, mgrB.Initialize(password))
	assert.True(t, mgrB.Status().Unlocked)

	// Simulate cloud restore / git pull overwriting Device B's vault.json with Device A's vault.json.
	vaultABytes, err := os.ReadFile(filepath.Join(dirA, "vault.json"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dirB, "vault.json"), vaultABytes, 0644))

	// Manager B must immediately detect the replacement and lock its stale DEK.
	st := mgrB.Status()
	assert.True(t, st.Initialized)
	assert.False(t, st.Unlocked)
	_, err = mgrB.Decrypt(blobFromA, "persona:1:.orca/bot-tools.json")
	assert.ErrorIs(t, err, ErrVaultLocked)

	// Re-unlocking unwraps Device A's DEK and decrypts Device A's payload cleanly.
	require.NoError(t, mgrB.Unlock(password))
	plain, err := mgrB.Decrypt(blobFromA, "persona:1:.orca/bot-tools.json")
	require.NoError(t, err)
	assert.Equal(t, `{"secret":"from-a"}`, string(plain))
}
