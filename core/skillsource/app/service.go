package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
)

type StarRepoStore interface {
	Load() ([]sourcedomain.StarRepo, error)
	Save([]sourcedomain.StarRepo) error
	LoadCatalog() (sourcedomain.StarRepoCatalog, error)
	SaveCatalog(sourcedomain.StarRepoCatalog) error
}

type RepoScanner interface {
	ScanSkillsWithMaxDepth(repoDir, repoURL, repoName, source string, maxDepth int) ([]sourcedomain.SourceSkillCandidate, error)
}

type GitClient interface {
	CheckGitInstalled() error
	ParseRepoName(repoURL string) (string, error)
	RepoSource(repoURL string) (string, error)
	CacheDir(dataDir, repoURL string) (string, error)
	SameRepo(repoA, repoB string) bool
	CloneOrUpdate(ctx context.Context, repoURL, dir, proxyURL string) error
	CloneOrUpdateWithCreds(ctx context.Context, repoURL, dir, proxyURL, username, password string) error
	IsAuthError(err error) bool
	IsSSHAuthError(err error) bool
}

type Service struct {
	store   StarRepoStore
	scanner RepoScanner
	git     GitClient
	now     func() time.Time
}

type RefreshResult struct {
	Repo sourcedomain.StarRepo
}

func NewService(store StarRepoStore, scanner RepoScanner, git GitClient) *Service {
	return &Service{
		store:   store,
		scanner: scanner,
		git:     git,
		now:     time.Now,
	}
}

func (s *Service) ListStarRepoGroups() ([]sourcedomain.StarRepoGroup, error) {
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	if len(catalog.Groups) == 0 {
		return sourcedomain.DefaultStarRepoGroups(), nil
	}
	return catalog.Groups, nil
}

func (s *Service) CreateStarRepoGroup(name string) (*sourcedomain.StarRepoGroup, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, fmt.Errorf("group name cannot be empty")
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	for _, g := range catalog.Groups {
		if !g.Builtin && strings.EqualFold(strings.TrimSpace(g.Name), trimmed) {
			return nil, fmt.Errorf("group already exists: %s", trimmed)
		}
	}
	id, err := generateCustomGroupID(catalog.Groups)
	if err != nil {
		return nil, err
	}
	created := sourcedomain.StarRepoGroup{
		ID:      id,
		Name:    trimmed,
		Builtin: false,
	}
	catalog.Groups = append(catalog.Groups, created)
	if err := s.store.SaveCatalog(catalog); err != nil {
		return nil, err
	}
	return &created, nil
}

func (s *Service) RenameStarRepoGroup(groupID sourcedomain.StarRepoKind, newName string) (*sourcedomain.StarRepoGroup, error) {
	parsedID, err := sourcedomain.ParseStarRepoKind(string(groupID))
	if err != nil {
		return nil, err
	}
	if parsedID.IsBuiltin() {
		return nil, fmt.Errorf("cannot rename built-in group: %s", parsedID)
	}
	trimmed := strings.TrimSpace(newName)
	if trimmed == "" {
		return nil, fmt.Errorf("group name cannot be empty")
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	targetIdx := -1
	for i, g := range catalog.Groups {
		if g.ID == parsedID {
			targetIdx = i
			continue
		}
		if !g.Builtin && strings.EqualFold(strings.TrimSpace(g.Name), trimmed) {
			return nil, fmt.Errorf("group already exists: %s", trimmed)
		}
	}
	if targetIdx < 0 {
		return nil, fmt.Errorf("group not found: %s", parsedID)
	}
	catalog.Groups[targetIdx].Name = trimmed
	if err := s.store.SaveCatalog(catalog); err != nil {
		return nil, err
	}
	updated := catalog.Groups[targetIdx]
	return &updated, nil
}

func (s *Service) DeleteStarRepoGroup(groupID sourcedomain.StarRepoKind) error {
	parsedID, err := sourcedomain.ParseStarRepoKind(string(groupID))
	if err != nil {
		return err
	}
	if parsedID.IsBuiltin() {
		return fmt.Errorf("cannot delete built-in group: %s", parsedID)
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return err
	}
	found := false
	nextGroups := make([]sourcedomain.StarRepoGroup, 0, len(catalog.Groups))
	for _, g := range catalog.Groups {
		if g.ID == parsedID {
			found = true
			continue
		}
		nextGroups = append(nextGroups, g)
	}
	if !found {
		return fmt.Errorf("group not found: %s", parsedID)
	}
	nextRepos := make([]sourcedomain.StarRepo, 0, len(catalog.Repos))
	for _, repo := range catalog.Repos {
		if sourcedomain.NormalizeStarRepoKind(repo.Kind) == parsedID {
			continue
		}
		nextRepos = append(nextRepos, repo)
	}
	catalog.Groups = nextGroups
	catalog.Repos = nextRepos
	return s.store.SaveCatalog(catalog)
}

func (s *Service) CreateStarRepoSubGroup(groupID sourcedomain.StarRepoKind, name string) error {
	parsedID, err := sourcedomain.ParseStarRepoKind(string(groupID))
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("subgroup name cannot be empty")
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return err
	}
	idx := findGroupIndex(catalog.Groups, parsedID)
	if idx < 0 {
		return fmt.Errorf("group not found: %s", parsedID)
	}
	for _, existing := range catalog.Groups[idx].SubGroups {
		if strings.EqualFold(strings.TrimSpace(existing), trimmed) {
			return fmt.Errorf("subgroup already exists: %s", trimmed)
		}
	}
	catalog.Groups[idx].SubGroups = append(catalog.Groups[idx].SubGroups, trimmed)
	return s.store.SaveCatalog(catalog)
}

