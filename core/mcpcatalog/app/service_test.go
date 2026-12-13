package app_test

import (
	"os"
	"path/filepath"
	"testing"

	mcpapp "github.com/shinerio/skillflow/core/mcpcatalog/app"
	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/shinerio/skillflow/core/mcpcatalog/infra/adapters"
	"github.com/shinerio/skillflow/core/mcpcatalog/infra/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestMCPService(t *testing.T) (*mcpapp.Service, string, []mcpapp.AgentTarget) {
	t.Helper()
	dataDir := t.TempDir()
	agentDir := t.TempDir()
	svc := mcpapp.NewService(
		repository.NewFilesystemRepository(dataDir),
		adapters.NewRegistry(),
		filepath.Join(dataDir, "runtime", "mcp-backups"),
	)
	targets := []mcpapp.AgentTarget{
		{Name: "claude-code", MCPConfigPath: filepath.Join(agentDir, ".claude.json"), Enabled: true},
		{Name: "antigravity", MCPConfigPath: filepath.Join(agentDir, "mcp_config.json"), Enabled: true},
		{Name: "codex", MCPConfigPath: filepath.Join(agentDir, "config.toml"), Enabled: true},
		{Name: "opencode", MCPConfigPath: filepath.Join(agentDir, "opencode.json"), Enabled: true},
		{Name: "copilot", MCPConfigPath: filepath.Join(agentDir, "mcp-config.json"), Enabled: true},
		{Name: "openclaw", MCPConfigPath: filepath.Join(agentDir, "openclaw.json"), Enabled: true},
		{Name: "cursor", MCPConfigPath: filepath.Join(agentDir, "cursor-mcp.json"), Enabled: true, Custom: true},
	}
	return svc, dataDir, targets
}

