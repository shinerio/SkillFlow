package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
)

type fakeStorage struct {
	groups []sourcedomain.StarRepoGroup
	repos  []sourcedomain.StarRepo
}

func (f *fakeStorage) Load() ([]sourcedomain.StarRepo, error) {
	return append([]sourcedomain.StarRepo(nil), f.repos...), nil
}

func (f *fakeStorage) Save(repos []sourcedomain.StarRepo) error {
	f.repos = append([]sourcedomain.StarRepo(nil), repos...)
	return nil
}

func (f *fakeStorage) LoadCatalog() (sourcedomain.StarRepoCatalog, error) {
	groups := f.groups
	if len(groups) == 0 {
		groups = sourcedomain.DefaultStarRepoGroups()
	}
	copiedGroups := make([]sourcedomain.StarRepoGroup, len(groups))
	for i, g := range groups {
		copiedGroups[i] = g
		copiedGroups[i].SubGroups = append([]string(nil), g.SubGroups...)
	}
	return sourcedomain.StarRepoCatalog{
		Groups: copiedGroups,
		Repos:  append([]sourcedomain.StarRepo(nil), f.repos...),
	}, nil
}

func (f *fakeStorage) SaveCatalog(catalog sourcedomain.StarRepoCatalog) error {
	copiedGroups := make([]sourcedomain.StarRepoGroup, len(catalog.Groups))
	for i, g := range catalog.Groups {
		copiedGroups[i] = g
		copiedGroups[i].SubGroups = append([]string(nil), g.SubGroups...)
	}
	f.groups = copiedGroups
	f.repos = append([]sourcedomain.StarRepo(nil), catalog.Repos...)
	return nil
}

type fakeScanner struct {
	byDir map[string][]sourcedomain.SourceSkillCandidate
}

func (f *fakeScanner) ScanSkillsWithMaxDepth(repoDir, repoURL, repoName, source string, maxDepth int) ([]sourcedomain.SourceSkillCandidate, error) {
	return append([]sourcedomain.SourceSkillCandidate(nil), f.byDir[repoDir]...), nil
}

type fakeGitClient struct {
	nameByURL       map[string]string
	sourceByURL     map[string]string
	cacheByURL      map[string]string
	cloneCalls      []string
	cloneErrByURL   map[string]error
	cloneCredsCalls []string
	authError       error
	sshAuthError    error
}

func (f *fakeGitClient) CheckGitInstalled() error { return nil }
func (f *fakeGitClient) ParseRepoName(repoURL string) (string, error) {
	return f.nameByURL[repoURL], nil
}
func (f *fakeGitClient) RepoSource(repoURL string) (string, error) {
	return f.sourceByURL[repoURL], nil
}
func (f *fakeGitClient) CacheDir(dataDir, repoURL string) (string, error) {
	return f.cacheByURL[repoURL], nil
}
func (f *fakeGitClient) SameRepo(repoA, repoB string) bool {
	return f.sourceByURL[repoA] == f.sourceByURL[repoB]
}
func (f *fakeGitClient) CloneOrUpdate(ctx context.Context, repoURL, dir, proxyURL string) error {
	f.cloneCalls = append(f.cloneCalls, repoURL)
	return f.cloneErrByURL[repoURL]
}
func (f *fakeGitClient) CloneOrUpdateWithCreds(ctx context.Context, repoURL, dir, proxyURL, username, password string) error {
	f.cloneCredsCalls = append(f.cloneCredsCalls, repoURL)
	return f.cloneErrByURL[repoURL]
}
func (f *fakeGitClient) IsAuthError(err error) bool    { return err == f.authError }
func (f *fakeGitClient) IsSSHAuthError(err error) bool { return err == f.sshAuthError }

