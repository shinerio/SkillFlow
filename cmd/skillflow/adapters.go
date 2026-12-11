package main

import (
	"context"

	agentapp "github.com/shinerio/skillflow/core/agentintegration/app"
	agentgateway "github.com/shinerio/skillflow/core/agentintegration/app/port/gateway"
	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	agentgatewayinfra "github.com/shinerio/skillflow/core/agentintegration/infra/gateway"
	agentinstallrepo "github.com/shinerio/skillflow/core/agentintegration/infra/installrepo"
	agentlink "github.com/shinerio/skillflow/core/agentintegration/infra/link"
	backupapp "github.com/shinerio/skillflow/core/backup/app"
	backupdomain "github.com/shinerio/skillflow/core/backup/domain"
	"github.com/shinerio/skillflow/core/config"
	memorycatalogapp "github.com/shinerio/skillflow/core/memorycatalog/app"
	memorypushgw "github.com/shinerio/skillflow/core/memorycatalog/app/port/gateway"
	memorygw "github.com/shinerio/skillflow/core/memorycatalog/infra/gateway"
	memoryadapters "github.com/shinerio/skillflow/core/memorycatalog/infra/adapters"
	memoryrepo "github.com/shinerio/skillflow/core/memorycatalog/infra/repository"
	platformgit "github.com/shinerio/skillflow/core/platform/git"
	skillsourceapp "github.com/shinerio/skillflow/core/skillsource/app"
	sourcediscovery "github.com/shinerio/skillflow/core/skillsource/infra/discovery"
	subagentdiscovery "github.com/shinerio/skillflow/core/subagentcatalog/infra/discovery"
)

var registeredAgentGateways = map[string]agentgateway.AgentGateway{}

func registerAdapters() {
	registeredAgentGateways = map[string]agentgateway.AgentGateway{}
	for _, name := range agentdomain.BuiltinAgentNames() {
		registerAgentGateway(agentgatewayinfra.NewFilesystemAdapter(name, agentdomain.DefaultProfile(name).PushDir))
	}
}

func registerAgentGateway(gateway agentgateway.AgentGateway) {
	registeredAgentGateways[gateway.Name()] = gateway
}

func agentGateway(name string) (agentgateway.AgentGateway, bool) {
	gateway, ok := registeredAgentGateways[name]
	return gateway, ok
}

func resolveAgentGateway(profile agentdomain.AgentProfile) agentgateway.AgentGateway {
	if adapter, ok := agentGateway(profile.Name); ok {
		return adapter
	}
	return agentgatewayinfra.NewFilesystemAdapter(profile.Name, profile.PushDir)
}

func newAgentIntegrationService() *agentapp.Service {
	return agentapp.NewServiceWithInstallRepository(
		resolveAgentGateway,
		agentinstallrepo.NewFilesystemStore(appDataDirFunc()),
		agentlink.Links{},
	)
}

type appSkillsourceGitClient struct{}

func (appSkillsourceGitClient) CheckGitInstalled() error {
	return platformgit.CheckGitInstalled()
}

func (appSkillsourceGitClient) ParseRepoName(repoURL string) (string, error) {
	return platformgit.ParseRepoName(repoURL)
}

func (appSkillsourceGitClient) RepoSource(repoURL string) (string, error) {
	return platformgit.RepoSource(repoURL)
}

func (appSkillsourceGitClient) CacheDir(cacheRoot, repoURL string) (string, error) {
	return platformgit.CacheDir(cacheRoot, repoURL)
}

func (appSkillsourceGitClient) SameRepo(repoA, repoB string) bool {
	return platformgit.SameRepo(repoA, repoB)
}

func (appSkillsourceGitClient) CloneOrUpdate(ctx context.Context, repoURL, dir, proxyURL string) error {
	return cloneOrUpdateRepo(ctx, repoURL, dir, proxyURL)
}

func (appSkillsourceGitClient) CloneOrUpdateWithCreds(ctx context.Context, repoURL, dir, proxyURL, username, password string) error {
	return platformgit.CloneOrUpdateWithCreds(ctx, repoURL, dir, proxyURL, username, password)
}

func (appSkillsourceGitClient) IsAuthError(err error) bool {
	return platformgit.IsAuthError(err)
}

func (appSkillsourceGitClient) IsSSHAuthError(err error) bool {
	return platformgit.IsSSHAuthError(err)
}

func (a *App) newSkillsourceService() *skillsourceapp.Service {
	return skillsourceapp.NewService(a.starStorage, sourcediscovery.NewRepoScanner(), appSkillsourceGitClient{})
}

func newSubagentDirScanner() subagentdiscovery.DirScanner {
	return subagentdiscovery.NewDirScanner()
}

// subagentGitSource implements the subagentcatalog app.GitSource port by
// delegating to the shared platform git helpers. CloneOrUpdate goes through
// the replaceable cloneOrUpdateRepo variable so tests can stub it.
type subagentGitSource struct{}

func (subagentGitSource) CheckGitInstalled() error {
	return platformgit.CheckGitInstalled()
}

func (subagentGitSource) CacheDir(cacheRoot, repoURL string) (string, error) {
	return platformgit.CacheDir(cacheRoot, repoURL)
}

func (subagentGitSource) CloneOrUpdate(ctx context.Context, repoURL, dir, proxyURL string) error {
	return cloneOrUpdateRepo(ctx, repoURL, dir, proxyURL)
}

func resolveCloudProvider(name string) (backupdomain.CloudProvider, bool) {
	return cloudProvider(name)
}

func (a *App) newBackupService() *backupapp.Service {
	return backupapp.NewService(resolveCloudProvider)
}

func (a *App) backupProfile(cfg config.AppConfig) backupdomain.BackupProfile {
	return backupdomain.BackupProfile{
		Provider:    cfg.Cloud.Provider,
		BucketName:  cfg.Cloud.BucketName,
		RemotePath:  cfg.Cloud.RemotePath,
		Credentials: cfg.Cloud.Credentials,
		AppDataDir:  a.dataDir(),
	}
}

func newMemoryServices(a *App) (*memorycatalogapp.MemoryService, *memorycatalogapp.PushService) {
	storage := memoryrepo.NewFsStorage(a.dataDir())

	profilesProvider := func() []agentdomain.AgentProfile {
		cfg, _ := a.config.Load()
		return cfg.Agents
	}
	agentGw := memorygw.NewAgentConfigGateway(profilesProvider)

	pusherResolver := func(agentType string) (memorypushgw.AgentMemoryPusher, bool) {
		switch agentType {
		case "claude-code":
			return memoryadapters.NewClaudeCodeAdapter(), true
		case "codex":
			return memoryadapters.NewCodexAdapter(), true
		case "antigravity":
			return memoryadapters.NewAntigravityAdapter(), true
		case "opencode":
			return memoryadapters.NewOpenCodeAdapter(), true
		case "openclaw":
			return memoryadapters.NewOpenClawAdapter(), true
		default:
			return memoryadapters.NewCustomAdapter(), true
		}
	}

	svc := memorycatalogapp.NewMemoryService(storage)
	pushSvc := memorycatalogapp.NewPushService(storage, agentGw, pusherResolver)
	return svc, pushSvc
}
