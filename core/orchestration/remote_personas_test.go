package orchestration_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shinerio/skillflow/core/orchestration"
	personadomain "github.com/shinerio/skillflow/core/personacatalog/domain"
	personarepo "github.com/shinerio/skillflow/core/personacatalog/infra/repository"
	"github.com/shinerio/skillflow/core/platform/eventbus"
	"github.com/shinerio/skillflow/core/platform/fscopy"
	"github.com/shinerio/skillflow/core/platform/sshclient"
	"github.com/shinerio/skillflow/core/platform/sshclient/sshtest"
	"github.com/shinerio/skillflow/core/platform/vault"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	remotehostrepo "github.com/shinerio/skillflow/core/remotehost/infra/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemotePersonasDiscoverAdoptEncryptAndMultiController3WaySync(t *testing.T) {
	ctx := context.Background()
	remoteHome := t.TempDir()

	// Create a remote Orca bot with a normal file + an encrypted secret file (.orca/bot-tools.json)
	remoteBotDir := filepath.Join(remoteHome, ".orca", "bots", "alpha")
	require.NoError(t, os.MkdirAll(filepath.Join(remoteBotDir, ".orca"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(remoteBotDir, "bot.json"), []byte(`{"name":"Alpha Bot","slug":"alpha","agent":"claude-code"}`), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(remoteBotDir, "SOUL.md"), []byte("Be concise."), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(remoteBotDir, ".orca", "bot-tools.json"), []byte(`{"apiKey":"sk-secret-999"}`), 0600))

	srv := sshtest.Start(t, remoteHome)

	// Controller A
	dataDirA := t.TempDir()
	vaultA := vault.NewManager(dataDirA)
	require.NoError(t, vaultA.Initialize("master-pass-123"))
	storeA := remotehostrepo.NewStore(dataDirA, dataDirA, vaultA)
	rhA := remotehostapp.NewService(storeA, vaultA, sshclient.NewPool(time.Minute), eventbus.NewHub())
	rhA.SetKnownHostsPath(filepath.Join(t.TempDir(), "empty_known_hosts"))
	defer rhA.Close()

	savedHost, err := rhA.SaveHost(ctx, remotehostdomain.SaveRemoteHostCommand{
		Name:               "Remote Orca Box",
		Enabled:            true,
		TrustedFingerprint: srv.Fingerprint,
		SSH: remotehostdomain.SSHConfig{
			Host:       srv.Host,
			Port:       srv.Port,
			User:       srv.User,
			AuthMethod: remotehostdomain.AuthVaultKey,
		},
		SecretUpdate: &remotehostdomain.SecretUpdate{PrivateKeyPEM: srv.ClientKeyPEM},
	})
	require.NoError(t, err)
	_, err = rhA.Connect(ctx, savedHost.ID)
	require.NoError(t, err)

	repoA := personarepo.NewFilesystemRepository(dataDirA, filepath.Join(dataDirA, "runtime", "persona-backups"))
	opsA := orchestration.NewRemotePersonaOps(rhA, repoA, vaultA, filepath.Join(dataDirA, "runtime", "persona-backups"))

	// 1. Discover on remote host
	discovered, err := opsA.DiscoverOnHost(ctx, savedHost.ID)
	require.NoError(t, err)
	require.Len(t, discovered, 1)
	assert.Equal(t, personadomain.PlatformOrca, discovered[0].Platform)
	assert.Equal(t, "Alpha Bot", discovered[0].Name)
	assert.True(t, discovered[0].HasSecrets)

	// 2. Adopt on remote host -> Mirror gets SOUL.md + encrypted .orca/bot-tools.json.sfenc
	persona, report, err := opsA.AdoptOnHost(ctx, savedHost.ID, personadomain.PlatformOrca, remoteBotDir, "Alpha Bot", "alpha")
	require.NoError(t, err)
	assert.Contains(t, report.LocalToMirror, "SOUL.md")
	assert.Contains(t, report.LocalToMirror, ".orca/bot-tools.json")
	assert.Empty(t, report.Conflicts)

	encMirrorPath := repoA.MirrorFilePath(persona.ID, ".orca/bot-tools.json", true)
	encBytes, err := os.ReadFile(encMirrorPath)
	require.NoError(t, err)
	assert.Contains(t, string(encBytes), "aes-256-gcm")
	assert.NotContains(t, string(encBytes), "sk-secret-999")

	// Verify no plaintext secret leaked into mirror
	_, plainStatErr := os.Stat(repoA.MirrorFilePath(persona.ID, ".orca/bot-tools.json", false))
	assert.True(t, os.IsNotExist(plainStatErr))

	// 3. Simulate Controller B synced via cloud/git (vault.json + hosts/ + personas/)
	dataDirB := t.TempDir()
	for _, rel := range []string{"vault.json", filepath.Join("hosts", "hosts.json"), filepath.Join("hosts", "hosts_secrets.sfenc")} {
		data, rErr := os.ReadFile(filepath.Join(dataDirA, rel))
		require.NoError(t, rErr)
		dst := filepath.Join(dataDirB, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0755))
		require.NoError(t, os.WriteFile(dst, data, 0600))
	}
	require.NoError(t, fscopy.Dir(filepath.Join(dataDirA, "personas"), filepath.Join(dataDirB, "personas")))

	vaultB := vault.NewManager(dataDirB)
	require.NoError(t, vaultB.Unlock("master-pass-123"))
	storeB := remotehostrepo.NewStore(dataDirB, dataDirB, vaultB)
	rhB := remotehostapp.NewService(storeB, vaultB, sshclient.NewPool(time.Minute), eventbus.NewHub())
	rhB.SetKnownHostsPath(filepath.Join(t.TempDir(), "empty_known_hosts"))
	defer rhB.Close()
	require.NoError(t, rhB.TrustHostKey(savedHost.ID, srv.Fingerprint))

	repoB := personarepo.NewFilesystemRepository(dataDirB, filepath.Join(dataDirB, "runtime", "persona-backups"))
	opsB := orchestration.NewRemotePersonaOps(rhB, repoB, vaultB, filepath.Join(dataDirB, "runtime", "persona-backups"))

	// Remote modifies SOUL.md -> Controller B syncs using shared remote managed_state.json base -> ZERO false conflicts!
	require.NoError(t, os.WriteFile(filepath.Join(remoteBotDir, "SOUL.md"), []byte("Be concise and accurate."), 0644))
	reportB, err := opsB.SyncOnHost(ctx, persona.ID, savedHost.ID)
	require.NoError(t, err)
	assert.Empty(t, reportB.Conflicts)
	assert.Equal(t, []string{"SOUL.md"}, reportB.LocalToMirror)

	mirrorSoulB, err := os.ReadFile(repoB.MirrorFilePath(persona.ID, "SOUL.md", false))
	require.NoError(t, err)
	assert.Equal(t, "Be concise and accurate.", string(mirrorSoulB))

	// 4. Trigger true both-modified conflict & resolve via manual_merge
	require.NoError(t, os.WriteFile(filepath.Join(remoteBotDir, "SOUL.md"), []byte("Remote edit"), 0644))
	require.NoError(t, os.WriteFile(repoB.MirrorFilePath(persona.ID, "SOUL.md", false), []byte("Mirror edit"), 0644))
	conflictRep, err := opsB.SyncOnHost(ctx, persona.ID, savedHost.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"SOUL.md"}, conflictRep.Conflicts)

	detailAfterResolve, err := opsB.ResolveConflictOnHost(ctx, persona.ID, savedHost.ID, "SOUL.md", "manual_merge", "Merged soul")
	require.NoError(t, err)
	assert.Empty(t, detailAfterResolve.Conflicts)
	remoteSoulFinal, err := os.ReadFile(filepath.Join(remoteBotDir, "SOUL.md"))
	require.NoError(t, err)
	assert.Equal(t, "Merged soul", string(remoteSoulFinal))

	// 5. Locking Vault skips encrypted secret safely
	vaultB.Lock()
	lockedRep, err := opsB.SyncOnHost(ctx, persona.ID, savedHost.ID)
	require.NoError(t, err)
	assert.Contains(t, lockedRep.LockedSecrets, ".orca/bot-tools.json")
}
