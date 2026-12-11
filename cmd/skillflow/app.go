package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	agentapp "github.com/shinerio/skillflow/core/agentintegration/app"
	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	backupdomain "github.com/shinerio/skillflow/core/backup/domain"
	"github.com/shinerio/skillflow/core/config"
	memorycatalogapp "github.com/shinerio/skillflow/core/memorycatalog/app"
	"github.com/shinerio/skillflow/core/orchestration"
	"github.com/shinerio/skillflow/core/platform/appdata"
	daemonruntime "github.com/shinerio/skillflow/core/platform/daemon"
	"github.com/shinerio/skillflow/core/platform/eventbus"
	platformgit "github.com/shinerio/skillflow/core/platform/git"
	"github.com/shinerio/skillflow/core/platform/logging"
	"github.com/shinerio/skillflow/core/platform/upgrade"
	readmodelskills "github.com/shinerio/skillflow/core/readmodel/skills"
	"github.com/shinerio/skillflow/core/readmodel/viewstate"
	skillcatalogapp "github.com/shinerio/skillflow/core/skillcatalog/app"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
	skillrepo "github.com/shinerio/skillflow/core/skillcatalog/infra/repository"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
	sourcerepo "github.com/shinerio/skillflow/core/skillsource/infra/repository"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx                context.Context
	backendRuntime     *daemonruntime.Runtime
	hub                *eventbus.Hub
	sysLog             *logging.Logger
	storage            *skillcatalogapp.Service
	config             *config.Service
	starStorage        *sourcerepo.StarRepoStorage
	cacheDir           string
	viewCache          *viewstate.Manager
	promptImports      *promptImportSessionStore
	initialWindowState config.WindowState
	autostartFactory   func() (launchAtLoginController, error)
	memoryService      *memorycatalogapp.MemoryService
	memoryPushService  *memorycatalogapp.PushService

	// Git sync state
	gitConflictMu      sync.Mutex
	gitConflictPending bool

	backupResultMu       sync.RWMutex
	lastBackupResult     []backupdomain.RemoteFile
	lastBackupAt         time.Time
	windowVisibilityMu   sync.Mutex
	windowVisibilityInit bool
	windowVisible        bool
	uiQuitMu             sync.Mutex
	uiQuitRequested      bool
	uiControlMu          sync.Mutex
	uiControlServer      *loopbackControlServer
}

const defaultCategoryName = "Default"
const proxyResponseHeaderTimeout = 10 * time.Second

var builtinStarredRepoURLs = []string{
	"https://github.com/anthropics/skills.git",
	"https://github.com/ComposioHQ/awesome-claude-skills.git",
	"https://github.com/affaan-m/everything-claude-code.git",
}

var appDataDirFunc = config.AppDataDir

var runStartupUpgrade = upgrade.Run

var cloneOrUpdateRepo = platformgit.CloneOrUpdate

var loadStartupConfig = func(dataDir string) (*config.Service, config.AppConfig, error) {
	svc := config.NewService(dataDir)
	cfg, err := svc.Load()
	return svc, cfg, err
}

var newDaemonRuntimeFn = daemonruntime.NewRuntime
var newDaemonAppFn = NewApp
var startAppAutoSyncTimerFn = func(app *App, intervalMinutes int) {
	app.startAutoSyncTimer(intervalMinutes)
}
var startAppSkillUpdateTimerFn = func(app *App) {
	app.startSkillUpdateTimer()
}
var startAppBackgroundTasksFn = func(app *App) {
	app.startBackgroundStartupTasks()
}
var runtimeQuitFn = runtime.Quit

func normalizeCategoryName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || strings.EqualFold(trimmed, defaultCategoryName) {
		return defaultCategoryName
	}
	return trimmed
}

func NewApp() *App {
	return &App{
		hub:           eventbus.NewHub(),
		promptImports: newPromptImportSessionStore(),
	}
}

func (a *App) dataDir() string {
	if a != nil && a.config != nil {
		return a.config.DataDir()
	}
	return appDataDirFunc()
}

func (a *App) repoCacheDir() string {
	dataDir := a.dataDir()
	if a == nil || a.config == nil {
		return appdata.RepoCacheDir(dataDir)
	}
	repoCacheDir := strings.TrimSpace(a.config.LoadLocalRuntimeConfig().RepoCacheDir)
	if repoCacheDir == "" {
		return appdata.RepoCacheDir(dataDir)
	}
	return repoCacheDir
}

func (a *App) rebuildPathBoundServices(repoCacheDir string) {
	dataDir := a.dataDir()
	a.storage = skillcatalogapp.NewService(skillrepo.NewFilesystemStorage(appdata.SkillsDir(dataDir)))
	a.starStorage = sourcerepo.NewStarRepoStorageWithBuiltinsAndCacheDir(
		filepath.Join(dataDir, "star_repos.json"),
		builtinStarredRepoURLs,
		repoCacheDir,
	)
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	dataDir := appDataDirFunc()
	if activeProcessRole == processRoleUI {
		a.startupUILightweight(dataDir)
		return
	}
	if ctx != nil {
		runtime.LogInfof(ctx, "daemon runtime initialization started: dataDir=%s", dataDir)
	}

	rt, err := newDaemonRuntimeFn(dataDir, daemonruntime.Dependencies{
		RunUpgrade:          runStartupUpgrade,
		LoadConfig:          loadStartupConfig,
		NewLogger:           logging.New,
		SyncLaunchAtLogin:   a.syncLaunchAtLogin,
		RegisterAdapters:    registerAdapters,
		RegisterProviders:   registerProviders,
		BuiltinStarredRepos: builtinStarredRepoURLs,
	})
	if err != nil {
		if ctx != nil {
			runtime.LogErrorf(ctx, "daemon runtime initialization failed: dataDir=%s err=%v", dataDir, err)
		}
		return
	}
	a.applyRuntime(rt)
	if ctx != nil {
		runtime.LogInfof(ctx, "daemon runtime initialization completed: dataDir=%s", dataDir)
	}
	if rt.ConfigLoadErr != nil {
		a.logErrorf("load config failed: %v", rt.ConfigLoadErr)
	}
	if rt.LoggerInitErr != nil && ctx != nil {
		runtime.LogErrorf(ctx, "logger init failed: %v", rt.LoggerInitErr)
	}
	a.logInfof("application startup, version=%s, dataDir=%s", Version, dataDir)
	if rt.LaunchAtLoginErr != nil {
		a.logErrorf("application startup launch-at-login reconcile failed: %v", rt.LaunchAtLoginErr)
	}
	if ctx != nil {
		go forwardEvents(ctx, a.hub)
	}
	a.logDebugf("startup background tasks deferred until ui ready")
	if activeProcessRole != processRoleUI {
		startAppAutoSyncTimerFn(a, rt.ConfigSnapshot.Cloud.SyncIntervalMinutes)
		startAppSkillUpdateTimerFn(a)
	}
}

