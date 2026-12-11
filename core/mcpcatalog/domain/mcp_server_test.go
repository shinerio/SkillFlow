package domain_test

import (
	"testing"

	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMCPServerStripsSecretValuesFromPersistedModelAndGatesResolve(t *testing.T) {
	srv := &domain.MCPServer{
		Name:          "github",
		Enabled:       true,
		Transport:     domain.TransportStdio,
		Command:       "npx",
		Args:          []string{"-y", "@modelcontextprotocol/server-github"},
		Env:           map[string]string{"GITHUB_API_URL": "https://api.github.com", "GITHUB_PERSONAL_ACCESS_TOKEN": "leaked"},
		SecretEnvKeys: []string{"GITHUB_PERSONAL_ACCESS_TOKEN"},
	}

	require.NoError(t, srv.NormalizeAndValidate())
	assert.NotContains(t, srv.Env, "GITHUB_PERSONAL_ACCESS_TOKEN", "persisted MCPServer must never retain secret values")
	assert.Equal(t, "https://api.github.com", srv.Env["GITHUB_API_URL"])

	// Missing local secret -> must block Resolve and IsReadyToPush
	assert.False(t, srv.IsReadyToPush(domain.ServerSecrets{}))
	_, err := srv.Resolve(domain.ServerSecrets{})
	var missingErr *domain.MissingSecretsError
	require.ErrorAs(t, err, &missingErr)
	require.Len(t, missingErr.Items, 1)
	assert.Equal(t, "GITHUB_PERSONAL_ACCESS_TOKEN", missingErr.Items[0].Key)

	// Configured local secret -> ready and merged in memory
	secrets := domain.ServerSecrets{
		Env: map[string]string{"GITHUB_PERSONAL_ACCESS_TOKEN": "ghp_real_token"},
	}
	assert.True(t, srv.IsReadyToPush(secrets))
	resolved, err := srv.Resolve(secrets)
	require.NoError(t, err)
	assert.Equal(t, "ghp_real_token", resolved.Env["GITHUB_PERSONAL_ACCESS_TOKEN"])
	assert.Equal(t, "https://api.github.com", resolved.Env["GITHUB_API_URL"])
}

func TestParseJSONSnippetSupportsMultipleDialectsAndDetectsSecrets(t *testing.T) {
	// 1. Standard README snippet with JSON5 comment, trailing comma, placeholder secret, and real secret
	snippet := `{
		// Copy from README
		"mcpServers": {
			"github": {
				"command": "npx",
				"args": ["-y", "@modelcontextprotocol/server-github"],
				"env": {
					"GITHUB_PERSONAL_ACCESS_TOKEN": "<YOUR_TOKEN>",
					"LOG_LEVEL": "info",
				},
			},
			"docs": {
				"url": "https://mcp.example.com/mcp",
				"headers": {
					"Authorization": "Bearer sk-live-12345",
				}
			}
		}
	}`

	candidates, err := domain.ParseJSONSnippet(snippet)
	require.NoError(t, err)
	require.Len(t, candidates, 2)

	// Sorted alphabetically: docs, github
	docs := candidates[0]
	assert.Equal(t, "docs", docs.Server.Name)
	assert.Equal(t, domain.TransportHTTP, docs.Server.Transport)
	assert.Equal(t, []string{"Authorization"}, docs.Server.SecretHeaderKeys)
	assert.Equal(t, "Bearer sk-live-12345", docs.Secrets.Headers["Authorization"])
	assert.True(t, docs.Server.IsReadyToPush(docs.Secrets))

	gh := candidates[1]
	assert.Equal(t, "github", gh.Server.Name)
	assert.Equal(t, domain.TransportStdio, gh.Server.Transport)
	assert.Equal(t, []string{"GITHUB_PERSONAL_ACCESS_TOKEN"}, gh.Server.SecretEnvKeys)
	assert.Empty(t, gh.Secrets.Env["GITHUB_PERSONAL_ACCESS_TOKEN"], "placeholder token must not count as configured secret")
	assert.False(t, gh.Server.IsReadyToPush(gh.Secrets))

	// 2. OpenCode format {"mcp": {"git": {"type": "local", "command": ["uvx", "mcp-server-git"], "environment": {...}}}}
	openCodeSnippet := `{
		"mcp": {
			"git": {
				"type": "local",
				"command": ["uvx", "mcp-server-git"],
				"environment": {
					"GIT_AUTHOR_NAME": "alice"
				}
			}
		}
	}`
	ocCandidates, err := domain.ParseJSONSnippet(openCodeSnippet)
	require.NoError(t, err)
	require.Len(t, ocCandidates, 1)
	assert.Equal(t, "uvx", ocCandidates[0].Server.Command)
	assert.Equal(t, []string{"mcp-server-git"}, ocCandidates[0].Server.Args)
	assert.Equal(t, "alice", ocCandidates[0].Server.Env["GIT_AUTHOR_NAME"])

	// 3. Unbraced fragment `"fetch": { "command": "uvx", "args": ["mcp-server-fetch"] },`
	fragCandidates, err := domain.ParseJSONSnippet(`"fetch": { "command": "uvx", "args": ["mcp-server-fetch"] },`)
	require.NoError(t, err)
	require.Len(t, fragCandidates, 1)
	assert.Equal(t, "fetch", fragCandidates[0].Server.Name)

	// Word-boundary secret classification avoids false positives on PATH / GIT_AUTHOR_NAME
	assert.False(t, domain.IsLikelySecretKey("PATH", "/usr/local/bin"))
	assert.False(t, domain.IsLikelySecretKey("GIT_AUTHOR_NAME", "alice"))
	assert.True(t, domain.IsLikelySecretKey("GITHUB_PAT", "xxx"))
	assert.True(t, domain.IsLikelySecretKey("apiKey", "123"))
	assert.True(t, domain.IsLikelySecretKey("X-Auth-Token", "123"))
}
