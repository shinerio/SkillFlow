package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	backupdomain "github.com/shinerio/skillflow/core/backup/domain"
	"github.com/shinerio/skillflow/core/config"
	"github.com/shinerio/skillflow/core/platform/appdata"
	platformgit "github.com/shinerio/skillflow/core/platform/git"
	skillcatalogapp "github.com/shinerio/skillflow/core/skillcatalog/app"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
	skillrepo "github.com/shinerio/skillflow/core/skillcatalog/infra/repository"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
	sourcerepo "github.com/shinerio/skillflow/core/skillsource/infra/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleRestoredCloudStateDoesNotAutoInstallRestoredSkills(t *testing.T) {
	app, pushDir, _, _ := newRestoreTestApp(t)
	before := app.captureCloudRestoreState()
	sourceDir := writeTestSkillDir(t, t.TempDir(), "demo-skill", "# Demo\nRestored\n")

	_, err := app.storage.Import(sourceDir, defaultCategoryName, skilldomain.SourceManual, "", "")
	require.NoError(t, err)

	require.NoError(t, app.handleRestoredCloudState(before, "test.restore"))

	// Install records are device-local: restored skills show as not installed
	// and the user installs them explicitly (issue #104).
	_, err = os.Stat(filepath.Join(pushDir, "demo-skill"))
	assert.True(t, os.IsNotExist(err))
}

func TestHandleRestoredCloudStateDoesNotTouchExistingManagedInstalls(t *testing.T) {
	app, pushDir, _, _ := newRestoreTestApp(t)
	// Copy mode so library edits do not propagate through a link.
	cfg, err := app.config.Load()
	require.NoError(t, err)
	cfg.SkillInstallMode = "copy"
	require.NoError(t, app.config.Save(cfg))
	sourceDir := writeTestSkillDir(t, t.TempDir(), "demo-skill", "# Demo\nVersion 1\n")

	sk, err := app.storage.Import(sourceDir, defaultCategoryName, skilldomain.SourceManual, "", "")
	require.NoError(t, err)
	result, err := app.InstallSkillToAgents(sk.ID, []string{"codex"})
	require.NoError(t, err)
	require.Empty(t, result.Conflicts)
	pushPath := filepath.Join(pushDir, "demo-skill", "skill.md")
	assertFileContentEquals(t, pushPath, "# Demo\nVersion 1\n")

	before := app.captureCloudRestoreState()
	require.NoError(t, os.WriteFile(filepath.Join(sk.Path, "skill.md"), []byte("# Demo\nVersion 2\n"), 0644))
	require.NoError(t, app.storage.UpdateMeta(sk))

	require.NoError(t, app.handleRestoredCloudState(before, "test.restore"))
	// Copy installs are only refreshed by forced source updates, not restore.
	assertFileContentEquals(t, pushPath, "# Demo\nVersion 1\n")
}

func TestHandleRestoredCloudStateClonesNewlyRestoredStarredRepos(t *testing.T) {
	if err := platformgit.CheckGitInstalled(); err != nil {
		t.Skip("git not installed")
	}

	app, _, _, _ := newRestoreTestApp(t)
	before := app.captureCloudRestoreState()
	sourceRepo := newLocalGitRepo(t)
	repoURL := "https://example.com/restored/test.git"
	cloneDir, err := platformgit.CacheDir(app.repoCacheDir(), repoURL)
	require.NoError(t, err)

	prevCloneOrUpdateRepo := cloneOrUpdateRepo
	cloneOrUpdateRepo = func(ctx context.Context, gotRepoURL, dir, proxyURL string) error {
		if gotRepoURL != repoURL {
			return exec.ErrNotFound
		}
		return platformgit.CloneOrUpdate(ctx, sourceRepo, dir, proxyURL)
	}
	t.Cleanup(func() {
		cloneOrUpdateRepo = prevCloneOrUpdateRepo
	})

	require.NoError(t, app.starStorage.Save([]sourcedomain.StarRepo{{
		URL:      repoURL,
		Name:     "local/test-repo",
		Source:   "example.com/restored/test",
		LocalDir: cloneDir,
	}}))

	require.NoError(t, app.handleRestoredCloudState(before, "test.restore"))

	assert.DirExists(t, filepath.Join(cloneDir, ".git"))
	assert.FileExists(t, filepath.Join(cloneDir, "README.md"))

	repos, err := app.starStorage.Load()
	require.NoError(t, err)
	require.Len(t, repos, 1)
	assert.Empty(t, repos[0].SyncError)
	assert.False(t, repos[0].LastSync.IsZero())
}

