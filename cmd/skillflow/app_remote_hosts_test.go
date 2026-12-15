package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/shinerio/skillflow/core/config"
	mcpapp "github.com/shinerio/skillflow/core/mcpcatalog/app"
	memoryapp "github.com/shinerio/skillflow/core/memorycatalog/app"
	memorygw "github.com/shinerio/skillflow/core/memorycatalog/app/port/gateway"
	memoryadapters "github.com/shinerio/skillflow/core/memorycatalog/infra/adapters"
	memorygateway "github.com/shinerio/skillflow/core/memorycatalog/infra/gateway"
	memoryrepo "github.com/shinerio/skillflow/core/memorycatalog/infra/repository"
	"github.com/shinerio/skillflow/core/platform/sshclient/sshtest"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
	skillcatalogapp "github.com/shinerio/skillflow/core/skillcatalog/app"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
	skillrepo "github.com/shinerio/skillflow/core/skillcatalog/infra/repository"
	subagentrepo "github.com/shinerio/skillflow/core/subagentcatalog/infra/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppRemoteHostFullStackEndToEnd(t *testing.T) {
	dataDir := t.TempDir()
	remoteHome := t.TempDir()

	// Seed remote directories for claude-code and an Orca bot.
	require.NoError(t, os.MkdirAll(filepath.Join(remoteHome, ".claude", "skills"), 0755))
	remoteBotDir := filepath.Join(remoteHome, ".orca", "bots", "remote-bot")
	require.NoError(t, os.MkdirAll(filepath.Join(remoteBotDir, ".orca"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(remoteBotDir, "bot.json"), []byte(`{"name":"Remote Bot","slug":"remote-bot"}`), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(remoteBotDir, "SOUL.md"), []byte("Remote soul v1"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(remoteBotDir, ".orca", "bot-tools.json"), []byte(`{"token":"secret-xyz"}`), 0600))

	srv := sshtest.Start(t, remoteHome)

	app := NewApp()
	app.config = config.NewService(dataDir)
	_, err := app.config.Load()
	require.NoError(t, err)
	app.storage = skillcatalogapp.NewService(skillrepo.NewFilesystemStorage(filepath.Join(dataDir, "skills")))
	memStore := memoryrepo.NewFsStorage(dataDir)
	app.memoryService = memoryapp.NewMemoryService(memStore)
	app.memoryPushService = memoryapp.NewPushService(memStore, memorygateway.NewAgentConfigGateway(func() []agentdomain.AgentProfile {
		c, _ := app.config.Load()
		return c.Agents
	}), func(agentType string) (memorygw.AgentMemoryPusher, bool) {
		switch agentType {
		case "antigravity":
			return memoryadapters.NewAntigravityAdapter(), true
		case "claude-code":
			return memoryadapters.NewClaudeCodeAdapter(), true
		default:
			return memoryadapters.NewCustomAdapter(), true
		}
	})
	t.Cleanup(func() { app.closeRemoteHosts() })

	// 1. Initialize Vault and configure test known_hosts path
	_, err = app.InitializeVault("master-secret-99")
	require.NoError(t, err)
	app.ensureRemoteHosts().SetKnownHostsPath(filepath.Join(t.TempDir(), "empty_known_hosts"))

	// 2. Test connection -> TOFU -> Trust -> Save -> Connect -> Probe
	test1 := app.TestRemoteHostConnection(remotehostdomain.TestHostConnectionCommand{
		SSH: remotehostdomain.SSHConfig{
			Host:       srv.Host,
			Port:       srv.Port,
			User:       srv.User,
			AuthMethod: remotehostdomain.AuthVaultKey,
		},
		SecretUpdate: &remotehostdomain.SecretUpdate{PrivateKeyPEM: srv.ClientKeyPEM},
	})
	assert.False(t, test1.OK)
	assert.True(t, test1.NeedsHostKeyTrust)

	saved, err := app.SaveRemoteHost(remotehostdomain.SaveRemoteHostCommand{
		Name:               "E2E Box",
		Enabled:            true,
		TrustedFingerprint: test1.Fingerprint,
		SSH: remotehostdomain.SSHConfig{
			Host:       srv.Host,
			Port:       srv.Port,
			User:       srv.User,
			AuthMethod: remotehostdomain.AuthVaultKey,
		},
		SecretUpdate: &remotehostdomain.SecretUpdate{PrivateKeyPEM: srv.ClientKeyPEM},
	})
	require.NoError(t, err)

	connected, err := app.ConnectRemoteHost(saved.ID)
	require.NoError(t, err)
	assert.Equal(t, remotehostdomain.StateConnected, connected.State)

	discovered, err := app.ProbeRemoteHostAgents(saved.ID)
	require.NoError(t, err)
	var claudeProfile remotehostdomain.RemoteAgentProfile
	for _, d := range discovered {
		if d.Kind == "claude-code" {
			assert.True(t, d.ExistsOnHost)
			claudeProfile = remotehostdomain.RemoteAgentProfile{
				Name:          d.Name,
				Kind:          d.Kind,
				ScanDirs:      d.ScanDirs,
				PushDir:       d.PushDir,
				MemoryPath:    d.MemoryPath,
				RulesDir:      d.RulesDir,
				AgentsDir:     d.AgentsDir,
				MCPConfigPath: d.MCPConfigPath,
				Enabled:       true,
			}
		}
	}
	_, err = app.SaveRemoteHostAgents(saved.ID, []remotehostdomain.RemoteAgentProfile{claudeProfile})
	require.NoError(t, err)

	remoteClaudeKey := targetkey.Remote(saved.ID, "claude-code").Key()

	// 3. Skill install + list + read + uninstall on remote host
	localSkillSrc := filepath.Join(t.TempDir(), "remote-test-skill")
	require.NoError(t, os.MkdirAll(localSkillSrc, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(localSkillSrc, "SKILL.md"), []byte("---\nname: remote-test-skill\n---\nHello"), 0644))
	sk, err := app.storage.Import(localSkillSrc, "Default", skilldomain.SourceManual, "", "")
	require.NoError(t, err)

	targets, err := app.ListSkillInstallTargets()
	require.NoError(t, err)
	hasRemoteTarget := false
	for _, tg := range targets {
		if tg.AgentName == remoteClaudeKey {
			hasRemoteTarget = true
			assert.False(t, tg.IsLocal)
			assert.False(t, tg.SupportsSymlink)
		}
	}
	assert.True(t, hasRemoteTarget)

	installRes, err := app.InstallSkillToAgents(sk.ID, []string{remoteClaudeKey})
	require.NoError(t, err)
	require.Len(t, installRes.Results, 1)

	agentSkills, err := app.ListAgentSkills(remoteClaudeKey)
	require.NoError(t, err)
	require.Len(t, agentSkills, 1)

	skillContent, err := app.ReadAgentSkillFile(remoteClaudeKey, agentSkills[0].Path)
	require.NoError(t, err)
	assert.Contains(t, skillContent, "Hello")

	// 4. Memory push + preview on remote host
	_, err = app.SaveMainMemory("Remote Main Memory")
	require.NoError(t, err)
	_, err = app.CreateModuleMemory("style", "Keep it simple")
	require.NoError(t, err)
	memResults, err := app.PushSelectedMemory([]string{remoteClaudeKey}, []string{"style"}, "merge")
	require.NoError(t, err)
	require.Len(t, memResults, 1)
	assert.True(t, memResults[0].Success)

	memPreview, err := app.GetAgentMemoryPreview(remoteClaudeKey)
	require.NoError(t, err)
	assert.True(t, memPreview.MainExists)
	assert.Contains(t, memPreview.MainContent, "Remote Main Memory")

	// 5. Subagent install + preview on remote host
	subStore := subagentrepo.NewFilesystemStorage(filepath.Join(dataDir, "subagents"))
	_, err = subStore.Create("architect", "Default", "---\nname: Architect\ndescription: Designs systems\n---\nBody", "manual", "")
	require.NoError(t, err)
	subCount, err := app.InstallSubagentsToAgents([]string{"architect"}, []string{remoteClaudeKey})
	require.NoError(t, err)
	assert.Equal(t, 1, subCount)

	subPreview, err := app.GetAgentSubagentsPreview(remoteClaudeKey)
	require.NoError(t, err)
	require.Len(t, subPreview.Subagents, 1)

	// 6. MCP push + preview on remote host
	_, err = app.SaveMCPServer(mcpapp.SaveServerCommand{
		Name:      "fetch",
		Enabled:   true,
		Transport: "stdio",
		Command:   "uvx",
		Args:      []string{"mcp-server-fetch"},
	})
	require.NoError(t, err)
	mcpRes, err := app.PushMCPServers(mcpapp.PushCommand{
		ServerNames: []string{"fetch"},
		AgentNames:  []string{remoteClaudeKey},
		Mode:        "merge",
	})
	require.NoError(t, err)
	require.Len(t, mcpRes, 1)
	assert.True(t, mcpRes[0].Success)

	mcpPreview, err := app.GetAgentMCPPreview(remoteClaudeKey)
	require.NoError(t, err)
	require.Len(t, mcpPreview.Servers, 1)
	assert.Equal(t, "fetch", mcpPreview.Servers[0].Name)

	// 7. Remote Persona discover + adopt + list + sync
	remotePersonas, err := app.DiscoverPersonasOnHost(saved.ID)
	require.NoError(t, err)
	require.Len(t, remotePersonas, 1)

	adopted, err := app.AdoptPersonaOnHost(AdoptPersonaOnHostCommand{
		HostID:     saved.ID,
		Platform:   remotePersonas[0].Platform,
		TargetPath: remotePersonas[0].LocalPath,
		Name:       remotePersonas[0].Name,
		Slug:       remotePersonas[0].Slug,
	})
	require.NoError(t, err)
	assert.True(t, adopted.Persona.Bound)
	assert.NotEmpty(t, adopted.Persona.HostBindings)

	allPersonas, err := app.ListPersonas()
	require.NoError(t, err)
	require.Len(t, allPersonas, 1)
	require.Len(t, allPersonas[0].HostBindings, 1)
	assert.Equal(t, saved.ID, allPersonas[0].HostBindings[0].HostID)

	// 8. Local vs Remote strict isolation & auto-sync verification with same agent name ("claude-code")
	localClaudeRoot := filepath.Join(t.TempDir(), "local-claude")
	localSkillsDir := filepath.Join(localClaudeRoot, "skills")
	localMemoryFile := filepath.Join(localClaudeRoot, "CLAUDE.md")
	localRulesDir := filepath.Join(localClaudeRoot, "rules")
	localMCPFile := filepath.Join(localClaudeRoot, "claude.json")
	require.NoError(t, os.MkdirAll(localSkillsDir, 0755))

	cfg, err := app.config.Load()
	require.NoError(t, err)
	cfg.Agents = []agentdomain.AgentProfile{
		{
			Name:          "claude-code",
			ScanDirs:      []string{localSkillsDir},
			PushDir:       localSkillsDir,
			MemoryPath:    localMemoryFile,
			RulesDir:      localRulesDir,
			MCPConfigPath: localMCPFile,
			Enabled:       true,
		},
	}
	require.NoError(t, app.config.Save(cfg))

	// ListSkillInstallTargets must distinguish local vs remote even with identical agentName "claude-code".
	targets, err = app.ListSkillInstallTargets()
	require.NoError(t, err)
	var foundLocalSkillTarget, foundRemoteSkillTarget bool
	for _, tg := range targets {
		if tg.IsLocal && tg.AgentName == "claude-code" {
			foundLocalSkillTarget = true
		}
		if !tg.IsLocal && tg.AgentName == remoteClaudeKey && tg.HostID == saved.ID {
			foundRemoteSkillTarget = true
		}
	}
	assert.True(t, foundLocalSkillTarget, "local claude-code target must be present with IsLocal=true")
	assert.True(t, foundRemoteSkillTarget, "remote claude-code target must be present with IsLocal=false")

	// Remote install must NOT have touched local claude-code skills directory.
	_, err = os.Stat(filepath.Join(localSkillsDir, "remote-test-skill"))
	assert.True(t, os.IsNotExist(err), "installing to remote claude-code must not touch local claude-code")

	// Installing to local claude-code keeps both local and remote distinct in ListSkills (and no duplicates on repeated calls).
	_, err = app.InstallSkillToAgents(sk.ID, []string{"claude-code"})
	require.NoError(t, err)
	listed1, err := app.ListSkills()
	require.NoError(t, err)
	listed2, err := app.ListSkills()
	require.NoError(t, err)
	require.Len(t, listed1, 1)
	require.Len(t, listed2, 1)
	assert.Equal(t, []string{"claude-code", remoteClaudeKey}, listed1[0].InstalledAgents)
	assert.Equal(t, listed1[0].InstalledAgents, listed2[0].InstalledAgents, "repeated ListSkills calls must not duplicate remote agents")

	// Remote-only Memory AutoPush must still sync when NO local agent has AutoPush enabled.
	require.NoError(t, app.SaveMemoryPushConfig(remoteClaudeKey, "merge", true))
	_, err = app.SaveMainMemory("Updated Remote AutoPush Memory")
	require.NoError(t, err)
	memPreviewAfter, err := app.GetAgentMemoryPreview(remoteClaudeKey)
	require.NoError(t, err)
	assert.Contains(t, memPreviewAfter.MainContent, "Updated Remote AutoPush Memory")
	_, localMemErr := os.Stat(localMemoryFile)
	assert.True(t, os.IsNotExist(localMemErr), "remote-only memory autoPush must not write local CLAUDE.md")

	// Remote-only MCP AutoPush must still sync when NO local agent has AutoPush enabled,
	// and ListMCPPushTargets must cleanly separate local vs remote claude-code.
	require.NoError(t, app.SaveMCPPushConfig(remoteClaudeKey, "merge", true))
	savedMCP, err := app.SaveMCPServer(mcpapp.SaveServerCommand{
		Name:      "auto-remote-srv",
		Enabled:   true,
		Transport: "stdio",
		Command:   "npx",
		Args:      []string{"-y", "demo-mcp"},
	})
	require.NoError(t, err)
	assert.Contains(t, savedMCP.PushedAgents, remoteClaudeKey)
	assert.NotContains(t, savedMCP.PushedAgents, "claude-code")
	_, localMCPErr := os.Stat(localMCPFile)
	assert.True(t, os.IsNotExist(localMCPErr), "remote-only MCP autoPush must not write local MCP config")

	mcpTargets, err := app.ListMCPPushTargets()
	require.NoError(t, err)
	var foundLocalMCP, foundRemoteMCP bool
	for _, mt := range mcpTargets {
		if mt.IsLocal && mt.AgentName == "claude-code" {
			foundLocalMCP = true
		}
		if !mt.IsLocal && mt.AgentName == remoteClaudeKey && mt.HostID == saved.ID {
			foundRemoteMCP = true
		}
	}
	assert.True(t, foundLocalMCP)
	assert.True(t, foundRemoteMCP)

	// Deleting the library skill cleans up orphaned remote managed_state record on connected host
	// while preserving the remote copy directory.
	require.NoError(t, app.DeleteSkills([]string{sk.ID}))
	remoteStateAfterDel, err := app.ensureRemoteHosts().LoadManagedState(context.Background(), saved.ID)
	require.NoError(t, err)
	_, stillTracked := remoteStateAfterDel.SkillInstalls[sk.ID]
	assert.False(t, stillTracked, "deleted skill ID should be removed from connected remote managed_state.json")
	_, remoteCopyErr := os.Stat(filepath.Join(remoteHome, ".claude", "skills", "remote-test-skill", "SKILL.md"))
	assert.NoError(t, remoteCopyErr, "remote copy files should be preserved on library delete")

	// Deleting persona with deleteMirror=true cleans up remote PersonaBindings from hosts.json.
	require.NoError(t, app.DeletePersona(adopted.Persona.ID, true, false))
	hostDetailAfterDel, err := app.GetRemoteHostDetail(saved.ID)
	require.NoError(t, err)
	assert.Empty(t, hostDetailAfterDel.PersonaBindings)
}