func (a *App) applyRuntime(rt *daemonruntime.Runtime) {
	if rt == nil {
		return
	}
	a.backendRuntime = rt
	a.hub = rt.Hub
	a.sysLog = rt.Logger
	a.config = rt.ConfigService
	a.storage = rt.Storage
	a.starStorage = rt.StarStorage
	a.cacheDir = rt.CacheDir
	a.viewCache = rt.ViewCache
	a.memoryService = rt.MemoryService
	a.memoryPushService = rt.MemoryPushService
}

// proxyHTTPClient builds an *http.Client configured according to the saved proxy settings.
// It preserves Go's default transport behavior and bounds header waits so proxy/network
// stalls do not hang forever.
func (a *App) proxyHTTPClient() *http.Client {
	if a.config == nil {
		return proxyHTTPClientWithConfig(config.ProxyConfig{Mode: config.ProxyModeSystem})
	}

	cfg, err := a.config.Load()
	if err != nil {
		return proxyHTTPClientWithConfig(config.ProxyConfig{Mode: config.ProxyModeSystem})
	}
	return proxyHTTPClientWithConfig(cfg.Proxy)
}

func (a *App) domReady(ctx context.Context) {
	a.fitInitialWindowToScreen(ctx)
	a.setupTrayForUI(ctx)
	a.startUIControlServer()
	a.startBackgroundStartupTasks()
}

func (a *App) startBackgroundStartupTasks() {
	if a.backendRuntime == nil || activeProcessRole == processRoleUI {
		return
	}
	tasks := a.startupBackgroundTaskPlan()
	a.logDebugf("startup background tasks scheduled, count=%d", len(tasks))
	a.backendRuntime.ScheduleStartupTasks(tasks, func(task daemonruntime.StartupTask) {
		time.AfterFunc(task.Delay, func() {
			a.logDebugf("startup background task started: task=%s delay=%s", task.Name, task.Delay)
			task.Run()
		})
	})
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.uiQuitInProgress() {
		return false
	}
	a.persistCurrentWindowSize(ctx)
	a.publishWindowVisibilityChanged(false)
	a.logInfof("application quit started")
	if a.shouldQuitUIProcessOnClose() && a.beginUIQuit() {
		a.requestRuntimeQuit(ctx)
		return true
	}
	return false
}

func (a *App) shutdown(_ context.Context) {
	a.stopUIControlServer()
	a.teardownTrayForUI()
	a.logInfof("application shutdown completed")
}

func (a *App) showMainWindow() {
	a.logInfof("main window show started")
	if err := showMainWindowNative(a.ctx); err != nil {
		a.logErrorf("main window show failed: %v", err)
		return
	}
	a.publishWindowVisibilityChanged(true)
	a.logInfof("main window show completed")
}

func (a *App) hideMainWindow() {
	if goruntime.GOOS != "darwin" {
		a.logInfof("main window hide started")
	}
	if err := hideMainWindowNative(a.ctx); err != nil {
		a.logErrorf("main window hide failed: %v", err)
		return
	}
	a.publishWindowVisibilityChanged(false)
	if goruntime.GOOS != "darwin" {
		a.logInfof("main window hide completed")
	}
}

func (a *App) quitApp() {
	if a.shouldQuitUIProcessOnClose() {
		a.beginUIQuit()
	}
	a.requestRuntimeQuit(a.ctx)
}

func (a *App) shouldQuitUIProcessOnClose() bool {
	return goruntime.GOOS == "darwin" && activeProcessRole == processRoleUI && helperBootstrapEnabled()
}

func (a *App) beginUIQuit() bool {
	if a == nil {
		return false
	}
	a.uiQuitMu.Lock()
	defer a.uiQuitMu.Unlock()
	if a.uiQuitRequested {
		return false
	}
	a.uiQuitRequested = true
	return true
}

func (a *App) uiQuitInProgress() bool {
	if a == nil {
		return false
	}
	a.uiQuitMu.Lock()
	defer a.uiQuitMu.Unlock()
	return a.uiQuitRequested
}

func (a *App) requestRuntimeQuit(ctx context.Context) {
	quitCtx := ctx
	if quitCtx == nil {
		quitCtx = a.ctx
	}
	runtimeQuitFn(quitCtx)
}

// autoBackup triggers cloud backup after any mutating operation if cloud is enabled.
func (a *App) autoBackup() {
	cfg, ok := a.loadAutoBackupConfig()
	if !ok {
		return
	}
	a.autoBackupWithConfig(cfg)
}

func (a *App) loadAutoBackupConfig() (config.AppConfig, bool) {
	if a.config == nil {
		return config.AppConfig{}, false
	}
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("auto backup skipped: load config failed: %v", err)
		return config.AppConfig{}, false
	}
	if !cfg.Cloud.Enabled || cfg.Cloud.Provider == "" {
		return config.AppConfig{}, false
	}
	return cfg, true
}

func (a *App) autoBackupWithConfig(cfg config.AppConfig) {
	a.logDebugf("auto backup triggered")
	_ = a.runBackupWithConfig(cfg)
}

func (a *App) scheduleAutoBackup() {
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("auto backup scheduling failed: load config failed: %v", err)
		return
	}
	if !cfg.Cloud.Enabled || strings.TrimSpace(cfg.Cloud.Provider) == "" {
		a.logDebugf("auto backup scheduling skipped: reason=cloud-disabled")
		return
	}
	go a.autoBackup()
}

