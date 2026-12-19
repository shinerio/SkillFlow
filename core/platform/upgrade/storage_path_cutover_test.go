package upgrade_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shinerio/skillflow/core/platform/upgrade"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunRemovesLegacySkillsStorageDirAndBackfillsRepoCacheDir(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config_local.json"), []byte(`{
  "skillsStorageDir": "/tmp/skills",
  "agents": []
}`), 0o644))

	require.NoError(t, upgrade.Run(dir))

	localData, err := os.ReadFile(filepath.Join(dir, "config_local.json"))
	require.NoError(t, err)
	assert.Contains(t, string(localData), `"repoCacheDir": "`+filepath.ToSlash(filepath.Join(dir, "cache", "repos"))+`"`)
	assert.NotContains(t, string(localData), "skillsStorageDir")
}

func TestRunRemovesLegacyStarRepoLocalDir(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "star_repos.json"), []byte(`[
  {
    "url": "https://github.com/example/demo",
    "name": "example/demo",
    "source": "github.com/example/demo",
    "localDir": "cache/repos/github.com/example/demo"
  }
]`), 0o644))

	require.NoError(t, upgrade.Run(dir))

	starData, err := os.ReadFile(filepath.Join(dir, "star_repos.json"))
	require.NoError(t, err)
	assert.False(t, strings.Contains(string(starData), "localDir"), "unexpected localDir in upgraded star_repos.json: %s", string(starData))
	assert.Contains(t, string(starData), `"groups"`)
	assert.Contains(t, string(starData), `"repos"`)
	assert.Contains(t, string(starData), `"kind": "skill"`)
}

func TestRunBackfillsStarRepoKindAndPreservesSubagentAndMCPKinds(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "star_repos.json"), []byte(`[
  {
    "url": "https://github.com/example/skills",
    "name": "example/skills",
    "source": "github.com/example/skills"
  },
  {
    "kind": "subagent",
    "url": "https://github.com/example/agents",
    "name": "example/agents",
    "source": "github.com/example/agents"
  },
  {
    "kind": "MCP",
    "url": "https://github.com/example/mcps",
    "name": "example/mcps",
    "source": "github.com/example/mcps"
  }
]`), 0o644))

	require.NoError(t, upgrade.Run(dir))

	starData, err := os.ReadFile(filepath.Join(dir, "star_repos.json"))
	require.NoError(t, err)
	text := string(starData)
	assert.Contains(t, text, `"groups"`)
	assert.Contains(t, text, `"id": "skill"`)
	assert.Contains(t, text, `"id": "subagent"`)
	assert.Contains(t, text, `"id": "mcp"`)
	assert.Contains(t, text, `"kind": "skill"`)
	assert.Contains(t, text, `"kind": "subagent"`)
	assert.Contains(t, text, `"kind": "mcp"`)
}

func TestRunPreservesCustomStarRepoGroupsSubGroupsAndNotes(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "star_repos.json"), []byte(`{
  "groups": [
    { "id": "skill", "builtin": true, "subGroups": ["Official", "official"] },
    { "id": "custom-11223344", "name": "AI Tools", "builtin": false, "subGroups": ["CLI"] }
  ],
  "repos": [
    {
      "kind": "custom-11223344",
      "subGroup": "CLI",
      "note": "# Great tool",
      "url": "https://github.com/example/tool",
      "name": "example/tool",
      "source": "github.com/example/tool",
      "localDir": "/tmp/should-be-removed"
    }
  ]
}`), 0o644))

	require.NoError(t, upgrade.Run(dir))

	starData, err := os.ReadFile(filepath.Join(dir, "star_repos.json"))
	require.NoError(t, err)
	text := string(starData)
	assert.NotContains(t, text, "localDir")
	assert.Contains(t, text, `"id": "subagent"`)
	assert.Contains(t, text, `"id": "mcp"`)
	assert.Contains(t, text, `"id": "custom-11223344"`)
	assert.Contains(t, text, `"name": "AI Tools"`)
	assert.Contains(t, text, `"subGroup": "CLI"`)
	assert.Contains(t, text, `"note": "# Great tool"`)
}
