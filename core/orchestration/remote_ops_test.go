package orchestration_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	mcpapp "github.com/shinerio/skillflow/core/mcpcatalog/app"
	mcpadapters "github.com/shinerio/skillflow/core/mcpcatalog/infra/adapters"
	mcprepo "github.com/shinerio/skillflow/core/mcpcatalog/infra/repository"
	memoryapp "github.com/shinerio/skillflow/core/memorycatalog/app"
	memorygw "github.com/shinerio/skillflow/core/memorycatalog/app/port/gateway"
	memorydomain "github.com/shinerio/skillflow/core/memorycatalog/domain"
	memoryadapters "github.com/shinerio/skillflow/core/memorycatalog/infra/adapters"
	memoryrepo "github.com/shinerio/skillflow/core/memorycatalog/infra/repository"
	"github.com/shinerio/skillflow/core/orchestration"
	"github.com/shinerio/skillflow/core/platform/eventbus"
	"github.com/shinerio/skillflow/core/platform/sshclient"
	"github.com/shinerio/skillflow/core/platform/sshclient/sshtest"
	"github.com/shinerio/skillflow/core/platform/vault"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	remotehostrepo "github.com/shinerio/skillflow/core/remotehost/infra/repository"
	"github.com/shinerio/skillflow/core/shared/targetkey"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
	subagentapp "github.com/shinerio/skillflow/core/subagentcatalog/app"
	subagentrepo "github.com/shinerio/skillflow/core/subagentcatalog/infra/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type noopMemoryAgentGateway struct{}

func (noopMemoryAgentGateway) GetAgent(string) (memorygw.AgentMemoryConfig, bool, error) {
	return memorygw.AgentMemoryConfig{}, false, nil
}
func (noopMemoryAgentGateway) ListEnabledAgents() ([]memorygw.AgentMemoryConfig, error) {
	return nil, nil
}

func setupTestRemoteHost(t *testing.T) (context.Context, string, string, *remotehostapp.Service, string) {
	t.Helper()
	ctx := context.Background()
	remoteHome := t.TempDir()
	dataDir := t.TempDir()

	srv := sshtest.Start(t, remoteHome)
	vaultMgr := vault.NewManager(dataDir)
	require.NoError(t, vaultMgr.Initialize("master-pass-123"))

	store := remotehostrepo.NewStore(dataDir, dataDir, vaultMgr)
	rhSvc := remotehostapp.NewService(store, vaultMgr, sshclient.NewPool(time.Minute), eventbus.NewHub())
	rhSvc.SetKnownHostsPath(filepath.Join(t.TempDir(), "empty_known_hosts"))
	t.Cleanup(func() { rhSvc.Close() })

	claude := remotehostdomain.DefaultRemoteAgentProfile("claude-code", "linux", remoteHome)
	anti := remotehostdomain.DefaultRemoteAgentProfile("antigravity", "linux", remoteHome)

	saved, err := rhSvc.SaveHost(ctx, remotehostdomain.SaveRemoteHostCommand{
		Name:               "Test Linux",
		Enabled:            true,
		TrustedFingerprint: srv.Fingerprint,
		SSH: remotehostdomain.SSHConfig{
			Host:       srv.Host,
			Port:       srv.Port,
			User:       srv.User,
			AuthMethod: remotehostdomain.AuthVaultKey,
		},
		SecretUpdate: &remotehostdomain.SecretUpdate{
			PrivateKeyPEM: srv.ClientKeyPEM,
		},
		Agents: []remotehostdomain.RemoteAgentProfile{claude, anti},
	})
	require.NoError(t, err)
	_, err = rhSvc.Connect(ctx, saved.ID)
	require.NoError(t, err)

	return ctx, dataDir, remoteHome, rhSvc, saved.ID
}