func TestTrackStarRepoAddsNewTrackedRepo(t *testing.T) {
	storage := &fakeStorage{}
	git := &fakeGitClient{
		nameByURL:   map[string]string{"https://github.com/octo/demo": "octo/demo"},
		sourceByURL: map[string]string{"https://github.com/octo/demo": "github.com/octo/demo"},
		cacheByURL:  map[string]string{"https://github.com/octo/demo": filepath.Join("/data", "cache", "github.com", "octo", "demo")},
	}
	service := NewService(storage, &fakeScanner{}, git)

	repo, err := service.TrackStarRepoByKind(context.Background(), "/data", sourcedomain.StarRepoKindSkill, "https://github.com/octo/demo", "")
	if err != nil {
		t.Fatal(err)
	}

	if repo.URL != "https://github.com/octo/demo" {
		t.Fatalf("unexpected repo: %+v", repo)
	}
	if repo.Name != "octo/demo" || repo.Source != "github.com/octo/demo" {
		t.Fatalf("unexpected repo metadata: %+v", repo)
	}
	if repo.LocalDir != filepath.Join("/data", "cache", "github.com", "octo", "demo") {
		t.Fatalf("unexpected local dir: %+v", repo)
	}
	if repo.LastSync.IsZero() {
		t.Fatalf("expected last sync after successful clone, got %+v", repo)
	}
	if len(storage.repos) != 1 {
		t.Fatalf("expected 1 repo persisted, got %+v", storage.repos)
	}
	if len(git.cloneCalls) != 1 || git.cloneCalls[0] != "https://github.com/octo/demo" {
		t.Fatalf("unexpected clone calls: %+v", git.cloneCalls)
	}
}

func TestTrackStarRepoReturnsExistingTrackedRepoWithoutCloning(t *testing.T) {
	storage := &fakeStorage{repos: []sourcedomain.StarRepo{{
		URL:      "https://github.com/octo/demo.git",
		Name:     "octo/demo",
		Source:   "github.com/octo/demo",
		LocalDir: "/data/cache/github.com/octo/demo",
	}}}
	git := &fakeGitClient{
		sourceByURL: map[string]string{
			"https://github.com/octo/demo.git": "github.com/octo/demo",
			"https://github.com/octo/demo":     "github.com/octo/demo",
		},
	}
	service := NewService(storage, &fakeScanner{}, git)

	repo, err := service.TrackStarRepoByKind(context.Background(), "/data", sourcedomain.StarRepoKindSkill, "https://github.com/octo/demo", "")
	if err != nil {
		t.Fatal(err)
	}
	if repo.URL != "https://github.com/octo/demo.git" {
		t.Fatalf("expected existing repo returned, got %+v", repo)
	}
	if len(git.cloneCalls) != 0 {
		t.Fatalf("expected no clone, got %+v", git.cloneCalls)
	}
}

func TestTrackStarRepoRecordsSyncErrorWhenCloneFails(t *testing.T) {
	storage := &fakeStorage{}
	git := &fakeGitClient{
		nameByURL:     map[string]string{"https://github.com/octo/demo": "octo/demo"},
		sourceByURL:   map[string]string{"https://github.com/octo/demo": "github.com/octo/demo"},
		cacheByURL:    map[string]string{"https://github.com/octo/demo": filepath.Join("/data", "cache", "github.com", "octo", "demo")},
		cloneErrByURL: map[string]error{"https://github.com/octo/demo": errors.New("network timeout")},
	}
	service := NewService(storage, &fakeScanner{}, git)

	repo, err := service.TrackStarRepoByKind(context.Background(), "/data", sourcedomain.StarRepoKindSkill, "https://github.com/octo/demo", "")
	if err != nil {
		t.Fatal(err)
	}
	if repo.SyncError != "network timeout" {
		t.Fatalf("expected sync error to be recorded, got %+v", repo)
	}
	if !repo.LastSync.IsZero() {
		t.Fatalf("expected zero last sync on failure, got %+v", repo)
	}
}

