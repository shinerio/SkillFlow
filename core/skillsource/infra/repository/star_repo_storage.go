package repository

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	platformgit "github.com/shinerio/skillflow/core/platform/git"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
)

type StarRepoStorage struct {
	path            string
	localPath       string
	cacheRoot       string
	builtinRepoURLs []string
	mu              sync.Mutex
}

func NewStarRepoStorageWithBuiltinsAndCacheDir(path string, builtinRepoURLs []string, cacheRoot string) *StarRepoStorage {
	cleanPath := filepath.Clean(path)
	builtins := append([]string(nil), builtinRepoURLs...)
	dataDir := filepath.Dir(cleanPath)
	return &StarRepoStorage{
		path:            cleanPath,
		localPath:       filepath.Join(dataDir, "star_repos_local.json"),
		cacheRoot:       filepath.Clean(cacheRoot),
		builtinRepoURLs: builtins,
	}
}

func (s *StarRepoStorage) Load() ([]sourcedomain.StarRepo, error) {
	catalog, err := s.LoadCatalog()
	if err != nil {
		return nil, err
	}
	return catalog.Repos, nil
}

func (s *StarRepoStorage) Save(repos []sourcedomain.StarRepo) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	groups := sourcedomain.DefaultStarRepoGroups()
	if data, err := os.ReadFile(s.path); err == nil {
		var existing sourcedomain.StarRepoCatalog
		if unmarshalErr := json.Unmarshal(data, &existing); unmarshalErr == nil {
			groups = normalizeStarRepoGroups(existing.Groups)
		}
	}
	return s.saveCatalogLocked(sourcedomain.StarRepoCatalog{
		Groups: groups,
		Repos:  repos,
	})
}

func (s *StarRepoStorage) LoadCatalog() (sourcedomain.StarRepoCatalog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadCatalogLocked()
}

func (s *StarRepoStorage) SaveCatalog(catalog sourcedomain.StarRepoCatalog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveCatalogLocked(catalog)
}

func (s *StarRepoStorage) loadCatalogLocked() (sourcedomain.StarRepoCatalog, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		groups := sourcedomain.DefaultStarRepoGroups()
		if len(s.builtinRepoURLs) == 0 {
			return sourcedomain.StarRepoCatalog{Groups: groups}, nil
		}
		repos, buildErr := s.buildBuiltinReposLocked()
		if buildErr != nil {
			return sourcedomain.StarRepoCatalog{}, buildErr
		}
		catalog := sourcedomain.StarRepoCatalog{
			Groups: groups,
			Repos:  repos,
		}
		if err := s.saveCatalogLocked(catalog); err != nil {
			return sourcedomain.StarRepoCatalog{}, err
		}
		return catalog, nil
	}
	if err != nil {
		return sourcedomain.StarRepoCatalog{}, err
	}

	var catalog sourcedomain.StarRepoCatalog
	if err := json.Unmarshal(data, &catalog); err != nil {
		return sourcedomain.StarRepoCatalog{}, err
	}

	localState, localErr := s.loadLocalStateLocked()
	if localErr != nil {
		return sourcedomain.StarRepoCatalog{}, localErr
	}

	changed := false
	normalizedGroups := normalizeStarRepoGroups(catalog.Groups)
	if !groupsEqual(catalog.Groups, normalizedGroups) {
		catalog.Groups = normalizedGroups
		changed = true
	}

	for i := range catalog.Repos {
		normalizedKind := sourcedomain.NormalizeStarRepoKind(catalog.Repos[i].Kind)
		if catalog.Repos[i].Kind != normalizedKind {
			catalog.Repos[i].Kind = normalizedKind
			changed = true
		}
		trimmedSubGroup := strings.TrimSpace(catalog.Repos[i].SubGroup)
		if catalog.Repos[i].SubGroup != trimmedSubGroup {
			catalog.Repos[i].SubGroup = trimmedSubGroup
			changed = true
		}
		if s.resolveLocalDir(&catalog.Repos[i]) {
			changed = true
		}
		if !catalog.Repos[i].LastSync.IsZero() || strings.TrimSpace(catalog.Repos[i].SyncError) != "" {
			changed = true
		}
		if catalog.Repos[i].Kind.IsBuiltin() {
			if local, ok := localState[s.localStateKey(catalog.Repos[i])]; ok {
				catalog.Repos[i].LastSync = local.LastSync
				catalog.Repos[i].SyncError = local.SyncError
			}
		} else {
			catalog.Repos[i].LastSync = time.Time{}
			catalog.Repos[i].SyncError = ""
		}
	}

	if changed {
		if err := s.saveCatalogLocked(catalog); err != nil {
			return sourcedomain.StarRepoCatalog{}, err
		}
	}
	return catalog, nil
}