func (a *App) runBackup() error {
	cfg, err := a.config.Load()
	if err != nil || !cfg.Cloud.Enabled || cfg.Cloud.Provider == "" {
		if err != nil {
			a.logErrorf("backup aborted: load config failed: %v", err)
		}
		return err
	}
	return a.runBackupWithConfig(cfg)
}

func (a *App) runBackupWithConfig(cfg config.AppConfig) error {
	a.logInfof("backup started (provider=%s)", cfg.Cloud.Provider)
	profile := a.backupProfile(cfg)
	isGit := profile.Provider == backupdomain.GitProviderName
	if isGit {
		a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncStarted})
	}
	a.hub.Publish(eventbus.Event{Type: eventbus.EventBackupStarted})
	result, err := a.newBackupService().RunBackup(a.ctx, profile,
		func(file string) {
			a.hub.Publish(eventbus.Event{
				Type:    eventbus.EventBackupProgress,
				Payload: eventbus.BackupProgressPayload{CurrentFile: file},
			})
		})
	if err != nil {
		a.logErrorf("backup failed: %v", err)
		var conflictErr *backupdomain.GitConflictError
		if isGit && errors.As(err, &conflictErr) {
			a.publishGitConflict(conflictErr)
		}
		if isGit {
			a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncFailed, Payload: err.Error()})
		}
		a.hub.Publish(eventbus.Event{Type: eventbus.EventBackupFailed, Payload: err.Error()})
		return err
	} else {
		a.recordBackupResult(result.Files, result.Snapshot)
		payload := eventbus.BackupCompletedPayload{Files: result.Files, CompletedAt: a.GetLastBackupCompletedAt()}
		a.logInfof("backup completed")
		if isGit {
			a.clearGitConflictPending()
			a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncCompleted, Payload: payload})
		}
		a.hub.Publish(eventbus.Event{Type: eventbus.EventBackupCompleted, Payload: payload})
		return nil
	}
}

func (a *App) publishGitConflict(conflictErr *backupdomain.GitConflictError) {
	a.gitConflictMu.Lock()
	a.gitConflictPending = true
	a.gitConflictMu.Unlock()
	a.hub.Publish(eventbus.Event{
		Type: eventbus.EventGitConflict,
		Payload: eventbus.GitConflictPayload{
			Message: conflictErr.Output,
			Files:   conflictErr.Files,
		},
	})
}

func (a *App) clearGitConflictPending() {
	a.gitConflictMu.Lock()
	a.gitConflictPending = false
	a.gitConflictMu.Unlock()
}

func (a *App) reloadStateFromDisk() {
	cfg, err := a.config.Load()
	if err != nil {
		return
	}
	a.rebuildPathBoundServices(cfg.RepoCacheDir)
	a.startAutoSyncTimer(cfg.Cloud.SyncIntervalMinutes)
	a.startSkillUpdateTimer()
}

// gitPullOnStartup pulls from the remote git repo at startup when the git provider is enabled.
func (a *App) gitPullOnStartup() {
	cfg, err := a.config.Load()
	if err != nil || !cfg.Cloud.Enabled || cfg.Cloud.Provider != backupdomain.GitProviderName {
		return
	}
	beforeRestore := a.captureCloudRestoreState()
	a.logInfof("startup git pull started")
	a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncStarted})
	result, err := a.newBackupService().RestoreBackup(a.ctx, a.backupProfile(cfg))
	if err != nil {
		a.logErrorf("startup git pull failed: %v", err)
		var conflictErr *backupdomain.GitConflictError
		if errors.As(err, &conflictErr) {
			a.publishGitConflict(conflictErr)
			a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncFailed, Payload: err.Error()})
		} else {
			a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncFailed, Payload: err.Error()})
		}
		return
	}
	a.recordBackupResult(result.Files, result.Snapshot)
	if err := a.handleRestoredCloudState(beforeRestore, "startup.git.pull"); err != nil {
		a.logErrorf("startup git pull failed: restore compensation failed: %v", err)
		a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncFailed, Payload: err.Error()})
		return
	}
	a.logInfof("startup git pull completed")
	a.clearGitConflictPending()
	a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncCompleted, Payload: eventbus.BackupCompletedPayload{Files: result.Files, CompletedAt: a.GetLastBackupCompletedAt()}})
}

// startAutoSyncTimer starts (or restarts) a periodic auto-backup ticker.
// intervalMinutes <= 0 disables the timer.
func (a *App) startAutoSyncTimer(intervalMinutes int) {
	if a.backendRuntime == nil {
		return
	}
	a.backendRuntime.StartAutoSyncTimer(intervalMinutes, a.autoBackup)
}

// skillUpdateInterval is the fixed polling cadence for forced skill updates
// (issue #104): startup and starred-repo refresh cover the main cases, the
// ticker catches upstream changes while the app stays open.
const skillUpdateInterval = 24 * time.Hour

// startSkillUpdateTimer starts (or restarts) the periodic forced-update ticker.
func (a *App) startSkillUpdateTimer() {
	if a.backendRuntime == nil {
		return
	}
	a.backendRuntime.StartSkillUpdateTimer(skillUpdateInterval, a.periodicSkillUpdate)
}

// GetGitConflictPending returns true when a git conflict from startup pull is waiting to be resolved.
func (a *App) GetGitConflictPending() bool {
	if shouldProxyAppMethodsToDaemon() {
		var pending bool
		if err := a.invokeDaemonService("GetGitConflictPending", nil, &pending); err == nil {
			return pending
		}
		return false
	}
	a.gitConflictMu.Lock()
	defer a.gitConflictMu.Unlock()
	return a.gitConflictPending
}

