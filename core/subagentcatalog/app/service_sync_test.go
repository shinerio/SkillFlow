package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shinerio/skillflow/core/subagentcatalog/domain"
	"github.com/shinerio/skillflow/core/subagentcatalog/infra/discovery"
	"github.com/shinerio/skillflow/core/subagentcatalog/infra/repository"
)

// fakeGitSource simulates CloneOrUpdate by copying a prepared source directory
// into the cache dir, so sync logic can be tested without a real git clone.
// The cache dir is derived from the repo URL (sha1) so en and zh repos do not
// collide.
type fakeGitSource struct {
	cacheRoot string
	sourceDir string
}

func (f fakeGitSource) CheckGitInstalled() error { return nil }
func (f fakeGitSource) CacheDir(cacheRoot, repoURL string) (string, error) {
	sum := sha1.Sum([]byte(repoURL))
	return filepath.Join(cacheRoot, "repo-"+hex.EncodeToString(sum[:8])), nil
}
func (f fakeGitSource) CloneOrUpdate(ctx context.Context, repoURL, dir, proxyURL string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := copyDir(f.sourceDir, dir); err != nil {
		return err
	}
	// Mimic a real clone which leaves a .git marker so cloned-state checks pass.
	return os.MkdirAll(filepath.Join(dir, ".git"), 0755)
}

func copyDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := os.MkdirAll(d, 0755); err != nil {
				return err
			}
			if err := copyDir(s, d); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(s)
		if err != nil {
			return err
		}
		if err := os.WriteFile(d, data, 0644); err != nil {
			return err
		}
	}
	return nil
}

func newSyncTestService(t *testing.T) (*Service, string, *fakeGitSource) {
	t.Helper()
	root := t.TempDir()
	cacheRoot := t.TempDir()
	sourceDir := t.TempDir()
	git := fakeGitSource{cacheRoot: cacheRoot, sourceDir: sourceDir}
	service := NewServiceWithGit(repository.NewFilesystemStorage(root), discovery.NewDirScanner(), git)
	return service, cacheRoot, &git
}