func TestTrackStarRepoReturnsAuthErrorWithoutPersistingFailedRepo(t *testing.T) {
	authErr := errors.New("authentication failed")
	storage := &fakeStorage{}
	git := &fakeGitClient{
		nameByURL:     map[string]string{"https://github.com/octo/demo": "octo/demo"},
		sourceByURL:   map[string]string{"https://github.com/octo/demo": "github.com/octo/demo"},
		cacheByURL:    map[string]string{"https://github.com/octo/demo": filepath.Join("/data", "cache", "github.com", "octo", "demo")},
		cloneErrByURL: map[string]error{"https://github.com/octo/demo": authErr},
		authError:     authErr,
	}
	service := NewService(storage, &fakeScanner{}, git)

	repo, err := service.TrackStarRepoByKind(context.Background(), "/data", sourcedomain.StarRepoKindSkill, "https://github.com/octo/demo", "")
	if err == nil {
		t.Fatal("expected auth error, got nil")
	}
	if repo != nil {
		t.Fatalf("expected nil repo on auth error, got %+v", repo)
	}
	if len(storage.repos) != 0 {
		t.Fatalf("expected failed auth repo not persisted, got %+v", storage.repos)
	}
}

func TestTrackStarRepoWithCredentialsReplacesFailedEntry(t *testing.T) {
	storage := &fakeStorage{repos: []sourcedomain.StarRepo{{
		URL:       "https://github.com/octo/demo",
		Name:      "octo/demo",
		Source:    "github.com/octo/demo",
		LocalDir:  "/old",
		SyncError: "auth failed",
	}}}
	git := &fakeGitClient{
		nameByURL:   map[string]string{"https://github.com/octo/demo": "octo/demo"},
		sourceByURL: map[string]string{"https://github.com/octo/demo": "github.com/octo/demo"},
		cacheByURL:  map[string]string{"https://github.com/octo/demo": "/new"},
	}
	service := NewService(storage, &fakeScanner{}, git)

	repo, err := service.TrackStarRepoWithCredentialsByKind(context.Background(), "/data", sourcedomain.StarRepoKindSkill, "https://github.com/octo/demo", "", "user", "pass")
	if err != nil {
		t.Fatal(err)
	}
	if repo.LocalDir != "/new" {
		t.Fatalf("expected replaced repo, got %+v", repo)
	}
	if len(storage.repos) != 1 {
		t.Fatalf("expected one repo after replace, got %+v", storage.repos)
	}
	if len(git.cloneCredsCalls) != 1 {
		t.Fatalf("expected credentialed clone call, got %+v", git.cloneCredsCalls)
	}
}

func TestUntrackStarRepoRemovesMatchingRepo(t *testing.T) {
	storage := &fakeStorage{repos: []sourcedomain.StarRepo{
		{URL: "https://github.com/octo/demo", Source: "github.com/octo/demo"},
		{URL: "https://github.com/octo/other", Source: "github.com/octo/other"},
	}}
	git := &fakeGitClient{
		sourceByURL: map[string]string{
			"https://github.com/octo/demo":  "github.com/octo/demo",
			"https://github.com/octo/other": "github.com/octo/other",
		},
	}
	service := NewService(storage, &fakeScanner{}, git)

	if err := service.UntrackStarRepoByKind(sourcedomain.StarRepoKindSkill, "https://github.com/octo/demo"); err != nil {
		t.Fatal(err)
	}
	if len(storage.repos) != 1 || storage.repos[0].URL != "https://github.com/octo/other" {
		t.Fatalf("unexpected persisted repos: %+v", storage.repos)
	}
}

func TestListAllSourceCandidatesAggregatesTrackedRepos(t *testing.T) {
	storage := &fakeStorage{repos: []sourcedomain.StarRepo{
		{URL: "https://github.com/octo/demo", Name: "octo/demo", Source: "github.com/octo/demo", LocalDir: "/demo"},
		{URL: "https://github.com/octo/other", Name: "octo/other", Source: "github.com/octo/other", LocalDir: "/other"},
	}}
	scanner := &fakeScanner{byDir: map[string][]sourcedomain.SourceSkillCandidate{
		"/demo":  {{Name: "demo-skill", Path: "/demo/skills/demo-skill", RepoURL: "https://github.com/octo/demo", RepoName: "octo/demo", Source: "github.com/octo/demo", SubPath: "skills/demo-skill"}},
		"/other": {{Name: "other-skill", Path: "/other/skills/other-skill", RepoURL: "https://github.com/octo/other", RepoName: "octo/other", Source: "github.com/octo/other", SubPath: "skills/other-skill"}},
	}}
	service := NewService(storage, scanner, &fakeGitClient{})

	candidates, err := service.ListAllSourceCandidates(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %+v", candidates)
	}
}