// ResolveGitConflict resolves a pending git merge conflict.
// useLocal=true  → keep local changes, force-push to remote.
// useLocal=false → discard local changes, reset to remote state.
func (a *App) ResolveGitConflict(useLocal bool) error {
	action := "use_remote"
	if useLocal {
		action = "use_local"
	}
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("git conflict resolution failed: strategy=%s load config failed: %v", action, err)
		return err
	}
	var beforeRestore cloudRestoreState
	if !useLocal {
		beforeRestore = a.captureCloudRestoreState()
	}
	backupDir := a.newBackupService().BackupRootDir(a.backupProfile(cfg))
	a.logInfof("git conflict resolution started: strategy=%s, backupDir=%s", action, backupDir)
	result, err := a.newBackupService().ResolveGitConflict(a.backupProfile(cfg), useLocal)
	if err != nil {
		a.logErrorf("git conflict resolution failed: strategy=%s, backupDir=%s, err=%v", action, backupDir, err)
		return err
	}
	a.gitConflictMu.Lock()
	a.gitConflictPending = false
	a.gitConflictMu.Unlock()
	a.recordBackupResult(result.Files, result.Snapshot)
	if !useLocal {
		if err := a.handleRestoredCloudState(beforeRestore, "git.conflict.use_remote"); err != nil {
			a.logErrorf("git conflict resolution failed: strategy=%s, backupDir=%s, restore compensation failed: %v", action, backupDir, err)
			return err
		}
	} else {
		a.reloadStateFromDisk()
	}
	a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncCompleted, Payload: eventbus.BackupCompletedPayload{Files: result.Files, CompletedAt: a.GetLastBackupCompletedAt()}})
	a.logInfof("git conflict resolution completed: strategy=%s, backupDir=%s", action, backupDir)
	return nil
}

func (a *App) recordBackupResult(files []backupdomain.RemoteFile, _ backupdomain.Snapshot) {
	a.setLastBackupResult(files)
}

func (a *App) setLastBackupResult(files []backupdomain.RemoteFile) {
	copied := make([]backupdomain.RemoteFile, len(files))
	copy(copied, files)

	a.backupResultMu.Lock()
	a.lastBackupResult = copied
	a.lastBackupAt = time.Now().UTC()
	a.backupResultMu.Unlock()
}

func (a *App) GetLastBackupChanges() []backupdomain.RemoteFile {
	a.backupResultMu.RLock()
	defer a.backupResultMu.RUnlock()

	copied := make([]backupdomain.RemoteFile, len(a.lastBackupResult))
	copy(copied, a.lastBackupResult)
	return copied
}

func (a *App) GetLastBackupCompletedAt() string {
	a.backupResultMu.RLock()
	defer a.backupResultMu.RUnlock()

	if a.lastBackupAt.IsZero() {
		return ""
	}
	return a.lastBackupAt.Format(time.RFC3339)
}

func (a *App) gitProxyURL() string {
	cfg, err := a.config.Load()
	if err != nil {
		return ""
	}
	if cfg.Proxy.Mode == config.ProxyModeManual {
		return cfg.Proxy.URL
	}
	return ""
}

// --- Skills ---

func (a *App) ListSkills() ([]InstalledSkillEntry, error) {
	if shouldProxyAppMethodsToDaemon() {
		var entries []InstalledSkillEntry
		if err := a.invokeDaemonService("ListSkills", nil, &entries); err != nil {
			return nil, err
		}
		return entries, nil
	}
	return measureOperation(a, "list_skills", func() ([]InstalledSkillEntry, error) {
		cfg, err := a.config.Load()
		if err != nil {
			return nil, err
		}
		fingerprint, err := a.installedSkillsFingerprint()
		if err != nil {
			return nil, err
		}
		return a.newSkillsReadmodelService().ListInstalledSkills(a.ctx, readmodelskills.InstalledSkillsInput{
			DefaultCategory:     defaultCategoryName,
			RepoScanMaxDepth:    config.NormalizeRepoScanMaxDepth(cfg.RepoScanMaxDepth),
			AgentProfiles:       cfg.Agents,
			SnapshotFingerprint: fingerprint,
		})
	})
}

func (a *App) ListCategories() ([]string, error) {
	if shouldProxyAppMethodsToDaemon() {
		var categories []string
		if err := a.invokeDaemonService("ListCategories", nil, &categories); err != nil {
			return nil, err
		}
		return categories, nil
	}
	cats, err := a.storage.ListCategories()
	if err != nil {
		return nil, err
	}
	// 检查默认分类是否已在列表中
	hasDefault := false
	for _, c := range cats {
		if normalizeCategoryName(c) == defaultCategoryName {
			hasDefault = true
			break
		}
	}
	if !hasDefault {
		// 将默认分类加到列表最前面
		cats = append([]string{defaultCategoryName}, cats...)
	}
	return cats, nil
}

func (a *App) CreateCategory(name string) error {
	return a.storage.CreateCategory(name)
}

func (a *App) RenameCategory(oldName, newName string) error {
	if normalizeCategoryName(oldName) == defaultCategoryName {
		return fmt.Errorf("默认分类不可重命名")
	}
	if normalizeCategoryName(newName) == defaultCategoryName {
		return fmt.Errorf("不能重命名为默认分类")
	}
	cfg, err := a.config.Load()
	if err != nil {
		return err
	}
	return a.newOrchestrationService().RenameSkillCategory(a.ctx, strings.TrimSpace(oldName), strings.TrimSpace(newName), cfg.Agents)
}

func (a *App) DeleteCategory(name string) error {
	name = strings.TrimSpace(name)
	a.logInfof("delete category started: category=%s", name)
	if normalizeCategoryName(name) == defaultCategoryName {
		err := fmt.Errorf("默认分类不可删除")
		a.logErrorf("delete category failed: category=%s, err=%v", name, err)
		return err
	}
	if err := a.storage.DeleteCategory(name); err != nil {
		if errors.Is(err, skillrepo.ErrCategoryNotEmpty) {
			wrapped := fmt.Errorf("分类下仍有 Skill，请先清空后再删除")
			a.logErrorf("delete category failed: category=%s, err=%v", name, wrapped)
			return wrapped
		}
		a.logErrorf("delete category failed: category=%s, err=%v", name, err)
		return err
	}
	a.logInfof("delete category completed: category=%s", name)
	return nil
}

