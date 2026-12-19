package repository

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shinerio/skillflow/core/platform/appdata"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
)

func TestStarRepoStorageLoadEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "star_repos.json")
	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, appdata.RepoCacheDir(filepath.Dir(path)))
	repos, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if repos != nil {
		t.Fatalf("expected nil, got %v", repos)
	}
}

func TestStarRepoStorageSaveLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "star_repos.json")
	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, appdata.RepoCacheDir(filepath.Dir(path)))
	localDir := filepath.Join(dir, "cache", "repos", "github.com", "a", "b")
	want := []sourcedomain.StarRepo{
		{Kind: sourcedomain.StarRepoKindSkill, URL: "https://github.com/a/b", Name: "a/b", LocalDir: localDir, LastSync: time.Time{}},
	}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"localDir"`) {
		t.Fatalf("expected synced file to exclude localDir, got %s", string(raw))
	}
	if strings.Contains(string(raw), `"lastSync"`) || strings.Contains(string(raw), `"syncError"`) {
		t.Fatalf("expected synced file to exclude local fields, got %s", string(raw))
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mismatch:\n got: %+v\nwant: %+v", got, want)
	}
}

func TestStarRepoStorageSaveLoadPersistsLocalStateInLocalFileOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "star_repos.json")
	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, appdata.RepoCacheDir(filepath.Dir(path)))
	localDir := filepath.Join(dir, "cache", "repos", "github.com", "a", "b")
	lastSync := time.Now().UTC().Truncate(time.Second)
	want := []sourcedomain.StarRepo{
		{
			URL:       "https://github.com/a/b",
			Name:      "a/b",
			Source:    "github.com/a/b",
			LocalDir:  localDir,
			LastSync:  lastSync,
			SyncError: "network timeout",
		},
	}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}

	syncedRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(syncedRaw), `"lastSync"`) || strings.Contains(string(syncedRaw), `"syncError"`) {
		t.Fatalf("expected synced file to exclude local state fields, got %s", string(syncedRaw))
	}

	localRaw, err := os.ReadFile(filepath.Join(dir, "star_repos_local.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(localRaw), `"lastSync"`) || !strings.Contains(string(localRaw), `"syncError"`) {
		t.Fatalf("expected local state file to include local fields, got %s", string(localRaw))
	}

	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(got))
	}
	if got[0].SyncError != "network timeout" {
		t.Fatalf("unexpected syncError: %q", got[0].SyncError)
	}
	if got[0].LastSync.UTC().Truncate(time.Second) != lastSync {
		t.Fatalf("unexpected lastSync: got %s want %s", got[0].LastSync.UTC().Format(time.RFC3339), lastSync.Format(time.RFC3339))
	}
}

func TestStarRepoStorageLoadMigratesLegacyLocalFieldsToLocalFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "star_repos.json")
	legacy := sourcedomain.StarRepoCatalog{
		Groups: sourcedomain.DefaultStarRepoGroups(),
		Repos: []sourcedomain.StarRepo{{
			URL:       "https://github.com/a/b",
			Name:      "a/b",
			Source:    "github.com/a/b",
			LocalDir:  "cache/repos/github.com/a/b",
			LastSync:  time.Now().UTC().Truncate(time.Second),
			SyncError: "legacy err",
		}},
	}
	data, err := json.MarshalIndent(legacy, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, appdata.RepoCacheDir(filepath.Dir(path)))
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 repo, got %+v", got)
	}
	if got[0].SyncError != "legacy err" || got[0].LastSync.IsZero() {
		t.Fatalf("expected local state to survive migration, got %+v", got[0])
	}

	syncedRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(syncedRaw), `"lastSync"`) || strings.Contains(string(syncedRaw), `"syncError"`) || strings.Contains(string(syncedRaw), `"localDir"`) {
		t.Fatalf("expected migrated synced file to drop local-only fields, got %s", string(syncedRaw))
	}
	if _, err := os.Stat(filepath.Join(dir, "star_repos_local.json")); err != nil {
		t.Fatalf("expected local state file created after migration: %v", err)
	}
}

func TestStarRepoStorageLoadCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "star_repos.json")
	if err := os.WriteFile(path, []byte("{not valid json"), 0644); err != nil {
		t.Fatal(err)
	}
	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, appdata.RepoCacheDir(filepath.Dir(path)))
	_, err := s.Load()
	if err == nil {
		t.Fatal("expected error for corrupt JSON, got nil")
	}
}

func TestStarRepoStorageLoadMigratesAbsoluteLocalDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "star_repos.json")
	localDir := filepath.Join(dir, "cache", "repos", "github.com", "a", "b")
	catalog := sourcedomain.StarRepoCatalog{
		Groups: sourcedomain.DefaultStarRepoGroups(),
		Repos:  []sourcedomain.StarRepo{{URL: "https://github.com/a/b", Name: "a/b", LocalDir: localDir}},
	}
	data, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, appdata.RepoCacheDir(filepath.Dir(path)))
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].LocalDir != localDir {
		t.Fatalf("unexpected load result: %+v", got)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"localDir"`) {
		t.Fatalf("expected migrated synced file to drop localDir, got %s", string(raw))
	}
}