func (s *Service) RenameStarRepoSubGroup(groupID sourcedomain.StarRepoKind, oldName, newName string) error {
	parsedID, err := sourcedomain.ParseStarRepoKind(string(groupID))
	if err != nil {
		return err
	}
	trimmedOld := strings.TrimSpace(oldName)
	trimmedNew := strings.TrimSpace(newName)
	if trimmedOld == "" || trimmedNew == "" {
		return fmt.Errorf("subgroup name cannot be empty")
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return err
	}
	idx := findGroupIndex(catalog.Groups, parsedID)
	if idx < 0 {
		return fmt.Errorf("group not found: %s", parsedID)
	}
	subIdx := -1
	for i, existing := range catalog.Groups[idx].SubGroups {
		if strings.EqualFold(strings.TrimSpace(existing), trimmedOld) {
			subIdx = i
			continue
		}
		if strings.EqualFold(strings.TrimSpace(existing), trimmedNew) {
			return fmt.Errorf("subgroup already exists: %s", trimmedNew)
		}
	}
	if subIdx < 0 {
		return fmt.Errorf("subgroup not found: %s", trimmedOld)
	}
	oldCanonical := catalog.Groups[idx].SubGroups[subIdx]
	catalog.Groups[idx].SubGroups[subIdx] = trimmedNew
	for i := range catalog.Repos {
		if sourcedomain.NormalizeStarRepoKind(catalog.Repos[i].Kind) == parsedID &&
			strings.EqualFold(strings.TrimSpace(catalog.Repos[i].SubGroup), oldCanonical) {
			catalog.Repos[i].SubGroup = trimmedNew
		}
	}
	return s.store.SaveCatalog(catalog)
}

func (s *Service) DeleteStarRepoSubGroup(groupID sourcedomain.StarRepoKind, name string) error {
	parsedID, err := sourcedomain.ParseStarRepoKind(string(groupID))
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("subgroup name cannot be empty")
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return err
	}
	idx := findGroupIndex(catalog.Groups, parsedID)
	if idx < 0 {
		return fmt.Errorf("group not found: %s", parsedID)
	}
	found := false
	nextSubs := make([]string, 0, len(catalog.Groups[idx].SubGroups))
	for _, existing := range catalog.Groups[idx].SubGroups {
		if strings.EqualFold(strings.TrimSpace(existing), trimmed) {
			found = true
			continue
		}
		nextSubs = append(nextSubs, existing)
	}
	if !found {
		return fmt.Errorf("subgroup not found: %s", trimmed)
	}
	catalog.Groups[idx].SubGroups = nextSubs
	for i := range catalog.Repos {
		if sourcedomain.NormalizeStarRepoKind(catalog.Repos[i].Kind) == parsedID &&
			strings.EqualFold(strings.TrimSpace(catalog.Repos[i].SubGroup), trimmed) {
			catalog.Repos[i].SubGroup = ""
		}
	}
	return s.store.SaveCatalog(catalog)
}

