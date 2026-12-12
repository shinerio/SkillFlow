package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	repoport "github.com/shinerio/skillflow/core/subagentcatalog/app/port/repository"
	"github.com/shinerio/skillflow/core/subagentcatalog/domain"
)

// AgentFileScanner discovers agent markdown candidates inside a source
// directory (for example a cloned agent collection repository).
type AgentFileScanner interface {
	ScanAgentFiles(srcDir string, maxDepth int) ([]domain.AgentFileCandidate, error)
}

// DefaultImportScanDepth is the recursive depth used when scanning a source
// directory for agent markdown files.
const DefaultImportScanDepth = 3

// GitSource is the minimal Git capability needed to clone/fetch the built-in
// agent collection repository and locate its local cache directory.
type GitSource interface {
	CheckGitInstalled() error
	CacheDir(cacheRoot, repoURL string) (string, error)
	CloneOrUpdate(ctx context.Context, repoURL, dir, proxyURL string) error
}

// SyncResult reports the outcome of a built-in repo synchronization.
type SyncResult struct {
	RepoURL    string `json:"repoUrl"`
	RepoName   string `json:"repoName"`
	Lang       string `json:"lang"`
	LocalDir   string `json:"localDir"`
	Added      int    `json:"added"`
	Updated    int    `json:"updated"`
	Unchanged  int    `json:"unchanged"`
	Total      int    `json:"total"`
	SyncError  string `json:"syncError,omitempty"`
	LastSyncAt string `json:"lastSyncAt,omitempty"`
}

// BuiltinRepoStatus describes the current state of the built-in agent repo
// cache without triggering a fetch.
type BuiltinRepoStatus struct {
	RepoURL       string `json:"repoUrl"`
	RepoName      string `json:"repoName"`
	Lang          string `json:"lang"`
	LocalDir      string `json:"localDir"`
	Cloned        bool   `json:"cloned"`
	GitInstalled  bool   `json:"gitInstalled"`
	LibraryCount  int    `json:"libraryCount"`
	LastSyncAt    string `json:"lastSyncAt,omitempty"`
}

type Service struct {
	repo    repoport.SubagentRepository
	scanner AgentFileScanner
	git     GitSource
	now     func() time.Time
}

func NewService(repo repoport.SubagentRepository, scanner AgentFileScanner) *Service {
	return &Service{repo: repo, scanner: scanner, now: time.Now}
}

// NewServiceWithGit returns a Service wired with a GitSource so the built-in
// repo synchronization methods are available.
func NewServiceWithGit(repo repoport.SubagentRepository, scanner AgentFileScanner, git GitSource) *Service {
	return &Service{repo: repo, scanner: scanner, git: git, now: time.Now}
}

func (s *Service) ListSubagents() ([]*domain.Subagent, error) {
	return s.repo.ListAll()
}

func (s *Service) GetSubagent(name string) (*domain.Subagent, error) {
	return s.repo.Get(name)
}

func (s *Service) ListCategories() ([]string, error) {
	return s.repo.ListCategories()
}

func (s *Service) DeleteSubagent(name string) error {
	return s.repo.Delete(name)
}

// ImportFilesResult reports the outcome of importing selected subagent markdown
// files into the library.
type ImportFilesResult struct {
	Imported int      `json:"imported"`
	Updated  int      `json:"updated"`
	Skipped  int      `json:"skipped"`
	Names    []string `json:"names,omitempty"`
}

// AgentSubagentEntry represents a single markdown subagent file discovered
// inside an agent's configured agentsDir.
type AgentSubagentEntry struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
	Emoji       string `json:"emoji,omitempty"`
	Vibe        string `json:"vibe,omitempty"`
	FilePath    string `json:"filePath"`
	Content     string `json:"content"`
	InLibrary   bool   `json:"inLibrary"`
	Importable  bool   `json:"importable"`
}

// AgentSubagentsPreview describes the current state of an agent's subagents
// directory and the markdown subagent files found inside it.
type AgentSubagentsPreview struct {
	AgentName string               `json:"agentName"`
	AgentsDir string               `json:"agentsDir"`
	DirExists bool                 `json:"dirExists"`
	Subagents []AgentSubagentEntry `json:"subagents"`
}

