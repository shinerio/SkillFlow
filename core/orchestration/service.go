package orchestration

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	agentapp "github.com/shinerio/skillflow/core/agentintegration/app"
	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	skillquery "github.com/shinerio/skillflow/core/skillcatalog/app/query"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
)

const (
	defaultCategoryName      = "Default"
	defaultRepoScanMaxDepth  = 5
	defaultRestoreSourceName = "restore.compensation"
)

type SkillCatalogService interface {
	Import(srcDir, category string, source skilldomain.SourceType, sourceURL, sourceSubPath string) (*skilldomain.InstalledSkill, error)
	Get(id string) (*skilldomain.InstalledSkill, error)
	ListAll() ([]*skilldomain.InstalledSkill, error)
	Delete(id string) error
	OverwriteFromDir(id, srcDir string) error
	UpdateMeta(sk *skilldomain.InstalledSkill) error
	SaveMeta(sk *skilldomain.InstalledSkill) error
	MoveCategory(id, newCategory string) error
	RenameCategory(oldName, newName string) error
}

type AgentIntegrationService interface {
	BuildPresenceIndex(ctx context.Context, profiles []agentdomain.AgentProfile, idx *skillquery.InstalledIndex, maxDepth int) (*agentdomain.AgentPresenceIndex, error)
	ScanAgentSkills(ctx context.Context, profile agentdomain.AgentProfile, idx *skillquery.InstalledIndex, presence *agentdomain.AgentPresenceIndex, maxDepth int) ([]agentdomain.AgentSkillCandidate, error)
	InstallSkillToAgents(ctx context.Context, profiles []agentdomain.AgentProfile, skill *skilldomain.InstalledSkill, agentNames []string, mode agentdomain.InstallMode) ([]agentdomain.InstallResult, error)
	UninstallSkillFromAgents(profiles []agentdomain.AgentProfile, skill *skilldomain.InstalledSkill, agentNames []string) error
	SkillInstallStatus(profiles []agentdomain.AgentProfile, skill *skilldomain.InstalledSkill) ([]agentdomain.AgentInstallState, error)
	InstallRecords() (map[string]map[string]agentdomain.SkillInstall, error)
	ManagedInstallPaths(profiles []agentdomain.AgentProfile, skills []*skilldomain.InstalledSkill) (map[string]struct{}, error)
	RefreshManagedInstalls(ctx context.Context, profiles []agentdomain.AgentProfile, skill *skilldomain.InstalledSkill) error
	RepairSkillLinks(profiles []agentdomain.AgentProfile, skill *skilldomain.InstalledSkill) error
	CleanupSkillInstalls(profiles []agentdomain.AgentProfile, skill *skilldomain.InstalledSkill) error
	ReconcileInstalls(profiles []agentdomain.AgentProfile, skills []*skilldomain.InstalledSkill) error
}

type SkillSourceResolver interface {
	ResolveCachedSource(ctx context.Context, skill *skilldomain.InstalledSkill) (sourceDir, latestSHA string, err error)
}

type StarRepoStore interface {
	Load() ([]sourcedomain.StarRepo, error)
	Save([]sourcedomain.StarRepo) error
}

type RepoCloner interface {
	CloneOrUpdate(ctx context.Context, repoURL, dir, proxyURL string) error
}

type AutoBackupScheduler interface {
	ScheduleAutoBackup(ctx context.Context, source string) error
}

type Logger interface {
	Infof(format string, args ...any)
	Errorf(format string, args ...any)
	Debugf(format string, args ...any)
}

type SkillExistsErrorMatcher func(err error) bool
type RepoSubPathSHAResolver func(ctx context.Context, repoDir, subPath string) (string, error)

type Dependencies struct {
	SkillCatalog          SkillCatalogService
	AgentIntegration      AgentIntegrationService
	SkillSource           SkillSourceResolver
	StarRepoStore         StarRepoStore
	RepoCloner            RepoCloner
	AutoBackup            AutoBackupScheduler
	IsSkillExistsError    SkillExistsErrorMatcher
	ResolveRepoSubPathSHA RepoSubPathSHAResolver
	Logger                Logger
	Now                   func() time.Time
	DefaultCategory       string
	// SkillUpdateBackupDir receives pre-overwrite backups of locally edited
	// library skills (device-local, excluded from cloud backup).
	SkillUpdateBackupDir string
}

