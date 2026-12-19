package discovery

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeRepoFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestScanRepoDiscoversJSONConfigsAndReadmeBlocks(t *testing.T) {
	root := t.TempDir()

	// 1. Root .mcp.json (hidden file allowed)
	writeRepoFile(t, filepath.Join(root, ".mcp.json"), `{
  "mcpServers": {
    "github": {
      "description": "GitHub MCP server",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {
        "GITHUB_PERSONAL_ACCESS_TOKEN": "<YOUR_TOKEN>",
        "GITHUB_HOST": "https://api.github.com"
      }
    }
  }
}`)

	// 2. Subfolder README.md + package.json (like modelcontextprotocol/servers)
	writeRepoFile(t, filepath.Join(root, "src", "memory", "package.json"), `{
  "name": "@modelcontextprotocol/server-memory",
  "description": "Knowledge graph memory server",
  "repository": {
    "type": "git",
    "url": "https://github.com/modelcontextprotocol/servers"
  },
  "bugs": {
    "url": "https://github.com/modelcontextprotocol/servers/issues"
  }
}`)
	writeRepoFile(t, filepath.Join(root, "src", "memory", "README.md"), "# Memory Server\n\n```json\n{\n  \"mcpServers\": {\n    \"memory\": {\n      \"command\": \"npx\",\n      \"args\": [\"-y\", \"@modelcontextprotocol/server-memory\"]\n    }\n  }\n}\n```\n\nRandom JSON example that should be ignored:\n```json\n{\n  \"hello\": \"world\",\n  \"count\": 3\n}\n```\n")

	// 3. Dedicated mcp-configs folder with HTTP server
	writeRepoFile(t, filepath.Join(root, "mcp-configs", "remote.json"), `{
  "docs": {
    "type": "http",
    "url": "https://docs.example.com/mcp",
    "headers": {
      "Authorization": "Bearer ${DOCS_TOKEN}"
    }
  }
}`)

	// 4. Ignored directories and files
	writeRepoFile(t, filepath.Join(root, "node_modules", "foo", "mcp.json"), `{"mcpServers":{"bad":{"command":"node"}}}`)
	writeRepoFile(t, filepath.Join(root, ".git", "mcp.json"), `{"mcpServers":{"gitbad":{"command":"node"}}}`)

	candidates, err := NewRepoScanner().ScanRepo(root, 5)
	require.NoError(t, err)
	require.Len(t, candidates, 3)

	byName := map[string]RepoCandidate{}
	for _, c := range candidates {
		byName[c.Candidate.Server.Name] = c
	}

	gh, ok := byName["github"]
	require.True(t, ok)
	assert.Equal(t, ".mcp.json", gh.SubPath)
	assert.Equal(t, "GitHub MCP server", gh.Candidate.Server.Description)
	assert.Equal(t, domain.TransportStdio, gh.Candidate.Server.Transport)
	assert.Equal(t, []string{"GITHUB_PERSONAL_ACCESS_TOKEN"}, gh.Candidate.Server.SecretEnvKeys)
	assert.Empty(t, gh.Candidate.Secrets.Env)
	assert.Equal(t, "https://api.github.com", gh.Candidate.Server.Env["GITHUB_HOST"])

	mem, ok := byName["memory"]
	require.True(t, ok)
	assert.Equal(t, "src/memory/README.md", mem.SubPath)
	assert.Equal(t, "Knowledge graph memory server", mem.Candidate.Server.Description)
	assert.Equal(t, "npx", mem.Candidate.Server.Command)

	docs, ok := byName["docs"]
	require.True(t, ok)
	assert.Equal(t, "mcp-configs/remote.json", docs.SubPath)
	assert.Equal(t, domain.TransportHTTP, docs.Candidate.Server.Transport)
	assert.Equal(t, "https://docs.example.com/mcp", docs.Candidate.Server.URL)
	assert.Equal(t, []string{"Authorization"}, docs.Candidate.Server.SecretHeaderKeys)
	assert.Empty(t, docs.Candidate.Secrets.Headers)
}

func TestScanRepoDeduplicatesIdenticalConfigsAndKeepsDistinctVariants(t *testing.T) {
	root := t.TempDir()
	writeRepoFile(t, filepath.Join(root, "src", "fetch", "README.md"), "# Fetch\n\nNPX:\n```json\n{\n  \"mcpServers\": {\n    \"fetch\": { \"command\": \"uvx\", \"args\": [\"mcp-server-fetch\"] }\n  }\n}\n```\n\nDuplicate NPX:\n```json\n{\n  \"mcpServers\": {\n    \"fetch\": { \"command\": \"uvx\", \"args\": [\"mcp-server-fetch\"] }\n  }\n}\n```\n\nDocker:\n```json\n{\n  \"mcpServers\": {\n    \"fetch\": { \"command\": \"docker\", \"args\": [\"run\", \"-i\", \"mcp/fetch\"] }\n  }\n}\n```\n")

	candidates, err := NewRepoScanner().ScanRepo(root, 5)
	require.NoError(t, err)
	require.Len(t, candidates, 2)
	assert.NotEqual(t, candidates[0].ID, candidates[1].ID)
}

func TestScanRepoMissingDirReturnsEmpty(t *testing.T) {
	candidates, err := NewRepoScanner().ScanRepo(filepath.Join(t.TempDir(), "missing"), 5)
	require.NoError(t, err)
	assert.Empty(t, candidates)
}

func TestScanRepoHandlesUntaggedMarkdownCodeFencesWithoutPanic(t *testing.T) {
	root := t.TempDir()
	writeRepoFile(t, filepath.Join(root, "README.md"), "# Demo\n\nPlain untagged fence:\n```\nhello world\n```\n\nUntagged JSON fence:\n```\n{\n  \"mcpServers\": {\n    \"demo\": {\n      \"command\": \"npx\",\n      \"args\": [\"-y\", \"demo-mcp\"]\n    }\n  }\n}\n```\n\nTilde fence:\n~~~\nnot json\n~~~\n")

	candidates, err := NewRepoScanner().ScanRepo(root, 5)
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	assert.Equal(t, "demo", candidates[0].Candidate.Server.Name)
	assert.Equal(t, "npx", candidates[0].Candidate.Server.Command)
}