func TestRefreshStarRepoUpdatesSyncState(t *testing.T) {
	storage := &fakeStorage{repos: []sourcedomain.StarRepo{{
		URL:      "https://github.com/octo/demo",
		Name:     "octo/demo",
		Source:   "github.com/octo/demo",
		LocalDir: "/demo",
	}}}
	service := NewService(storage, &fakeScanner{}, &fakeGitClient{})

	repo, err := service.RefreshStarRepo(context.Background(), "https://github.com/octo/demo", "")
	if err != nil {
		t.Fatal(err)
	}
	if repo.SyncError != "" || repo.LastSync.IsZero() {
		t.Fatalf("expected successful refresh, got %+v", repo)
	}
}

func TestRefreshAllStarReposRecordsFailuresAndSuccesses(t *testing.T) {
	storage := &fakeStorage{repos: []sourcedomain.StarRepo{
		{URL: "https://github.com/octo/demo", Name: "octo/demo", Source: "github.com/octo/demo", LocalDir: "/demo"},
		{URL: "https://github.com/octo/bad", Name: "octo/bad", Source: "github.com/octo/bad", LocalDir: "/bad"},
	}}
	git := &fakeGitClient{
		cloneErrByURL: map[string]error{
			"https://github.com/octo/bad": errors.New("forced sync failure"),
		},
	}
	service := NewService(storage, &fakeScanner{}, git)

	results, err := service.RefreshAllStarRepos(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %+v", results)
	}
	if storage.repos[0].LastSync.IsZero() {
		t.Fatalf("expected successful repo to have last sync, got %+v", storage.repos[0])
	}
	if storage.repos[1].SyncError != "forced sync failure" {
		t.Fatalf("expected failed repo to persist sync error, got %+v", storage.repos[1])
	}
	if storage.repos[1].LastSync.After(time.Now().Add(time.Second)) {
		t.Fatalf("unexpected last sync on failed repo: %+v", storage.repos[1])
	}
}

func TestTrackAndUntrackSameRepoAcrossDifferentKinds(t *testing.T) {
	storage := &fakeStorage{}
	git := &fakeGitClient{
		nameByURL:   map[string]string{"https://github.com/octo/mono": "octo/mono"},
		sourceByURL: map[string]string{"https://github.com/octo/mono": "github.com/octo/mono"},
		cacheByURL:  map[string]string{"https://github.com/octo/mono": "/cache/github.com/octo/mono"},
	}
	service := NewService(storage, &fakeScanner{}, git)

	skillRepo, err := service.TrackStarRepoByKind(context.Background(), "/data", sourcedomain.StarRepoKindSkill, "https://github.com/octo/mono", "")
	if err != nil {
		t.Fatal(err)
	}
	subRepo, err := service.TrackStarRepoByKind(context.Background(), "/data", sourcedomain.StarRepoKindSubagent, "https://github.com/octo/mono", "")
	if err != nil {
		t.Fatal(err)
	}
	mcpRepo, err := service.TrackStarRepoByKind(context.Background(), "/data", sourcedomain.StarRepoKindMCP, "https://github.com/octo/mono", "")
	if err != nil {
		t.Fatal(err)
	}
	if skillRepo.Kind != sourcedomain.StarRepoKindSkill || subRepo.Kind != sourcedomain.StarRepoKindSubagent || mcpRepo.Kind != sourcedomain.StarRepoKindMCP {
		t.Fatalf("unexpected repo kinds: %+v %+v %+v", skillRepo, subRepo, mcpRepo)
	}
	if len(storage.repos) != 3 {
		t.Fatalf("expected 3 entries across kinds, got %d", len(storage.repos))
	}

	// RefreshAll deduplicates git clone/update calls for identical repo URLs.
	git.cloneCalls = nil
	results, err := service.RefreshAllStarRepos(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 refresh results, got %d", len(results))
	}
	if len(git.cloneCalls) != 1 {
		t.Fatalf("expected 1 deduplicated git clone/update call, got %d (%v)", len(git.cloneCalls), git.cloneCalls)
	}

	// Untracking subagent leaves skill and mcp intact.
	if err := service.UntrackStarRepoByKind(sourcedomain.StarRepoKindSubagent, "https://github.com/octo/mono"); err != nil {
		t.Fatal(err)
	}
	remaining, err := service.ListStarRepos()
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 2 {
		t.Fatalf("expected 2 remaining repos, got %+v", remaining)
	}
}

