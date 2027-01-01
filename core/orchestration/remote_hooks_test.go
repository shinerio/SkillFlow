package orchestration_test

import (
	"os"
	"path/filepath"
	"testing"

	hookapp "github.com/shinerio/skillflow/core/hookcatalog/app"
	hookadapters "github.com/shinerio/skillflow/core/hookcatalog/infra/adapters"
	hookrepo "github.com/shinerio/skillflow/core/hookcatalog/infra/repository"
	"github.com/shinerio/skillflow/core/orchestration"
	"github.com/shinerio/skillflow/core/platform/vault"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoteHooksEndToEnd(t *testing.T) {
	ctx, dataDir, remoteHome, rhSvc, hostID := setupTestRemoteHost(t)
	claudeKey := targetkey.Remote(hostID, "claude-code").Key()

	vm := vault.NewManager(dataDir)
	require.NoError(t, vm.Unlock("master-pass-123"))

	hSvc := hookapp.NewService(
		hookrepo.NewFilesystemRepository(dataDir, vm),
		hookadapters.NewRegistry(),
		filepath.Join(dataDir, "runtime", "hooks-backups"),
	)
	_, err := hSvc.ImportPreset("preset-secret-guard", false)
	require.NoError(t, err)

	ops := orchestration.NewRemoteHooksOps(rhSvc, filepath.Join(dataDir, "runtime", "hooks-backups"))
	require.NoError(t, ops.SaveTargetConfig(ctx, hSvc, claudeKey, true, true, []string{"secret-guard"}))

	// Script bundle should be mirrored to remoteHome/.skillflow/hooks/secret-guard/scripts/secret-guard.sh
	mirroredScript := filepath.Join(remoteHome, ".skillflow", "hooks", "secret-guard", "scripts", "secret-guard.sh")
	scriptBytes, err := os.ReadFile(mirroredScript)
	require.NoError(t, err)
	assert.Contains(t, string(scriptBytes), "SkillFlow Secret Guard")

	// Remote settings.json should reference remote HOOK_DIR path
	remoteSettings := filepath.Join(remoteHome, ".claude", "settings.json")
	settingsBytes, err := os.ReadFile(remoteSettings)
	require.NoError(t, err)
	assert.Contains(t, string(settingsBytes), filepath.ToSlash(filepath.Join(remoteHome, ".skillflow", "hooks", "secret-guard")))

	// Preview should report the hook as managed
	preview, err := ops.GetAgentPreview(ctx, hSvc, claudeKey)
	require.NoError(t, err)
	require.True(t, preview.FileExists)
	require.Len(t, preview.Hooks, 1)
	assert.True(t, preview.Hooks[0].IsManaged)
	assert.Equal(t, "secret-guard", preview.Hooks[0].ManagedHookID)

	// Target status should be synced
	statuses := ops.ListTargetStatuses(hSvc)
	var found bool
	for _, st := range statuses {
		if st.AgentName == claudeKey {
			found = true
			assert.Equal(t, "synced", st.Status)
			assert.Equal(t, 1, st.ManagedCount)
		}
	}
	assert.True(t, found)

	// Add an extra script, push, then delete the extra script and re-push -> remote stale script must be pruned.
	require.NoError(t, hSvc.SaveScript("secret-guard", "extra.sh", "#!/bin/sh\necho extra\n"))
	_, err = ops.PushTarget(ctx, hSvc, claudeKey, false)
	require.NoError(t, err)
	remoteExtra := filepath.Join(remoteHome, ".skillflow", "hooks", "secret-guard", "scripts", "extra.sh")
	_, err = os.Stat(remoteExtra)
	require.NoError(t, err)

	require.NoError(t, hSvc.DeleteScript("secret-guard", "extra.sh"))
	_, err = ops.PushTarget(ctx, hSvc, claudeKey, false)
	require.NoError(t, err)
	_, err = os.Stat(remoteExtra)
	assert.True(t, os.IsNotExist(err), "deleted local script must be pruned on remote host")

	// DeleteHook with removeFromAgents=true removes managed hook from remote config and deletes remote bundle dir.
	require.NoError(t, hSvc.DeleteHook("secret-guard", false, nil))
	require.NoError(t, ops.DeleteHook(ctx, hSvc, "secret-guard", true))
	previewAfterDel, err := ops.GetAgentPreview(ctx, hSvc, claudeKey)
	require.NoError(t, err)
	assert.Empty(t, previewAfterDel.Hooks)
	_, err = os.Stat(filepath.Join(remoteHome, ".skillflow", "hooks", "secret-guard"))
	assert.True(t, os.IsNotExist(err), "remote hook bundle directory must be removed after DeleteHook")
}

func TestRemoteHooksOpenCodeSidecarPushAndCleanup(t *testing.T) {
	ctx, dataDir, remoteHome, rhSvc, hostID := setupTestRemoteHost(t)

	// Add opencode agent to the remote host.
	hosts, err := rhSvc.ListVisibleRawHosts()
	require.NoError(t, err)
	require.Len(t, hosts, 1)
	h := hosts[0]
	oc := remotehostdomain.DefaultRemoteAgentProfile("opencode", "linux", remoteHome)
	_, err = rhSvc.SaveHost(ctx, remotehostdomain.SaveRemoteHostCommand{
		ID:      h.ID,
		Name:    h.Name,
		Enabled: true,
		SSH:     h.SSH,
		Agents:  append(h.Agents, oc),
	})
	require.NoError(t, err)

	vm := vault.NewManager(dataDir)
	require.NoError(t, vm.Unlock("master-pass-123"))
	hSvc := hookapp.NewService(
		hookrepo.NewFilesystemRepository(dataDir, vm),
		hookadapters.NewRegistry(),
		filepath.Join(dataDir, "runtime", "hooks-backups"),
	)
	_, err = hSvc.ImportPreset("preset-session-notify", false)
	require.NoError(t, err)

	ocKey := targetkey.Remote(hostID, "opencode").Key()
	ops := orchestration.NewRemoteHooksOps(rhSvc, filepath.Join(dataDir, "runtime", "hooks-backups"))
	require.NoError(t, ops.SaveTargetConfig(ctx, hSvc, ocKey, true, true, []string{"session-notify"}))

	remoteBridge := filepath.Join(remoteHome, ".config", "opencode", "plugins", "skillflow-hooks.ts")
	remoteManifest := filepath.Join(remoteHome, ".config", "opencode", "plugins", "sf-hooks-manifest.json")
	_, err = os.Stat(remoteBridge)
	require.NoError(t, err)
	_, err = os.Stat(remoteManifest)
	require.NoError(t, err)

	// Clearing all hooks removes both remote OpenCode sidecar files!
	require.NoError(t, ops.SaveTargetConfig(ctx, hSvc, ocKey, true, true, []string{}))
	_, err = os.Stat(remoteBridge)
	assert.True(t, os.IsNotExist(err), "remote bridge plugin must be deleted when hooks cleared")
	_, err = os.Stat(remoteManifest)
	assert.True(t, os.IsNotExist(err), "remote manifest must be deleted when hooks cleared")
}
