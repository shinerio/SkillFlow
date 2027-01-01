package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	hookapp "github.com/shinerio/skillflow/core/hookcatalog/app"
	hookdomain "github.com/shinerio/skillflow/core/hookcatalog/domain"
	hookdiscovery "github.com/shinerio/skillflow/core/hookcatalog/infra/discovery"
	mcpapp "github.com/shinerio/skillflow/core/mcpcatalog/app"
	mcpdomain "github.com/shinerio/skillflow/core/mcpcatalog/domain"
	mcpdiscovery "github.com/shinerio/skillflow/core/mcpcatalog/infra/discovery"
	"github.com/shinerio/skillflow/core/platform/eventbus"
	platformgit "github.com/shinerio/skillflow/core/platform/git"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
	subagentcatalogapp "github.com/shinerio/skillflow/core/subagentcatalog/app"
	subagentdomain "github.com/shinerio/skillflow/core/subagentcatalog/domain"
)

type StarSubagentEntry struct {
	Name            string   `json:"name"`
	DisplayName     string   `json:"displayName,omitempty"`
	Description     string   `json:"description,omitempty"`
	Category        string   `json:"category"`
	Color           string   `json:"color,omitempty"`
	Emoji           string   `json:"emoji,omitempty"`
	Vibe            string   `json:"vibe,omitempty"`
	Path            string   `json:"path"`
	SubPath         string   `json:"subPath"`
	RepoURL         string   `json:"repoUrl"`
	RepoName        string   `json:"repoName"`
	Source          string   `json:"source"`
	Imported        bool     `json:"imported"`
	InstalledAgents []string `json:"installedAgents,omitempty"`
}

type StarMCPEntry struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Description      string            `json:"description,omitempty"`
	Transport        string            `json:"transport"`
	Command          string            `json:"command,omitempty"`
	Args             []string          `json:"args,omitempty"`
	Env              map[string]string `json:"env,omitempty"`
	SecretEnvKeys    []string          `json:"secretEnvKeys,omitempty"`
	URL              string            `json:"url,omitempty"`
	Headers          map[string]string `json:"headers,omitempty"`
	SecretHeaderKeys []string          `json:"secretHeaderKeys,omitempty"`
	Path             string            `json:"path"`
	SubPath          string            `json:"subPath"`
	RepoURL          string            `json:"repoUrl"`
	RepoName         string            `json:"repoName"`
	Source           string            `json:"source"`
	Imported         bool              `json:"imported"`
	PushedAgents     []string          `json:"pushedAgents,omitempty"`
}

type ImportStarMCPItem struct {
	RepoURL     string `json:"repoUrl"`
	CandidateID string `json:"candidateId"`
}

type StarHookEntry struct {
	ID           string   `json:"id"`
	HookID       string   `json:"hookId"`
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	Category     string   `json:"category"`
	Event        string   `json:"event"`
	HandlerType  string   `json:"handlerType"`
	Command      string   `json:"command,omitempty"`
	URL          string   `json:"url,omitempty"`
	ScriptCount  int      `json:"scriptCount"`
	Path         string   `json:"path"`
	SubPath      string   `json:"subPath"`
	RepoURL      string   `json:"repoUrl"`
	RepoName     string   `json:"repoName"`
	Source       string   `json:"source"`
	LogicalKey   string   `json:"logicalKey"`
	Imported     bool     `json:"imported"`
	PushedAgents []string `json:"pushedAgents,omitempty"`
}

type ImportStarHookItem struct {
	RepoURL     string `json:"repoUrl"`
	CandidateID string `json:"candidateId"`
}

func (a *App) ListStarRepoGroups() ([]sourcedomain.StarRepoGroup, error) {
	return a.newSkillsourceService().ListStarRepoGroups()
}

