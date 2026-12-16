package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shinerio/skillflow/core/platform/eventbus"
	"github.com/shinerio/skillflow/core/platform/sshclient"
	"github.com/shinerio/skillflow/core/platform/sshclient/sshtest"
	"github.com/shinerio/skillflow/core/platform/vault"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	"github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/remotehost/infra/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoteHostLifecycleVaultTOFUProbeAndMultiControllerState(t *testing.T) {
	ctx := context.Background()
	remoteHome := t.TempDir()
	// Pre-create a claude-code directory on remote host so probe detects it.
	require.NoError(t, os.MkdirAll(filepath.Join(remoteHome, ".claude", "skills"), 0755))

	srv := sshtest.Start(t, remoteHome)

	// Controller A setup
	dataDirA := t.TempDir()
	vaultA := vault.NewManager(dataDirA)
	require.NoError(t, vaultA.Initialize("master-pass-123"))
	storeA := repository.NewStore(dataDirA, dataDirA, vaultA)
	hubA := eventbus.NewHub()
	svcA := remotehostapp.NewService(storeA, vaultA, sshclient.NewPool(time.Minute), hubA)
	svcA.SetKnownHostsPath(filepath.Join(t.TempDir(), "empty_known_hosts"))
	defer svcA.Close()

	// 1. Test connection without trust -> TOFU challenge
	testRes := svcA.TestConnection(ctx, domain.TestHostConnectionCommand{
		SSH: domain.SSHConfig{
			Host:       srv.Host,
			Port:       srv.Port,
			User:       srv.User,
			AuthMethod: domain.AuthVaultKey,
		},
		SecretUpdate: &domain.SecretUpdate{
			PrivateKeyPEM: srv.ClientKeyPEM,
		},
	})
	assert.False(t, testRes.OK)
	assert.True(t, testRes.NeedsHostKeyTrust)
	assert.Equal(t, srv.Fingerprint, testRes.Fingerprint)

	// 2. Test connection with trusted fingerprint -> succeeds and returns OS/Home
	testRes2 := svcA.TestConnection(ctx, domain.TestHostConnectionCommand{
		SSH: domain.SSHConfig{
			Host:       srv.Host,
			Port:       srv.Port,
			User:       srv.User,
			AuthMethod: domain.AuthVaultKey,
		},
		TrustedFingerprint: srv.Fingerprint,
		SecretUpdate: &domain.SecretUpdate{
			PrivateKeyPEM: srv.ClientKeyPEM,
		},
	})
	require.True(t, testRes2.OK, "expected OK, err=%s", testRes2.Error)
	assert.Equal(t, "linux", testRes2.RemoteOS)
	assert.Equal(t, remoteHome, testRes2.RemoteHome)

	// 3. Save remote host with encrypted key in Vault
	saved, err := svcA.SaveHost(ctx, domain.SaveRemoteHostCommand{
		Name:               "Prod GPU-01",
		Tags:               []string{"gpu", "prod"},
		Enabled:            true,
		AutoSyncOnline:     true,
		TrustedFingerprint: srv.Fingerprint,
		SSH: domain.SSHConfig{
			Host:       srv.Host,
			Port:       srv.Port,
			User:       srv.User,
			AuthMethod: domain.AuthVaultKey,
		},
		SecretUpdate: &domain.SecretUpdate{
			PrivateKeyPEM: srv.ClientKeyPEM,
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "Prod GPU-01", saved.Name)

	// Verify hosts.json does not leak private key material!
	hostsBytes, err := os.ReadFile(filepath.Join(dataDirA, "hosts", "hosts.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(hostsBytes), "BEGIN OPENSSH PRIVATE KEY")
	// Verify secrets file exists and is encrypted envelope.
	secretBytes, err := os.ReadFile(filepath.Join(dataDirA, "hosts", "hosts_secrets.sfenc"))
	require.NoError(t, err)
	assert.Contains(t, string(secretBytes), "aes-256-gcm")
	assert.NotContains(t, string(secretBytes), "BEGIN OPENSSH PRIVATE KEY")

	// 4. Connect & probe remote agents
	connected, err := svcA.Connect(ctx, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StateConnected, connected.State)
	assert.Equal(t, "linux", connected.RemoteOS)
	assert.Equal(t, remoteHome, connected.RemoteHome)

	discovered, err := svcA.ProbeAgents(ctx, saved.ID)
	require.NoError(t, err)
	var claudeFound bool
	for _, d := range discovered {
		if d.Kind == "claude-code" {
			claudeFound = d.ExistsOnHost
		}
	}
	assert.True(t, claudeFound, "expected probe to detect ~/.claude on remote host")

	// 5. Controller A mutates remote managed_state.json
	_, err = svcA.UpdateManagedState(ctx, saved.ID, func(st *domain.RemoteManagedState) error {
		st.SkillInstalls["skill-1"] = map[string]domain.RemoteSkillInstall{
			"claude-code": {
				Mode:        "copy",
				SkillName:   "my-skill",
				ContentHash: "hash-v1",
				InstalledAt: time.Now().UTC(),
			},
		}
		return nil
	})
	require.NoError(t, err)

	// 6. Simulate Controller B (brand new machine) with synced hosts.json + vault.json + hosts_secrets.sfenc
	dataDirB := t.TempDir()
	for _, rel := range []string{"vault.json", filepath.Join("hosts", "hosts.json"), filepath.Join("hosts", "hosts_secrets.sfenc")} {
		data, rErr := os.ReadFile(filepath.Join(dataDirA, rel))
		require.NoError(t, rErr)
		dst := filepath.Join(dataDirB, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0755))
		require.NoError(t, os.WriteFile(dst, data, 0600))
	}

	vaultB := vault.NewManager(dataDirB)
	require.NoError(t, vaultB.Unlock("master-pass-123"))
	storeB := repository.NewStore(dataDirB, dataDirB, vaultB)
	svcB := remotehostapp.NewService(storeB, vaultB, sshclient.NewPool(time.Minute), eventbus.NewHub())
	svcB.SetKnownHostsPath(filepath.Join(t.TempDir(), "empty_known_hosts"))
	defer svcB.Close()

	require.NoError(t, svcB.TrustHostKey(saved.ID, srv.Fingerprint))
	stateB, err := svcB.LoadManagedState(ctx, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), stateB.Revision)
	assert.Equal(t, "hash-v1", stateB.SkillInstalls["skill-1"]["claude-code"].ContentHash)

	// 7. Locking Vault marks host as vault_locked when disconnected
	require.NoError(t, svcB.Disconnect(saved.ID))
	vaultB.Lock()
	listB, err := svcB.ListHosts(ctx)
	require.NoError(t, err)
	require.Len(t, listB, 1)
	assert.Equal(t, domain.StateVaultLocked, listB[0].State)
}

func TestSetHostHiddenIsLocalOnlyAndFiltersVisibleHosts(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	vaultMgr := vault.NewManager(dataDir)
	store := repository.NewStore(dataDir, dataDir, vaultMgr)
	svc := remotehostapp.NewService(store, vaultMgr, sshclient.NewPool(time.Minute), eventbus.NewHub())
	t.Cleanup(svc.Close)

	saved, err := svc.SaveHost(ctx, domain.SaveRemoteHostCommand{
		Name:    "Remote Box",
		Enabled: true,
		SSH: domain.SSHConfig{
			Host:       "127.0.0.1",
			Port:       22,
			User:       "dev",
			AuthMethod: domain.AuthSSHAgent,
		},
	})
	require.NoError(t, err)
	assert.False(t, saved.Hidden)

	visible, err := svc.ListVisibleRawHosts()
	require.NoError(t, err)
	require.Len(t, visible, 1)

	hiddenSummary, err := svc.SetHostHidden(ctx, saved.ID, true)
	require.NoError(t, err)
	assert.True(t, hiddenSummary.Hidden)

	// ListHosts still returns the host (so Settings can unhide it), with Hidden=true.
	all, err := svc.ListHosts(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.True(t, all[0].Hidden)

	// ListVisibleRawHosts filters it out.
	visible, err = svc.ListVisibleRawHosts()
	require.NoError(t, err)
	assert.Empty(t, visible)

	// hosts.json must not contain the local-only hidden flag; hosts_local.json must contain it.
	hostsJSON, err := os.ReadFile(filepath.Join(dataDir, "hosts", "hosts.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(hostsJSON), `"hidden"`)

	localJSON, err := os.ReadFile(filepath.Join(dataDir, "hosts", "hosts_local.json"))
	require.NoError(t, err)
	assert.Contains(t, string(localJSON), `"hidden": true`)

	// Unhiding restores visibility.
	shownSummary, err := svc.SetHostHidden(ctx, saved.ID, false)
	require.NoError(t, err)
	assert.False(t, shownSummary.Hidden)
	visible, err = svc.ListVisibleRawHosts()
	require.NoError(t, err)
	require.Len(t, visible, 1)
}