// ScanDir discovers agent markdown candidates inside srcDir without modifying the library.
func (s *Service) ScanDir(srcDir string, maxDepth int) ([]domain.AgentFileCandidate, error) {
	if maxDepth <= 0 {
		maxDepth = DefaultImportScanDepth
	}
	return s.scanner.ScanAgentFiles(srcDir, maxDepth)
}

// ImportFromFiles imports selected agent markdown files under repoDir into the
// subagent library. When categoryOverride is empty, each file's category is
// derived from its top-level directory under repoDir (falling back to Default).
// Existing subagents are skipped unless overwrite is true. Never installs to agents.
func (s *Service) ImportFromFiles(filePaths []string, repoDir, categoryOverride, source, sourceURL string, overwrite bool) (*ImportFilesResult, error) {
	res := &ImportFilesResult{}
	cleanRoot := filepath.Clean(repoDir)
	normalizedOverride := ""
	if strings.TrimSpace(categoryOverride) != "" {
		cat, err := domain.NormalizeCategoryName(categoryOverride)
		if err != nil {
			return nil, err
		}
		normalizedOverride = cat
	}

	seen := make(map[string]struct{}, len(filePaths))
	for _, rawPath := range filePaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			continue
		}
		cleanPath := filepath.Clean(trimmed)
		if _, dup := seen[cleanPath]; dup {
			continue
		}
		seen[cleanPath] = struct{}{}

		rel, err := filepath.Rel(cleanRoot, cleanPath)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return nil, fmt.Errorf("subagent file path %q is outside repo directory", rawPath)
		}

		name := domain.SlugFromFileBase(filepath.Base(cleanPath))
		if _, err := domain.NormalizeSubagentName(name); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(cleanPath)
		if err != nil {
			return nil, err
		}
		content := string(data)
		if !domain.IsAgentMarkdown(content) {
			return nil, fmt.Errorf("%s: %w", name, domain.ErrMissingFrontmatter)
		}

		category := normalizedOverride
		if category == "" {
			parts := strings.Split(filepath.ToSlash(rel), "/")
			if len(parts) > 1 && strings.TrimSpace(parts[0]) != "" {
				if cat, err := domain.NormalizeCategoryName(parts[0]); err == nil {
					category = cat
				}
			}
			if category == "" {
				category = domain.DefaultCategoryName
			}
		}

		_, getErr := s.repo.Get(name)
		if getErr == nil {
			if !overwrite {
				res.Skipped++
				continue
			}
			if _, err := s.repo.Update(name, category, content, source, sourceURL); err != nil {
				return res, err
			}
			res.Updated++
			res.Names = append(res.Names, name)
			continue
		}
		if getErr != domain.ErrSubagentNotFound {
			return res, getErr
		}
		if _, err := s.repo.Create(name, category, content, source, sourceURL); err != nil {
			if err == domain.ErrSubagentExists && !overwrite {
				res.Skipped++
				continue
			}
			return res, err
		}
		res.Imported++
		res.Names = append(res.Names, name)
	}
	return res, nil
}

// ImportFromDir scans srcDir for agent markdown files and imports each valid
// one as a subagent card. The category is derived from the first path
// segment under srcDir. Existing subagents with the same name are skipped.
// It returns the number of imported cards.
func (s *Service) ImportFromDir(srcDir, source, sourceURL string, maxDepth int) (int, error) {
	if maxDepth <= 0 {
		maxDepth = DefaultImportScanDepth
	}
	candidates, err := s.scanner.ScanAgentFiles(srcDir, maxDepth)
	if err != nil {
		return 0, err
	}
	imported := 0
	for _, candidate := range candidates {
		if _, err := s.repo.Get(candidate.Name); err == nil {
			continue
		} else if err != domain.ErrSubagentNotFound {
			return imported, err
		}
		if _, err := s.repo.Create(candidate.Name, candidate.Category, candidate.Content, source, sourceURL); err != nil {
			if err == domain.ErrSubagentExists {
				continue
			}
			return imported, err
		}
		imported++
	}
	return imported, nil
}