func (s *StarRepoStorage) saveCatalogLocked(catalog sourcedomain.StarRepoCatalog) error {
	groups := normalizeStarRepoGroups(catalog.Groups)
	repos := catalog.Repos
	if repos == nil {
		repos = []sourcedomain.StarRepo{}
	}
	snapshot := syncedStarRepoCatalog{
		Groups: groups,
		Repos:  make([]syncedStarRepo, len(repos)),
	}
	for i := range repos {
		snapshot.Repos[i] = s.serializedRepo(repos[i])
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".star_repos_*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return err
	}
	return s.saveLocalStateLocked(repos)
}

type syncedStarRepoCatalog struct {
	Groups []sourcedomain.StarRepoGroup `json:"groups"`
	Repos  []syncedStarRepo             `json:"repos"`
}

type syncedStarRepo struct {
	Kind     sourcedomain.StarRepoKind `json:"kind"`
	SubGroup string                    `json:"subGroup,omitempty"`
	Note     string                    `json:"note,omitempty"`
	URL      string                    `json:"url"`
	Name     string                    `json:"name"`
	Source   string                    `json:"source"`
}

func (s *StarRepoStorage) serializedRepo(repo sourcedomain.StarRepo) syncedStarRepo {
	return syncedStarRepo{
		Kind:     sourcedomain.NormalizeStarRepoKind(repo.Kind),
		SubGroup: strings.TrimSpace(repo.SubGroup),
		Note:     repo.Note,
		URL:      repo.URL,
		Name:     repo.Name,
		Source:   repo.Source,
	}
}

