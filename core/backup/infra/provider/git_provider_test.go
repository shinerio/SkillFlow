package provider

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	backupdomain "github.com/shinerio/skillflow/core/backup/domain"
)

func newGitTestCommand(args ...string) *exec.Cmd {
	return exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := newGitTestCommand(args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v, output: %s", args, err, string(out))
	}
	return string(out)
}

func runGitWithError(dir string, args ...string) (string, error) {
	cmd := newGitTestCommand(args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeRepoFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
}

func TestGitProviderSyncInitializesRepoAndPushes(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	base := t.TempDir()
	remoteDir := filepath.Join(base, "remote.git")
	runGit(t, "", "init", "--bare", remoteDir)

	localDir := filepath.Join(base, "skills")
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("mkdir localDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "skill.md"), []byte("# test"), 0644); err != nil {
		t.Fatalf("write skill.md: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(localDir, "cache"), 0755); err != nil {
		t.Fatalf("mkdir cache: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "cache", "tmp.bin"), []byte("tmp"), 0644); err != nil {
		t.Fatalf("write cache file: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(localDir, "memory"), 0755); err != nil {
		t.Fatalf("mkdir memory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "memory", "memory_local.json"), []byte(`{}`), 0644); err != nil {
		t.Fatalf("write memory_local.json: %v", err)
	}

	p := NewGitProvider()
	if err := p.Init(map[string]string{
		"repo_url": remoteDir,
		"branch":   "main",
	}); err != nil {
		t.Fatalf("init provider: %v", err)
	}
	if err := p.Sync(context.Background(), localDir, "", "", func(string) {}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(localDir, ".git")); err != nil {
		t.Fatalf("expected .git directory: %v", err)
	}

	origin := strings.TrimSpace(runGit(t, localDir, "remote", "get-url", "origin"))
	if origin != remoteDir {
		t.Fatalf("unexpected origin: got %q want %q", origin, remoteDir)
	}
	gitignore, err := os.ReadFile(filepath.Join(localDir, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if !strings.Contains(string(gitignore), "cache/") {
		t.Fatalf("expected .gitignore to contain cache/, got: %q", string(gitignore))
	}
	if !strings.Contains(string(gitignore), "*local.json") {
		t.Fatalf("expected .gitignore to contain *local.json, got: %q", string(gitignore))
	}
	_ = runGit(t, "", "--git-dir", remoteDir, "rev-parse", "--verify", "refs/heads/main")
	remoteFiles := runGit(t, "", "--git-dir", remoteDir, "ls-tree", "-r", "--name-only", "main")
	if strings.Contains(remoteFiles, "cache/") {
		t.Fatalf("cache should not be tracked, remote files: %s", remoteFiles)
	}
	if strings.Contains(remoteFiles, "memory_local.json") {
		t.Fatalf("memory_local.json should not be tracked, remote files: %s", remoteFiles)
	}
}

func TestGitProviderRestoreAllowsMissingRemoteBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	base := t.TempDir()
	remoteDir := filepath.Join(base, "remote.git")
	runGit(t, "", "init", "--bare", remoteDir)

	localDir := filepath.Join(base, "skills")
	p := NewGitProvider()
	if err := p.Init(map[string]string{
		"repo_url": remoteDir,
		"branch":   "main",
	}); err != nil {
		t.Fatalf("init provider: %v", err)
	}

	if err := p.Restore(context.Background(), "", "", localDir); err != nil {
		t.Fatalf("restore should allow missing remote branch, got: %v", err)
	}
}

func TestParseConflictFilesFromOutput(t *testing.T) {
	out := `
Auto-merging skills/a/skill.md
CONFLICT (content): Merge conflict in skills/a/skill.md
Auto-merging meta/123.json
CONFLICT (content): Merge conflict in meta/123.json
`
	files := parseConflictFilesFromOutput(out)
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d: %#v", len(files), files)
	}
	if files[0] != "skills/a/skill.md" || files[1] != "meta/123.json" {
		t.Fatalf("unexpected files: %#v", files)
	}
}

func TestGitProviderPendingChanges(t *testing.T) {
	remoteDir := t.TempDir()
	runGit(t, remoteDir, "init", "--bare")

	localDir := t.TempDir()
	p := NewGitProvider()
	if err := p.Init(map[string]string{
		"repo_url": remoteDir,
		"branch":   "main",
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	if err := p.ensureRepo(localDir); err != nil {
		t.Fatalf("ensureRepo failed: %v", err)
	}

	if err := os.WriteFile(filepath.Join(localDir, "existing.txt"), []byte("one"), 0644); err != nil {
		t.Fatalf("WriteFile existing.txt failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "delete.txt"), []byte("gone"), 0644); err != nil {
		t.Fatalf("WriteFile delete.txt failed: %v", err)
	}
	runGit(t, localDir, "add", "existing.txt", "delete.txt")
	runGit(t, localDir, "commit", "-m", "base")
	runGit(t, localDir, "push", "-u", "origin", "HEAD:main")

	if err := os.WriteFile(filepath.Join(localDir, "existing.txt"), []byte("two"), 0644); err != nil {
		t.Fatalf("WriteFile existing.txt update failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "added.txt"), []byte("new"), 0644); err != nil {
		t.Fatalf("WriteFile added.txt failed: %v", err)
	}
	if err := os.Remove(filepath.Join(localDir, "delete.txt")); err != nil {
		t.Fatalf("Remove delete.txt failed: %v", err)
	}

	changes, err := p.PendingChanges(localDir)
	if err != nil {
		t.Fatalf("PendingChanges failed: %v", err)
	}

	want := map[string]string{
		"added.txt":    "added",
		"delete.txt":   "deleted",
		"existing.txt": "modified",
	}
	if len(changes) != len(want) {
		t.Fatalf("expected %d changes, got %d: %+v", len(want), len(changes), changes)
	}
	for _, change := range changes {
		if want[change.Path] != change.Action {
			t.Fatalf("unexpected action for %s: got %s want %s", change.Path, change.Action, want[change.Path])
		}
	}
}

func TestGitProviderResolveConflictUseRemoteWithoutInit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	base := t.TempDir()
	remoteDir := filepath.Join(base, "remote.git")
	runGit(t, "", "init", "--bare", remoteDir)

	seedDir := filepath.Join(base, "seed")
	if err := os.MkdirAll(seedDir, 0755); err != nil {
		t.Fatalf("mkdir seedDir: %v", err)
	}
	runGit(t, seedDir, "init")
	runGit(t, seedDir, "config", "user.email", "skillflow@test")
	runGit(t, seedDir, "config", "user.name", "SkillFlow Test")
	runGit(t, seedDir, "checkout", "-b", "master")
	writeRepoFiles(t, seedDir, map[string]string{
		"config.json":     "{\n  \"source\": \"base\"\n}\n",
		"star_repos.json": "[\n  \"base\"\n]\n",
	})
	runGit(t, seedDir, "add", "-A")
	runGit(t, seedDir, "commit", "-m", "base")
	runGit(t, seedDir, "remote", "add", "origin", remoteDir)
	runGit(t, seedDir, "push", "-u", "origin", "master")
	runGit(t, "", "--git-dir", remoteDir, "symbolic-ref", "HEAD", "refs/heads/master")

	localDir := filepath.Join(base, "local")
	runGit(t, "", "clone", remoteDir, localDir)
	runGit(t, localDir, "config", "user.email", "skillflow@test")
	runGit(t, localDir, "config", "user.name", "SkillFlow Test")

	remoteWorkDir := filepath.Join(base, "remote-work")
	runGit(t, "", "clone", remoteDir, remoteWorkDir)
	runGit(t, remoteWorkDir, "config", "user.email", "skillflow@test")
	runGit(t, remoteWorkDir, "config", "user.name", "SkillFlow Test")
	writeRepoFiles(t, remoteWorkDir, map[string]string{
		"config.json":     "{\n  \"source\": \"remote\"\n}\n",
		"star_repos.json": "[\n  \"remote\"\n]\n",
	})
	runGit(t, remoteWorkDir, "add", "-A")
	runGit(t, remoteWorkDir, "commit", "-m", "remote change")
	runGit(t, remoteWorkDir, "push", "origin", "master")

	writeRepoFiles(t, localDir, map[string]string{
		"config.json":     "{\n  \"source\": \"local\"\n}\n",
		"star_repos.json": "[\n  \"local\"\n]\n",
	})
	runGit(t, localDir, "add", "-A")
	runGit(t, localDir, "commit", "-m", "local change")

	pullOut, err := runGitWithError(localDir, "pull", "--no-rebase", "--allow-unrelated-histories", "origin", "master")
	if err == nil {
		t.Fatal("expected git pull conflict")
	}
	if !strings.Contains(pullOut, "CONFLICT") {
		t.Fatalf("expected conflict output, got: %s", pullOut)
	}

	p := NewGitProvider()
	if err := p.ResolveConflictUseRemote(localDir); err != nil {
		t.Fatalf("ResolveConflictUseRemote() failed: %v", err)
	}
}

func seedBareRepoBranch(t *testing.T, remoteDir, branch string, files map[string]string, setHead bool) {
	t.Helper()
	seedDir := t.TempDir()
	runGit(t, seedDir, "init")
	runGit(t, seedDir, "config", "user.email", "skillflow@test")
	runGit(t, seedDir, "config", "user.name", "SkillFlow Test")
	runGit(t, seedDir, "checkout", "-b", branch)
	writeRepoFiles(t, seedDir, files)
	runGit(t, seedDir, "add", "-A")
	runGit(t, seedDir, "commit", "-m", "seed "+branch)
	runGit(t, seedDir, "remote", "add", "origin", remoteDir)
	runGit(t, seedDir, "push", "-u", "origin", branch)
	if setHead {
		runGit(t, "", "--git-dir", remoteDir, "symbolic-ref", "HEAD", "refs/heads/"+branch)
	}
}

func TestGitProviderRestoreAutoDetectsRemoteDefaultMasterBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	base := t.TempDir()
	remoteDir := filepath.Join(base, "remote.git")
	runGit(t, "", "init", "--bare", remoteDir)
	seedBareRepoBranch(t, remoteDir, "master", map[string]string{
		"skills/demo/skill.md": "# Restored from master\n",
	}, true)

	localDir := filepath.Join(base, "local")
	p := NewGitProvider()
	if err := p.Init(map[string]string{
		"repo_url": remoteDir,
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if err := p.Restore(context.Background(), "", "", localDir); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(localDir, "skills", "demo", "skill.md"))
	if err != nil {
		t.Fatalf("expected restored skill file: %v", err)
	}
	if string(content) != "# Restored from master\n" {
		t.Fatalf("unexpected skill content: %q", string(content))
	}
}

func TestGitProviderRestoreErrorsWhenConfiguredBranchMissingOnNonEmptyRemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	base := t.TempDir()
	remoteDir := filepath.Join(base, "remote.git")
	runGit(t, "", "init", "--bare", remoteDir)
	seedBareRepoBranch(t, remoteDir, "master", map[string]string{
		"skills/demo/skill.md": "# Master data\n",
	}, true)

	localDir := filepath.Join(base, "local")
	p := NewGitProvider()
	if err := p.Init(map[string]string{
		"repo_url": remoteDir,
		"branch":   "main",
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	err := p.Restore(context.Background(), "", "", localDir)
	if err == nil {
		t.Fatal("expected error when configured branch is missing on non-empty remote")
	}
	if !strings.Contains(err.Error(), "main") || !strings.Contains(err.Error(), "master") {
		t.Fatalf("expected error to mention configured and available branches, got: %v", err)
	}
}

func TestGitProviderResolveConflictUseRemoteHonorsConfiguredBranchOverLocalBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	base := t.TempDir()
	remoteDir := filepath.Join(base, "remote.git")
	runGit(t, "", "init", "--bare", remoteDir)
	seedBareRepoBranch(t, remoteDir, "master", map[string]string{
		"config.json":          "{\n  \"source\": \"master\"\n}\n",
		"skills/demo/skill.md": "# Real master skill\n",
	}, true)
	seedBareRepoBranch(t, remoteDir, "main", map[string]string{
		"config.json": "{\n  \"source\": \"main\"\n}\n",
	}, false)

	localDir := filepath.Join(base, "local")
	runGit(t, "", "clone", "-b", "main", remoteDir, localDir)
	runGit(t, localDir, "config", "user.email", "skillflow@test")
	runGit(t, localDir, "config", "user.name", "SkillFlow Test")
	writeRepoFiles(t, localDir, map[string]string{
		"config_local.json": "{\"localOnly\":true}\n",
	})

	p := NewGitProvider()
	if err := p.Init(map[string]string{
		"repo_url": remoteDir,
		"branch":   "master",
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	err := p.Restore(context.Background(), "", "", localDir)
	var conflictErr *backupdomain.GitConflictError
	if !errors.As(err, &conflictErr) {
		t.Fatalf("expected GitConflictError when pulling unrelated master into main, got: %v", err)
	}

	if err := p.ResolveConflictUseRemote(localDir); err != nil {
		t.Fatalf("ResolveConflictUseRemote failed: %v", err)
	}

	cfgBytes, err := os.ReadFile(filepath.Join(localDir, "config.json"))
	if err != nil {
		t.Fatalf("read config.json: %v", err)
	}
	if !strings.Contains(string(cfgBytes), `"source": "master"`) {
		t.Fatalf("expected config.json from master, got: %s", string(cfgBytes))
	}
	skillBytes, err := os.ReadFile(filepath.Join(localDir, "skills", "demo", "skill.md"))
	if err != nil {
		t.Fatalf("expected master skill file after ResolveConflictUseRemote: %v", err)
	}
	if string(skillBytes) != "# Real master skill\n" {
		t.Fatalf("unexpected skill content: %q", string(skillBytes))
	}
	currentBranch := strings.TrimSpace(runGit(t, localDir, "branch", "--show-current"))
	if currentBranch != "master" {
		t.Fatalf("expected local branch to be aligned to master, got %q", currentBranch)
	}
	if _, err := os.Stat(filepath.Join(localDir, "config_local.json")); err != nil {
		t.Fatalf("expected ignored local-only file to be preserved: %v", err)
	}
}

func TestGitProviderSyncAutoDetectsRemoteDefaultMasterBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	base := t.TempDir()
	remoteDir := filepath.Join(base, "remote.git")
	runGit(t, "", "init", "--bare", remoteDir)
	seedBareRepoBranch(t, remoteDir, "master", map[string]string{
		"config.json": "{\"v\":1}\n",
	}, true)

	localDir := filepath.Join(base, "local")
	runGit(t, "", "clone", remoteDir, localDir)
	writeRepoFiles(t, localDir, map[string]string{
		"config.json": "{\"v\":2}\n",
	})

	p := NewGitProvider()
	if err := p.Init(map[string]string{
		"repo_url": remoteDir,
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if err := p.Sync(context.Background(), localDir, "", "", func(string) {}); err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	heads := runGit(t, "", "--git-dir", remoteDir, "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	if strings.TrimSpace(heads) != "master" {
		t.Fatalf("expected only master branch on remote, got: %q", strings.TrimSpace(heads))
	}
	masterCfg := runGit(t, "", "--git-dir", remoteDir, "show", "master:config.json")
	if !strings.Contains(masterCfg, `"v":2`) {
		t.Fatalf("expected updated config on master, got: %s", masterCfg)
	}
}

func TestGitProviderResolveConflictUseLocalHonorsConfiguredBranchAndExcludesLocalFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	base := t.TempDir()
	remoteDir := filepath.Join(base, "remote.git")
	runGit(t, "", "init", "--bare", remoteDir)
	seedBareRepoBranch(t, remoteDir, "master", map[string]string{
		"config.json": "{\"source\":\"remote-master\"}\n",
	}, true)
	seedBareRepoBranch(t, remoteDir, "main", map[string]string{
		"config.json": "{\"source\":\"local-main\"}\n",
	}, false)

	localDir := filepath.Join(base, "local")
	runGit(t, "", "clone", "-b", "main", remoteDir, localDir)
	runGit(t, localDir, "config", "user.email", "skillflow@test")
	runGit(t, localDir, "config", "user.name", "SkillFlow Test")
	writeRepoFiles(t, localDir, map[string]string{
		"config_local.json": "{\"secret\":\"do-not-push\"}\n",
		"cache/tmp.txt":     "temp",
	})

	p := NewGitProvider()
	if err := p.Init(map[string]string{
		"repo_url": remoteDir,
		"branch":   "master",
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	err := p.Restore(context.Background(), "", "", localDir)
	var conflictErr *backupdomain.GitConflictError
	if !errors.As(err, &conflictErr) {
		t.Fatalf("expected GitConflictError, got: %v", err)
	}

	if err := p.ResolveConflictUseLocal(localDir); err != nil {
		t.Fatalf("ResolveConflictUseLocal failed: %v", err)
	}

	masterCfg := runGit(t, "", "--git-dir", remoteDir, "show", "master:config.json")
	if !strings.Contains(masterCfg, `"source":"local-main"`) {
		t.Fatalf("expected local content force-pushed to master, got: %s", masterCfg)
	}
	masterFiles := runGit(t, "", "--git-dir", remoteDir, "ls-tree", "-r", "--name-only", "master")
	if strings.Contains(masterFiles, "config_local.json") || strings.Contains(masterFiles, "cache/") {
		t.Fatalf("excluded files should not be pushed to master: %s", masterFiles)
	}
}