// InstallSubagents copies each named subagent's agent markdown file into the
// agents directory of every provided install target, overwriting any previous
// copy. It returns the number of installed files (names × targets).
func (s *Service) InstallSubagents(names []string, targets []domain.InstallTarget) (int, error) {
	if len(names) == 0 || len(targets) == 0 {
		return 0, fmt.Errorf("no subagents or install targets selected")
	}
	installed := 0
	for _, rawName := range names {
		item, err := s.repo.Get(rawName)
		if err != nil {
			return installed, err
		}
		data, err := os.ReadFile(item.FilePath)
		if err != nil {
			return installed, err
		}
		for _, target := range targets {
			if err := os.MkdirAll(target.Dir, 0755); err != nil {
				return installed, err
			}
			dest := filepath.Join(target.Dir, domain.InstallFileName(item.Name))
			if err := os.WriteFile(dest, data, 0644); err != nil {
				return installed, err
			}
			installed++
		}
	}
	return installed, nil
}

// UninstallSubagents removes each named subagent's agent markdown file from
// the agents directory of every provided install target. Missing files are
// ignored.
func (s *Service) UninstallSubagents(names []string, targets []domain.InstallTarget) error {
	for _, rawName := range names {
		name, err := domain.NormalizeSubagentName(rawName)
		if err != nil {
			return err
		}
		if _, err := s.repo.Get(name); err != nil {
			return err
		}
		for _, target := range targets {
			dest := filepath.Join(target.Dir, domain.InstallFileName(name))
			if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

// InstallStatus reports, for every subagent in the library, which of the
// provided install targets currently have the subagent's file installed.
func (s *Service) InstallStatus(targets []domain.InstallTarget) (map[string][]string, error) {
	items, err := s.repo.ListAll()
	if err != nil {
		return nil, err
	}
	status := make(map[string][]string, len(items))
	for _, item := range items {
		installedOn := make([]string, 0, len(targets))
		for _, target := range targets {
			if fileExists(filepath.Join(target.Dir, domain.InstallFileName(item.Name))) {
				installedOn = append(installedOn, target.AgentName)
			}
		}
		status[item.Name] = installedOn
	}
	return status, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// GetAgentPreview inspects an agent's subagents directory and returns every
// markdown subagent file discovered inside it, enriched with frontmatter
// metadata and library correlation.
func (s *Service) GetAgentPreview(agentName, agentsDir string) (*AgentSubagentsPreview, error) {
	trimmedDir := strings.TrimSpace(agentsDir)
	preview := &AgentSubagentsPreview{
		AgentName: strings.TrimSpace(agentName),
		AgentsDir: trimmedDir,
		Subagents: []AgentSubagentEntry{},
	}
	if trimmedDir == "" {
		return preview, nil
	}
	info, err := os.Stat(trimmedDir)
	if err != nil {
		if os.IsNotExist(err) {
			return preview, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return preview, nil
	}
	preview.DirExists = true

	inLibrary := map[string]struct{}{}
	if s.repo != nil {
		items, err := s.repo.ListAll()
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			inLibrary[item.Name] = struct{}{}
		}
	}

	var entries []AgentSubagentEntry
	if err := scanAgentSubagentPreviewDir(trimmedDir, 1, DefaultImportScanDepth, inLibrary, &entries); err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		leftName := strings.ToLower(strings.TrimSpace(entries[i].DisplayName))
		if leftName == "" {
			leftName = strings.ToLower(entries[i].Name)
		}
		rightName := strings.ToLower(strings.TrimSpace(entries[j].DisplayName))
		if rightName == "" {
			rightName = strings.ToLower(entries[j].Name)
		}
		if leftName == rightName {
			return entries[i].FilePath < entries[j].FilePath
		}
		return leftName < rightName
	})
	preview.Subagents = entries
	return preview, nil
}

func scanAgentSubagentPreviewDir(dir string, depth, maxDepth int, inLibrary map[string]struct{}, out *[]AgentSubagentEntry) error {
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range dirEntries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		fullPath := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			if depth >= maxDepth {
				continue
			}
			if err := scanAgentSubagentPreviewDir(fullPath, depth+1, maxDepth, inLibrary, out); err != nil {
				return err
			}
			continue
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".md") || strings.EqualFold(entry.Name(), "skill.md") {
			continue
		}
		data, err := os.ReadFile(fullPath)
		if err != nil {
			return err
		}
		content := string(data)
		slug := domain.SlugFromFileBase(entry.Name())
		item := AgentSubagentEntry{
			Name:     slug,
			FilePath: fullPath,
			Content:  content,
		}
		if fm, ok := domain.ParseFrontmatter(content); ok {
			item.DisplayName = strings.TrimSpace(fm.Name)
			item.Description = strings.TrimSpace(fm.Description)
			item.Emoji = strings.TrimSpace(fm.Emoji)
			item.Vibe = strings.TrimSpace(fm.Vibe)
		}
		if _, exists := inLibrary[slug]; exists {
			item.InLibrary = true
		}
		if _, err := domain.NormalizeSubagentName(slug); err == nil && domain.IsAgentMarkdown(content) {
			item.Importable = true
		}
		*out = append(*out, item)
	}
	return nil
}

