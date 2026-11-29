package app

import (
	"testing"

	"github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultSettingsIncludeBuiltinAgents(t *testing.T) {
	settings := DefaultSettings()
	assert.Equal(t, DefaultRepoScanMaxDepth, settings.Shared.RepoScanMaxDepth)
	assert.NotEmpty(t, settings.Shared.Agents)
	assert.NotEmpty(t, settings.Local.Agents)
}

func TestDefaultSettingsIncludeBuiltinAgentMemoryPaths(t *testing.T) {
	settings := DefaultSettings()
	assert.NotEmpty(t, settings.Local.Agents)

	for _, agent := range settings.Local.Agents {
		assert.NotEmpty(t, agent.MemoryPath)
		if agent.Name == "copilot" {
			assert.Empty(t, agent.RulesDir)
			continue
		}
		assert.NotEmpty(t, agent.RulesDir)
	}
}

func TestDefaultSettingsIncludeCopilotProfile(t *testing.T) {
	settings := DefaultSettings()
	require.NotEmpty(t, settings.Local.Agents)

	var found bool
	for _, agent := range settings.Local.Agents {
		if agent.Name != "copilot" {
			continue
		}
		found = true
		expected := domain.DefaultProfile("copilot")
		assert.Equal(t, expected.ScanDirs, agent.ScanDirs)
		assert.Equal(t, expected.PushDir, agent.PushDir)
		assert.Equal(t, expected.MemoryPath, agent.MemoryPath)
		assert.Equal(t, expected.RulesDir, agent.RulesDir)
		assert.Equal(t, expected.AgentsDir, agent.AgentsDir)
		break
	}

	assert.True(t, found)
}

// TestDefaultSettingsAgentsDirPerPlatform verifies that AgentsDir defaults are
// set per platform (not a single shared value), matching the pattern used by
// PushDir/MemoryPath/RulesDir. Markdown-agent platforms get a non-empty
// agents directory; codex/openclaw default to empty because their native
// agent formats require conversion.
func TestDefaultSettingsAgentsDirPerPlatform(t *testing.T) {
	settings := DefaultSettings()
	require.NotEmpty(t, settings.Local.Agents)

	markdownAgents := map[string]bool{
		"claude-code": false,
		"antigravity":  false,
		"opencode":    false,
		"copilot":     false,
	}
	emptyAgents := map[string]bool{
		"codex":    false,
		"openclaw": false,
	}
	dirs := map[string]string{}
	for _, agent := range settings.Local.Agents {
		expected := domain.DefaultProfile(agent.Name)
		assert.Equal(t, expected.AgentsDir, agent.AgentsDir, "AgentsDir mismatch for %s", agent.Name)
		dirs[agent.Name] = agent.AgentsDir
		if _, ok := markdownAgents[agent.Name]; ok {
			markdownAgents[agent.Name] = true
			assert.NotEmpty(t, agent.AgentsDir, "expected non-empty AgentsDir for %s", agent.Name)
		}
		if _, ok := emptyAgents[agent.Name]; ok {
			emptyAgents[agent.Name] = true
			assert.Empty(t, agent.AgentsDir, "expected empty AgentsDir for %s (format requires conversion)", agent.Name)
		}
	}
	for name, seen := range markdownAgents {
		assert.True(t, seen, "expected %s in default agents", name)
	}
	for name, seen := range emptyAgents {
		assert.True(t, seen, "expected %s in default agents", name)
	}
	// Each markdown-agent platform must have a distinct directory.
	uniqueDirs := map[string]string{}
	for name, dir := range dirs {
		if _, ok := markdownAgents[name]; !ok {
			continue
		}
		if other, exists := uniqueDirs[dir]; exists {
			t.Fatalf("agents %s and %s share the same AgentsDir %q", other, name, dir)
		}
		uniqueDirs[dir] = name
	}
}

func TestNormalizeAutoPushAgentNames(t *testing.T) {
	normalized := NormalizeAutoPushAgentNames([]string{" codex ", "antigravity", "codex", ""})
	assert.Equal(t, []string{"codex", "antigravity"}, normalized)
}

func TestNormalizeRepoScanMaxDepth(t *testing.T) {
	assert.Equal(t, DefaultRepoScanMaxDepth, NormalizeRepoScanMaxDepth(0))
	assert.Equal(t, MaxRepoScanMaxDepth, NormalizeRepoScanMaxDepth(999))
	assert.Equal(t, 7, NormalizeRepoScanMaxDepth(7))
}