func TestListAllSourceCandidatesOnlyScansSkillRepos(t *testing.T) {
	storage := &fakeStorage{repos: []sourcedomain.StarRepo{
		{Kind: sourcedomain.StarRepoKindSkill, URL: "https://github.com/octo/skills", Name: "octo/skills", Source: "github.com/octo/skills", LocalDir: "/skills"},
		{Kind: sourcedomain.StarRepoKindSubagent, URL: "https://github.com/octo/agents", Name: "octo/agents", Source: "github.com/octo/agents", LocalDir: "/agents"},
		{Kind: sourcedomain.StarRepoKindMCP, URL: "https://github.com/octo/mcps", Name: "octo/mcps", Source: "github.com/octo/mcps", LocalDir: "/mcps"},
	}}
	scanner := &fakeScanner{byDir: map[string][]sourcedomain.SourceSkillCandidate{
		"/skills": {{Name: "s1", Path: "/skills/s1", RepoURL: "https://github.com/octo/skills"}},
		"/agents": {{Name: "a1", Path: "/agents/a1", RepoURL: "https://github.com/octo/agents"}},
		"/mcps":   {{Name: "m1", Path: "/mcps/m1", RepoURL: "https://github.com/octo/mcps"}},
	}}
	service := NewService(storage, scanner, &fakeGitClient{})

	candidates, err := service.ListAllSourceCandidates(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].Name != "s1" {
		t.Fatalf("expected only skill repo candidates, got %+v", candidates)
	}
}