// RemoveAgentSubagent removes a subagent markdown file inside the agent's
// configured agentsDir without affecting the SkillFlow subagent library.
func (s *Service) RemoveAgentSubagent(agentsDir, filePath string) error {
	cleanDir := filepath.Clean(strings.TrimSpace(agentsDir))
	cleanFile := filepath.Clean(strings.TrimSpace(filePath))
	if cleanDir == "" || cleanDir == "." || cleanFile == "" || cleanFile == "." {
		return fmt.Errorf("agentsDir and filePath are required")
	}
	rel, err := filepath.Rel(cleanDir, cleanFile)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return fmt.Errorf("subagent file path %q is outside agent directory", filePath)
	}
	if err := os.Remove(cleanFile); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ImportAgentSubagent imports a single markdown subagent file from an agent's
// agentsDir into the SkillFlow subagent library under the Default category.
func (s *Service) ImportAgentSubagent(agentsDir, filePath, agentName string) (string, error) {
	cleanDir := filepath.Clean(strings.TrimSpace(agentsDir))
	cleanFile := filepath.Clean(strings.TrimSpace(filePath))
	if cleanDir == "" || cleanDir == "." || cleanFile == "" || cleanFile == "." {
		return "", fmt.Errorf("agentsDir and filePath are required")
	}
	res, err := s.ImportFromFiles([]string{cleanFile}, cleanDir, domain.DefaultCategoryName, strings.TrimSpace(agentName), "", false)
	if err != nil {
		return "", err
	}
	if len(res.Names) > 0 {
		return res.Names[0], nil
	}
	return domain.SlugFromFileBase(filepath.Base(cleanFile)), nil
}