type Service struct {
	skillCatalog          SkillCatalogService
	agentIntegration      AgentIntegrationService
	skillSource           SkillSourceResolver
	starRepoStore         StarRepoStore
	repoCloner            RepoCloner
	autoBackup            AutoBackupScheduler
	isSkillExistsError    SkillExistsErrorMatcher
	resolveRepoSubPathSHA RepoSubPathSHAResolver
	logger                Logger
	now                   func() time.Time
	defaultCategory       string
	skillUpdateBackupDir  string
	// skillLocks serializes forced updates against user install/uninstall
	// operations on the same skill (24h ticker vs. dialog actions).
	skillLocks sync.Map
}

func NewService(deps Dependencies) *Service {
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	category := strings.TrimSpace(deps.DefaultCategory)
	if category == "" {
		category = defaultCategoryName
	}
	matcher := deps.IsSkillExistsError
	if matcher == nil {
		matcher = func(error) bool { return false }
	}
	lg := deps.Logger
	if lg == nil {
		lg = noopLogger{}
	}
	return &Service{
		skillCatalog:          deps.SkillCatalog,
		agentIntegration:      deps.AgentIntegration,
		skillSource:           deps.SkillSource,
		starRepoStore:         deps.StarRepoStore,
		repoCloner:            deps.RepoCloner,
		autoBackup:            deps.AutoBackup,
		isSkillExistsError:    matcher,
		resolveRepoSubPathSHA: deps.ResolveRepoSubPathSHA,
		logger:                lg,
		now:                   now,
		defaultCategory:       category,
		skillUpdateBackupDir:  strings.TrimSpace(deps.SkillUpdateBackupDir),
	}
}

// lockSkill serializes operations on one skill. The returned func releases.
func (s *Service) lockSkill(skillID string) func() {
	value, _ := s.skillLocks.LoadOrStore(skillID, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

type noopLogger struct{}

func (noopLogger) Infof(string, ...any)  {}
func (noopLogger) Errorf(string, ...any) {}
func (noopLogger) Debugf(string, ...any) {}

type BackupReport struct {
	Triggered bool
	Source    string
	Err       error
}

func (s *Service) triggerAutoBackup(ctx context.Context, source string, enabled bool) BackupReport {
	if !enabled {
		return BackupReport{Source: source}
	}
	if s.autoBackup == nil {
		s.logger.Debugf("orchestration auto-backup skipped: source=%s reason=missing-scheduler", source)
		return BackupReport{Source: source}
	}
	s.logger.Infof("orchestration auto-backup started: source=%s", source)
	report := BackupReport{
		Triggered: true,
		Source:    source,
	}
	if err := s.autoBackup.ScheduleAutoBackup(coalesceContext(ctx), source); err != nil {
		report.Err = err
		s.logger.Errorf("orchestration auto-backup failed: source=%s err=%v", source, err)
		return report
	}
	s.logger.Infof("orchestration auto-backup completed: source=%s", source)
	return report
}

func (s *Service) normalizeCategory(category string) string {
	trimmed := strings.TrimSpace(category)
	if trimmed == "" || strings.EqualFold(trimmed, s.defaultCategory) {
		return s.defaultCategory
	}
	return trimmed
}

func normalizeScanDepth(depth int) int {
	if depth <= 0 {
		return defaultRepoScanMaxDepth
	}
	return depth
}

func coalesceContext(ctx context.Context) context.Context {
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func requireDependency(dep any, name string) error {
	if dep == nil {
		return fmt.Errorf("%s is not configured", name)
	}
	return nil
}

func findAgentProfile(profiles []agentdomain.AgentProfile, agentName string) (agentdomain.AgentProfile, bool) {
	return agentapp.FindProfile(profiles, strings.TrimSpace(agentName))
}