func TestCustomGroupCRUDAndBookmarkRepos(t *testing.T) {
	storage := &fakeStorage{}
	git := &fakeGitClient{
		nameByURL:   map[string]string{"https://github.com/octo/awesome-go": "octo/awesome-go"},
		sourceByURL: map[string]string{"https://github.com/octo/awesome-go": "github.com/octo/awesome-go"},
		cacheByURL:  map[string]string{"https://github.com/octo/awesome-go": "/cache/github.com/octo/awesome-go"},
	}
	service := NewService(storage, &fakeScanner{}, git)

	// Built-in groups cannot be renamed or deleted.
	if _, err := service.RenameStarRepoGroup(sourcedomain.StarRepoKindSkill, "Renamed"); err == nil {
		t.Fatal("expected error renaming built-in group")
	}
	if err := service.DeleteStarRepoGroup(sourcedomain.StarRepoKindMCP); err == nil {
		t.Fatal("expected error deleting built-in group")
	}

	group, err := service.CreateStarRepoGroup("OSS Projects")
	if err != nil {
		t.Fatal(err)
	}
	if group.Builtin || group.Name != "OSS Projects" || group.ID == "" {
		t.Fatalf("unexpected custom group: %+v", group)
	}
	if _, err := service.CreateStarRepoGroup("oss projects"); err == nil {
		t.Fatal("expected duplicate group name error")
	}

	// Add subgroup inside custom group and track repo without cloning.
	if err := service.CreateStarRepoSubGroup(group.ID, "Go"); err != nil {
		t.Fatal(err)
	}
	repo, err := service.TrackStarRepoWithOptions(context.Background(), "/data", group.ID, "https://github.com/octo/awesome-go", "", "Go", "# Awesome Go\nCurated list")
	if err != nil {
		t.Fatal(err)
	}
	if len(git.cloneCalls) != 0 {
		t.Fatalf("expected custom group repo not to git clone, got %v", git.cloneCalls)
	}
	if repo.LocalDir != "" || repo.SubGroup != "Go" || repo.Note != "# Awesome Go\nCurated list" {
		t.Fatalf("unexpected custom repo: %+v", repo)
	}

	// RefreshAllStarRepos and RefreshStarReposByKind skip custom groups.
	results, err := service.RefreshAllStarRepos(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 || len(git.cloneCalls) != 0 {
		t.Fatalf("expected RefreshAllStarRepos to skip custom repos, got results=%+v clones=%v", results, git.cloneCalls)
	}

	// Rename custom group preserves repos.
	renamed, err := service.RenameStarRepoGroup(group.ID, "Open Source")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Name != "Open Source" {
		t.Fatalf("unexpected renamed group: %+v", renamed)
	}

	// Delete custom group removes its repos too.
	if err := service.DeleteStarRepoGroup(group.ID); err != nil {
		t.Fatal(err)
	}
	remainingRepos, err := service.ListStarRepos()
	if err != nil {
		t.Fatal(err)
	}
	if len(remainingRepos) != 0 {
		t.Fatalf("expected repos in deleted custom group to be removed, got %+v", remainingRepos)
	}
}

func TestSubGroupCRUDMoveAndNotesOnBuiltinGroups(t *testing.T) {
	storage := &fakeStorage{
		repos: []sourcedomain.StarRepo{
			{
				Kind:     sourcedomain.StarRepoKindSkill,
				URL:      "https://github.com/octo/skills",
				Name:     "octo/skills",
				Source:   "github.com/octo/skills",
				LocalDir: "/skills",
			},
		},
	}
	git := &fakeGitClient{
		sourceByURL: map[string]string{
			"https://github.com/octo/skills": "github.com/octo/skills",
		},
	}
	service := NewService(storage, &fakeScanner{}, git)

	if err := service.CreateStarRepoSubGroup(sourcedomain.StarRepoKindSkill, "Official"); err != nil {
		t.Fatal(err)
	}
	moved, err := service.MoveStarRepoSubGroup(sourcedomain.StarRepoKindSkill, "https://github.com/octo/skills", "Official")
	if err != nil {
		t.Fatal(err)
	}
	if moved.SubGroup != "Official" {
		t.Fatalf("expected repo in Official subgroup, got %+v", moved)
	}

	noted, err := service.UpdateStarRepoNote(sourcedomain.StarRepoKindSkill, "https://github.com/octo/skills", "## Notes\nUseful skills")
	if err != nil {
		t.Fatal(err)
	}
	if noted.Note != "## Notes\nUseful skills" {
		t.Fatalf("unexpected note: %+v", noted)
	}

	// Renaming subgroup updates repos in that subgroup.
	if err := service.RenameStarRepoSubGroup(sourcedomain.StarRepoKindSkill, "Official", "Verified"); err != nil {
		t.Fatal(err)
	}
	repos, err := service.ListStarReposByKind(sourcedomain.StarRepoKindSkill)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 || repos[0].SubGroup != "Verified" {
		t.Fatalf("expected repo subgroup renamed to Verified, got %+v", repos)
	}

	// Deleting subgroup clears repo.SubGroup without deleting the repo.
	if err := service.DeleteStarRepoSubGroup(sourcedomain.StarRepoKindSkill, "Verified"); err != nil {
		t.Fatal(err)
	}
	reposAfter, err := service.ListStarReposByKind(sourcedomain.StarRepoKindSkill)
	if err != nil {
		t.Fatal(err)
	}
	if len(reposAfter) != 1 || reposAfter[0].SubGroup != "" || reposAfter[0].Note != "## Notes\nUseful skills" {
		t.Fatalf("expected repo preserved as uncategorized with note intact, got %+v", reposAfter)
	}
}
