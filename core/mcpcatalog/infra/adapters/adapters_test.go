package adapters_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/mcpcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/shinerio/skillflow/core/mcpcatalog/infra/adapters"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sampleStdioServer(name string) domain.ResolvedMCPServer {
	return domain.ResolvedMCPServer{
		Name:      name,
		Transport: domain.TransportStdio,
		Command:   "npx",
		Args:      []string{"-y", "@modelcontextprotocol/server-github"},
		Env:       map[string]string{"GITHUB_PERSONAL_ACCESS_TOKEN": "ghp_test"},
	}
}

func sampleHTTPServer(name string) domain.ResolvedMCPServer {
	return domain.ResolvedMCPServer{
		Name:      name,
		Transport: domain.TransportHTTP,
		URL:       "https://mcp.example.com/mcp",
		Headers:   map[string]string{"Authorization": "Bearer secret"},
	}
}

func TestAllJSONDialectsPreserveHostFieldsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	backupDir := filepath.Join(dir, "backups")
	reg := adapters.NewRegistry()

	// 1. Claude Code (~/.claude.json with unrelated user state and manual MCP)
	claudePath := filepath.Join(dir, ".claude.json")
	require.NoError(t, os.WriteFile(claudePath, []byte(`{
  "numStartups": 42,
  "mcpServers": {
    "user-manual": {
      "type": "stdio",
      "command": "node",
      "args": ["manual.js"]
    },
    "conflict-srv": {
      "command": "echo"
    }
  }
}`), 0o600))

	claudeAdapter := reg.ForAgent("claude-code", false)
	res, err := claudeAdapter.ApplyServers(gateway.ApplyRequest{
		ConfigPath: claudePath,
		BackupDir:  backupDir,
		AgentName:  "claude-code",
		Operation:  gateway.ApplyOperationUpsert,
		Desired: []domain.ResolvedMCPServer{
			sampleStdioServer("github"),
			sampleHTTPServer("conflict-srv"),
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"conflict-srv"}, res.Conflicts)
	assert.Equal(t, []string{"github"}, res.ManagedServers)

	rawClaude, err := os.ReadFile(claudePath)
	require.NoError(t, err)
	var parsedClaude map[string]any
	require.NoError(t, json.Unmarshal(rawClaude, &parsedClaude))
	assert.Equal(t, float64(42), parsedClaude["numStartups"])

	obsClaude, err := claudeAdapter.ReadServers(claudePath)
	require.NoError(t, err)
	assert.Len(t, obsClaude, 3)

	// Reconcile pruning removes previously managed "github" when no longer desired, keeping "user-manual"
	res, err = claudeAdapter.ApplyServers(gateway.ApplyRequest{
		ConfigPath:  claudePath,
		BackupDir:   backupDir,
		AgentName:   "claude-code",
		Operation:   gateway.ApplyOperationReconcile,
		Desired:     nil,
		PrevManaged: []string{"github"},
	})
	require.NoError(t, err)
	assert.Empty(t, res.ManagedServers)
	obsClaude, err = claudeAdapter.ReadServers(claudePath)
	require.NoError(t, err)
	assert.Len(t, obsClaude, 2)

	// 2. OpenCode (~/.config/opencode/opencode.json with instructions array + command slice + environment key)
	openCodePath := filepath.Join(dir, "opencode.json")
	require.NoError(t, os.WriteFile(openCodePath, []byte(`{
  "$schema": "https://opencode.ai/config.json",
  "instructions": ["/Users/demo/.config/opencode/rules/*.md"]
}`), 0o600))
	ocAdapter := reg.ForAgent("opencode", false)
	_, err = ocAdapter.ApplyServers(gateway.ApplyRequest{
		ConfigPath: openCodePath,
		BackupDir:  backupDir,
		AgentName:  "opencode",
		Operation:  gateway.ApplyOperationUpsert,
		Desired:    []domain.ResolvedMCPServer{sampleStdioServer("github"), sampleHTTPServer("docs")},
	})
	require.NoError(t, err)

	rawOC, err := os.ReadFile(openCodePath)
	require.NoError(t, err)
	assert.Contains(t, string(rawOC), `"instructions"`)
	assert.Contains(t, string(rawOC), `"environment"`)

	obsOC, err := ocAdapter.ReadServers(openCodePath)
	require.NoError(t, err)
	require.Len(t, obsOC, 2)
	assert.Equal(t, "npx", obsOC[1].Command)
	assert.Equal(t, []string{"-y", "@modelcontextprotocol/server-github"}, obsOC[1].Args)
	assert.Equal(t, "ghp_test", obsOC[1].Env["GITHUB_PERSONAL_ACCESS_TOKEN"])

	// 3. OpenClaw (JSON5 with comments and trailing comma!)
	openClawPath := filepath.Join(dir, "openclaw.json")
	require.NoError(t, os.WriteFile(openClawPath, []byte(`{
  // OpenClaw JSON5 config
  "gateway": { "port": 18789, },
  "mcp": {
    "servers": {
      "local-tool": {
        "transport": "stdio",
        "command": "uvx",
        "args": ["mcp-git",],
      },
    },
  },
}`), 0o600))
	clawAdapter := reg.ForAgent("openclaw", false)
	_, err = clawAdapter.ApplyServers(gateway.ApplyRequest{
		ConfigPath: openClawPath,
		BackupDir:  backupDir,
		AgentName:  "openclaw",
		Operation:  gateway.ApplyOperationUpsert,
		Desired:    []domain.ResolvedMCPServer{sampleHTTPServer("docs")},
	})
	require.NoError(t, err)
	obsClaw, err := clawAdapter.ReadServers(openClawPath)
	require.NoError(t, err)
	assert.Len(t, obsClaw, 2)

	// 4. Antigravity & Copilot & Custom Agent
	agyPath := filepath.Join(dir, "mcp_config.json")
	agyRes, err := reg.ForAgent("antigravity", false).ApplyServers(gateway.ApplyRequest{
		ConfigPath: agyPath,
		BackupDir:  backupDir,
		AgentName:  "antigravity",
		Operation:  gateway.ApplyOperationUpsert,
		Desired: []domain.ResolvedMCPServer{{
			Name:      "legacy-sse",
			Transport: domain.TransportSSE,
			URL:       "https://example.com/sse",
		}},
	})
	require.NoError(t, err)
	assert.NotEmpty(t, agyRes.Warnings, "Antigravity must warn on legacy SSE transport")

	// Pi (~/.pi/agent/mcp.json with unrelated user state; Claude-shaped mcpServers)
	piPath := filepath.Join(dir, "pi-mcp.json")
	require.NoError(t, os.WriteFile(piPath, []byte(`{
  "theme": "dark",
  "mcpServers": {
    "user-manual": {
      "command": "node",
      "args": ["manual.js"]
    }
  }
}`), 0o600))
	piAdapter := reg.ForAgent("pi", false)
	piRes, err := piAdapter.ApplyServers(gateway.ApplyRequest{
		ConfigPath: piPath,
		BackupDir:  backupDir,
		AgentName:  "pi",
		Operation:  gateway.ApplyOperationUpsert,
		Desired: []domain.ResolvedMCPServer{
			sampleStdioServer("github"),
			sampleHTTPServer("remote"),
		},
	})
	require.NoError(t, err)
	assert.Empty(t, piRes.Warnings)
	rawPi, err := os.ReadFile(piPath)
	require.NoError(t, err)
	var parsedPi map[string]any
	require.NoError(t, json.Unmarshal(rawPi, &parsedPi))
	assert.Equal(t, "dark", parsedPi["theme"])
	obsPi, err := piAdapter.ReadServers(piPath)
	require.NoError(t, err)
	assert.Len(t, obsPi, 3)

	copilotPath := filepath.Join(dir, "copilot-mcp.json")
	_, err = reg.ForAgent("copilot", false).ApplyServers(gateway.ApplyRequest{
		ConfigPath: copilotPath,
		BackupDir:  backupDir,
		AgentName:  "copilot",
		Operation:  gateway.ApplyOperationUpsert,
		Desired:    []domain.ResolvedMCPServer{sampleStdioServer("github")},
	})
	require.NoError(t, err)
	rawCopilot, _ := os.ReadFile(copilotPath)
	assert.Contains(t, string(rawCopilot), `"tools"`)

	customPath := filepath.Join(dir, "cursor-mcp.json")
	_, err = reg.ForAgent("cursor", true).ApplyServers(gateway.ApplyRequest{
		ConfigPath: customPath,
		BackupDir:  backupDir,
		AgentName:  "cursor",
		Operation:  gateway.ApplyOperationUpsert,
		Desired:    []domain.ResolvedMCPServer{sampleStdioServer("github")},
	})
	require.NoError(t, err)
	obsCustom, err := reg.ForAgent("cursor", true).ReadServers(customPath)
	require.NoError(t, err)
	require.Len(t, obsCustom, 1)
}