func (a *App) MoveSkillCategory(skillID, category string) error {
	category = normalizeCategoryName(category)
	cfg, err := a.config.Load()
	if err != nil {
		return err
	}
	return a.newOrchestrationService().MoveSkillCategory(a.ctx, skillID, category, cfg.Agents)
}

func (a *App) DeleteSkill(skillID string) error {
	cfg, err := a.config.Load()
	if err != nil {
		return err
	}
	if err := a.newOrchestrationService().DeleteSkillWithInstalls(a.ctx, skillID, cfg.Agents); err != nil {
		return err
	}
	a.scheduleAutoBackup()
	return nil
}

func (a *App) DeleteSkills(skillIDs []string) error {
	cfg, err := a.config.Load()
	if err != nil {
		return err
	}
	svc := a.newOrchestrationService()
	for _, id := range skillIDs {
		if err := svc.DeleteSkillWithInstalls(a.ctx, id, cfg.Agents); err != nil {
			return err
		}
	}
	a.scheduleAutoBackup()
	return nil
}

func (a *App) GetSkillMeta(skillID string) (*skilldomain.SkillMeta, error) {
	if shouldProxyAppMethodsToDaemon() {
		var meta *skilldomain.SkillMeta
		if err := a.invokeDaemonService("GetSkillMeta", skillID, &meta); err != nil {
			return nil, err
		}
		return meta, nil
	}
	sk, err := a.storage.Get(skillID)
	if err != nil {
		return nil, err
	}
	return skilldomain.ReadMeta(sk.Path)
}

// GetSkillMetaByPath reads skill.md frontmatter from a skill directory path (no ID required).
func (a *App) GetSkillMetaByPath(path string) (*skilldomain.SkillMeta, error) {
	if shouldProxyAppMethodsToDaemon() {
		var meta *skilldomain.SkillMeta
		if err := a.invokeDaemonService("GetSkillMetaByPath", path, &meta); err != nil {
			return nil, err
		}
		return meta, nil
	}
	return skilldomain.ReadMeta(path)
}

// ReadSkillFileContent returns the full text content of skill.md inside the given skill directory.
func (a *App) ReadSkillFileContent(path string) (string, error) {
	if shouldProxyAppMethodsToDaemon() {
		var content string
		if err := a.invokeDaemonService("ReadSkillFileContent", path, &content); err != nil {
			return "", err
		}
		return content, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.ToLower(e.Name()) == "skill.md" {
			data, err := os.ReadFile(filepath.Join(path, e.Name()))
			if err != nil {
				return "", err
			}
			return string(data), nil
		}
	}
	return "", fmt.Errorf("skill.md not found in %s", path)
}

// OpenURL opens the given URL in the system default browser.
// Non-HTTP URLs (e.g. SSH git remotes) are first converted to HTTPS.
func (a *App) OpenURL(rawURL string) error {
	target := rawURL
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		if canonical, err := platformgit.CanonicalRepoURL(rawURL); err == nil {
			target = canonical
		}
	}
	runtime.BrowserOpenURL(a.ctx, target)
	return nil
}

func (a *App) ImportLocal(dir, category string) (*skilldomain.InstalledSkill, error) {
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	result, err := a.newOrchestrationService().ImportLocalSkill(a.ctx, orchestration.ImportLocalCommand{
		SourceDir:         dir,
		Category:          category,
		AgentProfiles:     cfg.Agents,
		TriggerAutoBackup: true,
	})
	if err != nil {
		return nil, err
	}
	return result.Skill, nil
}

// --- Sync ---

func (a *App) GetEnabledAgents() ([]config.AgentConfig, error) {
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	return newAgentIntegrationService().EnabledProfiles(cfg.Agents), nil
}

// ScanAgentSkills lists all skills in an agent's configured scan directories for the pull page.
func (a *App) ScanAgentSkills(agentName string) ([]agentdomain.AgentSkillCandidate, error) {
	cfg, _ := a.config.Load()
	profile, ok := agentapp.FindProfile(cfg.Agents, agentName)
	if !ok {
		return nil, nil
	}
	_, installedIndex, err := a.installedIndex()
	if err != nil {
		return nil, err
	}
	return newAgentIntegrationService().ScanAgentSkills(a.ctx, profile, installedIndex, a.buildAgentPresenceIndex(installedIndex), a.repoScanMaxDepth())
}

// ListAgentSkills returns all skills for an agent, annotated with whether each
// skill lives in the push directory and/or the scan directories.
func (a *App) ListAgentSkills(agentName string) ([]agentdomain.AgentSkillEntry, error) {
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	profile, ok := agentapp.FindProfile(cfg.Agents, agentName)
	if !ok {
		return nil, fmt.Errorf("agent %s not found", agentName)
	}
	_, installedIndex, err := a.installedIndex()
	if err != nil {
		return nil, err
	}
	return newAgentIntegrationService().ListAgentSkills(a.ctx, profile, installedIndex, a.buildAgentPresenceIndex(installedIndex), a.repoScanMaxDepth())
}

// DeleteAgentSkill removes a skill directory from an agent's push directory.
// Returns an error if skillPath is not within the agent's configured push directory.
func (a *App) DeleteAgentSkill(agentName string, skillPath string) error {
	cfg, err := a.config.Load()
	if err != nil {
		return err
	}
	profile, ok := agentapp.FindProfile(cfg.Agents, agentName)
	if !ok {
		return fmt.Errorf("agent %s not found", agentName)
	}
	a.logInfof("DeleteAgentSkill: deleting %s from agent %s push dir started", filepath.Base(skillPath), agentName)
	if err := newAgentIntegrationService().DeletePushedSkill(profile, skillPath); err != nil {
		a.logErrorf("DeleteAgentSkill: delete %s failed: %v", skillPath, err)
		return err
	}
	a.logInfof("DeleteAgentSkill: deleted %s from agent %s push dir completed", filepath.Base(skillPath), agentName)
	return nil
}

