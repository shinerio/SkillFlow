package repository_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	repoPort "github.com/shinerio/skillflow/core/hookcatalog/app/port/repository"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/hookcatalog/infra/repository"
	"github.com/shinerio/skillflow/core/platform/vault"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilesystemRepositoryCRUDVaultAndScriptGuards(t *testing.T) {
	root := t.TempDir()
	vm := vault.NewManager(root)
	require.NoError(t, vm.Initialize("vault-pass-123"))

	repo := repository.NewFilesystemRepository(root, vm)
	h := &domain.Hook{
		ID:      "audit-hook",
		Name:    "Audit Hook",
		Enabled: true,
		Event:   domain.EventPostToolUse,
		Handler: domain.HookHandler{Type: domain.HandlerCommand, Command: `sh "${HOOK_DIR}/scripts/run.sh"`},
	}
	require.NoError(t, repo.SaveHook(h))

	// Script guards: valid script, oversized script, binary script, path traversal.
	require.NoError(t, repo.WriteScript("audit-hook", "run.sh", "#!/bin/sh\necho ok\n"))
	assert.ErrorIs(t, repo.WriteScript("audit-hook", "../evil.sh", "bad"), domain.ErrInvalidScriptName)
	assert.ErrorIs(t, repo.WriteScript("audit-hook", "bin.sh", "abc\x00def"), domain.ErrInvalidScriptName)
	assert.ErrorIs(t, repo.WriteScript("audit-hook", "huge.sh", strings.Repeat("a", repoPort.MaxScriptSizeBytes+1)), domain.ErrInvalidScriptName)

	// Vault secrets + AAD fingerprint + locked vault error.
	require.NoError(t, repo.WriteSecrets("audit-hook", &domain.HookSecretPayload{
		Env: map[string]string{"API_TOKEN": "tok-123456"},
	}))
	assert.True(t, repo.HasSecrets("audit-hook"))
	fp1 := repo.SecretsFingerprint("audit-hook")
	assert.NotEmpty(t, fp1)

	sec, err := repo.ReadSecrets("audit-hook")
	require.NoError(t, err)
	assert.Equal(t, "tok-123456", sec.Env["API_TOKEN"])

	// Invalid env key rejected.
	assert.ErrorIs(t, repo.WriteSecrets("audit-hook", &domain.HookSecretPayload{
		Env: map[string]string{"BAD KEY;rm": "val"},
	}), domain.ErrInvalidHook)

	vm.Lock()
	_, err = repo.ReadSecrets("audit-hook")
	assert.ErrorIs(t, err, domain.ErrVaultLocked)
	// Fingerprint still readable while locked.
	assert.Equal(t, fp1, repo.SecretsFingerprint("audit-hook"))
}

func TestFilesystemRepositoryConcurrentUpdateLocalState(t *testing.T) {
	root := t.TempDir()
	repo := repository.NewFilesystemRepository(root, nil)

	const workers = 12
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		idx := i
		go func() {
			defer wg.Done()
			ag := fmt.Sprintf("agent-%d", idx)
			err := repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
				st.Targets[ag] = domain.LocalTargetPushState{
					AutoPush:        true,
					SelectedHookIDs: []string{"hook-1"},
				}
				return nil
			})
			assert.NoError(t, err)
		}()
	}
	wg.Wait()

	st, err := repo.LoadLocalState()
	require.NoError(t, err)
	assert.Len(t, st.Targets, workers)
}