func normalizeStarRepoGroups(groups []sourcedomain.StarRepoGroup) []sourcedomain.StarRepoGroup {
	builtinSubGroups := map[sourcedomain.StarRepoKind][]string{}
	customGroups := make([]sourcedomain.StarRepoGroup, 0)
	seenCustom := map[string]struct{}{}

	for _, group := range groups {
		id, err := sourcedomain.ParseStarRepoKind(string(group.ID))
		if err != nil {
			continue
		}
		cleanSubs := normalizeSubGroups(group.SubGroups)
		if id.IsBuiltin() {
			builtinSubGroups[id] = cleanSubs
			continue
		}
		name := strings.TrimSpace(group.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(string(id))
		if _, exists := seenCustom[key]; exists {
			continue
		}
		seenCustom[key] = struct{}{}
		customGroups = append(customGroups, sourcedomain.StarRepoGroup{
			ID:        id,
			Name:      name,
			Builtin:   false,
			SubGroups: cleanSubs,
		})
	}

	out := make([]sourcedomain.StarRepoGroup, 0, len(sourcedomain.BuiltinStarRepoKinds())+len(customGroups))
	for _, builtinID := range sourcedomain.BuiltinStarRepoKinds() {
		out = append(out, sourcedomain.StarRepoGroup{
			ID:        builtinID,
			Builtin:   true,
			SubGroups: builtinSubGroups[builtinID],
		})
	}
	out = append(out, customGroups...)
	return out
}

func normalizeSubGroups(subGroups []string) []string {
	if len(subGroups) == 0 {
		return nil
	}
	out := make([]string, 0, len(subGroups))
	seen := map[string]struct{}{}
	for _, raw := range subGroups {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func groupsEqual(a, b []sourcedomain.StarRepoGroup) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Name != b[i].Name || a[i].Builtin != b[i].Builtin {
			return false
		}
		if len(a[i].SubGroups) != len(b[i].SubGroups) {
			return false
		}
		for j := range a[i].SubGroups {
			if a[i].SubGroups[j] != b[i].SubGroups[j] {
				return false
			}
		}
	}
	return true
}

type localRepoState struct {
	LastSync  time.Time `json:"lastSync,omitempty"`
	SyncError string    `json:"syncError,omitempty"`
}

type starReposLocalSnapshot struct {
	Repos map[string]localRepoState `json:"repos"`
}

func (s *StarRepoStorage) localStateKey(repo sourcedomain.StarRepo) string {
	if source := strings.TrimSpace(repo.Source); source != "" {
		return strings.ToLower(source)
	}
	if source, err := platformgit.RepoSource(repo.URL); err == nil && strings.TrimSpace(source) != "" {
		return strings.ToLower(strings.TrimSpace(source))
	}
	return strings.ToLower(strings.TrimSpace(repo.URL))
}

func (s *StarRepoStorage) saveLocalStateLocked(repos []sourcedomain.StarRepo) error {
	snapshot := starReposLocalSnapshot{Repos: map[string]localRepoState{}}
	for _, repo := range repos {
		if !sourcedomain.NormalizeStarRepoKind(repo.Kind).IsBuiltin() {
			continue
		}
		if repo.LastSync.IsZero() && strings.TrimSpace(repo.SyncError) == "" {
			continue
		}
		key := s.localStateKey(repo)
		if key == "" {
			continue
		}
		snapshot.Repos[key] = localRepoState{
			LastSync:  repo.LastSync,
			SyncError: repo.SyncError,
		}
	}
	if len(snapshot.Repos) == 0 {
		if err := os.Remove(s.localPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.localPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".star_repos_local_*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.localPath)
}

func (s *StarRepoStorage) loadLocalStateLocked() (map[string]localRepoState, error) {
	data, err := os.ReadFile(s.localPath)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]localRepoState{}, nil
	}
	if err != nil {
		return nil, err
	}
	var snapshot starReposLocalSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	if snapshot.Repos == nil {
		return map[string]localRepoState{}, nil
	}
	return snapshot.Repos, nil
}

func (s *StarRepoStorage) resolveLocalDir(repo *sourcedomain.StarRepo) bool {
	hadLocalDir := strings.TrimSpace(repo.LocalDir) != ""
	if !repo.Kind.IsBuiltin() {
		repo.LocalDir = ""
		return hadLocalDir
	}
	derived := s.derivedLocalDir(repo.URL)
	repo.LocalDir = derived
	return hadLocalDir
}

func (s *StarRepoStorage) derivedLocalDir(repoURL string) string {
	dir, err := platformgit.CacheDir(s.cacheRoot, repoURL)
	if err != nil {
		return ""
	}
	return dir
}

func (s *StarRepoStorage) buildBuiltinReposLocked() ([]sourcedomain.StarRepo, error) {
	repos := make([]sourcedomain.StarRepo, 0, len(s.builtinRepoURLs))
	for _, repoURL := range s.builtinRepoURLs {
		name, err := platformgit.ParseRepoName(repoURL)
		if err != nil {
			return nil, err
		}
		source, err := platformgit.RepoSource(repoURL)
		if err != nil {
			return nil, err
		}
		repos = append(repos, sourcedomain.StarRepo{
			Kind:     sourcedomain.StarRepoKindSkill,
			URL:      repoURL,
			Name:     name,
			Source:   source,
			LocalDir: s.derivedLocalDir(repoURL),
		})
	}
	return repos, nil
}
