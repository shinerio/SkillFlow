package main

import (
	"fmt"
	"os"
	"path/filepath"

	subagentcatalogapp "github.com/shinerio/skillflow/core/subagentcatalog/app"
	subagentdomain "github.com/shinerio/skillflow/core/subagentcatalog/domain"
	subagentrepo "github.com/shinerio/skillflow/core/subagentcatalog/infra/repository"
)

type SubagentInstallTarget struct {
	AgentName string `json:"agentName"`
	Dir       string `json:"dir"`
	DirExists bool   `json:"dirExists"`
}

func (a *App) subagentService() (*subagentcatalogapp.Service, string, error) {
	cfg, err := a.config.Load()
	if err != nil {
		return nil, "", err
	}
	root := filepath.Join(a.newBackupService().BackupRootDir(a.backupProfile(cfg)), "subagents")
	service := subagentcatalogapp.NewServiceWithGit(subagentrepo.NewFilesystemStorage(root), newSubagentDirScanner(), subagentGitSource{})
	return service, root, nil
}

// resolveSubagentInstallTargets reads the agent profiles from config and
// resolves them into concrete install targets. When no AgentsDir is configured
// for a built-in agent, the default directory is used as a fallback. When the
// config has no supported markdown-agent profiles at all, all built-in default
// targets are returned so the feature still works out of the box.
func (a *App) resolveSubagentInstallTargets(agentNames []string) ([]subagentdomain.InstallTarget, error) {
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	configs := make([]subagentdomain.InstallTargetConfig, 0, len(cfg.Agents))
	for _, profile := range cfg.Agents {
		configs = append(configs, subagentdomain.InstallTargetConfig{
			AgentName: profile.Name,
			AgentsDir: profile.AgentsDir,
			Enabled:   profile.Enabled,
		})
	}
	targets := subagentdomain.ResolveInstallTargets(configs, agentNames)
	if len(targets) == 0 && len(agentNames) == 0 {
		targets = subagentdomain.DefaultInstallTargets()
	}
	return targets, nil
}

func (a *App) ListSubagents() ([]*subagentdomain.Subagent, error) {
	service, _, err := a.subagentService()
	if err != nil {
		return nil, err
	}
	return service.ListSubagents()
}

func (a *App) ListSubagentCategories() ([]string, error) {
	service, _, err := a.subagentService()
	if err != nil {
		return nil, err
	}
	categories, err := service.ListCategories()
	if err != nil {
		return nil, err
	}
	hasDefault := false
	for _, category := range categories {
		if category == subagentdomain.DefaultCategoryName {
			hasDefault = true
			break
		}
	}
	if !hasDefault {
		categories = append([]string{subagentdomain.DefaultCategoryName}, categories...)
	}
	return categories, nil
}

func (a *App) GetSubagent(name string) (*subagentdomain.Subagent, error) {
	service, _, err := a.subagentService()
	if err != nil {
		return nil, err
	}
	return service.GetSubagent(name)
}