func (s *Service) UpdateStarRepoNote(kind sourcedomain.StarRepoKind, repoURL, note string) (*sourcedomain.StarRepo, error) {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return nil, err
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	for i := range catalog.Repos {
		if sourcedomain.NormalizeStarRepoKind(catalog.Repos[i].Kind) == normalizedKind && s.git.SameRepo(catalog.Repos[i].URL, repoURL) {
			catalog.Repos[i].Note = note
			if err := s.store.SaveCatalog(catalog); err != nil {
				return nil, err
			}
			updated := catalog.Repos[i]
			return &updated, nil
		}
	}
	return nil, fmt.Errorf("starred repo not found: %s", repoURL)
}

func (s *Service) MoveStarRepoSubGroup(kind sourcedomain.StarRepoKind, repoURL, subGroup string) (*sourcedomain.StarRepo, error) {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return nil, err
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	groupIdx := findGroupIndex(catalog.Groups, normalizedKind)
	if groupIdx < 0 {
		return nil, fmt.Errorf("group not found: %s", normalizedKind)
	}
	resolvedSub, err := resolveSubGroupName(catalog.Groups[groupIdx].SubGroups, subGroup)
	if err != nil {
		return nil, err
	}
	for i := range catalog.Repos {
		if sourcedomain.NormalizeStarRepoKind(catalog.Repos[i].Kind) == normalizedKind && s.git.SameRepo(catalog.Repos[i].URL, repoURL) {
			catalog.Repos[i].SubGroup = resolvedSub
			if err := s.store.SaveCatalog(catalog); err != nil {
				return nil, err
			}
			updated := catalog.Repos[i]
			return &updated, nil
		}
	}
	return nil, fmt.Errorf("starred repo not found: %s", repoURL)
}

func (s *Service) TrackStarRepoByKind(ctx context.Context, dataDir string, kind sourcedomain.StarRepoKind, repoURL, proxyURL string) (*sourcedomain.StarRepo, error) {
	return s.TrackStarRepoWithOptions(ctx, dataDir, kind, repoURL, proxyURL, "", "")
}

func (s *Service) TrackStarRepoWithOptions(ctx context.Context, dataDir string, kind sourcedomain.StarRepoKind, repoURL, proxyURL, subGroup, note string) (*sourcedomain.StarRepo, error) {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return nil, err
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	groupIdx := findGroupIndex(catalog.Groups, normalizedKind)
	if groupIdx < 0 {
		return nil, fmt.Errorf("group not found: %s", normalizedKind)
	}
	resolvedSub, err := resolveSubGroupName(catalog.Groups[groupIdx].SubGroups, subGroup)
	if err != nil {
		return nil, err
	}
	if normalizedKind.IsBuiltin() {
		if err := s.git.CheckGitInstalled(); err != nil {
			return nil, err
		}
	}
	for i := range catalog.Repos {
		if sourcedomain.NormalizeStarRepoKind(catalog.Repos[i].Kind) == normalizedKind && s.git.SameRepo(catalog.Repos[i].URL, repoURL) {
			changed := false
			if catalog.Repos[i].Source == "" {
				if source, err := s.git.RepoSource(catalog.Repos[i].URL); err == nil {
					catalog.Repos[i].Source = source
					changed = true
				}
			}
			if resolvedSub != "" && catalog.Repos[i].SubGroup != resolvedSub {
				catalog.Repos[i].SubGroup = resolvedSub
				changed = true
			}
			if strings.TrimSpace(note) != "" && catalog.Repos[i].Note != note {
				catalog.Repos[i].Note = note
				changed = true
			}
			if changed {
				_ = s.store.SaveCatalog(catalog)
			}
			existing := catalog.Repos[i]
			return &existing, nil
		}
	}

	var repo sourcedomain.StarRepo
	if normalizedKind.IsBuiltin() {
		repo, err = s.newRepo(dataDir, normalizedKind, repoURL)
		if err != nil {
			return nil, err
		}
		repo.SubGroup = resolvedSub
		repo.Note = note
		if cloneErr := s.git.CloneOrUpdate(ctx, repoURL, repo.LocalDir, proxyURL); cloneErr != nil {
			if s.git.IsSSHAuthError(cloneErr) || s.git.IsAuthError(cloneErr) {
				return nil, cloneErr
			}
			repo.SyncError = cloneErr.Error()
		} else {
			repo.LastSync = s.now()
		}
	} else {
		repo, err = s.newCustomRepo(normalizedKind, repoURL)
		if err != nil {
			return nil, err
		}
		repo.SubGroup = resolvedSub
		repo.Note = note
	}

	catalog.Repos = append(catalog.Repos, repo)
	if err := s.store.SaveCatalog(catalog); err != nil {
		return nil, err
	}
	added := catalog.Repos[len(catalog.Repos)-1]
	return &added, nil
}