// PullFromAgent imports selected skills from an agent into SkillFlow storage.
func (a *App) PullFromAgent(agentName string, skillPaths []string, category string) ([]string, error) {
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	result, err := a.newOrchestrationService().PullFromAgent(a.ctx, orchestration.PullFromAgentCommand{
		AgentName:         agentName,
		SkillPaths:        skillPaths,
		Category:          category,
		AgentProfiles:     cfg.Agents,
		RepoScanMaxDepth:  cfg.RepoScanMaxDepth,
		Force:             false,
		TriggerAutoBackup: true,
	})
	if err != nil {
		return nil, err
	}
	if !result.AgentFound {
		return nil, nil
	}
	return result.Conflicts, nil
}

// PullFromAgentForce imports selected skills, overwriting existing ones.
func (a *App) PullFromAgentForce(agentName string, skillPaths []string, category string) error {
	cfg, err := a.config.Load()
	if err != nil {
		return err
	}
	result, err := a.newOrchestrationService().PullFromAgent(a.ctx, orchestration.PullFromAgentCommand{
		AgentName:         agentName,
		SkillPaths:        skillPaths,
		Category:          category,
		AgentProfiles:     cfg.Agents,
		RepoScanMaxDepth:  cfg.RepoScanMaxDepth,
		Force:             true,
		TriggerAutoBackup: true,
	})
	if err != nil {
		return err
	}
	if !result.AgentFound {
		return nil
	}
	return nil
}

func (a *App) repoScanMaxDepth() int {
	cfg, err := a.config.Load()
	if err != nil {
		return config.DefaultRepoScanMaxDepth
	}
	return config.NormalizeRepoScanMaxDepth(cfg.RepoScanMaxDepth)
}

func (a *App) AddCustomAgent(name, pushDir string) error {
	a.logInfof("add custom agent requested: name=%s", name)
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("add custom agent failed: %v", err)
		return err
	}
	cfg.Agents = append(cfg.Agents, config.AgentConfig{
		Name:     name,
		ScanDirs: []string{pushDir},
		PushDir:  pushDir,
		Enabled:  true,
		Custom:   true,
	})
	if err := a.config.Save(cfg); err != nil {
		a.logErrorf("add custom agent failed: %v", err)
		return err
	}
	a.logInfof("add custom agent done: name=%s", name)
	return nil
}

func (a *App) RemoveCustomAgent(name string) error {
	a.logInfof("remove custom agent requested: name=%s", name)
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("remove custom agent failed: %v", err)
		return err
	}
	var filtered []config.AgentConfig
	for _, t := range cfg.Agents {
		if !(t.Custom && t.Name == name) {
			filtered = append(filtered, t)
		}
	}
	cfg.Agents = filtered
	if err := a.config.Save(cfg); err != nil {
		a.logErrorf("remove custom agent failed: %v", err)
		return err
	}
	a.logInfof("remove custom agent done: name=%s", name)
	return nil
}

// --- Backup ---

func (a *App) BackupNow() error {
	a.logInfof("manual backup requested")
	return a.runBackup()
}

func (a *App) ListCloudFiles() ([]backupdomain.RemoteFile, error) {
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("list cloud files failed: load config failed: %v", err)
		return nil, err
	}
	a.logInfof("list cloud files started (provider=%s, remotePath=%s)", cfg.Cloud.Provider, cfg.Cloud.RemotePath)
	files, err := a.newBackupService().ListRemoteBackupFiles(a.ctx, a.backupProfile(cfg))
	if err != nil {
		a.logErrorf("list cloud files failed: provider=%s, remotePath=%s, err=%v", cfg.Cloud.Provider, cfg.Cloud.RemotePath, err)
		return nil, err
	}
	a.logInfof("list cloud files completed (provider=%s, remotePath=%s, count=%d)", cfg.Cloud.Provider, cfg.Cloud.RemotePath, len(files))
	return files, nil
}

func (a *App) RestoreFromCloud() error {
	a.logInfof("restore from cloud requested")
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("restore from cloud failed: %v", err)
		return err
	}
	beforeRestore := a.captureCloudRestoreState()
	profile := a.backupProfile(cfg)
	isGit := profile.Provider == backupdomain.GitProviderName
	if isGit {
		a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncStarted})
	}
	result, err := a.newBackupService().RestoreBackup(a.ctx, profile)
	if err != nil {
		a.logErrorf("restore from cloud failed: %v", err)
		var conflictErr *backupdomain.GitConflictError
		if isGit && errors.As(err, &conflictErr) {
			a.publishGitConflict(conflictErr)
		}
		if isGit {
			a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncFailed, Payload: err.Error()})
		}
		return err
	}
	a.recordBackupResult(result.Files, result.Snapshot)
	a.logInfof("restore from cloud completed")
	if err := a.handleRestoredCloudState(beforeRestore, "cloud.restore"); err != nil {
		a.logErrorf("restore from cloud failed: restore compensation failed: %v", err)
		if isGit {
			a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncFailed, Payload: err.Error()})
		}
		return err
	}
	if isGit {
		a.clearGitConflictPending()
		a.hub.Publish(eventbus.Event{Type: eventbus.EventGitSyncCompleted, Payload: eventbus.BackupCompletedPayload{Files: result.Files, CompletedAt: a.GetLastBackupCompletedAt()}})
	}
	return nil
}

// ListCloudProviders returns all registered provider names and their required credential fields.
func (a *App) ListCloudProviders() []map[string]any {
	var result []map[string]any
	for _, p := range allCloudProviders() {
		result = append(result, map[string]any{
			"name":   p.Name(),
			"fields": p.RequiredCredentials(),
		})
	}
	return result
}

// --- Updates ---