func (a *App) ReadSubagentFile(name string) (string, error) {
	service, _, err := a.subagentService()
	if err != nil {
		return "", err
	}
	item, err := service.GetSubagent(name)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(item.FilePath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (a *App) ImportSubagentsFromDir(dir, source string) (int, error) {
	service, root, err := a.subagentService()
	if err != nil {
		a.logErrorf("subagent import failed: load storage failed: %v", err)
		return 0, err
	}
	a.logInfof("subagent import started: dir=%s source=%s root=%s", dir, source, root)
	count, err := service.ImportFromDir(dir, source, "", subagentcatalogapp.DefaultImportScanDepth)
	if err != nil {
		a.logErrorf("subagent import failed: dir=%s root=%s err=%v", dir, root, err)
		return 0, err
	}
	a.logInfof("subagent import completed: dir=%s count=%d", dir, count)
	a.scheduleAutoBackup()
	return count, nil
}

func (a *App) DeleteSubagent(name string) error {
	service, root, err := a.subagentService()
	if err != nil {
		a.logErrorf("subagent delete failed: name=%s load storage failed: %v", name, err)
		return err
	}
	a.logInfof("subagent delete started: name=%s root=%s", name, root)
	if err := service.DeleteSubagent(name); err != nil {
		a.logErrorf("subagent delete failed: name=%s root=%s err=%v", name, root, err)
		return err
	}
	a.logInfof("subagent delete completed: name=%s", name)
	a.scheduleAutoBackup()
	return nil
}

func (a *App) ListSubagentInstallTargets() ([]SubagentInstallTarget, error) {
	targets, err := a.resolveSubagentInstallTargets(nil)
	if err != nil {
		return nil, err
	}
	result := make([]SubagentInstallTarget, 0, len(targets))
	for _, target := range targets {
		info, err := os.Stat(target.Dir)
		result = append(result, SubagentInstallTarget{
			AgentName: target.AgentName,
			Dir:       target.Dir,
			DirExists: err == nil && info.IsDir(),
		})
	}
	return result, nil
}

func (a *App) InstallSubagentsToAgents(names []string, agentNames []string) (int, error) {
	service, _, err := a.subagentService()
	if err != nil {
		a.logErrorf("subagent install failed: load storage failed: %v", err)
		return 0, err
	}
	targets, err := a.resolveSubagentInstallTargets(agentNames)
	if err != nil {
		a.logErrorf("subagent install failed: resolve targets failed: %v", err)
		return 0, err
	}
	a.logInfof("subagent install started: names=%d agents=%v", len(names), agentNames)
	count, err := service.InstallSubagents(names, targets)
	if err != nil {
		a.logErrorf("subagent install failed: names=%d agents=%v err=%v", len(names), agentNames, err)
		return 0, err
	}
	a.logInfof("subagent install completed: names=%d agents=%v count=%d", len(names), agentNames, count)
	return count, nil
}

func (a *App) UninstallSubagentsFromAgents(names []string, agentNames []string) error {
	service, _, err := a.subagentService()
	if err != nil {
		a.logErrorf("subagent uninstall failed: load storage failed: %v", err)
		return err
	}
	targets, err := a.resolveSubagentInstallTargets(agentNames)
	if err != nil {
		a.logErrorf("subagent uninstall failed: resolve targets failed: %v", err)
		return err
	}
	a.logInfof("subagent uninstall started: names=%d agents=%v", len(names), agentNames)
	if err := service.UninstallSubagents(names, targets); err != nil {
		a.logErrorf("subagent uninstall failed: names=%d agents=%v err=%v", len(names), agentNames, err)
		return err
	}
	a.logInfof("subagent uninstall completed: names=%d agents=%v", len(names), agentNames)
	return nil
}

func (a *App) GetSubagentInstallStatus() (map[string][]string, error) {
	service, _, err := a.subagentService()
	if err != nil {
		return nil, err
	}
	targets, err := a.resolveSubagentInstallTargets(nil)
	if err != nil {
		return nil, err
	}
	return service.InstallStatus(targets)
}

func (a *App) SubagentRootDir() (string, error) {
	_, root, err := a.subagentService()
	if err != nil {
		return "", err
	}
	return root, nil
}

// resolveSubagentSourceLang returns the effective built-in source language for
// the given UI language: an explicit config value wins, otherwise the UI
// language is used. Falls back to English on config errors.
func (a *App) resolveSubagentSourceLang(uiLang string) string {
	cfg, err := a.config.Load()
	if err != nil {
		return subagentdomain.ResolveBuiltinSourceLang("", uiLang)
	}
	return subagentdomain.ResolveBuiltinSourceLang(cfg.SubagentSourceLang, uiLang)
}

// SyncBuiltinSubagentRepo clones or fetches the built-in agency-agents
// repository for the effective source language and imports every discovered
// agent markdown file, overwriting cards whose content changed. uiLang is the
// active UI language used to resolve the effective source when the user has
// not pinned a language.
func (a *App) SyncBuiltinSubagentRepo(uiLang string) (*subagentcatalogapp.SyncResult, error) {
	service, _, err := a.subagentService()
	if err != nil {
		return nil, err
	}
	lang := a.resolveSubagentSourceLang(uiLang)
	result, err := service.SyncBuiltinRepo(a.cloneContext(), a.repoCacheDir(), a.gitProxyURL(), lang)
	if err != nil {
		a.logErrorf("subagent builtin sync failed: lang=%s err=%v", lang, err)
		if result != nil && result.SyncError != "" {
			return result, err
		}
		return nil, err
	}
	a.logInfof("subagent builtin sync completed: lang=%s added=%d updated=%d unchanged=%d total=%d", lang, result.Added, result.Updated, result.Unchanged, result.Total)
	a.scheduleAutoBackup()
	return result, nil
}

// GetBuiltinSubagentRepoStatus reports the current cache and library state
// for the effective built-in agent repo without triggering a fetch.
func (a *App) GetBuiltinSubagentRepoStatus(uiLang string) (*subagentcatalogapp.BuiltinRepoStatus, error) {
	service, _, err := a.subagentService()
	if err != nil {
		return nil, err
	}
	lang := a.resolveSubagentSourceLang(uiLang)
	return service.GetBuiltinRepoStatus(a.repoCacheDir(), lang)
}

// SubagentSourceInfo describes the current built-in source language selection.
type SubagentSourceInfo struct {
	ConfigLang    string `json:"configLang"`    // "" (auto) | "en" | "zh"
	EffectiveLang string `json:"effectiveLang"` // "en" | "zh"
	RepoURL       string `json:"repoUrl"`
	RepoName      string `json:"repoName"`
}

// GetSubagentSourceInfo returns the persisted built-in source language and the
// effective one after resolving "auto" against the given UI language.
func (a *App) GetSubagentSourceInfo(uiLang string) (*SubagentSourceInfo, error) {
	configLang := ""
	if cfg, err := a.config.Load(); err == nil {
		configLang = cfg.SubagentSourceLang
	}
	effective := subagentdomain.ResolveBuiltinSourceLang(configLang, uiLang)
	repo := subagentdomain.BuiltinRepoByLang(effective)
	return &SubagentSourceInfo{
		ConfigLang:    configLang,
		EffectiveLang: effective,
		RepoURL:       repo.URL,
		RepoName:      repo.Name,
	}, nil
}

// SwitchBuiltinSubagentSource pins the built-in source language to lang ("en"
// or "zh"; "" means auto/follow UI language), removes cards imported from the
// other language's built-in repo, and syncs the newly selected source. Returns
// the sync outcome. The config change is persisted and therefore covered by
// cloud backup.
func (a *App) SwitchBuiltinSubagentSource(lang, uiLang string) (*subagentcatalogapp.SyncResult, error) {
	if lang != "" && lang != subagentdomain.BuiltinAgentSourceLangEN && lang != subagentdomain.BuiltinAgentSourceLangZH {
		return nil, fmt.Errorf("invalid subagent source language %q", lang)
	}
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	if cfg.SubagentSourceLang != lang {
		cfg.SubagentSourceLang = lang
		if err := a.config.Save(cfg); err != nil {
			return nil, err
		}
	}
	effective := subagentdomain.ResolveBuiltinSourceLang(lang, uiLang)
	service, _, err := a.subagentService()
	if err != nil {
		return nil, err
	}
	result, err := service.SwitchBuiltinRepoSource(a.cloneContext(), a.repoCacheDir(), a.gitProxyURL(), effective)
	if err != nil {
		a.logErrorf("subagent source switch failed: lang=%s effective=%s err=%v", lang, effective, err)
		if result != nil && result.SyncError != "" {
			return result, err
		}
		return nil, err
	}
	a.logInfof("subagent source switch completed: lang=%s effective=%s added=%d updated=%d total=%d", lang, effective, result.Added, result.Updated, result.Total)
	a.scheduleAutoBackup()
	return result, nil
}