func (s *Service) TrackStarRepoWithCredentialsByKind(ctx context.Context, dataDir string, kind sourcedomain.StarRepoKind, repoURL, proxyURL, username, password string) (*sourcedomain.StarRepo, error) {
	return s.TrackStarRepoWithCredentialsAndOptions(ctx, dataDir, kind, repoURL, proxyURL, username, password, "", "")
}

func (s *Service) TrackStarRepoWithCredentialsAndOptions(ctx context.Context, dataDir string, kind sourcedomain.StarRepoKind, repoURL, proxyURL, username, password, subGroup, note string) (*sourcedomain.StarRepo, error) {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return nil, err
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	groupIdx := findGroupIndex(catalog.Groups, normalizedKind)
	if groupIdx < 0 {
		return nil, fmt.Errorf("group not found: %s", normalizedKind)
	}
	resolvedSub, err := resolveSubGroupName(catalog.Groups[groupIdx].SubGroups, subGroup)
	if err != nil {
		return nil, err
	}
	if !normalizedKind.IsBuiltin() {
		return s.TrackStarRepoWithOptions(ctx, dataDir, normalizedKind, repoURL, proxyURL, resolvedSub, note)
	}
	if err := s.git.CheckGitInstalled(); err != nil {
		return nil, err
	}
	filtered := catalog.Repos[:0]
	for _, repo := range catalog.Repos {
		if !(sourcedomain.NormalizeStarRepoKind(repo.Kind) == normalizedKind && s.git.SameRepo(repo.URL, repoURL)) {
			filtered = append(filtered, repo)
		}
	}
	repo, err := s.newRepo(dataDir, normalizedKind, repoURL)
	if err != nil {
		return nil, err
	}
	repo.SubGroup = resolvedSub
	repo.Note = note
	if err := s.git.CloneOrUpdateWithCreds(ctx, repoURL, repo.LocalDir, proxyURL, username, password); err != nil {
		return nil, err
	}
	repo.LastSync = s.now()
	filtered = append(filtered, repo)
	catalog.Repos = filtered
	if err := s.store.SaveCatalog(catalog); err != nil {
		return nil, err
	}
	added := catalog.Repos[len(catalog.Repos)-1]
	return &added, nil
}

func (s *Service) UntrackStarRepoByKind(kind sourcedomain.StarRepoKind, repoURL string) error {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return err
	}
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return err
	}
	filtered := make([]sourcedomain.StarRepo, 0, len(catalog.Repos))
	for _, repo := range catalog.Repos {
		if !(sourcedomain.NormalizeStarRepoKind(repo.Kind) == normalizedKind && s.git.SameRepo(repo.URL, repoURL)) {
			filtered = append(filtered, repo)
		}
	}
	catalog.Repos = filtered
	return s.store.SaveCatalog(catalog)
}

func (s *Service) ListStarRepos() ([]sourcedomain.StarRepo, error) {
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	repos := catalog.Repos
	if repos == nil {
		return []sourcedomain.StarRepo{}, nil
	}
	changed := false
	for i := range repos {
		normalizedKind := sourcedomain.NormalizeStarRepoKind(repos[i].Kind)
		if repos[i].Kind != normalizedKind {
			repos[i].Kind = normalizedKind
			changed = true
		}
		if repos[i].Source != "" {
			continue
		}
		if source, parseErr := s.git.RepoSource(repos[i].URL); parseErr == nil {
			repos[i].Source = source
			changed = true
		}
	}
	if changed {
		catalog.Repos = repos
		_ = s.store.SaveCatalog(catalog)
	}
	return repos, nil
}

func (s *Service) ListStarReposByKind(kind sourcedomain.StarRepoKind) ([]sourcedomain.StarRepo, error) {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return nil, err
	}
	repos, err := s.ListStarRepos()
	if err != nil {
		return nil, err
	}
	filtered := make([]sourcedomain.StarRepo, 0, len(repos))
	for _, repo := range repos {
		if sourcedomain.NormalizeStarRepoKind(repo.Kind) == normalizedKind {
			filtered = append(filtered, repo)
		}
	}
	return filtered, nil
}