func writeSyncAgent(t *testing.T, dir, category, slug, description string) {
	t.Helper()
	path := filepath.Join(dir, category, slug+".md")
	content := "---\nname: " + slug + "\ndescription: " + description + "\nemoji: X\n---\n\n# " + slug + "\n"
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestSyncBuiltinRepoImportsAllOnFirstSync(t *testing.T) {
	service, cacheRoot, git := newSyncTestService(t)
	writeSyncAgent(t, git.sourceDir, "engineering", "backend-architect", "Scalable systems")
	writeSyncAgent(t, git.sourceDir, "marketing", "seo-specialist", "SEO expert")

	result, err := service.SyncBuiltinRepo(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangEN)
	if err != nil {
		t.Fatal(err)
	}
	if result.Added != 2 || result.Updated != 0 || result.Unchanged != 0 || result.Total != 2 {
		t.Fatalf("unexpected sync result: %+v", result)
	}
	if result.SyncError != "" {
		t.Fatalf("unexpected sync error: %s", result.SyncError)
	}
	wantSource := domain.BuiltinRepoByLang(domain.BuiltinAgentSourceLangEN).Source
	items, _ := service.ListSubagents()
	if len(items) != 2 {
		t.Fatalf("expected 2 items in library, got %d", len(items))
	}
	for _, item := range items {
		if item.Source != wantSource {
			t.Fatalf("expected source %q, got %q", wantSource, item.Source)
		}
	}
}

func TestSyncBuiltinRepoOverwritesChangedContent(t *testing.T) {
	service, cacheRoot, git := newSyncTestService(t)
	writeSyncAgent(t, git.sourceDir, "engineering", "backend-architect", "Scalable systems")

	if _, err := service.SyncBuiltinRepo(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangEN); err != nil {
		t.Fatal(err)
	}

	// Change the description upstream and sync again.
	writeSyncAgent(t, git.sourceDir, "engineering", "backend-architect", "Distributed systems architect")
	result, err := service.SyncBuiltinRepo(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangEN)
	if err != nil {
		t.Fatal(err)
	}
	if result.Added != 0 || result.Updated != 1 || result.Unchanged != 0 {
		t.Fatalf("expected 1 updated, got %+v", result)
	}
	item, _ := service.GetSubagent("backend-architect")
	if item.Description != "Distributed systems architect" {
		t.Fatalf("description not refreshed: %q", item.Description)
	}
}

func TestSyncBuiltinRepoReportsUnchangedForIdenticalContent(t *testing.T) {
	service, cacheRoot, git := newSyncTestService(t)
	writeSyncAgent(t, git.sourceDir, "engineering", "backend-architect", "Scalable systems")

	if _, err := service.SyncBuiltinRepo(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangEN); err != nil {
		t.Fatal(err)
	}
	result, err := service.SyncBuiltinRepo(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangEN)
	if err != nil {
		t.Fatal(err)
	}
	if result.Unchanged != 1 || result.Updated != 0 || result.Added != 0 {
		t.Fatalf("expected 1 unchanged, got %+v", result)
	}
}

func TestSyncBuiltinRepoAddsNewAgentsOnResync(t *testing.T) {
	service, cacheRoot, git := newSyncTestService(t)
	writeSyncAgent(t, git.sourceDir, "engineering", "backend-architect", "Scalable systems")
	if _, err := service.SyncBuiltinRepo(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangEN); err != nil {
		t.Fatal(err)
	}

	writeSyncAgent(t, git.sourceDir, "design", "ui-designer", "UI design expert")
	result, err := service.SyncBuiltinRepo(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangEN)
	if err != nil {
		t.Fatal(err)
	}
	if result.Added != 1 || result.Unchanged != 1 {
		t.Fatalf("expected 1 added + 1 unchanged, got %+v", result)
	}
}

func TestGetBuiltinRepoStatusReportsCacheAndLibrary(t *testing.T) {
	service, cacheRoot, git := newSyncTestService(t)
	writeSyncAgent(t, git.sourceDir, "engineering", "backend-architect", "Scalable systems")

	status, err := service.GetBuiltinRepoStatus(cacheRoot, domain.BuiltinAgentSourceLangEN)
	if err != nil {
		t.Fatal(err)
	}
	if status.Cloned {
		t.Fatal("expected cloned=false before sync")
	}
	if status.LibraryCount != 0 {
		t.Fatalf("expected 0 library count before sync, got %d", status.LibraryCount)
	}

	if _, err := service.SyncBuiltinRepo(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangEN); err != nil {
		t.Fatal(err)
	}
	status, _ = service.GetBuiltinRepoStatus(cacheRoot, domain.BuiltinAgentSourceLangEN)
	if !status.Cloned {
		t.Fatal("expected cloned=true after sync")
	}
	if status.LibraryCount != 1 {
		t.Fatalf("expected 1 library count after sync, got %d", status.LibraryCount)
	}
	_ = git
}

// TestSwitchBuiltinRepoSourceRemovesOtherLangCards verifies that switching
// language deletes cards imported from the other language's built-in repo and
// imports the new language's cards, while manually imported cards are kept.
func TestSwitchBuiltinRepoSourceRemovesOtherLangCards(t *testing.T) {
	service, cacheRoot, git := newSyncTestService(t)
	// Seed the English repo content.
	writeSyncAgent(t, git.sourceDir, "engineering", "backend-architect", "EN scalable systems")
	if _, err := service.SyncBuiltinRepo(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangEN); err != nil {
		t.Fatal(err)
	}

	// Manually import a card (empty source) that must survive a language switch.
	manualDir := t.TempDir()
	writeSyncAgent(t, manualDir, "custom", "my-manual-agent", "Manual agent")
	if _, err := service.ImportFromDir(manualDir, "local", "", DefaultImportScanDepth); err != nil {
		t.Fatal(err)
	}

	// Switch to Chinese: EN builtin cards must be removed, manual card kept,
	// ZH builtin cards (same source dir for the fake) imported.
	result, err := service.SwitchBuiltinRepoSource(context.Background(), cacheRoot, "", domain.BuiltinAgentSourceLangZH)
	if err != nil {
		t.Fatal(err)
	}
	if result.Added == 0 {
		t.Fatalf("expected ZH cards to be imported on switch, got %+v", result)
	}
	items, _ := service.ListSubagents()
	enSource := domain.BuiltinRepoByLang(domain.BuiltinAgentSourceLangEN).Source
	zhSource := domain.BuiltinRepoByLang(domain.BuiltinAgentSourceLangZH).Source
	var hasEN, hasZH, hasManual bool
	for _, item := range items {
		if strings.EqualFold(item.Source, enSource) {
			hasEN = true
		}
		if strings.EqualFold(item.Source, zhSource) {
			hasZH = true
		}
		if item.Name == "my-manual-agent" {
			hasManual = true
		}
	}
	if hasEN {
		t.Fatal("EN builtin cards should have been removed on switch to ZH")
	}
	if !hasZH {
		t.Fatal("ZH builtin cards should be present after switch")
	}
	if !hasManual {
		t.Fatal("manually imported card should survive language switch")
	}
}

func TestSwitchBuiltinRepoSourceRejectsInvalidLang(t *testing.T) {
	service, cacheRoot, _ := newSyncTestService(t)
	if _, err := service.SwitchBuiltinRepoSource(context.Background(), cacheRoot, "", "fr"); err == nil {
		t.Fatal("expected error for invalid language")
	}
}
