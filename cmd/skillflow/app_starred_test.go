package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/config"
	"github.com/shinerio/skillflow/core/platform/appdata"
	skillcatalogapp "github.com/shinerio/skillflow/core/skillcatalog/app"
	skillrepo "github.com/shinerio/skillflow/core/skillcatalog/infra/repository"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
	sourcerepo "github.com/shinerio/skillflow/core/skillsource/infra/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newStarredTestApp(t *testing.T) (*App, string, string) {
	t.Helper()
	dataDir := t.TempDir()
	agentDir := t.TempDir()
	cfgSvc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{
		{
			Name:          "claude-code",
			PushDir:       filepath.Join(agentDir, "claude-skills"),
			ScanDirs:      []string{filepath.Join(agentDir, "claude-skills")},
			AgentsDir:     filepath.Join(agentDir, "claude-agents"),
			MCPConfigPath: filepath.Join(agentDir, ".claude.json"),
			Enabled:       true,
		},
	}
	require.NoError(t, cfgSvc.Save(cfg))

	app := NewApp()
	app.config = cfgSvc
	app.storage = skillcatalogapp.NewService(skillrepo.NewFilesystemStorage(appdata.SkillsDir(dataDir)))
	app.starStorage = sourcerepo.NewStarRepoStorageWithBuiltinsAndCacheDir(
		filepath.Join(dataDir, "star_repos.json"),
		nil,
		app.repoCacheDir(),
	)
	return app, dataDir, agentDir
}