func (s *Service) ListAllSourceCandidates(maxDepth int) ([]sourcedomain.SourceSkillCandidate, error) {
	repos, err := s.ListStarReposByKind(sourcedomain.StarRepoKindSkill)
	if err != nil {
		return nil, err
	}
	var all []sourcedomain.SourceSkillCandidate
	for _, repo := range repos {
		candidates, err := s.scanner.ScanSkillsWithMaxDepth(repo.LocalDir, repo.URL, repo.Name, repo.Source, maxDepth)
		if err != nil {
			return nil, err
		}
		all = append(all, candidates...)
	}
	if all == nil {
		return []sourcedomain.SourceSkillCandidate{}, nil
	}
	return all, nil
}

func (s *Service) ListSourceCandidatesByRepo(repoURL string, maxDepth int) ([]sourcedomain.SourceSkillCandidate, error) {
	repos, err := s.ListStarReposByKind(sourcedomain.StarRepoKindSkill)
	if err != nil {
		return nil, err
	}
	for _, repo := range repos {
		if !s.git.SameRepo(repo.URL, repoURL) {
			continue
		}
		candidates, err := s.scanner.ScanSkillsWithMaxDepth(repo.LocalDir, repo.URL, repo.Name, repo.Source, maxDepth)
		if err != nil {
			return nil, err
		}
		if candidates == nil {
			return []sourcedomain.SourceSkillCandidate{}, nil
		}
		return candidates, nil
	}
	return []sourcedomain.SourceSkillCandidate{}, nil
}

func (s *Service) RefreshStarRepo(ctx context.Context, repoURL, proxyURL string) (*sourcedomain.StarRepo, error) {
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	repos := catalog.Repos
	firstMatch := -1
	for i, repo := range repos {
		if sourcedomain.NormalizeStarRepoKind(repo.Kind).IsBuiltin() && s.git.SameRepo(repo.URL, repoURL) {
			firstMatch = i
			break
		}
	}
	if firstMatch < 0 {
		return nil, nil
	}
	syncErr := s.git.CloneOrUpdate(ctx, repos[firstMatch].URL, repos[firstMatch].LocalDir, proxyURL)
	now := s.now()
	for i := range repos {
		if !sourcedomain.NormalizeStarRepoKind(repos[i].Kind).IsBuiltin() || !s.git.SameRepo(repos[i].URL, repoURL) {
			continue
		}
		if syncErr != nil {
			repos[i].SyncError = syncErr.Error()
		} else {
			repos[i].SyncError = ""
			repos[i].LastSync = now
		}
	}
	catalog.Repos = repos
	if err := s.store.SaveCatalog(catalog); err != nil {
		return nil, err
	}
	return &catalog.Repos[firstMatch], nil
}

func (s *Service) RefreshAllStarRepos(ctx context.Context, proxyURL string) ([]RefreshResult, error) {
	return s.refreshMatchingStarRepos(ctx, proxyURL, func(repo sourcedomain.StarRepo) bool {
		return sourcedomain.NormalizeStarRepoKind(repo.Kind).IsBuiltin()
	})
}

func (s *Service) RefreshStarReposByKind(ctx context.Context, kind sourcedomain.StarRepoKind, proxyURL string) ([]RefreshResult, error) {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return nil, err
	}
	if !normalizedKind.IsBuiltin() {
		return []RefreshResult{}, nil
	}
	return s.refreshMatchingStarRepos(ctx, proxyURL, func(repo sourcedomain.StarRepo) bool {
		return sourcedomain.NormalizeStarRepoKind(repo.Kind) == normalizedKind
	})
}

func (s *Service) sameStarRepo(a, b sourcedomain.StarRepo) bool {
	srcA := strings.TrimSpace(a.Source)
	srcB := strings.TrimSpace(b.Source)
	if srcA != "" && srcB != "" {
		return strings.EqualFold(srcA, srcB)
	}
	if strings.EqualFold(strings.TrimSpace(a.URL), strings.TrimSpace(b.URL)) {
		return true
	}
	return s.git.SameRepo(a.URL, b.URL)
}