func (a *App) CreateStarRepoGroup(name string) (*sourcedomain.StarRepoGroup, error) {
	a.logInfof("create starred repo group started: name=%s", name)
	group, err := a.newSkillsourceService().CreateStarRepoGroup(name)
	if err != nil {
		a.logErrorf("create starred repo group failed: name=%s err=%v", name, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("create starred repo group completed: id=%s name=%s", group.ID, group.Name)
	return group, nil
}

func (a *App) RenameStarRepoGroup(groupID, newName string) (*sourcedomain.StarRepoGroup, error) {
	parsedID, err := sourcedomain.ParseStarRepoKind(groupID)
	if err != nil {
		return nil, err
	}
	a.logInfof("rename starred repo group started: id=%s newName=%s", parsedID, newName)
	group, err := a.newSkillsourceService().RenameStarRepoGroup(parsedID, newName)
	if err != nil {
		a.logErrorf("rename starred repo group failed: id=%s newName=%s err=%v", parsedID, newName, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("rename starred repo group completed: id=%s name=%s", group.ID, group.Name)
	return group, nil
}

func (a *App) DeleteStarRepoGroup(groupID string) error {
	parsedID, err := sourcedomain.ParseStarRepoKind(groupID)
	if err != nil {
		return err
	}
	a.logInfof("delete starred repo group started: id=%s", parsedID)
	if err := a.newSkillsourceService().DeleteStarRepoGroup(parsedID); err != nil {
		a.logErrorf("delete starred repo group failed: id=%s err=%v", parsedID, err)
		return err
	}
	a.scheduleAutoBackup()
	a.logInfof("delete starred repo group completed: id=%s", parsedID)
	return nil
}

func (a *App) CreateStarRepoSubGroup(groupID, name string) error {
	parsedID, err := sourcedomain.ParseStarRepoKind(groupID)
	if err != nil {
		return err
	}
	a.logInfof("create starred repo subgroup started: group=%s name=%s", parsedID, name)
	if err := a.newSkillsourceService().CreateStarRepoSubGroup(parsedID, name); err != nil {
		a.logErrorf("create starred repo subgroup failed: group=%s name=%s err=%v", parsedID, name, err)
		return err
	}
	a.scheduleAutoBackup()
	a.logInfof("create starred repo subgroup completed: group=%s name=%s", parsedID, name)
	return nil
}

func (a *App) RenameStarRepoSubGroup(groupID, oldName, newName string) error {
	parsedID, err := sourcedomain.ParseStarRepoKind(groupID)
	if err != nil {
		return err
	}
	a.logInfof("rename starred repo subgroup started: group=%s oldName=%s newName=%s", parsedID, oldName, newName)
	if err := a.newSkillsourceService().RenameStarRepoSubGroup(parsedID, oldName, newName); err != nil {
		a.logErrorf("rename starred repo subgroup failed: group=%s oldName=%s newName=%s err=%v", parsedID, oldName, newName, err)
		return err
	}
	a.scheduleAutoBackup()
	a.logInfof("rename starred repo subgroup completed: group=%s oldName=%s newName=%s", parsedID, oldName, newName)
	return nil
}

func (a *App) DeleteStarRepoSubGroup(groupID, name string) error {
	parsedID, err := sourcedomain.ParseStarRepoKind(groupID)
	if err != nil {
		return err
	}
	a.logInfof("delete starred repo subgroup started: group=%s name=%s", parsedID, name)
	if err := a.newSkillsourceService().DeleteStarRepoSubGroup(parsedID, name); err != nil {
		a.logErrorf("delete starred repo subgroup failed: group=%s name=%s err=%v", parsedID, name, err)
		return err
	}
	a.scheduleAutoBackup()
	a.logInfof("delete starred repo subgroup completed: group=%s name=%s", parsedID, name)
	return nil
}

func (a *App) UpdateStarRepoNote(kind, repoURL, note string) (*sourcedomain.StarRepo, error) {
	parsedKind, err := sourcedomain.ParseStarRepoKind(kind)
	if err != nil {
		return nil, err
	}
	a.logInfof("update starred repo note started: kind=%s repo=%s", parsedKind, repoURL)
	repo, err := a.newSkillsourceService().UpdateStarRepoNote(parsedKind, repoURL, note)
	if err != nil {
		a.logErrorf("update starred repo note failed: kind=%s repo=%s err=%v", parsedKind, repoURL, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("update starred repo note completed: kind=%s repo=%s", parsedKind, repoURL)
	return repo, nil
}

func (a *App) MoveStarRepoSubGroup(kind, repoURL, subGroup string) (*sourcedomain.StarRepo, error) {
	parsedKind, err := sourcedomain.ParseStarRepoKind(kind)
	if err != nil {
		return nil, err
	}
	a.logInfof("move starred repo subgroup started: kind=%s repo=%s subGroup=%s", parsedKind, repoURL, subGroup)
	repo, err := a.newSkillsourceService().MoveStarRepoSubGroup(parsedKind, repoURL, subGroup)
	if err != nil {
		a.logErrorf("move starred repo subgroup failed: kind=%s repo=%s subGroup=%s err=%v", parsedKind, repoURL, subGroup, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("move starred repo subgroup completed: kind=%s repo=%s subGroup=%s", parsedKind, repoURL, subGroup)
	return repo, nil
}

func (a *App) ListStarredReposByKind(kind string) ([]sourcedomain.StarRepo, error) {
	parsedKind, err := sourcedomain.ParseStarRepoKind(kind)
	if err != nil {
		return nil, err
	}
	return a.newSkillsourceService().ListStarReposByKind(parsedKind)
}

func (a *App) AddStarredRepoByKind(kind, repoURL, subGroup, note string) (*sourcedomain.StarRepo, error) {
	parsedKind, err := sourcedomain.ParseStarRepoKind(kind)
	if err != nil {
		return nil, err
	}
	a.logInfof("add starred repo started: kind=%s repo=%s subGroup=%s", parsedKind, repoURL, subGroup)
	repo, err := a.newSkillsourceService().TrackStarRepoWithOptions(a.cloneContext(), a.repoCacheDir(), parsedKind, repoURL, a.gitProxyURL(), subGroup, note)
	if err != nil {
		if platformgit.IsSSHAuthError(err) {
			a.logErrorf("add starred repo failed: kind=%s repo=%s err=%v", parsedKind, repoURL, err)
			return nil, fmt.Errorf("AUTH_SSH:%s", err.Error())
		}
		if platformgit.IsAuthError(err) {
			a.logErrorf("add starred repo failed: kind=%s repo=%s err=%v", parsedKind, repoURL, err)
			return nil, fmt.Errorf("AUTH_HTTP:%s", err.Error())
		}
		a.logErrorf("add starred repo failed: kind=%s repo=%s err=%v", parsedKind, repoURL, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("add starred repo completed: kind=%s repo=%s", parsedKind, repoURL)
	return repo, nil
}

func (a *App) AddStarredRepoWithCredentialsByKind(kind, repoURL, username, password, subGroup, note string) (*sourcedomain.StarRepo, error) {
	parsedKind, err := sourcedomain.ParseStarRepoKind(kind)
	if err != nil {
		return nil, err
	}
	a.logInfof("add starred repo with credentials started: kind=%s repo=%s subGroup=%s", parsedKind, repoURL, subGroup)
	repo, err := a.newSkillsourceService().TrackStarRepoWithCredentialsAndOptions(a.cloneContext(), a.repoCacheDir(), parsedKind, repoURL, a.gitProxyURL(), username, password, subGroup, note)
	if err != nil {
		a.logErrorf("add starred repo with credentials failed: kind=%s repo=%s err=%v", parsedKind, repoURL, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("add starred repo with credentials completed: kind=%s repo=%s", parsedKind, repoURL)
	return repo, nil
}

func (a *App) RemoveStarredRepoByKind(kind, repoURL string) error {
	parsedKind, err := sourcedomain.ParseStarRepoKind(kind)
	if err != nil {
		return err
	}
	a.logInfof("remove starred repo started: kind=%s repo=%s", parsedKind, repoURL)
	if err := a.newSkillsourceService().UntrackStarRepoByKind(parsedKind, repoURL); err != nil {
		a.logErrorf("remove starred repo failed: kind=%s repo=%s err=%v", parsedKind, repoURL, err)
		return err
	}
	a.scheduleAutoBackup()
	a.logInfof("remove starred repo completed: kind=%s repo=%s", parsedKind, repoURL)
	return nil
}

func (a *App) UpdateStarredReposByKind(kind string) error {
	parsedKind, err := sourcedomain.ParseStarRepoKind(kind)
	if err != nil {
		return err
	}
	a.logInfof("update starred repos by kind started: kind=%s", parsedKind)
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	results, err := a.newSkillsourceService().RefreshStarReposByKind(ctx, parsedKind, a.gitProxyURL())
	if err != nil {
		a.logErrorf("update starred repos by kind failed: kind=%s err=%v", parsedKind, err)
		return err
	}
	if len(results) == 0 {
		a.hub.Publish(eventbus.Event{Type: eventbus.EventStarSyncDone})
		a.logInfof("update starred repos by kind completed: kind=%s count=0", parsedKind)
		return nil
	}
	successfulRepoURLs := make([]string, 0, len(results))
	for _, result := range results {
		repo := result.Repo
		if strings.TrimSpace(repo.SyncError) != "" {
			a.logErrorf("update starred repo failed: kind=%s repo=%s err=%s", parsedKind, repo.URL, repo.SyncError)
		} else {
			a.logInfof("update starred repo completed: kind=%s repo=%s", parsedKind, repo.URL)
			successfulRepoURLs = append(successfulRepoURLs, repo.URL)
		}
		a.hub.Publish(eventbus.Event{
			Type: eventbus.EventStarSyncProgress,
			Payload: eventbus.StarSyncProgressPayload{
				RepoURL:   repo.URL,
				RepoName:  repo.Name,
				SyncError: repo.SyncError,
			},
		})
	}
	if parsedKind == sourcedomain.StarRepoKindSkill && len(successfulRepoURLs) > 0 {
		a.autoUpdateInstalledSkills("starred.refresh.all", successfulRepoURLs)
	}
	a.hub.Publish(eventbus.Event{Type: eventbus.EventStarSyncDone})
	a.logInfof("update starred repos by kind completed: kind=%s count=%d", parsedKind, len(results))
	return nil
}

func (a *App) ListAllStarSubagents() ([]StarSubagentEntry, error) {
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindSubagent)
	if err != nil {
		return nil, err
	}
	return a.scanStarSubagentRepos(repos)
}

func (a *App) ListRepoStarSubagents(repoURL string) ([]StarSubagentEntry, error) {
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindSubagent)
	if err != nil {
		return nil, err
	}
	for _, repo := range repos {
		if platformgit.SameRepo(repo.URL, repoURL) {
			return a.scanStarSubagentRepos([]sourcedomain.StarRepo{repo})
		}
	}
	return []StarSubagentEntry{}, nil
}

func (a *App) scanStarSubagentRepos(repos []sourcedomain.StarRepo) ([]StarSubagentEntry, error) {
	if len(repos) == 0 {
		return []StarSubagentEntry{}, nil
	}
	subSvc, _, err := a.subagentService()
	if err != nil {
		return nil, err
	}
	existing, err := subSvc.ListSubagents()
	if err != nil {
		return nil, err
	}
	existingSet := make(map[string]bool, len(existing))
	for _, item := range existing {
		existingSet[item.Name] = true
	}
	installStatus := map[string][]string{}
	if targets, targetErr := a.resolveSubagentInstallTargets(nil); targetErr == nil {
		if statusMap, statusErr := subSvc.InstallStatus(targets); statusErr == nil {
			installStatus = statusMap
		}
	}

	maxDepth := a.repoScanMaxDepth()
	entries := make([]StarSubagentEntry, 0)
	for _, repo := range repos {
		candidates, scanErr := subSvc.ScanDir(repo.LocalDir, maxDepth)
		if scanErr != nil {
			return nil, scanErr
		}
		for _, candidate := range candidates {
			fm, _ := subagentdomain.ParseFrontmatter(candidate.Content)
			rel, relErr := filepath.Rel(repo.LocalDir, candidate.Path)
			subPath := candidate.Name + ".md"
			if relErr == nil {
				subPath = filepath.ToSlash(rel)
			}
			imported := existingSet[candidate.Name]
			var installedAgents []string
			if imported {
				installedAgents = append([]string(nil), installStatus[candidate.Name]...)
			}
			entries = append(entries, StarSubagentEntry{
				Name:            candidate.Name,
				DisplayName:     strings.TrimSpace(fm.Name),
				Description:     strings.TrimSpace(fm.Description),
				Category:        candidate.Category,
				Color:           strings.TrimSpace(fm.Color),
				Emoji:           strings.TrimSpace(fm.Emoji),
				Vibe:            strings.TrimSpace(fm.Vibe),
				Path:            candidate.Path,
				SubPath:         subPath,
				RepoURL:         repo.URL,
				RepoName:        repo.Name,
				Source:          repo.Source,
				Imported:        imported,
				InstalledAgents: installedAgents,
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		li := strings.ToLower(strings.TrimSpace(entries[i].DisplayName))
		if li == "" {
			li = strings.ToLower(entries[i].Name)
		}
		lj := strings.ToLower(strings.TrimSpace(entries[j].DisplayName))
		if lj == "" {
			lj = strings.ToLower(entries[j].Name)
		}
		if li != lj {
			return li < lj
		}
		return entries[i].Path < entries[j].Path
	})
	return entries, nil
}

func (a *App) ReadStarSubagentFile(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", fmt.Errorf("subagent path is empty")
	}
	cleanPath := filepath.Clean(trimmed)
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindSubagent)
	if err != nil {
		return "", err
	}
	allowed := false
	for _, repo := range repos {
		if strings.TrimSpace(repo.LocalDir) == "" {
			continue
		}
		rel, relErr := filepath.Rel(filepath.Clean(repo.LocalDir), cleanPath)
		if relErr == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", fmt.Errorf("path is outside starred subagent repositories")
	}
	data, err := os.ReadFile(cleanPath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ImportStarSubagents imports selected subagent files from a starred subagent
// repository into the My Subagents library only (never installs to agents).
func (a *App) ImportStarSubagents(filePaths []string, repoURL, category string, overwrite bool) (*subagentcatalogapp.ImportFilesResult, error) {
	a.logInfof("import star subagents started: repo=%s count=%d category=%s overwrite=%t", repoURL, len(filePaths), category, overwrite)
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindSubagent)
	if err != nil {
		a.logErrorf("import star subagents failed: repo=%s err=%v", repoURL, err)
		return nil, err
	}
	var matched *sourcedomain.StarRepo
	for i := range repos {
		if platformgit.SameRepo(repos[i].URL, repoURL) {
			matched = &repos[i]
			break
		}
	}
	if matched == nil || strings.TrimSpace(matched.LocalDir) == "" {
		err := fmt.Errorf("starred subagent repo not found: %s", repoURL)
		a.logErrorf("import star subagents failed: repo=%s err=%v", repoURL, err)
		return nil, err
	}
	subSvc, _, err := a.subagentService()
	if err != nil {
		a.logErrorf("import star subagents failed: repo=%s err=%v", repoURL, err)
		return nil, err
	}
	canonicalURL := matched.URL
	if normalized, normErr := platformgit.CanonicalRepoURL(matched.URL); normErr == nil {
		canonicalURL = normalized
	}
	res, err := subSvc.ImportFromFiles(filePaths, matched.LocalDir, category, matched.Source, canonicalURL, overwrite)
	if err != nil {
		a.logErrorf("import star subagents failed: repo=%s err=%v", repoURL, err)
		return nil, err
	}
	if res.Imported+res.Updated > 0 {
		a.scheduleAutoBackup()
	}
	a.logInfof("import star subagents completed: repo=%s imported=%d updated=%d skipped=%d", repoURL, res.Imported, res.Updated, res.Skipped)
	return res, nil
}

func (a *App) ListAllStarMCPServers() ([]StarMCPEntry, error) {
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindMCP)
	if err != nil {
		return nil, err
	}
	return a.scanStarMCPRepos(repos)
}

func (a *App) ListRepoStarMCPServers(repoURL string) ([]StarMCPEntry, error) {
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindMCP)
	if err != nil {
		return nil, err
	}
	for _, repo := range repos {
		if platformgit.SameRepo(repo.URL, repoURL) {
			return a.scanStarMCPRepos([]sourcedomain.StarRepo{repo})
		}
	}
	return []StarMCPEntry{}, nil
}

func (a *App) scanStarMCPRepos(repos []sourcedomain.StarRepo) ([]StarMCPEntry, error) {
	if len(repos) == 0 {
		return []StarMCPEntry{}, nil
	}
	mcpSvc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		return nil, err
	}
	existing, err := mcpSvc.ListServers(targets)
	if err != nil {
		return nil, err
	}
	existingByName := make(map[string]*mcpapp.ServerSummary, len(existing))
	for _, srv := range existing {
		existingByName[srv.Name] = srv
	}

	scanner := mcpdiscovery.NewRepoScanner()
	maxDepth := a.repoScanMaxDepth()
	entries := make([]StarMCPEntry, 0)
	for _, repo := range repos {
		candidates, scanErr := scanner.ScanRepo(repo.LocalDir, maxDepth)
		if scanErr != nil {
			return nil, scanErr
		}
		for _, item := range candidates {
			srv := item.Candidate.Server
			existingSrv, imported := existingByName[srv.Name]
			var pushedAgents []string
			if imported && existingSrv != nil {
				pushedAgents = append([]string(nil), existingSrv.PushedAgents...)
			}
			entries = append(entries, StarMCPEntry{
				ID:               item.ID,
				Name:             srv.Name,
				Description:      srv.Description,
				Transport:        string(srv.Transport),
				Command:          srv.Command,
				Args:             append([]string(nil), srv.Args...),
				Env:              cloneStarStringMap(srv.Env),
				SecretEnvKeys:    append([]string(nil), srv.SecretEnvKeys...),
				URL:              srv.URL,
				Headers:          cloneStarStringMap(srv.Headers),
				SecretHeaderKeys: append([]string(nil), srv.SecretHeaderKeys...),
				Path:             item.FilePath,
				SubPath:          item.SubPath,
				RepoURL:          repo.URL,
				RepoName:         repo.Name,
				Source:           repo.Source,
				Imported:         imported,
				PushedAgents:     pushedAgents,
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		ni := strings.ToLower(entries[i].Name)
		nj := strings.ToLower(entries[j].Name)
		if ni != nj {
			return ni < nj
		}
		if entries[i].RepoName != entries[j].RepoName {
			return entries[i].RepoName < entries[j].RepoName
		}
		return entries[i].ID < entries[j].ID
	})
	return entries, nil
}

// ImportStarMCPServers imports selected MCP server candidates from starred MCP
// repositories into the My MCP library only (never pushes to any agent).
func (a *App) ImportStarMCPServers(items []ImportStarMCPItem, overwrite bool) (*mcpapp.ImportResult, error) {
	a.logInfof("import star mcp servers started: count=%d overwrite=%t", len(items), overwrite)
	if len(items) == 0 {
		return &mcpapp.ImportResult{}, nil
	}
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindMCP)
	if err != nil {
		a.logErrorf("import star mcp servers failed: %v", err)
		return nil, err
	}
	mcpSvc, _, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("import star mcp servers failed: %v", err)
		return nil, err
	}

	wantedByRepo := make(map[string]map[string]struct{})
	repoOrder := make([]string, 0)
	for _, item := range items {
		rURL := strings.TrimSpace(item.RepoURL)
		cid := strings.TrimSpace(item.CandidateID)
		if rURL == "" || cid == "" {
			continue
		}
		if _, exists := wantedByRepo[rURL]; !exists {
			wantedByRepo[rURL] = make(map[string]struct{})
			repoOrder = append(repoOrder, rURL)
		}
		wantedByRepo[rURL][cid] = struct{}{}
	}

	scanner := mcpdiscovery.NewRepoScanner()
	maxDepth := a.repoScanMaxDepth()
	selected := make([]mcpdomain.ParsedCandidate, 0, len(items))
	for _, repoURL := range repoOrder {
		var matched *sourcedomain.StarRepo
		for i := range repos {
			if platformgit.SameRepo(repos[i].URL, repoURL) {
				matched = &repos[i]
				break
			}
		}
		if matched == nil {
			err := fmt.Errorf("starred mcp repo not found: %s", repoURL)
			a.logErrorf("import star mcp servers failed: repo=%s err=%v", repoURL, err)
			return nil, err
		}
		candidates, scanErr := scanner.ScanRepo(matched.LocalDir, maxDepth)
		if scanErr != nil {
			a.logErrorf("import star mcp servers failed: repo=%s err=%v", repoURL, scanErr)
			return nil, scanErr
		}
		wanted := wantedByRepo[repoURL]
		for _, candidate := range candidates {
			if _, ok := wanted[candidate.ID]; ok {
				selected = append(selected, candidate.Candidate)
			}
		}
	}

	res, err := mcpSvc.ImportParsedCandidates(selected, overwrite)
	if err != nil {
		a.logErrorf("import star mcp servers failed: %v", err)
		return nil, err
	}
	if res.Imported > 0 {
		a.scheduleAutoBackup()
	}
	a.logInfof("import star mcp servers completed: imported=%d skipped=%d", res.Imported, res.Skipped)
	return res, nil
}

func (a *App) ListAllStarHooks() ([]StarHookEntry, error) {
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindHook)
	if err != nil {
		return nil, err
	}
	return a.scanStarHookRepos(repos)
}

func (a *App) ListRepoStarHooks(repoURL string) ([]StarHookEntry, error) {
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindHook)
	if err != nil {
		return nil, err
	}
	for _, repo := range repos {
		if platformgit.SameRepo(repo.URL, repoURL) {
			return a.scanStarHookRepos([]sourcedomain.StarRepo{repo})
		}
	}
	return []StarHookEntry{}, nil
}

func (a *App) scanStarHookRepos(repos []sourcedomain.StarRepo) ([]StarHookEntry, error) {
	if len(repos) == 0 {
		return []StarHookEntry{}, nil
	}
	hookSvc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		return nil, err
	}
	existing, err := hookSvc.ListHooks(targets)
	if err != nil {
		return nil, err
	}
	a.remoteHooksOps().EnrichHookSummaries(existing)
	existingByLogical := make(map[string]*hookapp.HookSummary, len(existing))
	existingByID := make(map[string]*hookapp.HookSummary, len(existing))
	for _, h := range existing {
		if h.LogicalKey != "" {
			existingByLogical[h.LogicalKey] = h
		}
		existingByID[h.ID] = h
	}

	scanner := hookdiscovery.NewRepoScanner()
	maxDepth := a.repoScanMaxDepth()
	entries := make([]StarHookEntry, 0)
	for _, repo := range repos {
		candidates, scanErr := scanner.ScanRepo(repo.LocalDir, repo.Source, repo.URL, maxDepth)
		if scanErr != nil {
			return nil, scanErr
		}
		for _, cand := range candidates {
			matched := existingByLogical[cand.LogicalKey]
			if matched == nil {
				matched = existingByID[cand.Hook.ID]
			}
			imported := matched != nil
			var pushedAgents []string
			if matched != nil {
				pushedAgents = append([]string(nil), matched.PushedAgents...)
			}
			entries = append(entries, StarHookEntry{
				ID:           cand.CandidateID,
				HookID:       cand.Hook.ID,
				Name:         cand.Hook.Name,
				Description:  cand.Hook.Description,
				Category:     cand.Hook.Category,
				Event:        string(cand.Hook.Event),
				HandlerType:  string(cand.Hook.Handler.Type),
				Command:      cand.Hook.Handler.Command,
				URL:          cand.Hook.Handler.URL,
				ScriptCount:  len(cand.Scripts),
				Path:         cand.FilePath,
				SubPath:      cand.SubPath,
				RepoURL:      repo.URL,
				RepoName:     repo.Name,
				Source:       repo.Source,
				LogicalKey:   cand.LogicalKey,
				Imported:     imported,
				PushedAgents: pushedAgents,
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		ni := strings.ToLower(entries[i].Name)
		nj := strings.ToLower(entries[j].Name)
		if ni != nj {
			return ni < nj
		}
		if entries[i].RepoName != entries[j].RepoName {
			return entries[i].RepoName < entries[j].RepoName
		}
		return entries[i].ID < entries[j].ID
	})
	return entries, nil
}

func (a *App) ImportStarHooks(items []ImportStarHookItem, overwrite bool) (*hookapp.AdoptResult, error) {
	a.logInfof("import star hooks started: count=%d overwrite=%t", len(items), overwrite)
	if len(items) == 0 {
		return &hookapp.AdoptResult{}, nil
	}
	repos, err := a.newSkillsourceService().ListStarReposByKind(sourcedomain.StarRepoKindHook)
	if err != nil {
		a.logErrorf("import star hooks failed: %v", err)
		return nil, err
	}
	hookSvc, _, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("import star hooks failed: %v", err)
		return nil, err
	}

	wantedByRepo := make(map[string]map[string]struct{})
	repoOrder := make([]string, 0)
	for _, item := range items {
		rURL := strings.TrimSpace(item.RepoURL)
		cid := strings.TrimSpace(item.CandidateID)
		if rURL == "" || cid == "" {
			continue
		}
		if _, exists := wantedByRepo[rURL]; !exists {
			wantedByRepo[rURL] = make(map[string]struct{})
			repoOrder = append(repoOrder, rURL)
		}
		wantedByRepo[rURL][cid] = struct{}{}
	}

	scanner := hookdiscovery.NewRepoScanner()
	maxDepth := a.repoScanMaxDepth()
	res := &hookapp.AdoptResult{}
	for _, repoURL := range repoOrder {
		var matched *sourcedomain.StarRepo
		for i := range repos {
			if platformgit.SameRepo(repos[i].URL, repoURL) {
				matched = &repos[i]
				break
			}
		}
		if matched == nil {
			err := fmt.Errorf("starred hook repo not found: %s", repoURL)
			a.logErrorf("import star hooks failed: repo=%s err=%v", repoURL, err)
			return nil, err
		}
		candidates, scanErr := scanner.ScanRepo(matched.LocalDir, matched.Source, matched.URL, maxDepth)
		if scanErr != nil {
			a.logErrorf("import star hooks failed: repo=%s err=%v", repoURL, scanErr)
			return nil, scanErr
		}
		wanted := wantedByRepo[repoURL]
		found := make(map[string]bool, len(wanted))
		for _, cand := range candidates {
			if _, ok := wanted[cand.CandidateID]; !ok {
				continue
			}
			found[cand.CandidateID] = true
			saved, impErr := hookSvc.ImportHookBundle(cand.Hook, cand.Scripts, overwrite)
			if impErr != nil {
				if !overwrite && errors.Is(impErr, hookdomain.ErrHookExists) {
					res.Skipped++
					continue
				}
				a.logErrorf("import star hook failed: repo=%s candidate=%s err=%v", repoURL, cand.CandidateID, impErr)
				return res, impErr
			}
			res.Imported++
			res.HookIDs = append(res.HookIDs, saved.ID)
		}
		for cid := range wanted {
			if !found[cid] {
				msg := fmt.Sprintf("starred hook candidate %q in %s was not found after rescan (stale list); refresh and retry", cid, repoURL)
				res.Errors = append(res.Errors, msg)
				a.logErrorf("import star hook failed: %s", msg)
			}
		}
	}
	if len(res.Errors) > 0 && res.Imported == 0 && res.Skipped == 0 {
		return res, errors.New(strings.Join(res.Errors, "; "))
	}
	if res.Imported > 0 {
		a.scheduleAutoBackup()
	}
	a.logInfof("import star hooks completed: imported=%d skipped=%d", res.Imported, res.Skipped)
	return res, nil
}

func cloneStarStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