func TestRemoteSkillsMemorySubagentsMCPEndToEnd(t *testing.T) {
	ctx, dataDir, remoteHome, rhSvc, hostID := setupTestRemoteHost(t)
	claudeKey := targetkey.Remote(hostID, "claude-code").Key()
	antiKey := targetkey.Remote(hostID, "antigravity").Key()

	// === 1. SKILLS ===
	skillSrc := filepath.Join(t.TempDir(), "demo-skill")
	require.NoError(t, os.MkdirAll(skillSrc, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(skillSrc, "SKILL.md"), []byte("---\nname: demo-skill\n---\nv1\n"), 0644))
	skill := &skilldomain.InstalledSkill{
		ID:          "sk-1",
		Name:        "demo-skill",
		Path:        skillSrc,
		ContentHash: "hash-v1",
	}

	skillOps := orchestration.NewRemoteSkillOps(rhSvc)
	res, err := skillOps.InstallSkill(ctx, skill, []*skilldomain.InstalledSkill{skill}, []string{claudeKey})
	require.NoError(t, err)
	require.Len(t, res.Results, 1)
	assert.Equal(t, "copy", string(res.Results[0].Mode))

	// Verify file exists on remote host and managed_state.json records ContentHash.
	remoteSkillMD := filepath.Join(remoteHome, ".claude", "skills", "demo-skill", "SKILL.md")
	gotMD, err := os.ReadFile(remoteSkillMD)
	require.NoError(t, err)
	assert.Contains(t, string(gotMD), "v1")

	// Update skill locally -> GetInstallStatus marks Outdated -> SyncOutdatedSkillsToHost updates remote.
	require.NoError(t, os.WriteFile(filepath.Join(skillSrc, "SKILL.md"), []byte("---\nname: demo-skill\n---\nv2\n"), 0644))
	skill.ContentHash = "hash-v2"
	statuses := skillOps.GetInstallStatus(skill, []*skilldomain.InstalledSkill{skill})
	require.NotEmpty(t, statuses)
	assert.True(t, statuses[0].Installed)
	assert.True(t, statuses[0].Outdated)

	syncResults, err := skillOps.SyncOutdatedSkillsToHost(ctx, hostID, []*skilldomain.InstalledSkill{skill})
	require.NoError(t, err)
	require.Len(t, syncResults, 1)
	assert.True(t, syncResults[0].OK)

	gotMD2, err := os.ReadFile(remoteSkillMD)
	require.NoError(t, err)
	assert.Contains(t, string(gotMD2), "v2")

	// ListAgentSkills and UninstallSkill
	listed, err := skillOps.ListAgentSkills(ctx, claudeKey, nil, 2)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "demo-skill", listed[0].Name)

	require.NoError(t, skillOps.UninstallSkill(ctx, skill, []string{claudeKey}))
	_, statErr := os.Stat(remoteSkillMD)
	assert.True(t, os.IsNotExist(statErr))

	// === 2. MEMORY ===
	// Pre-populate user hand-written content in remote CLAUDE.md to verify lossless merge.
	require.NoError(t, os.MkdirAll(filepath.Join(remoteHome, ".claude"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(remoteHome, ".claude", "CLAUDE.md"), []byte("# User Notes\nKeep me!\n"), 0644))

	memRepo := memoryrepo.NewFsStorage(dataDir)
	memSvc := memoryapp.NewMemoryService(memRepo)
	_, err = memSvc.SaveMainMemory("Global rule A")
	require.NoError(t, err)
	_, err = memSvc.CreateModule("coding", "Use Go idioms")
	require.NoError(t, err)

	pushSvc := memoryapp.NewPushService(memRepo, noopMemoryAgentGateway{}, func(agentType string) (memorygw.AgentMemoryPusher, bool) {
		switch agentType {
		case "antigravity":
			return memoryadapters.NewAntigravityAdapter(), true
		case "claude-code":
			return memoryadapters.NewClaudeCodeAdapter(), true
		default:
			return memoryadapters.NewCustomAdapter(), true
		}
	})

	memOps := orchestration.NewRemoteMemoryOps(rhSvc)
	require.NoError(t, memOps.PushToTarget(ctx, pushSvc, claudeKey, []string{"coding"}, memorydomain.PushModeMerge))
	require.NoError(t, memOps.PushToTarget(ctx, pushSvc, antiKey, []string{"coding"}, memorydomain.PushModeMerge))

	claudeMem, err := os.ReadFile(filepath.Join(remoteHome, ".claude", "CLAUDE.md"))
	require.NoError(t, err)
	assert.Contains(t, string(claudeMem), "Keep me!")
	assert.Contains(t, string(claudeMem), "Global rule A")

	antiRule, err := os.ReadFile(filepath.Join(remoteHome, ".gemini", "config", "rules", "sf-coding.md"))
	require.NoError(t, err)
	assert.Contains(t, string(antiRule), "trigger: always_on")

	memPreview, err := memOps.GetAgentMemoryPreview(ctx, claudeKey)
	require.NoError(t, err)
	assert.True(t, memPreview.MainExists)
	assert.Len(t, memPreview.Rules, 1)

	// === 3. SUBAGENTS ===
	subRepo := subagentrepo.NewFilesystemStorage(filepath.Join(dataDir, "subagents"))
	_, err = subRepo.Create("reviewer", "Default", "---\nname: Reviewer\ndescription: Reviews code\n---\nReview carefully.", "manual", "")
	require.NoError(t, err)
	subSvc := subagentapp.NewService(subRepo, nil)

	subOps := orchestration.NewRemoteSubagentOps(rhSvc)
	cnt, err := subOps.InstallSubagents(ctx, subSvc, []string{"reviewer"}, []string{claudeKey})
	require.NoError(t, err)
	assert.Equal(t, 1, cnt)

	subPreview, err := subOps.GetAgentPreview(ctx, subSvc, claudeKey)
	require.NoError(t, err)
	require.Len(t, subPreview.Subagents, 1)
	assert.Equal(t, "reviewer", subPreview.Subagents[0].Name)

	require.NoError(t, subOps.UninstallSubagents(ctx, []string{"reviewer"}, []string{claudeKey}))
	_, statErr = os.Stat(filepath.Join(remoteHome, ".claude", "agents", "reviewer.md"))
	assert.True(t, os.IsNotExist(statErr))

	// === 4. MCP ===
	// Pre-populate an unmanaged user MCP server on remote ~/.claude.json
	require.NoError(t, os.WriteFile(filepath.Join(remoteHome, ".claude.json"), []byte(`{"mcpServers":{"user-local":{"command":"echo","args":["hi"]}}}`), 0600))

	mcpBackupDir := filepath.Join(dataDir, "runtime", "mcp-backups")
	mcpSvc := mcpapp.NewService(mcprepo.NewFilesystemRepository(dataDir), mcpadapters.NewRegistry(), mcpBackupDir)
	_, err = mcpSvc.SaveServer(mcpapp.SaveServerCommand{
		Name:      "github",
		Enabled:   true,
		Transport: "stdio",
		Command:   "npx",
		Args:      []string{"-y", "@modelcontextprotocol/server-github"},
		EnvEntries: []mcpapp.KeyValueEntry{
			{Key: "GITHUB_TOKEN", Value: "ghp_test_token", Secret: true},
		},
	})
	require.NoError(t, err)

	mcpOps := orchestration.NewRemoteMCPOps(rhSvc, mcpBackupDir)
	pushResults, err := mcpOps.PushServers(ctx, mcpSvc, mcpapp.PushCommand{
		ServerNames: []string{"github"},
		AgentNames:  []string{claudeKey},
		Mode:        "merge",
	}, []string{claudeKey})
	require.NoError(t, err)
	require.Len(t, pushResults, 1)
	assert.True(t, pushResults[0].Success, "push err=%s", pushResults[0].Error)

	// Verify both unmanaged user-local and managed github exist on remote ~/.claude.json
	mcpPreview, err := mcpOps.GetAgentPreview(ctx, mcpSvc, claudeKey)
	require.NoError(t, err)
	assert.True(t, mcpPreview.FileExists)
	assert.Len(t, mcpPreview.Servers, 2)

	// Verify managed_state.json on remote host has zero plaintext secret leakage!
	stateBytes, err := os.ReadFile(filepath.Join(remoteHome, ".skillflow", "managed_state.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(stateBytes), "ghp_test_token")
	assert.Contains(t, string(stateBytes), `"github"`)

	// Remove github server remotely -> user-local remains intact!
	require.NoError(t, mcpOps.RemoveAgentServer(ctx, mcpSvc, claudeKey, "github"))
	mcpPreview2, err := mcpOps.GetAgentPreview(ctx, mcpSvc, claudeKey)
	require.NoError(t, err)
	require.Len(t, mcpPreview2.Servers, 1)
	assert.Equal(t, "user-local", mcpPreview2.Servers[0].Name)
}
