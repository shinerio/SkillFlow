package app

import (
	"context"
	"strings"
	"time"

	platformgit "github.com/shinerio/skillflow/core/platform/git"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
)

type StarRepoStore interface {
	Load() ([]sourcedomain.StarRepo, error)
	Save([]sourcedomain.StarRepo) error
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

type platformGitClient struct{}

func NewPlatformGitClient() GitClient {
	return platformGitClient{}
}

func (platformGitClient) CheckGitInstalled() error {
	return platformgit.CheckGitInstalled()
}

func (platformGitClient) ParseRepoName(repoURL string) (string, error) {
	return platformgit.ParseRepoName(repoURL)
}

func (platformGitClient) RepoSource(repoURL string) (string, error) {
	return platformgit.RepoSource(repoURL)
}

func (platformGitClient) CacheDir(dataDir, repoURL string) (string, error) {
	return platformgit.CacheDir(dataDir, repoURL)
}

func (platformGitClient) SameRepo(repoA, repoB string) bool {
	return platformgit.SameRepo(repoA, repoB)
}

func (platformGitClient) CloneOrUpdate(ctx context.Context, repoURL, dir, proxyURL string) error {
	return platformgit.CloneOrUpdate(ctx, repoURL, dir, proxyURL)
}

func (platformGitClient) CloneOrUpdateWithCreds(ctx context.Context, repoURL, dir, proxyURL, username, password string) error {
	return platformgit.CloneOrUpdateWithCreds(ctx, repoURL, dir, proxyURL, username, password)
}

func (platformGitClient) IsAuthError(err error) bool {
	return platformgit.IsAuthError(err)
}

func (platformGitClient) IsSSHAuthError(err error) bool {
	return platformgit.IsSSHAuthError(err)
}

func (s *Service) TrackStarRepo(ctx context.Context, dataDir, repoURL, proxyURL string) (*sourcedomain.StarRepo, error) {
	return s.TrackStarRepoByKind(ctx, dataDir, sourcedomain.StarRepoKindSkill, repoURL, proxyURL)
}

func (s *Service) TrackStarRepoByKind(ctx context.Context, dataDir string, kind sourcedomain.StarRepoKind, repoURL, proxyURL string) (*sourcedomain.StarRepo, error) {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return nil, err
	}
	if err := s.git.CheckGitInstalled(); err != nil {
		return nil, err
	}
	repos, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	for i := range repos {
		if sourcedomain.NormalizeStarRepoKind(repos[i].Kind) == normalizedKind && s.git.SameRepo(repos[i].URL, repoURL) {
			if repos[i].Source == "" {
				if source, err := s.git.RepoSource(repos[i].URL); err == nil {
					repos[i].Source = source
					_ = s.store.Save(repos)
				}
			}
			return &repos[i], nil
		}
	}
	repo, err := s.newRepo(dataDir, normalizedKind, repoURL)
	if err != nil {
		return nil, err
	}
	if cloneErr := s.git.CloneOrUpdate(ctx, repoURL, repo.LocalDir, proxyURL); cloneErr != nil {
		if s.git.IsSSHAuthError(cloneErr) || s.git.IsAuthError(cloneErr) {
			return nil, cloneErr
		}
		repo.SyncError = cloneErr.Error()
	} else {
		repo.LastSync = s.now()
	}
	repos = append(repos, repo)
	if err := s.store.Save(repos); err != nil {
		return nil, err
	}
	return &repos[len(repos)-1], nil
}

func (s *Service) TrackStarRepoWithCredentials(ctx context.Context, dataDir, repoURL, proxyURL, username, password string) (*sourcedomain.StarRepo, error) {
	return s.TrackStarRepoWithCredentialsByKind(ctx, dataDir, sourcedomain.StarRepoKindSkill, repoURL, proxyURL, username, password)
}

func (s *Service) TrackStarRepoWithCredentialsByKind(ctx context.Context, dataDir string, kind sourcedomain.StarRepoKind, repoURL, proxyURL, username, password string) (*sourcedomain.StarRepo, error) {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return nil, err
	}
	if err := s.git.CheckGitInstalled(); err != nil {
		return nil, err
	}
	repos, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	filtered := repos[:0]
	for _, repo := range repos {
		if !(sourcedomain.NormalizeStarRepoKind(repo.Kind) == normalizedKind && s.git.SameRepo(repo.URL, repoURL)) {
			filtered = append(filtered, repo)
		}
	}
	repo, err := s.newRepo(dataDir, normalizedKind, repoURL)
	if err != nil {
		return nil, err
	}
	if err := s.git.CloneOrUpdateWithCreds(ctx, repoURL, repo.LocalDir, proxyURL, username, password); err != nil {
		return nil, err
	}
	repo.LastSync = s.now()
	filtered = append(filtered, repo)
	if err := s.store.Save(filtered); err != nil {
		return nil, err
	}
	return &filtered[len(filtered)-1], nil
}

func (s *Service) UntrackStarRepo(repoURL string) error {
	return s.UntrackStarRepoByKind(sourcedomain.StarRepoKindSkill, repoURL)
}

func (s *Service) UntrackStarRepoByKind(kind sourcedomain.StarRepoKind, repoURL string) error {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return err
	}
	repos, err := s.store.Load()
	if err != nil {
		return err
	}
	filtered := make([]sourcedomain.StarRepo, 0, len(repos))
	for _, repo := range repos {
		if !(sourcedomain.NormalizeStarRepoKind(repo.Kind) == normalizedKind && s.git.SameRepo(repo.URL, repoURL)) {
			filtered = append(filtered, repo)
		}
	}
	return s.store.Save(filtered)
}

func (s *Service) ListStarRepos() ([]sourcedomain.StarRepo, error) {
	repos, err := s.store.Load()
	if repos == nil {
		return []sourcedomain.StarRepo{}, err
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
		_ = s.store.Save(repos)
	}
	return repos, err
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
	repos, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	firstMatch := -1
	for i, repo := range repos {
		if s.git.SameRepo(repo.URL, repoURL) {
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
		if !s.git.SameRepo(repos[i].URL, repoURL) {
			continue
		}
		if syncErr != nil {
			repos[i].SyncError = syncErr.Error()
		} else {
			repos[i].SyncError = ""
			repos[i].LastSync = now
		}
	}
	if err := s.store.Save(repos); err != nil {
		return nil, err
	}
	return &repos[firstMatch], nil
}

func (s *Service) RefreshAllStarRepos(ctx context.Context, proxyURL string) ([]RefreshResult, error) {
	return s.refreshMatchingStarRepos(ctx, proxyURL, func(sourcedomain.StarRepo) bool { return true })
}

func (s *Service) RefreshStarReposByKind(ctx context.Context, kind sourcedomain.StarRepoKind, proxyURL string) ([]RefreshResult, error) {
	normalizedKind, err := sourcedomain.ParseStarRepoKind(string(kind))
	if err != nil {
		return nil, err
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
	repos, err := s.store.Load()
	if err != nil {
		return nil, err
	}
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

	// Propagate sync outcome to any other kind entry sharing the same underlying repo.
	if changed {
		for i := range repos {
			if match(repos[i]) {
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
		if err := s.store.Save(repos); err != nil {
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