// SyncBuiltinRepo clones or fetches the built-in agent collection repository
// for the given language and imports every discovered agent markdown file,
// overwriting existing cards whose content changed. It never deletes cards
// that disappeared from the upstream repo (users may still depend on them);
// removal stays a manual action. Returns a SyncResult describing the outcome.
// lang must be domain.BuiltinAgentSourceLangEN or BuiltinAgentSourceLangZH;
// an empty or unknown value falls back to English.
func (s *Service) SyncBuiltinRepo(ctx context.Context, cacheRoot, proxyURL, lang string) (*SyncResult, error) {
	if s.git == nil {
		return nil, fmt.Errorf("git source not configured")
	}
	repo := domain.BuiltinRepoByLang(lang)
	result := &SyncResult{
		RepoURL:  repo.URL,
		RepoName: repo.Name,
		Lang:     repo.Lang,
	}
	if err := s.git.CheckGitInstalled(); err != nil {
		result.SyncError = err.Error()
		return result, err
	}
	localDir, err := s.git.CacheDir(cacheRoot, repo.URL)
	if err != nil {
		result.SyncError = err.Error()
		return result, err
	}
	result.LocalDir = localDir
	if err := s.git.CloneOrUpdate(ctx, repo.URL, localDir, proxyURL); err != nil {
		result.SyncError = err.Error()
		return result, err
	}
	candidates, err := s.scanner.ScanAgentFiles(localDir, DefaultImportScanDepth)
	if err != nil {
		result.SyncError = err.Error()
		return result, err
	}
	result.LastSyncAt = s.now().Format(time.RFC3339)
	for _, candidate := range candidates {
		existing, getErr := s.repo.Get(candidate.Name)
		if getErr == nil {
			// Overwrite when content or category changed.
			if existing.Description == extractDescription(candidate.Content) && existing.Category == candidate.Category && sameFileContent(existing.FilePath, candidate.Content) {
				result.Unchanged++
				continue
			}
			if _, err := s.repo.Update(candidate.Name, candidate.Category, candidate.Content, repo.Source, repo.URL); err != nil {
				return result, err
			}
			result.Updated++
		} else if getErr == domain.ErrSubagentNotFound {
			if _, err := s.repo.Create(candidate.Name, candidate.Category, candidate.Content, repo.Source, repo.URL); err != nil {
				if err == domain.ErrSubagentExists {
					if _, uerr := s.repo.Update(candidate.Name, candidate.Category, candidate.Content, repo.Source, repo.URL); uerr != nil {
						return result, uerr
					}
					result.Updated++
				} else {
					return result, err
				}
			} else {
				result.Added++
			}
		} else {
			return result, getErr
		}
	}
	result.Total = result.Added + result.Updated + result.Unchanged
	return result, nil
}

// SwitchBuiltinRepoSource persists a switch to the given built-in source
// language. Cards previously imported from the other language's built-in repo
// are removed so the library reflects only the newly selected source; cards
// imported manually (empty or custom source) are preserved. It then syncs the
// newly selected source. lang must be "en" or "zh".
func (s *Service) SwitchBuiltinRepoSource(ctx context.Context, cacheRoot, proxyURL, lang string) (*SyncResult, error) {
	if lang != domain.BuiltinAgentSourceLangEN && lang != domain.BuiltinAgentSourceLangZH {
		return nil, fmt.Errorf("invalid builtin source language %q", lang)
	}
	target := domain.BuiltinRepoByLang(lang)
	other := domain.BuiltinRepoByLang(domain.BuiltinAgentSourceLangEN)
	if lang == domain.BuiltinAgentSourceLangEN {
		other = domain.BuiltinRepoByLang(domain.BuiltinAgentSourceLangZH)
	}
	if s.repo != nil {
		if _, err := s.repo.DeleteBySource(other.Source); err != nil {
			return nil, err
		}
	}
	return s.SyncBuiltinRepo(ctx, cacheRoot, proxyURL, target.Lang)
}

// GetBuiltinRepoStatus reports the current cache and library state for the
// built-in agent repo of the given language without performing a fetch.
func (s *Service) GetBuiltinRepoStatus(cacheRoot, lang string) (*BuiltinRepoStatus, error) {
	repo := domain.BuiltinRepoByLang(lang)
	status := &BuiltinRepoStatus{
		RepoURL:  repo.URL,
		RepoName: repo.Name,
		Lang:     repo.Lang,
	}
	if s.git != nil {
		if err := s.git.CheckGitInstalled(); err == nil {
			status.GitInstalled = true
		}
		if dir, err := s.git.CacheDir(cacheRoot, repo.URL); err == nil {
			status.LocalDir = dir
			status.Cloned = fileExists(filepath.Join(dir, ".git"))
		}
	}
	items, err := s.repo.ListAll()
	if err != nil {
		return status, err
	}
	var lastSync time.Time
	for _, item := range items {
		if !strings.EqualFold(item.Source, repo.Source) {
			continue
		}
		status.LibraryCount++
		if item.UpdatedAt.After(lastSync) {
			lastSync = item.UpdatedAt
		}
	}
	if !lastSync.IsZero() {
		status.LastSyncAt = lastSync.Format(time.RFC3339)
	}
	return status, nil
}

func extractDescription(content string) string {
	fm, ok := domain.ParseFrontmatter(content)
	if !ok {
		return ""
	}
	return strings.TrimSpace(fm.Description)
}

func sameFileContent(path, expected string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return string(data) == expected
}
