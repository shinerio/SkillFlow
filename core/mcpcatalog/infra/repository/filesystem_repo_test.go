package repository_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/shinerio/skillflow/core/mcpcatalog/infra/repository"
	"github.com/shinerio/skillflow/core/backup/infra/snapshot"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilesystemRepositorySeparatesSyncedServersAndLocalSecrets(t *testing.T) {
	dataDir := t.TempDir()
	repo := repository.NewFilesystemRepository(dataDir)

	err := repo.SaveServers([]*domain.MCPServer{
		{
			Name:          "github",
			Enabled:       true,
			Transport:     domain.TransportStdio,
			Command:       "npx",
			Args:          []string{"-y", "@modelcontextprotocol/server-github"},
			Env:           map[string]string{"GITHUB_PERSONAL_ACCESS_TOKEN": "must-strip", "PUBLIC_VAR": "ok"},
			SecretEnvKeys: []string{"GITHUB_PERSONAL_ACCESS_TOKEN"},
		},
	})
	require.NoError(t, err)

	local := &
		struct {
			Secrets map[string]domain.ServerSecrets
		}{}
	_ = local
	ld, err := repo.LoadLocalData()
	require.NoError(t, err)
	ld.Secrets["github"] = domain.ServerSecrets{
		Env: map[string]string{"GITHUB_PERSONAL_ACCESS_TOKEN": "ghp_secret_123"},
	}
	require.NoError(t, repo.SaveLocalData(ld))

	rawSynced, err := os.ReadFile(filepath.Join(dataDir, "mcp", "servers.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(rawSynced), "must-strip")
	assert.NotContains(t, string(rawSynced), "ghp_secret_123")
	assert.Contains(t, string(rawSynced), "GITHUB_PERSONAL_ACCESS_TOKEN")

	// Backup path filter verification: servers.json is backed up, mcp_local.json is skipped!
	assert.False(t, snapshot.ShouldSkipBackupPath("mcp/servers.json"))
	assert.True(t, snapshot.ShouldSkipBackupPath("mcp/mcp_local.json"))
}