func TestResolveGitConflictUseRemoteRunsRestoreCompensationAndHonorsConfiguredBranch(t *testing.T) {
	if err := platformgit.CheckGitInstalled(); err != nil {
		t.Skip("git not installed")
	}

	registerProviders()
	prevCloneOrUpdateRepo := cloneOrUpdateRepo
	cloneOrUpdateRepo = func(ctx context.Context, gotRepoURL, dir, proxyURL string) error {
		return nil
	}
	t.Cleanup(func() {
		cloneOrUpdateRepo = prevCloneOrUpdateRepo
	})

	app, pushDir, _, _ := newRestoreTestApp(t)
	dataDir := app.dataDir()

	// Create a bare remote repo with the real backup on "master" (including a skill).
	remoteDir := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, "", "init", "--bare", remoteDir)

	seedDir := t.TempDir()
	seedStorage := skillcatalogapp.NewService(skillrepo.NewFilesystemStorage(appdata.SkillsDir(seedDir)))
	srcSkill := writeTestSkillDir(t, t.TempDir(), "remote-skill", "# Remote Skill\nFrom master\n")
	_, err := seedStorage.Import(srcSkill, defaultCategoryName, skilldomain.SourceManual, "", "")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(seedDir, "star_repos.json"), []byte("[]\n"), 0644))
	seedCfgSvc := config.NewService(seedDir)
	seedCfg := config.DefaultConfig(seedDir)
	seedCfg.Cloud.Enabled = true
	seedCfg.Cloud.Provider = backupdomain.GitProviderName
	seedCfg.Cloud.Credentials = map[string]string{
		"repo_url": remoteDir,
		"branch":   "master",
	}
	require.NoError(t, seedCfgSvc.Save(seedCfg))

	runGit(t, seedDir, "init")
	runGit(t, seedDir, "config", "user.email", "test@test.com")
	runGit(t, seedDir, "config", "user.name", "Test")
	runGit(t, seedDir, "checkout", "-b", "master")
	runGit(t, seedDir, "add", "skills", "meta", "config.json", "star_repos.json")
	runGit(t, seedDir, "commit", "-m", "seed master")
	runGit(t, seedDir, "remote", "add", "origin", remoteDir)
	runGit(t, seedDir, "push", "-u", "origin", "master")
	runGit(t, "", "--git-dir", remoteDir, "symbolic-ref", "HEAD", "refs/heads/master")

	// Simulate local repo initially on "main" with conflicting config.json, then configured to pull "master".
	cfg, err := app.config.Load()
	require.NoError(t, err)
	cfg.Cloud.Enabled = true
	cfg.Cloud.Provider = backupdomain.GitProviderName
	cfg.Cloud.Credentials = map[string]string{
		"repo_url": remoteDir,
		"branch":   "master",
	}
	require.NoError(t, app.config.Save(cfg))

	runGit(t, dataDir, "init")
	runGit(t, dataDir, "config", "user.email", "test@test.com")
	runGit(t, dataDir, "config", "user.name", "Test")
	runGit(t, dataDir, "checkout", "-b", "main")
	runGit(t, dataDir, "remote", "add", "origin", remoteDir)
	runGit(t, dataDir, "add", "config.json", "star_repos.json")
	runGit(t, dataDir, "commit", "-m", "local main")
	runGit(t, dataDir, "push", "-u", "origin", "main")

	err = app.RestoreFromCloud()
	require.Error(t, err)
	assert.True(t, app.GetGitConflictPending())

	require.NoError(t, app.ResolveGitConflict(false))
	assert.False(t, app.GetGitConflictPending())

	skills, err := app.storage.ListAll()
	require.NoError(t, err)
	require.Len(t, skills, 1)
	assert.Equal(t, "remote-skill", skills[0].Name)

	// Restore no longer auto-installs into agents (issue #104).
	_, err = os.Stat(filepath.Join(pushDir, "remote-skill"))
	assert.True(t, os.IsNotExist(err))
}

func newRestoreTestApp(t *testing.T) (*App, string, string, string) {
	t.Helper()

	dataDir := t.TempDir()
	pushDir := filepath.Join(dataDir, "agent-skills")
	skillsDir := appdata.SkillsDir(dataDir)
	starsPath := filepath.Join(dataDir, "star_repos.json")
	require.NoError(t, os.WriteFile(starsPath, []byte("[]"), 0644))

	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{{
		Name:     "codex",
		ScanDirs: []string{pushDir},
		PushDir:  pushDir,
		Enabled:  true,
	}}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.storage = skillcatalogapp.NewService(skillrepo.NewFilesystemStorage(skillsDir))
	app.cacheDir = filepath.Join(dataDir, "cache")
	app.starStorage = sourcerepo.NewStarRepoStorageWithBuiltinsAndCacheDir(starsPath, nil, cfg.RepoCacheDir)
	return app, pushDir, skillsDir, starsPath
}

func newLocalGitRepo(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@test.com")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "commit.gpgsign", "false")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello"), 0644))
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "init")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v failed: %s", args, string(output))
}