// autoUpdateInstalledSkills force-applies pending skill updates (issue #104:
// no check button, no opt-out switch). repoURLs limits the scope to refreshed
// repos; empty means all GitHub-backed skills. Emits skills.updated per
// success and skills.update_failed per failure for frontend status strips.
func (a *App) autoUpdateInstalledSkills(source string, repoURLs []string) {
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("auto update installed skills failed: source=%s load config failed: %v", source, err)
		return
	}
	result, err := a.newOrchestrationService().AutoUpdateInstalledSkills(a.ctx, orchestration.AutoUpdateInstalledSkillsCommand{
		RepoURLs:      repoURLs,
		AgentProfiles: cfg.Agents,
		Trigger:       source,
	})
	if err != nil {
		a.logErrorf("auto update installed skills failed: source=%s err=%v", source, err)
		return
	}
	backedUp := make(map[string]struct{}, len(result.LocalEditsBackedUp))
	for _, id := range result.LocalEditsBackedUp {
		backedUp[id] = struct{}{}
	}
	for _, skill := range result.Updated {
		if skill == nil {
			continue
		}
		_, localEdits := backedUp[skill.ID]
		a.hub.Publish(eventbus.Event{
			Type: eventbus.EventSkillsUpdated,
			Payload: eventbus.SkillsUpdatedPayload{
				SkillID:            skill.ID,
				SkillName:          skill.Name,
				Trigger:            source,
				LocalEditsBackedUp: localEdits,
			},
		})
	}
	for _, failure := range result.Failed {
		a.hub.Publish(eventbus.Event{
			Type: eventbus.EventSkillsUpdateFailed,
			Payload: eventbus.SkillsUpdateFailedPayload{
				SkillID:   failure.SkillID,
				SkillName: failure.Name,
				Reason:    failure.Reason,
				Trigger:   source,
			},
		})
	}
	a.logInfof("auto update installed skills completed: source=%s updated=%d failed=%d", source, len(result.Updated), len(result.Failed))
}

func (a *App) cachedSkillSourceDir(sk *skilldomain.InstalledSkill) (string, string, error) {
	if sk == nil {
		return "", "", fmt.Errorf("skill is required")
	}
	if a.config == nil {
		return "", "", fmt.Errorf("config service is not initialized")
	}

	cacheDir, err := platformgit.CacheDir(a.repoCacheDir(), sk.SourceURL)
	if err != nil {
		return "", "", err
	}
	if _, err := os.Stat(filepath.Join(cacheDir, ".git")); err != nil {
		if os.IsNotExist(err) {
			return "", "", fmt.Errorf("local cache missing for repo: %s", sk.SourceURL)
		}
		return "", "", err
	}

	subPath := strings.TrimSpace(sk.SourceSubPath)
	sourceDir := cacheDir
	shaPath := "."
	if subPath != "" {
		sourceDir = filepath.Join(cacheDir, filepath.FromSlash(subPath))
		shaPath = filepath.ToSlash(filepath.Clean(filepath.FromSlash(subPath)))
	}
	info, err := os.Stat(sourceDir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", fmt.Errorf("cached skill path missing: %s", sk.SourceSubPath)
		}
		return "", "", err
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("cached skill path is not a directory: %s", sk.SourceSubPath)
	}

	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	latestSHA, err := platformgit.GetSubPathSHA(ctx, cacheDir, shaPath)
	if err != nil {
		return "", "", err
	}
	return sourceDir, latestSHA, nil
}

func (a *App) updateStarredReposOnStartup() {
	_ = a.UpdateAllStarredRepos()
}

func (a *App) reconcileSkillInstallsOnStartup() {
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("reconcile skill installs failed: load config err=%v", err)
		return
	}
	if err := a.newOrchestrationService().ReconcileSkillInstalls(cfg.Agents); err != nil {
		a.logErrorf("reconcile skill installs failed: err=%v", err)
	}
}

// periodicSkillUpdate refreshes all starred repo caches and force-applies
// pending skill updates every 24 hours (issue #104 polling trigger).
func (a *App) periodicSkillUpdate() {
	a.logInfof("periodic skill update started")
	if err := a.UpdateAllStarredRepos(); err != nil {
		a.logErrorf("periodic skill update failed: refresh repos err=%v", err)
	}
	// UpdateAllStarredRepos already triggers auto-update for successful repos.
}

// OpenFolderDialog wraps Wails file dialog for frontend use.
func (a *App) OpenFolderDialog(defaultDir string) (string, error) {
	options := runtime.OpenDialogOptions{Title: "选择 Skill 目录"}
	if dir := nearestExistingDirectory(defaultDir); dir != "" {
		options.DefaultDirectory = dir
	}
	return runtime.OpenDirectoryDialog(a.ctx, options)
}

// OpenPath opens the given filesystem path in the OS default file manager.
func (a *App) OpenPath(path string) error {
	target, err := resolveOpenPathTarget(path)
	if err != nil {
		a.logErrorf("open path failed: path=%s, err=%v", path, err)
		return err
	}
	a.logInfof("open path started: requested=%s target=%s", path, target)
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "--", target)
	case "windows":
		cmd = exec.Command("explorer.exe", filepath.Clean(target))
	default:
		cmd = exec.Command("xdg-open", target)
	}
	if err := cmd.Start(); err != nil {
		a.logErrorf("open path failed: requested=%s target=%s err=%v", path, target, err)
		return err
	}
	a.logInfof("open path completed: requested=%s target=%s", path, target)
	return nil
}

// GetLogDir returns the app log directory path.
func (a *App) GetLogDir() string {
	return a.logDir()
}

// OpenLogDir opens the app log directory in the OS file manager.
func (a *App) OpenLogDir() error {
	return a.OpenPath(a.logDir())
}

// Greet is kept for Wails template compatibility.
func (a *App) Greet(name string) string {
	return fmt.Sprintf("Hello %s, It's show time!", name)
}

// --- Starred Repos ---

func (a *App) AddStarredRepo(repoURL string) (*sourcedomain.StarRepo, error) {
	a.logInfof("add starred repo requested: %s", repoURL)
	repo, err := a.newSkillsourceService().TrackStarRepo(a.cloneContext(), a.repoCacheDir(), repoURL, a.gitProxyURL())
	if err != nil {
		if platformgit.IsSSHAuthError(err) {
			a.logErrorf("add starred repo failed: %v", err)
			return nil, fmt.Errorf("AUTH_SSH:%s", err.Error())
		}
		if platformgit.IsAuthError(err) {
			a.logErrorf("add starred repo failed: %v", err)
			return nil, fmt.Errorf("AUTH_HTTP:%s", err.Error())
		}
		a.logErrorf("add starred repo failed: %v", err)
		return nil, err
	}
	a.logInfof("add starred repo completed: %s", repoURL)
	return repo, nil
}