func TestStarredSubagentDiscoveryAndLibraryOnlyImport(t *testing.T) {
	app, _, agentDir := newStarredTestApp(t)
	repoURL := "https://github.com/octo/agents.git"
	require.NoError(t, app.starStorage.Save([]sourcedomain.StarRepo{
		{
			Kind:   sourcedomain.StarRepoKindSubagent,
			URL:    repoURL,
			Name:   "octo/agents",
			Source: "github.com/octo/agents",
		},
	}))
	repos, err := app.ListStarredReposByKind("subagent")
	require.NoError(t, err)
	require.Len(t, repos, 1)

	agentFile := filepath.Join(repos[0].LocalDir, "engineering", "reviewer.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(agentFile), 0o755))
	require.NoError(t, os.WriteFile(agentFile, []byte("---\nname: Code Reviewer\ndescription: Reviews code thoroughly\nemoji: \"🔍\"\n---\n\n# Reviewer\n"), 0o644))

	// SKILL.md inside the same repo should not appear as a subagent.
	skillFile := filepath.Join(repos[0].LocalDir, "skills", "demo", "SKILL.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(skillFile), 0o755))
	require.NoError(t, os.WriteFile(skillFile, []byte("---\nname: Demo Skill\ndescription: Skill description\n---\n\n# Skill\n"), 0o644))

	entries, err := app.ListAllStarSubagents()
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "reviewer", entries[0].Name)
	assert.Equal(t, "Code Reviewer", entries[0].DisplayName)
	assert.Equal(t, "engineering", entries[0].Category)
	assert.False(t, entries[0].Imported)

	// ReadStarSubagentFile works for repo file and rejects outside paths.
	content, err := app.ReadStarSubagentFile(agentFile)
	require.NoError(t, err)
	assert.Contains(t, content, "# Reviewer")
	_, err = app.ReadStarSubagentFile(filepath.Join(t.TempDir(), "secret.md"))
	require.Error(t, err)

	// Import into My Subagents library only (must NOT install into claude-agents).
	res, err := app.ImportStarSubagents([]string{agentFile}, repoURL, "", false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Imported)
	assert.Equal(t, 0, res.Skipped)

	subagents, err := app.ListSubagents()
	require.NoError(t, err)
	require.Len(t, subagents, 1)
	assert.Equal(t, "reviewer", subagents[0].Name)
	assert.Equal(t, "engineering", subagents[0].Category)

	// Agent directory must NOT be created/written.
	_, statErr := os.Stat(filepath.Join(agentDir, "claude-agents", "reviewer.md"))
	assert.True(t, os.IsNotExist(statErr))

	// Re-listing shows imported=true.
	entriesAfter, err := app.ListRepoStarSubagents(repoURL)
	require.NoError(t, err)
	require.Len(t, entriesAfter, 1)
	assert.True(t, entriesAfter[0].Imported)
}

func TestStarredMCPDiscoveryAndLibraryOnlyImport(t *testing.T) {
	app, _, agentDir := newStarredTestApp(t)
	// Enable auto-push on claude-code to prove starred MCP import still does NOT push directly to agents.
	require.NoError(t, app.SaveMCPPushConfig("claude-code", "merge", true))

	repoURL := "https://github.com/octo/mcp-servers.git"
	require.NoError(t, app.starStorage.Save([]sourcedomain.StarRepo{
		{
			Kind:   sourcedomain.StarRepoKindMCP,
			URL:    repoURL,
			Name:   "octo/mcp-servers",
			Source: "github.com/octo/mcp-servers",
		},
	}))
	repos, err := app.ListStarredReposByKind("mcp")
	require.NoError(t, err)
	require.Len(t, repos, 1)

	cfgPath := filepath.Join(repos[0].LocalDir, ".mcp.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(cfgPath), 0o755))
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
  "mcpServers": {
    "memory": {
      "description": "Local memory server",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-memory"]
    }
  }
}`), 0o644))

	entries, err := app.ListAllStarMCPServers()
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "memory", entries[0].Name)
	assert.Equal(t, "stdio", entries[0].Transport)
	assert.False(t, entries[0].Imported)

	// Import into My MCP library only.
	res, err := app.ImportStarMCPServers([]ImportStarMCPItem{
		{RepoURL: repoURL, CandidateID: entries[0].ID},
	}, false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Imported)
	assert.Equal(t, 0, res.Skipped)

	servers, err := app.ListMCPServers()
	require.NoError(t, err)
	require.Len(t, servers, 1)
	assert.Equal(t, "memory", servers[0].Name)

	// Agent MCP config file must NOT be created by starred import!
	_, statErr := os.Stat(filepath.Join(agentDir, ".claude.json"))
	assert.True(t, os.IsNotExist(statErr))

	// Re-listing shows imported=true.
	entriesAfter, err := app.ListRepoStarMCPServers(repoURL)
	require.NoError(t, err)
	require.Len(t, entriesAfter, 1)
	assert.True(t, entriesAfter[0].Imported)
}

func TestStarredCustomGroupsSubGroupsAndMarkdownNotes(t *testing.T) {
	app, _, _ := newStarredTestApp(t)

	// Built-in groups exist initially.
	groups, err := app.ListStarRepoGroups()
	require.NoError(t, err)
	require.Len(t, groups, 4)

	// Create a subgroup inside built-in skill group.
	require.NoError(t, app.CreateStarRepoSubGroup("skill", "Official"))
	require.NoError(t, app.starStorage.Save([]sourcedomain.StarRepo{
		{
			Kind:   sourcedomain.StarRepoKindSkill,
			URL:    "https://github.com/octo/skills",
			Name:   "octo/skills",
			Source: "github.com/octo/skills",
		},
	}))
	moved, err := app.MoveStarRepoSubGroup("skill", "https://github.com/octo/skills", "Official")
	require.NoError(t, err)
	assert.Equal(t, "Official", moved.SubGroup)

	noted, err := app.UpdateStarRepoNote("skill", "https://github.com/octo/skills", "# Skills Note\n- Item 1")
	require.NoError(t, err)
	assert.Equal(t, "# Skills Note\n- Item 1", noted.Note)

	// Create custom group, add subgroup, add repo without git clone.
	customGroup, err := app.CreateStarRepoGroup("AI Tools")
	require.NoError(t, err)
	assert.False(t, customGroup.Builtin)
	assert.Equal(t, "AI Tools", customGroup.Name)

	require.NoError(t, app.CreateStarRepoSubGroup(string(customGroup.ID), "Frameworks"))
	added, err := app.AddStarredRepoByKind(string(customGroup.ID), "https://github.com/example/framework", "Frameworks", "## Framework\nDocs")
	require.NoError(t, err)
	assert.Equal(t, "Frameworks", added.SubGroup)
	assert.Equal(t, "## Framework\nDocs", added.Note)
	assert.Empty(t, added.LocalDir)

	// Rename subgroup and verify repo updated.
	require.NoError(t, app.RenameStarRepoSubGroup(string(customGroup.ID), "Frameworks", "Libraries"))
	customRepos, err := app.ListStarredReposByKind(string(customGroup.ID))
	require.NoError(t, err)
	require.Len(t, customRepos, 1)
	assert.Equal(t, "Libraries", customRepos[0].SubGroup)

	// Delete subgroup moves repo to uncategorized.
	require.NoError(t, app.DeleteStarRepoSubGroup(string(customGroup.ID), "Libraries"))
	customRepos, err = app.ListStarredReposByKind(string(customGroup.ID))
	require.NoError(t, err)
	require.Len(t, customRepos, 1)
	assert.Empty(t, customRepos[0].SubGroup)

	// Rename and delete custom group.
	renamed, err := app.RenameStarRepoGroup(string(customGroup.ID), "Dev Tools")
	require.NoError(t, err)
	assert.Equal(t, "Dev Tools", renamed.Name)

	require.NoError(t, app.DeleteStarRepoGroup(string(customGroup.ID)))
	groupsAfter, err := app.ListStarRepoGroups()
	require.NoError(t, err)
	require.Len(t, groupsAfter, 4)
}

func TestStarredHookDiscoveryAndLibraryOnlyImport(t *testing.T) {
	app, _, agentDir := newStarredTestApp(t)
	cfg, err := app.config.Load()
	require.NoError(t, err)
	cfg.Agents[0].HooksConfigPath = filepath.Join(agentDir, "claude-settings.json")
	require.NoError(t, app.config.Save(cfg))

	repoURL := "https://github.com/octo/hooks.git"
	require.NoError(t, app.starStorage.Save([]sourcedomain.StarRepo{
		{
			Kind:   sourcedomain.StarRepoKindHook,
			URL:    repoURL,
			Name:   "octo/hooks",
			Source: "github.com/octo/hooks",
		},
	}))
	repos, err := app.ListStarredReposByKind("hook")
	require.NoError(t, err)
	require.Len(t, repos, 1)

	bundleDir := filepath.Join(repos[0].LocalDir, "guards", "lint-guard")
	require.NoError(t, os.MkdirAll(filepath.Join(bundleDir, "scripts"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "hook.json"), []byte(`{
  "name": "Lint Guard",
  "description": "Runs linter after edit",
  "event": "post_tool_use",
  "handler": { "type": "command", "command": "sh \"${HOOK_DIR}/scripts/lint.sh\"" }
}`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "scripts", "lint.sh"), []byte("#!/bin/sh\necho lint\n"), 0o755))

	entries, err := app.ListAllStarHooks()
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "Lint Guard", entries[0].Name)
	assert.False(t, entries[0].Imported)

	// Import into My Hooks library only (does NOT touch agent hooks config).
	res, err := app.ImportStarHooks([]ImportStarHookItem{
		{RepoURL: repoURL, CandidateID: entries[0].ID},
	}, false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Imported)
	assert.Equal(t, 0, res.Skipped)
	assert.Empty(t, res.Errors)

	_, statErr := os.Stat(filepath.Join(agentDir, "claude-settings.json"))
	assert.True(t, os.IsNotExist(statErr))

	// Re-import without overwrite skips cleanly.
	resSkip, err := app.ImportStarHooks([]ImportStarHookItem{
		{RepoURL: repoURL, CandidateID: entries[0].ID},
	}, false)
	require.NoError(t, err)
	assert.Equal(t, 0, resSkip.Imported)
	assert.Equal(t, 1, resSkip.Skipped)

	// Re-import with overwrite succeeds.
	resOver, err := app.ImportStarHooks([]ImportStarHookItem{
		{RepoURL: repoURL, CandidateID: entries[0].ID},
	}, true)
	require.NoError(t, err)
	assert.Equal(t, 1, resOver.Imported)

	// Re-listing shows imported=true.
	entriesAfter, err := app.ListRepoStarHooks(repoURL)
	require.NoError(t, err)
	require.Len(t, entriesAfter, 1)
	assert.True(t, entriesAfter[0].Imported)
}