func (s *Service) refreshMatchingStarRepos(ctx context.Context, proxyURL string, match func(sourcedomain.StarRepo) bool) ([]RefreshResult, error) {
	catalog, err := s.store.LoadCatalog()
	if err != nil {
		return nil, err
	}
	repos := catalog.Repos
	type syncOutcome struct {
		err      error
		syncedAt time.Time
	}
	outcomes := make([]syncOutcome, 0)
	outcomeIndices := make([]int, 0)
	results := make([]RefreshResult, 0, len(repos))
	changed := false

	for i := range repos {
		if !match(repos[i]) {
			continue
		}
		var outcome syncOutcome
		reused := false
		for j, prevIdx := range outcomeIndices {
			if s.sameStarRepo(repos[prevIdx], repos[i]) {
				outcome = outcomes[j]
				reused = true
				break
			}
		}
		if !reused {
			syncErr := s.git.CloneOrUpdate(ctx, repos[i].URL, repos[i].LocalDir, proxyURL)
			outcome = syncOutcome{err: syncErr, syncedAt: s.now()}
			outcomes = append(outcomes, outcome)
			outcomeIndices = append(outcomeIndices, i)
		}
		if outcome.err != nil {
			repos[i].SyncError = outcome.err.Error()
		} else {
			repos[i].SyncError = ""
			repos[i].LastSync = outcome.syncedAt
		}
		changed = true
		results = append(results, RefreshResult{Repo: repos[i]})
	}

	// Propagate sync outcome to any other built-in kind entry sharing the same underlying repo.
	if changed {
		for i := range repos {
			if match(repos[i]) || !sourcedomain.NormalizeStarRepoKind(repos[i].Kind).IsBuiltin() {
				continue
			}
			for j, prevIdx := range outcomeIndices {
				if s.sameStarRepo(repos[prevIdx], repos[i]) {
					if outcomes[j].err != nil {
						repos[i].SyncError = outcomes[j].err.Error()
					} else {
						repos[i].SyncError = ""
						repos[i].LastSync = outcomes[j].syncedAt
					}
					break
				}
			}
		}
		catalog.Repos = repos
		if err := s.store.SaveCatalog(catalog); err != nil {
			return nil, err
		}
	}
	return results, nil
}

func (s *Service) newRepo(dataDir string, kind sourcedomain.StarRepoKind, repoURL string) (sourcedomain.StarRepo, error) {
	name, err := s.git.ParseRepoName(repoURL)
	if err != nil {
		return sourcedomain.StarRepo{}, err
	}
	localDir, err := s.git.CacheDir(dataDir, repoURL)
	if err != nil {
		return sourcedomain.StarRepo{}, err
	}
	source, err := s.git.RepoSource(repoURL)
	if err != nil {
		return sourcedomain.StarRepo{}, err
	}
	return sourcedomain.StarRepo{
		Kind:     sourcedomain.NormalizeStarRepoKind(kind),
		URL:      strings.TrimSpace(repoURL),
		Name:     name,
		Source:   source,
		LocalDir: localDir,
	}, nil
}

func (s *Service) newCustomRepo(kind sourcedomain.StarRepoKind, repoURL string) (sourcedomain.StarRepo, error) {
	name, err := s.git.ParseRepoName(repoURL)
	if err != nil {
		return sourcedomain.StarRepo{}, err
	}
	source, err := s.git.RepoSource(repoURL)
	if err != nil {
		return sourcedomain.StarRepo{}, err
	}
	return sourcedomain.StarRepo{
		Kind:   sourcedomain.NormalizeStarRepoKind(kind),
		URL:    strings.TrimSpace(repoURL),
		Name:   name,
		Source: source,
	}, nil
}

func findGroupIndex(groups []sourcedomain.StarRepoGroup, id sourcedomain.StarRepoKind) int {
	for i, g := range groups {
		if g.ID == id {
			return i
		}
	}
	return -1
}

func resolveSubGroupName(subGroups []string, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	for _, existing := range subGroups {
		if strings.EqualFold(strings.TrimSpace(existing), trimmed) {
			return existing, nil
		}
	}
	return "", fmt.Errorf("subgroup not found: %s", trimmed)
}

func generateCustomGroupID(existing []sourcedomain.StarRepoGroup) (sourcedomain.StarRepoKind, error) {
	seen := make(map[sourcedomain.StarRepoKind]struct{}, len(existing))
	for _, g := range existing {
		seen[g.ID] = struct{}{}
	}
	var buf [4]byte
	for attempt := 0; attempt < 16; attempt++ {
		if _, err := rand.Read(buf[:]); err != nil {
			return "", err
		}
		candidate := sourcedomain.StarRepoKind("custom-" + hex.EncodeToString(buf[:]))
		if _, exists := seen[candidate]; !exists {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("failed to generate unique custom group id")
}