func TestCodexTOMLAdapterPreservesCommentsSkillsConfigAndSubtables(t *testing.T) {
	dir := t.TempDir()
	backupDir := filepath.Join(dir, "backups")
	codexPath := filepath.Join(dir, "config.toml")

	initial := `# User Codex settings
model = "gpt-5-codex"

[[skills.config]]
path = "/Users/demo/.agents/skills/legacy"
enabled = false

[mcp_servers.manual-db]
command = "uvx"
args = [
  "mcp-postgres",
  "--readonly"
]

[mcp_servers.manual-db.env]
PGHOST = "127.0.0.1"
`
	require.NoError(t, os.WriteFile(codexPath, []byte(initial), 0o600))

	adapter := adapters.NewCodexTOMLAdapter()
	obs, err := adapter.ReadServers(codexPath)
	require.NoError(t, err)
	require.Len(t, obs, 1)
	assert.Equal(t, "manual-db", obs[0].Name)
	assert.Equal(t, []string{"mcp-postgres", "--readonly"}, obs[0].Args)
	assert.Equal(t, "127.0.0.1", obs[0].Env["PGHOST"])

	// Upsert stdio + dotted name HTTP server
	res, err := adapter.ApplyServers(gateway.ApplyRequest{
		ConfigPath: codexPath,
		BackupDir:  backupDir,
		AgentName:  "codex",
		Operation:  gateway.ApplyOperationUpsert,
		Desired: []domain.ResolvedMCPServer{
			sampleStdioServer("github"),
			sampleHTTPServer("corp.docs"),
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"corp.docs", "github"}, res.ManagedServers)

	updatedBytes, err := os.ReadFile(codexPath)
	require.NoError(t, err)
	updatedText := string(updatedBytes)
	assert.Contains(t, updatedText, "# User Codex settings")
	assert.Contains(t, updatedText, "[[skills.config]]")
	assert.Contains(t, updatedText, `[mcp_servers.manual-db]`)
	assert.Contains(t, updatedText, `[mcp_servers."corp.docs"]`)

	obsAfter, err := adapter.ReadServers(codexPath)
	require.NoError(t, err)
	assert.Len(t, obsAfter, 3)

	// Remove dotted server
	removed, err := adapter.RemoveServer(codexPath, backupDir, "codex", "corp.docs")
	require.NoError(t, err)
	assert.True(t, removed)
	obsAfterRemove, err := adapter.ReadServers(codexPath)
	require.NoError(t, err)
	assert.Len(t, obsAfterRemove, 2)
}

func TestAdaptersRefuseToOverwriteCorruptedFiles(t *testing.T) {
	dir := t.TempDir()
	badJSON := filepath.Join(dir, "broken.json")
	require.NoError(t, os.WriteFile(badJSON, []byte(`{"mcpServers": { broken`), 0o600))

	_, err := adapters.NewClaudeAdapter().ApplyServers(gateway.ApplyRequest{
		ConfigPath: badJSON,
		AgentName:  "claude-code",
		Operation:  gateway.ApplyOperationUpsert,
		Desired:    []domain.ResolvedMCPServer{sampleStdioServer("github")},
	})
	require.Error(t, err)

	badTOML := filepath.Join(dir, "broken.toml")
	require.NoError(t, os.WriteFile(badTOML, []byte("[mcp_servers.unclosed\ncommand = \"npx\""), 0o600))
	_, err = adapters.NewCodexTOMLAdapter().ApplyServers(gateway.ApplyRequest{
		ConfigPath: badTOML,
		AgentName:  "codex",
		Operation:  gateway.ApplyOperationUpsert,
		Desired:    []domain.ResolvedMCPServer{sampleStdioServer("github")},
	})
	require.Error(t, err)
}

func TestPiAdapterWarnsOnLegacySSETransport(t *testing.T) {
	dir := t.TempDir()
	piPath := filepath.Join(dir, "mcp.json")
	res, err := adapters.NewRegistry().ForAgent("pi", false).ApplyServers(gateway.ApplyRequest{
		ConfigPath: piPath,
		BackupDir:  filepath.Join(dir, "backups"),
		AgentName:  "pi",
		Operation:  gateway.ApplyOperationUpsert,
		Desired: []domain.ResolvedMCPServer{{
			Name:      "legacy-sse",
			Transport: domain.TransportSSE,
			URL:       "https://example.com/sse",
		}},
	})
	require.NoError(t, err)
	assert.NotEmpty(t, res.Warnings, "pi must warn on legacy SSE transport")
}

func TestDeepSeekHarnessFallsBackToStandardJSONAdapter(t *testing.T) {
	dir := t.TempDir()
	reg := adapters.NewRegistry()
	dshPath := filepath.Join(dir, "mcp.json")
	_, err := reg.ForAgent("deepseek-harness", false).ApplyServers(gateway.ApplyRequest{
		ConfigPath: dshPath,
		BackupDir:  filepath.Join(dir, "backups"),
		AgentName:  "deepseek-harness",
		Operation:  gateway.ApplyOperationUpsert,
		Desired:    []domain.ResolvedMCPServer{sampleStdioServer("github")},
	})
	require.NoError(t, err)
	obs, err := reg.ForAgent("deepseek-harness", false).ReadServers(dshPath)
	require.NoError(t, err)
	require.Len(t, obs, 1)
	assert.Equal(t, "github", obs[0].Name)
}