// AddStarredRepoWithCredentials clones a repo using the provided HTTP username/password,
// removing any previously failed entry for the same URL first.
func (a *App) AddStarredRepoWithCredentials(repoURL, username, password string) (*sourcedomain.StarRepo, error) {
	a.logInfof("add starred repo with credentials requested: %s", repoURL)
	repo, err := a.newSkillsourceService().TrackStarRepoWithCredentials(a.cloneContext(), a.repoCacheDir(), repoURL, a.gitProxyURL(), username, password)
	if err != nil {
		a.logErrorf("add starred repo with credentials failed: %v", err)
		return nil, err
	}
	a.logInfof("add starred repo with credentials completed: %s", repoURL)
	return repo, nil
}

func (a *App) RemoveStarredRepo(repoURL string) error {
	a.logInfof("remove starred repo requested: %s", repoURL)
	if err := a.newSkillsourceService().UntrackStarRepo(repoURL); err != nil {
		a.logErrorf("remove starred repo failed: %v", err)
		return err
	}
	a.logInfof("remove starred repo completed: %s", repoURL)
	return nil
}

func (a *App) ListStarredRepos() ([]sourcedomain.StarRepo, error) {
	return a.newSkillsourceService().ListStarRepos()
}

func (a *App) ListAllStarSkills() ([]StarSkillEntry, error) {
	return measureOperation(a, "list_all_star_skills", func() ([]StarSkillEntry, error) {
		cfg, err := a.config.Load()
		if err != nil {
			return nil, err
		}
		fingerprint, err := a.allStarSkillsFingerprint()
		if err != nil {
			return nil, err
		}
		return a.newSkillsReadmodelService().ListAllStarSkills(a.ctx, readmodelskills.StarSkillsInput{
			RepoScanMaxDepth:    config.NormalizeRepoScanMaxDepth(cfg.RepoScanMaxDepth),
			AgentProfiles:       cfg.Agents,
			SnapshotFingerprint: fingerprint,
		})
	})
}

func (a *App) ListRepoStarSkills(repoURL string) ([]StarSkillEntry, error) {
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	skills, err := a.newSkillsReadmodelService().ListRepoStarSkills(a.ctx, repoURL, readmodelskills.StarSkillsInput{
		RepoScanMaxDepth: config.NormalizeRepoScanMaxDepth(cfg.RepoScanMaxDepth),
		AgentProfiles:    cfg.Agents,
	})
	if err != nil {
		return nil, err
	}
	if skills == nil {
		return []StarSkillEntry{}, nil
	}
	return skills, nil
}

func (a *App) UpdateStarredRepo(repoURL string) error {
	a.logInfof("update starred repo started: repo=%s", repoURL)
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	repo, err := a.newSkillsourceService().RefreshStarRepo(ctx, repoURL, a.gitProxyURL())
	if err != nil {
		a.logErrorf("update starred repo failed: repo=%s err=%v", repoURL, err)
		return err
	}
	if repo == nil {
		a.logErrorf("update starred repo failed: repo=%s err=starred repo not found", repoURL)
		return nil
	}
	if strings.TrimSpace(repo.SyncError) != "" {
		a.logErrorf("update starred repo failed: repo=%s err=%s", repo.URL, repo.SyncError)
	} else {
		a.logInfof("update starred repo completed: repo=%s", repo.URL)
		a.autoUpdateInstalledSkills("starred.refresh.one", []string{repo.URL})
	}
	a.hub.Publish(eventbus.Event{
		Type: eventbus.EventStarSyncProgress,
		Payload: eventbus.StarSyncProgressPayload{
			RepoURL:   repo.URL,
			RepoName:  repo.Name,
			SyncError: repo.SyncError,
		},
	})
	return nil
}

func (a *App) UpdateAllStarredRepos() error {
	a.logInfof("update all starred repos requested")
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	results, err := a.newSkillsourceService().RefreshAllStarRepos(ctx, a.gitProxyURL())
	if err != nil {
		a.logErrorf("update all starred repos failed: %v", err)
		return err
	}
	if len(results) == 0 {
		return nil
	}
	successfulRepoURLs := make([]string, 0, len(results))
	for _, result := range results {
		repo := result.Repo
		if strings.TrimSpace(repo.SyncError) != "" {
			a.logErrorf("update starred repo failed: repo=%s err=%s", repo.URL, repo.SyncError)
		} else {
			a.logInfof("update starred repo completed: repo=%s", repo.URL)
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
	a.autoUpdateInstalledSkills("starred.refresh.all", successfulRepoURLs)
	a.hub.Publish(eventbus.Event{Type: eventbus.EventStarSyncDone})
	a.logInfof("update all starred repos completed")
	return nil
}

func (a *App) ImportStarSkills(skillPaths []string, repoURL, category string) error {
	cfg, err := a.config.Load()
	if err != nil {
		return err
	}
	repos, _ := a.newSkillsourceService().ListStarRepos()
	var repoLocalDir string
	canonicalRepoURL := repoURL
	if normalized, err := platformgit.CanonicalRepoURL(repoURL); err == nil {
		canonicalRepoURL = normalized
	}
	for _, r := range repos {
		if platformgit.SameRepo(r.URL, repoURL) {
			repoLocalDir = r.LocalDir
			if normalized, err := platformgit.CanonicalRepoURL(r.URL); err == nil {
				canonicalRepoURL = normalized
			}
			break
		}
	}
	if repoLocalDir == "" {
		return fmt.Errorf("starred repo not found: %s", repoURL)
	}
	_, err = a.newOrchestrationService().ImportRepoSourceSkills(a.ctx, orchestration.ImportRepoSourceSkillsCommand{
		SkillPaths:        skillPaths,
		RepoRootDir:       repoLocalDir,
		CanonicalRepoURL:  canonicalRepoURL,
		Category:          category,
		AgentProfiles:     cfg.Agents,
		TriggerAutoBackup: true,
	})
	return err
}
