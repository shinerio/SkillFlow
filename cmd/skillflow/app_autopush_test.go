package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/config"
	"github.com/shinerio/skillflow/core/platform/appdata"
	skillcatalogapp "github.com/shinerio/skillflow/core/skillcatalog/app"
	skillrepo "github.com/shinerio/skillflow/core/skillcatalog/infra/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Issue #104 removed auto-push: importing a skill only adds it to the library;
// installation into agents is an explicit per-skill action.

func TestImportLocalDoesNotAutoInstall(t *testing.T) {
	app, pushDir, skillsDir := newImportTestApp(t)
	sourceDir := writeTestSkillDir(t, t.TempDir(), "demo-skill", "# Demo\nImported\n")

	_, err := app.ImportLocal(sourceDir, "")
	require.NoError(t, err)

	importedPath := filepath.Join(skillsDir, defaultCategoryName, "demo-skill", "skill.md")
	assert.FileExists(t, importedPath)
	_, err = os.Stat(filepath.Join(pushDir, "demo-skill"))
	assert.True(t, os.IsNotExist(err), "import must not install into agents")
}

func TestImportLocalPreservesExistingAgentContent(t *testing.T) {
	app, pushDir, skillsDir := newImportTestApp(t)
	existingDir := writeTestSkillDir(t, pushDir, "demo-skill", "# Demo\nExisting\n")
	sourceDir := writeTestSkillDir(t, t.TempDir(), "demo-skill", "# Demo\nImported\n")

	_, err := app.ImportLocal(sourceDir, "")
	require.NoError(t, err)

	importedPath := filepath.Join(skillsDir, defaultCategoryName, "demo-skill", "skill.md")
	assert.FileExists(t, importedPath)
	assertFileContentEquals(t, filepath.Join(existingDir, "skill.md"), "# Demo\nExisting\n")
}

func TestSaveConfigDoesNotAutoInstall(t *testing.T) {
	app, pushDir, _ := newImportTestApp(t)
	sourceDir := writeTestSkillDir(t, t.TempDir(), "demo-skill", "# Demo\nImported\n")

	_, err := app.ImportLocal(sourceDir, "")
	require.NoError(t, err)

	cfg, err := app.GetConfig()
	require.NoError(t, err)
	require.NoError(t, app.SaveConfig(cfg))

	_, err = os.Stat(filepath.Join(pushDir, "demo-skill"))
	assert.True(t, os.IsNotExist(err), "saving config must not install skills")
}

func newImportTestApp(t *testing.T) (*App, string, string) {
	t.Helper()

	dataDir := t.TempDir()
	pushDir := filepath.Join(dataDir, "agent-skills")
	skillsDir := appdata.SkillsDir(dataDir)

	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{
		{
			Name:     "codex",
			ScanDirs: []string{pushDir},
			PushDir:  pushDir,
			Enabled:  true,
		},
	}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.storage = skillcatalogapp.NewService(skillrepo.NewFilesystemStorage(skillsDir))
	return app, pushDir, skillsDir
}

func writeTestSkillDir(t *testing.T, parentDir, name, content string) string {
	t.Helper()

	skillDir := filepath.Join(parentDir, name)
	require.NoError(t, os.MkdirAll(skillDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(skillDir, "skill.md"), []byte(content), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(skillDir, "notes.txt"), []byte("notes"), 0644))
	return skillDir
}