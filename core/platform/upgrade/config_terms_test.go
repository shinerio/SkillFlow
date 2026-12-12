package upgrade_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/platform/upgrade"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunMigratesToolTerminologyInConfigFiles(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{
  "defaultCategory": "Default",
  "logLevel": "info",
  "repoScanMaxDepth": 5,
  "skillStatusVisibility": {
    "mySkills": ["updatable", "pushedTools"],
    "myTools": ["imported", "updatable", "pushedTools"],
    "pushToTool": ["pushedTools"],
    "pullFromTool": ["imported"],
    "starredRepos": ["imported", "pushedTools"],
    "githubInstall": ["imported", "updatable", "pushedTools"]
  },
  "tools": [
    { "name": "codex", "enabled": true }
  ]
}`), 0o644))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config_local.json"), []byte(`{
  "skillsStorageDir": "/tmp/skills",
  "autoPushTools": ["codex", "antigravity"],
  "tools": [
    {
      "name": "codex",
      "scanDirs": ["/tmp/codex/skills"],
      "pushDir": "/tmp/codex/skills",
      "custom": false,
      "enabled": true
    }
  ]
}`), 0o644))

	require.NoError(t, upgrade.Run(dir))

	shared := readJSONMap(t, filepath.Join(dir, "config.json"))
	require.Contains(t, shared, "agents")
	require.NotContains(t, shared, "tools")

	sharedAgents := requireJSONArrayMaps(t, shared["agents"])
	require.Len(t, sharedAgents, 1)
	assert.Equal(t, "codex", sharedAgents[0]["name"])
	assert.Equal(t, true, sharedAgents[0]["enabled"])

	require.NotContains(t, shared, "skillStatusVisibility")

	local := readJSONMap(t, filepath.Join(dir, "config_local.json"))
	require.Contains(t, local, "agents")
	require.NotContains(t, local, "tools")
	require.NotContains(t, local, "autoPushAgents")
	require.NotContains(t, local, "autoPushTools")
	require.NotContains(t, local, "autoUpdateSkills")

	localAgents := requireJSONArrayMaps(t, local["agents"])
	require.Len(t, localAgents, 1)
	assert.Equal(t, "codex", localAgents[0]["name"])
	assert.Equal(t, []any{"/tmp/codex/skills"}, requireJSONArray(t, localAgents[0]["scanDirs"]))
	assert.Equal(t, "/tmp/codex/skills", localAgents[0]["pushDir"])
}

func TestRunIsNoOpForAlreadyUpgradedConfigFiles(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{
  "defaultCategory": "Default",
  "agents": [
    { "name": "codex", "enabled": true }
  ]
}`), 0o644))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config_local.json"), []byte(`{
  "repoCacheDir": "/tmp/cache/repos",
  "agents": [
    {
      "name": "codex",
      "scanDirs": ["/tmp/codex/skills"],
      "pushDir": "/tmp/codex/skills",
      "custom": false,
      "enabled": true
    }
  ]
}`), 0o644))

	beforeShared, err := os.ReadFile(filepath.Join(dir, "config.json"))
	require.NoError(t, err)
	beforeLocal, err := os.ReadFile(filepath.Join(dir, "config_local.json"))
	require.NoError(t, err)

	require.NoError(t, upgrade.Run(dir))
	require.NoError(t, upgrade.Run(dir))

	afterShared, err := os.ReadFile(filepath.Join(dir, "config.json"))
	require.NoError(t, err)
	afterLocal, err := os.ReadFile(filepath.Join(dir, "config_local.json"))
	require.NoError(t, err)

	assert.Equal(t, string(beforeShared), string(afterShared))
	assert.Equal(t, string(beforeLocal), string(afterLocal))
}

func TestRunRemovesSkillStatusVisibilityFromExistingSharedConfig(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{
  "defaultCategory": "Default",
  "skillStatusVisibility": {
    "mySkills": ["updatable", "pushedAgents"],
    "myAgents": ["imported", "updatable", "pushedAgents"],
    "pushToAgent": ["pushedAgents"],
    "pullFromAgent": ["imported"],
    "starredRepos": ["imported", "pushedAgents"],
    "githubInstall": ["imported", "updatable", "pushedAgents"]
  }
}`), 0o644))

	require.NoError(t, upgrade.Run(dir))

	shared := readJSONMap(t, filepath.Join(dir, "config.json"))
	require.NotContains(t, shared, "skillStatusVisibility")
}

