package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	agentapp "github.com/shinerio/skillflow/core/agentintegration/app"
	"github.com/shinerio/skillflow/core/orchestration"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
	subagentcatalogapp "github.com/shinerio/skillflow/core/subagentcatalog/app"
	subagentdomain "github.com/shinerio/skillflow/core/subagentcatalog/domain"
	subagentrepo "github.com/shinerio/skillflow/core/subagentcatalog/infra/repository"
)

type SubagentInstallTarget struct {
	AgentName   string `json:"agentName"`
	DisplayName string `json:"displayName,omitempty"`
	AgentKind   string `json:"agentKind,omitempty"`
	HostID      string `json:"hostId,omitempty"`
	HostName    string `json:"hostName,omitempty"`
	IsLocal     bool   `json:"isLocal"`
	HostState   string `json:"hostState,omitempty"`
	Dir         string `json:"dir"`
	DirExists   bool   `json:"dirExists"`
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
			AgentName:   target.AgentName,
			DisplayName: target.AgentName,
			AgentKind:   target.AgentName,
			HostID:      targetkey.LocalHostID,
			IsLocal:     true,
			HostState:   string(remotehostdomain.StateConnected),
			Dir:         target.Dir,
			DirExists:   err == nil && info.IsDir(),
		})
	}
	for _, rt := range orchestration.NewRemoteSubagentOps(a.ensureRemoteHosts()).ListInstallTargets() {
		result = append(result, SubagentInstallTarget{
			AgentName:   rt.AgentName,
			DisplayName: rt.DisplayName,
			AgentKind:   rt.AgentKind,
			HostID:      rt.HostID,
			HostName:    rt.HostName,
			IsLocal:     false,
			HostState:   rt.HostState,
			Dir:         rt.Dir,
			DirExists:   rt.DirExists,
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
	localKeys, remoteKeys := splitTargetKeys(agentNames)
	a.logInfof("subagent install started: names=%d local=%d remote=%d", len(names), len(localKeys), len(remoteKeys))
	total := 0
	if len(localKeys) > 0 {
		targets, tErr := a.resolveSubagentInstallTargets(localKeys)
		if tErr != nil {
			a.logErrorf("subagent install failed: resolve targets failed: %v", tErr)
			return 0, tErr
		}
		count, lErr := service.InstallSubagents(names, targets)
		if lErr != nil {
			a.logErrorf("subagent install failed: names=%d agents=%v err=%v", len(names), localKeys, lErr)
			return 0, lErr
		}
		total += count
	}
	if len(remoteKeys) > 0 {
		ctx, cancel := a.remoteOpContext(45 * time.Second)
		defer cancel()
		rCount, rErr := orchestration.NewRemoteSubagentOps(a.ensureRemoteHosts()).InstallSubagents(ctx, service, names, remoteKeys)
		if rErr != nil {
			a.logErrorf("subagent remote install failed: names=%d targets=%v err=%v", len(names), remoteKeys, rErr)
			return total, rErr
		}
		total += rCount
	}
	a.logInfof("subagent install completed: names=%d count=%d", len(names), total)
	return total, nil
}

func (a *App) UninstallSubagentsFromAgents(names []string, agentNames []string) error {
	service, _, err := a.subagentService()
	if err != nil {
		a.logErrorf("subagent uninstall failed: load storage failed: %v", err)
		return err
	}
	localKeys, remoteKeys := splitTargetKeys(agentNames)
	a.logInfof("subagent uninstall started: names=%d local=%d remote=%d", len(names), len(localKeys), len(remoteKeys))
	if len(localKeys) > 0 {
		targets, tErr := a.resolveSubagentInstallTargets(localKeys)
		if tErr != nil {
			a.logErrorf("subagent uninstall failed: resolve targets failed: %v", tErr)
			return tErr
		}
		if err := service.UninstallSubagents(names, targets); err != nil {
			a.logErrorf("subagent uninstall failed: names=%d agents=%v err=%v", len(names), localKeys, err)
			return err
		}
	}
	if len(remoteKeys) > 0 {
		ctx, cancel := a.remoteOpContext(45 * time.Second)
		defer cancel()
		if err := orchestration.NewRemoteSubagentOps(a.ensureRemoteHosts()).UninstallSubagents(ctx, names, remoteKeys); err != nil {
			a.logErrorf("subagent remote uninstall failed: names=%d targets=%v err=%v", len(names), remoteKeys, err)
			return err
		}
	}
	a.logInfof("subagent uninstall completed: names=%d", len(names))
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
	status, err := service.InstallStatus(targets)
	if err != nil {
		return nil, err
	}
	if status == nil {
		status = map[string][]string{}
	}
	orchestration.NewRemoteSubagentOps(a.ensureRemoteHosts()).CollectInstallStatus(status)
	return status, nil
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

func (a *App) GetAgentSubagentsPreview(agentName string) (*subagentcatalogapp.AgentSubagentsPreview, error) {
	trimmed := strings.TrimSpace(agentName)
	a.logInfof("agent subagents preview load started: agent=%s", trimmed)
	service, _, err := a.subagentService()
	if err != nil {
		a.logErrorf("agent subagents preview load failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	if ref := targetkey.Parse(trimmed); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(25 * time.Second)
		defer cancel()
		preview, rErr := orchestration.NewRemoteSubagentOps(a.ensureRemoteHosts()).GetAgentPreview(ctx, service, ref.Key())
		if rErr != nil {
			a.logErrorf("agent subagents preview load failed: agent=%s err=%v", trimmed, rErr)
			return nil, rErr
		}
		a.logInfof("agent subagents preview load completed: agent=%s dirExists=%t subagents=%d", trimmed, preview.DirExists, len(preview.Subagents))
		return preview, nil
	}
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("agent subagents preview load failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	profile, ok := agentapp.FindProfile(cfg.Agents, trimmed)
	if !ok {
		err := fmt.Errorf("agent %s not found", trimmed)
		a.logErrorf("agent subagents preview load failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	preview, err := service.GetAgentPreview(profile.Name, profile.AgentsDir)
	if err != nil {
		a.logErrorf("agent subagents preview load failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	a.logInfof("agent subagents preview load completed: agent=%s dirExists=%t subagents=%d", trimmed, preview.DirExists, len(preview.Subagents))
	return preview, nil
}

func (a *App) RemoveAgentSubagent(agentName, filePath string) error {
	trimmedAgent := strings.TrimSpace(agentName)
	trimmedPath := strings.TrimSpace(filePath)
	a.logInfof("remove agent subagent started: agent=%s path=%s", trimmedAgent, trimmedPath)
	if ref := targetkey.Parse(trimmedAgent); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(25 * time.Second)
		defer cancel()
		if err := orchestration.NewRemoteSubagentOps(a.ensureRemoteHosts()).RemoveAgentSubagent(ctx, ref.Key(), trimmedPath); err != nil {
			a.logErrorf("remove agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, err)
			return err
		}
		a.logInfof("remove agent subagent completed: agent=%s path=%s", trimmedAgent, trimmedPath)
		return nil
	}
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("remove agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, err)
		return err
	}
	profile, ok := agentapp.FindProfile(cfg.Agents, trimmedAgent)
	if !ok {
		err := fmt.Errorf("agent %s not found", trimmedAgent)
		a.logErrorf("remove agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, err)
		return err
	}
	service, _, err := a.subagentService()
	if err != nil {
		a.logErrorf("remove agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, err)
		return err
	}
	if err := service.RemoveAgentSubagent(profile.AgentsDir, trimmedPath); err != nil {
		a.logErrorf("remove agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, err)
		return err
	}
	a.logInfof("remove agent subagent completed: agent=%s path=%s", trimmedAgent, trimmedPath)
	return nil
}

func (a *App) ImportAgentSubagent(agentName, filePath string) (string, error) {
	trimmedAgent := strings.TrimSpace(agentName)
	trimmedPath := strings.TrimSpace(filePath)
	a.logInfof("import agent subagent started: agent=%s path=%s", trimmedAgent, trimmedPath)
	service, _, err := a.subagentService()
	if err != nil {
		a.logErrorf("import agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, err)
		return "", err
	}
	if ref := targetkey.Parse(trimmedAgent); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(25 * time.Second)
		defer cancel()
		name, rErr := orchestration.NewRemoteSubagentOps(a.ensureRemoteHosts()).ImportAgentSubagent(ctx, service, ref.Key(), trimmedPath)
		if rErr != nil {
			a.logErrorf("import agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, rErr)
			return "", rErr
		}
		a.logInfof("import agent subagent completed: agent=%s name=%s", trimmedAgent, name)
		a.scheduleAutoBackup()
		return name, nil
	}
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("import agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, err)
		return "", err
	}
	profile, ok := agentapp.FindProfile(cfg.Agents, trimmedAgent)
	if !ok {
		err := fmt.Errorf("agent %s not found", trimmedAgent)
		a.logErrorf("import agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, err)
		return "", err
	}
	name, err := service.ImportAgentSubagent(profile.AgentsDir, trimmedPath, profile.Name)
	if err != nil {
		a.logErrorf("import agent subagent failed: agent=%s path=%s err=%v", trimmedAgent, trimmedPath, err)
		return "", err
	}
	a.logInfof("import agent subagent completed: agent=%s name=%s", trimmedAgent, name)
	a.scheduleAutoBackup()
	return name, nil
}