func TestSecretGateBlocksManualPushUntilLocalSecretConfigured(t *testing.T) {
	svc, dataDir, targets := newTestMCPService(t)

	// Save server with required secret env key, but empty value (simulating cloud-synced structure)
	summary, err := svc.SaveServer(mcpapp.SaveServerCommand{
		Name:      "github",
		Enabled:   true,
		Transport: "stdio",
		Command:   "npx",
		Args:      []string{"-y", "@modelcontextprotocol/server-github"},
		EnvEntries: []mcpapp.KeyValueEntry{
			{Key: "GITHUB_PERSONAL_ACCESS_TOKEN", Value: "", Secret: true},
		},
	})
	require.NoError(t, err)
	assert.False(t, summary.ReadyToPush)
	require.Len(t, summary.MissingSecrets, 1)

	// 1. PreviewPush must fail with MissingSecretsError
	_, err = svc.PreviewPush(mcpapp.PushCommand{
		ServerNames: []string{"github"},
		AgentNames:  []string{"claude-code", "codex"},
		Mode:        "merge",
	}, targets)
	var missingErr *domain.MissingSecretsError
	require.ErrorAs(t, err, &missingErr)

	// 2. PushServers must fail with MissingSecretsError and MUST NOT create target files
	_, err = svc.PushServers(mcpapp.PushCommand{
		ServerNames: []string{"github"},
		AgentNames:  []string{"claude-code", "codex"},
		Mode:        "merge",
	}, targets)
	require.ErrorAs(t, err, &missingErr)
	_, statErr := os.Stat(targets[0].MCPConfigPath)
	assert.True(t, os.IsNotExist(statErr))

	// 3. Auto-sync must skip unready server and show pendingSecrets
	require.NoError(t, svc.SavePushConfig("claude-code", "merge", true, targets))
	statuses, err := svc.ListTargetStatuses(targets)
	require.NoError(t, err)
	assert.Equal(t, string(domain.SyncStatusPendingSecrets), statuses[0].Status)

	// 4. Configure local secret -> verify servers.json stays secret-free and push to ALL 7 targets succeeds!
	summary, err = svc.SaveServer(mcpapp.SaveServerCommand{
		OriginalName: "github",
		Name:         "github",
		Enabled:      true,
		Transport:    "stdio",
		Command:      "npx",
		Args:         []string{"-y", "@modelcontextprotocol/server-github"},
		EnvEntries: []mcpapp.KeyValueEntry{
			{Key: "GITHUB_PERSONAL_ACCESS_TOKEN", Value: "ghp_live_secret_999", Secret: true},
		},
	})
	require.NoError(t, err)
	assert.True(t, summary.ReadyToPush)

	rawSynced, err := os.ReadFile(filepath.Join(dataDir, "mcp", "servers.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(rawSynced), "ghp_live_secret_999")

	allNames := make([]string, 0, len(targets))
	for _, tgt := range targets {
		allNames = append(allNames, tgt.Name)
	}
	results, err := svc.PushServers(mcpapp.PushCommand{
		ServerNames: []string{"github"},
		AgentNames:  allNames,
		Mode:        "merge",
	}, targets)
	require.NoError(t, err)
	require.Len(t, results, 7)
	for _, r := range results {
		assert.True(t, r.Success, "agent %s failed: %s", r.AgentName, r.Error)
	}

	listed, err := svc.ListServers(targets)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Len(t, listed[0].PushedAgents, 7)
}

func TestReverseScanAndImportFromAgentRoutesSecretsToLocalAndDistributes(t *testing.T) {
	svc, dataDir, targets := newTestMCPService(t)

	// Seed an existing unmanaged MCP in Claude Code with a real secret token
	require.NoError(t, os.WriteFile(targets[0].MCPConfigPath, []byte(`{
  "mcpServers": {
    "linear": {
      "type": "http",
      "url": "https://mcp.linear.app/mcp",
      "headers": {
        "Authorization": "Bearer lin_api_secret_xyz",
        "X-Region": "us"
      }
    }
  }
}`), 0o600))

	scanned, err := svc.ScanAllAgents(targets)
	require.NoError(t, err)
	require.Len(t, scanned, 1)
	assert.Equal(t, "claude-code", scanned[0].AgentName)
	assert.Equal(t, "linear", scanned[0].Name)
	assert.False(t, scanned[0].Managed)

	// Import into library and adopt as managed on claude-code
	impRes, err := svc.ImportFromAgents(mcpapp.ImportFromAgentCommand{
		Items: []mcpapp.ImportFromAgentItem{{
			AgentName:        "claude-code",
			ServerName:       "linear",
			SecretHeaderKeys: []string{"Authorization"},
			AdoptAsManaged:   true,
		}},
	}, targets)
	require.NoError(t, err)
	assert.Equal(t, 1, impRes.Imported)

	// Synced servers.json must NOT contain lin_api_secret_xyz, yet server is ReadyToPush!
	rawSynced, err := os.ReadFile(filepath.Join(dataDir, "mcp", "servers.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(rawSynced), "lin_api_secret_xyz")

	servers, err := svc.ListServers(targets)
	require.NoError(t, err)
	require.Len(t, servers, 1)
	assert.True(t, servers[0].ReadyToPush)

	// Single-card distribute to claude-code + codex + opencode, then uncheck opencode
	_, conflicts, err := svc.UpdateServerAgents("linear", []string{"claude-code", "codex", "opencode"}, false, targets)
	require.NoError(t, err)
	assert.Empty(t, conflicts)

	codexPreview, err := svc.GetAgentPreview(targets[2])
	require.NoError(t, err)
	require.Len(t, codexPreview.Servers, 1)
	assert.True(t, codexPreview.Servers[0].Managed)
	assert.True(t, codexPreview.Servers[0].InLibrary)

	// Uncheck opencode
	_, _, err = svc.UpdateServerAgents("linear", []string{"claude-code", "codex"}, false, targets)
	require.NoError(t, err)
	ocPreview, err := svc.GetAgentPreview(targets[3])
	require.NoError(t, err)
	assert.Empty(t, ocPreview.Servers)
}

func TestImportParsedCandidatesSavesToLibraryOnlyWithoutPushingToAgents(t *testing.T) {
	svc, _, targets := newTestMCPService(t)

	parsed, err := domain.ParseJSONSnippet(`{
  "mcpServers": {
    "memory": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-memory"]
    },
    "github": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {
        "GITHUB_TOKEN": "<YOUR_TOKEN>"
      }
    }
  }
}`)
	require.NoError(t, err)

	res, err := svc.ImportParsedCandidates(parsed, false)
	require.NoError(t, err)
	assert.Equal(t, 2, res.Imported)
	assert.Equal(t, 0, res.Skipped)

	// Re-importing without overwrite skips existing
	res2, err := svc.ImportParsedCandidates(parsed, false)
	require.NoError(t, err)
	assert.Equal(t, 0, res2.Imported)
	assert.Equal(t, 2, res2.Skipped)

	// Re-importing with overwrite updates existing
	res3, err := svc.ImportParsedCandidates(parsed, true)
	require.NoError(t, err)
	assert.Equal(t, 2, res3.Imported)
	assert.Equal(t, 0, res3.Skipped)

	// Verify no agent config files were written
	for _, tgt := range targets {
		_, statErr := os.Stat(tgt.MCPConfigPath)
		assert.True(t, os.IsNotExist(statErr), "agent config %s should not be touched by library import", tgt.Name)
	}
}

func TestManualAndIdleTargetStatusesAndReconcileManagedAgent(t *testing.T) {
	svc, _, targets := newTestMCPService(t)

	_, err := svc.SaveServer(mcpapp.SaveServerCommand{
		Name:      "alpha",
		Enabled:   true,
		Transport: "stdio",
		Command:   "npx",
		Args:      []string{"-y", "alpha"},
	})
	require.NoError(t, err)
	_, err = svc.SaveServer(mcpapp.SaveServerCommand{
		Name:      "beta",
		Enabled:   true,
		Transport: "stdio",
		Command:   "npx",
		Args:      []string{"-y", "beta"},
	})
	require.NoError(t, err)

	// Manually distribute only "alpha" to codex (codex has autoPush=false)
	_, err = svc.PushServers(mcpapp.PushCommand{
		ServerNames: []string{"alpha"},
		AgentNames:  []string{"codex"},
		Mode:        "merge",
	}, targets)
	require.NoError(t, err)

	// Modifying unrelated "beta" must keep codex in "manual" (not "pendingPush")
	_, err = svc.SaveServer(mcpapp.SaveServerCommand{
		OriginalName: "beta",
		Name:         "beta",
		Enabled:      true,
		Transport:    "stdio",
		Command:      "uvx",
		Args:         []string{"beta"},
	})
	require.NoError(t, err)

	statuses, err := svc.ListTargetStatuses(targets)
	require.NoError(t, err)
	statusByAgent := make(map[string]*mcpapp.TargetStatusView, len(statuses))
	for _, st := range statuses {
		statusByAgent[st.AgentName] = st
	}
	assert.Equal(t, string(domain.SyncStatusManual), statusByAgent["codex"].Status)
	assert.Equal(t, 1, statusByAgent["codex"].ManagedCount)
	assert.Equal(t, string(domain.SyncStatusNeverPushed), statusByAgent["claude-code"].Status)

	// Disabling "alpha" marks manual codex as pendingPush (needs sync to remove alpha)
	_, err = svc.SetServerEnabled("alpha", false)
	require.NoError(t, err)

	statuses, err = svc.ListTargetStatuses(targets)
	require.NoError(t, err)
	for _, st := range statuses {
		statusByAgent[st.AgentName] = st
	}
	assert.Equal(t, string(domain.SyncStatusPendingPush), statusByAgent["codex"].Status)

	// ReconcileManagedAgent removes disabled "alpha" from codex without touching other servers
	res, err := svc.ReconcileManagedAgent("codex", targets)
	require.NoError(t, err)
	assert.True(t, res.Success)

	statuses, err = svc.ListTargetStatuses(targets)
	require.NoError(t, err)
	for _, st := range statuses {
		statusByAgent[st.AgentName] = st
	}
	assert.Equal(t, string(domain.SyncStatusNeverPushed), statusByAgent["codex"].Status)
	assert.Equal(t, 0, statusByAgent["codex"].ManagedCount)

	// Enabling auto-sync on claude-code when all servers are disabled reports "idle", not "synced"
	_, err = svc.SetServerEnabled("beta", false)
	require.NoError(t, err)
	require.NoError(t, svc.SavePushConfig("claude-code", "merge", true, targets))
	statuses, err = svc.ListTargetStatuses(targets)
	require.NoError(t, err)
	for _, st := range statuses {
		statusByAgent[st.AgentName] = st
	}
	assert.Equal(t, string(domain.SyncStatusIdle), statusByAgent["claude-code"].Status)
}