func TestStarRepoStorageResolvesLocalDirFromCustomRepoCacheRoot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "star_repos.json")
	cacheRoot := filepath.Join(dir, "volumes", "repo-cache")
	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, cacheRoot)
	repos := []sourcedomain.StarRepo{{
		URL:    "https://github.com/a/b",
		Name:   "a/b",
		Source: "github.com/a/b",
	}}
	if err := s.Save(repos); err != nil {
		t.Fatal(err)
	}

	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 repo, got %+v", got)
	}
	wantLocalDir := filepath.Join(cacheRoot, "github.com", "a", "b")
	if got[0].LocalDir != wantLocalDir {
		t.Fatalf("unexpected localDir: got %q want %q", got[0].LocalDir, wantLocalDir)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"localDir"`) {
		t.Fatalf("expected synced file to exclude localDir, got %s", string(raw))
	}
}

func TestStarRepoStorageLoadSeedsBuiltinsOnlyOnFirstInit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "star_repos.json")
	builtins := []string{
		"https://github.com/anthropics/skills.git",
		"https://github.com/ComposioHQ/awesome-claude-skills.git",
		"https://github.com/affaan-m/everything-claude-code.git",
	}
	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, builtins, appdata.RepoCacheDir(dir))

	first, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(builtins) {
		t.Fatalf("expected %d builtin repos, got %d", len(builtins), len(first))
	}
	for _, wantURL := range builtins {
		found := false
		for _, gotRepo := range first {
			if gotRepo.URL == wantURL {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected seeded repo list to include %s, got %+v", wantURL, first)
		}
	}

	if err := s.Save([]sourcedomain.StarRepo{}); err != nil {
		t.Fatal(err)
	}

	second, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 0 {
		t.Fatalf("expected empty repos after user deletion, got %d", len(second))
	}
}

func TestStarRepoStorageLoadDoesNotSeedWhenBuiltinsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "star_repos.json")
	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, appdata.RepoCacheDir(filepath.Dir(path)))
	repos, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if repos != nil {
		t.Fatalf("expected nil repos without builtins, got %+v", repos)
	}
}

func TestStarRepoStoragePersistsAndRestoresKinds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "star_repos.json")
	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, appdata.RepoCacheDir(filepath.Dir(path)))
	want := []sourcedomain.StarRepo{
		{Kind: sourcedomain.StarRepoKindSkill, URL: "https://github.com/a/shared", Name: "a/shared", Source: "github.com/a/shared"},
		{Kind: sourcedomain.StarRepoKindSubagent, URL: "https://github.com/a/shared", Name: "a/shared", Source: "github.com/a/shared"},
		{Kind: sourcedomain.StarRepoKindMCP, URL: "https://github.com/a/mcps", Name: "a/mcps", Source: "github.com/a/mcps"},
	}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 repos, got %+v", got)
	}
	if got[0].Kind != sourcedomain.StarRepoKindSkill || got[1].Kind != sourcedomain.StarRepoKindSubagent || got[2].Kind != sourcedomain.StarRepoKindMCP {
		t.Fatalf("unexpected kinds: %+v", got)
	}
	if got[0].LocalDir != got[1].LocalDir || got[0].LocalDir == "" {
		t.Fatalf("expected shared cache localDir across kinds for same repo, got %q vs %q", got[0].LocalDir, got[1].LocalDir)
	}
}

func TestStarRepoStorageCatalogCustomGroupsSubGroupsAndNotes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "star_repos.json")
	s := NewStarRepoStorageWithBuiltinsAndCacheDir(path, nil, appdata.RepoCacheDir(dir))

	catalog := sourcedomain.StarRepoCatalog{
		Groups: []sourcedomain.StarRepoGroup{
			{ID: sourcedomain.StarRepoKindSkill, Builtin: true, SubGroups: []string{"Official", "Tools"}},
			{ID: sourcedomain.StarRepoKindSubagent, Builtin: true, SubGroups: []string{"Review"}},
			{ID: sourcedomain.StarRepoKindMCP, Builtin: true},
			{ID: sourcedomain.StarRepoKind("custom-aabbccdd"), Name: "OSS Projects", Builtin: false, SubGroups: []string{"Frontend"}},
		},
		Repos: []sourcedomain.StarRepo{
			{
				Kind:     sourcedomain.StarRepoKindSkill,
				SubGroup: "Official",
				Note:     "# Official Skills",
				URL:      "https://github.com/a/skills",
				Name:     "a/skills",
				Source:   "github.com/a/skills",
			},
			{
				Kind:     sourcedomain.StarRepoKind("custom-aabbccdd"),
				SubGroup: "Frontend",
				Note:     "Great UI library",
				URL:      "https://github.com/a/ui",
				Name:     "a/ui",
				Source:   "github.com/a/ui",
			},
		},
	}
	if err := s.SaveCatalog(catalog); err != nil {
		t.Fatal(err)
	}

	loaded, err := s.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Groups) != 4 {
		t.Fatalf("expected 4 groups, got %+v", loaded.Groups)
	}
	if len(loaded.Groups[0].SubGroups) != 2 || loaded.Groups[3].Name != "OSS Projects" {
		t.Fatalf("unexpected groups: %+v", loaded.Groups)
	}
	if len(loaded.Repos) != 2 {
		t.Fatalf("expected 2 repos, got %+v", loaded.Repos)
	}
	if loaded.Repos[0].SubGroup != "Official" || loaded.Repos[0].Note != "# Official Skills" || loaded.Repos[0].LocalDir == "" {
		t.Fatalf("unexpected builtin repo: %+v", loaded.Repos[0])
	}
	if loaded.Repos[1].SubGroup != "Frontend" || loaded.Repos[1].Note != "Great UI library" || loaded.Repos[1].LocalDir != "" {
		t.Fatalf("expected custom repo without localDir, got %+v", loaded.Repos[1])
	}

	// Save(repos) must preserve custom groups and subgroups.
	if err := s.Save(loaded.Repos); err != nil {
		t.Fatal(err)
	}
	afterSave, err := s.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(afterSave.Groups) != 4 || len(afterSave.Groups[0].SubGroups) != 2 {
		t.Fatalf("expected Save(repos) to preserve groups, got %+v", afterSave.Groups)
	}
}