func TestRunMigratesLegacyToolsWhenAgentsArrayAlreadyExistsButIsEmpty(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{
  "defaultCategory": "Default",
  "agents": [],
  "tools": [
    { "name": "codex", "enabled": true }
  ]
}`), 0o644))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config_local.json"), []byte(`{
  "skillsStorageDir": "/tmp/skills",
  "agents": [],
  "tools": [
    {
      "name": "codex",
      "scanDirs": ["/tmp/codex/skills"],
      "pushDir": "/tmp/codex/skills",
      "custom": false,
      "enabled": true
    }
  ],
  "autoPushAgents": [],
  "autoPushTools": ["codex"]
}`), 0o644))

	require.NoError(t, upgrade.Run(dir))

	shared := readJSONMap(t, filepath.Join(dir, "config.json"))
	sharedAgents := requireJSONArrayMaps(t, shared["agents"])
	require.Len(t, sharedAgents, 1)
	assert.Equal(t, "codex", sharedAgents[0]["name"])
	assert.Equal(t, true, sharedAgents[0]["enabled"])
	require.NotContains(t, shared, "tools")

	local := readJSONMap(t, filepath.Join(dir, "config_local.json"))
	localAgents := requireJSONArrayMaps(t, local["agents"])
	require.Len(t, localAgents, 1)
	assert.Equal(t, "codex", localAgents[0]["name"])
	assert.Equal(t, []any{"/tmp/codex/skills"}, requireJSONArray(t, localAgents[0]["scanDirs"]))
	assert.Equal(t, "/tmp/codex/skills", localAgents[0]["pushDir"])
	require.NotContains(t, local, "autoPushAgents")
	require.NotContains(t, local, "tools")
	require.NotContains(t, local, "autoPushTools")
}

func TestRunFailsOnMalformedConfigJSON(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"tools": [`), 0o644))

	err := upgrade.Run(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "config.json")
}

func TestRunRenamesGeminiCLIToAntigravityAndRemapsPaths(t *testing.T) {
	dir := t.TempDir()
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	legacySkills := filepath.Join(home, ".gemini", "skills")
	legacyRules := filepath.Join(home, ".gemini", "rules")
	legacyAgents := filepath.Join(home, ".gemini", "agents")
	sharedSkills := filepath.Join(home, ".gemini", "config", "skills")
	sharedRules := filepath.Join(home, ".gemini", "config", "rules")
	sharedAgentsDir := filepath.Join(home, ".gemini", "config", "agents")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{
  "agents": [
    { "name": "gemini-cli", "enabled": false }
  ]
}`), 0o644))

	local := map[string]any{
		"autoPushAgents": []any{"codex", "gemini-cli"},
		"agents": []any{
			map[string]any{
				"name":       "gemini-cli",
				"scanDirs":   []any{legacySkills, filepath.Join(home, ".agents", "skills")},
				"pushDir":    legacySkills,
				"memoryPath": filepath.Join(home, ".gemini", "GEMINI.md"),
				"rulesDir":   legacyRules,
				"agentsDir":  legacyAgents,
				"enabled":    true,
			},
		},
	}
	encoded, err := json.MarshalIndent(local, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config_local.json"), encoded, 0o644))

	require.NoError(t, upgrade.Run(dir))

	shared := readJSONMap(t, filepath.Join(dir, "config.json"))
	sharedAgents := requireJSONArrayMaps(t, shared["agents"])
	require.Len(t, sharedAgents, 1)
	assert.Equal(t, "antigravity", sharedAgents[0]["name"])

	after := readJSONMap(t, filepath.Join(dir, "config_local.json"))
	assert.NotContains(t, after, "autoPushAgents")
	localAgents := requireJSONArrayMaps(t, after["agents"])
	require.Len(t, localAgents, 1)
	assert.Equal(t, "antigravity", localAgents[0]["name"])
	assert.Equal(t, sharedSkills, localAgents[0]["pushDir"])
	assert.Equal(t, sharedRules, localAgents[0]["rulesDir"])
	assert.Equal(t, sharedAgentsDir, localAgents[0]["agentsDir"])
	assert.Equal(t, []any{sharedSkills, filepath.Join(home, ".agents", "skills")}, requireJSONArray(t, localAgents[0]["scanDirs"]))
	assert.Equal(t, filepath.Join(home, ".gemini", "GEMINI.md"), localAgents[0]["memoryPath"])

	beforeSecond, err := os.ReadFile(filepath.Join(dir, "config_local.json"))
	require.NoError(t, err)
	require.NoError(t, upgrade.Run(dir))
	afterSecond, err := os.ReadFile(filepath.Join(dir, "config_local.json"))
	require.NoError(t, err)
	assert.Equal(t, string(beforeSecond), string(afterSecond))
}

func TestRunDropsDuplicateLegacyAgentEntries(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config_local.json"), []byte(`{
  "autoPushAgents": ["gemini-cli", "antigravity", "gemini-cli"],
  "agentSkillManagement": {
    "groups": ["frontend"],
    "assignments": [{ "skillName": "react-expert", "groupName": "frontend" }],
    "agentStates": [{ "agentName": "codex", "disabledSkillNames": ["react-expert"] }]
  },
  "agents": [
    { "name": "gemini-cli", "enabled": true },
    { "name": "antigravity", "enabled": true }
  ]
}`), 0o644))

	require.NoError(t, upgrade.Run(dir))

	local := readJSONMap(t, filepath.Join(dir, "config_local.json"))
	assert.NotContains(t, local, "autoPushAgents")
	assert.NotContains(t, local, "agentSkillManagement")
	assert.Len(t, requireJSONArrayMaps(t, local["agents"]), 1)
}

func readJSONMap(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	var out map[string]any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

func requireJSONMap(t *testing.T, value any) map[string]any {
	t.Helper()
	out, ok := value.(map[string]any)
	require.True(t, ok)
	return out
}

func requireJSONArray(t *testing.T, value any) []any {
	t.Helper()
	out, ok := value.([]any)
	require.True(t, ok)
	return out
}

func requireJSONArrayMaps(t *testing.T, value any) []map[string]any {
	t.Helper()
	items := requireJSONArray(t, value)
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, requireJSONMap(t, item))
	}
	return out
}
