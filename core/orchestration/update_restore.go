package orchestration

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/shinerio/skillflow/core/platform/fscopy"
	"github.com/shinerio/skillflow/core/platform/git"
	"github.com/shinerio/skillflow/core/shared/logicalkey"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
)

type UpdateInstalledSkillCommand struct {
	SkillID           string
	AgentProfiles     []agentdomain.AgentProfile
	TriggerAutoBackup bool
	// Trigger labels the update source for logs/events (e.g. "startup",
	// "starred.refresh.one", "periodic").
	Trigger string
}

type UpdateInstalledSkillResult struct {
	Skill              *skilldomain.InstalledSkill
	LocalEditsBackedUp bool
	BackupDir          string
	Backup             BackupReport
}

func (s *Service) UpdateInstalledSkill(ctx context.Context, cmd UpdateInstalledSkillCommand) (UpdateInstalledSkillResult, error) {
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return UpdateInstalledSkillResult{}, err
	}
	if err := requireDependency(s.skillSource, "skill source resolver"); err != nil {
		return UpdateInstalledSkillResult{}, err
	}
	if err := requireDependency(s.agentIntegration, "agent integration service"); err != nil {
		return UpdateInstalledSkillResult{}, err
	}
	unlock := s.lockSkill(cmd.SkillID)
	defer unlock()

	source := strings.TrimSpace(cmd.Trigger)
	if source == "" {
		source = "skill.update"
	}
	s.logger.Infof("orchestration update installed skill started: source=%s skillID=%s", source, cmd.SkillID)
	skill, err := s.skillCatalog.Get(cmd.SkillID)
	if err != nil {
		s.logger.Errorf("orchestration update installed skill failed: source=%s skillID=%s err=%v", source, cmd.SkillID, err)
		return UpdateInstalledSkillResult{}, err
	}

	sourceDir, latestSHA, err := s.skillSource.ResolveCachedSource(coalesceContext(ctx), skill)
	if err != nil {
		s.logger.Errorf("orchestration update installed skill failed: source=%s skillID=%s resolve cached source failed: %v", source, cmd.SkillID, err)
		return UpdateInstalledSkillResult{}, err
	}

	result := UpdateInstalledSkillResult{Skill: skill}
	backupDir, backedUp := s.backupLocalEditsBeforeOverwrite(skill, source)
	result.LocalEditsBackedUp = backedUp
	result.BackupDir = backupDir

	if err := s.skillCatalog.OverwriteFromDir(cmd.SkillID, sourceDir); err != nil {
		s.logger.Errorf("orchestration update installed skill failed: source=%s skillID=%s overwrite failed: %v", source, cmd.SkillID, err)
		return UpdateInstalledSkillResult{}, err
	}

	skill.SourceSHA = latestSHA
	skill.LatestSHA = ""
	skill.LastUpdateError = ""
	skill.LastUpdateErrorAt = time.Time{}
	_ = s.skillCatalog.UpdateMeta(skill)

	if err := s.agentIntegration.RefreshManagedInstalls(coalesceContext(ctx), cmd.AgentProfiles, skill); err != nil {
		s.logger.Errorf("orchestration update installed skill failed: source=%s skillID=%s refresh managed installs failed: %v", source, cmd.SkillID, err)
		result.Backup = s.triggerAutoBackup(ctx, source, cmd.TriggerAutoBackup)
		return result, err
	}

	result.Backup = s.triggerAutoBackup(ctx, source, cmd.TriggerAutoBackup)
	s.logger.Infof("orchestration update installed skill completed: source=%s skillID=%s name=%s localEditsBackedUp=%t", source, cmd.SkillID, skill.Name, backedUp)
	return result, nil
}

// recordUpdateFailure persists the failure reason device-locally so the skill
// detail dialog can show it; the next successful update clears it.
func (s *Service) recordUpdateFailure(skill *skilldomain.InstalledSkill, reason string) {
	if skill == nil {
		return
	}
	skill.LastUpdateError = reason
	skill.LastUpdateErrorAt = s.now()
	_ = s.skillCatalog.SaveMeta(skill)
}

// backupLocalEditsBeforeOverwrite detects user edits to the library copy via
// the stored content fingerprint and backs the edited tree up before the
// forced overwrite. Returns the backup dir and whether a backup was made.
func (s *Service) backupLocalEditsBeforeOverwrite(skill *skilldomain.InstalledSkill, source string) (string, bool) {
	if skill == nil || strings.TrimSpace(skill.ContentHash) == "" || s.skillUpdateBackupDir == "" {
		return "", false
	}
	currentHash, err := logicalkey.ContentFromDir(skill.Path)
	if err != nil || currentHash == skill.ContentHash {
		return "", false
	}
	backupDir := filepath.Join(s.skillUpdateBackupDir, fmt.Sprintf("%s-%s", skill.Name, s.now().UTC().Format("20060102-150405")))
	if err := fscopy.Dir(skill.Path, backupDir); err != nil {
		s.logger.Errorf("orchestration local-edit backup failed: source=%s skillID=%s name=%s err=%v", source, skill.ID, skill.Name, err)
		return "", false
	}
	s.pruneSkillUpdateBackups(skill.Name)
	s.logger.Infof("orchestration local-edit backup completed: source=%s skillID=%s name=%s dir=%s", source, skill.ID, skill.Name, backupDir)
	return backupDir, true
}

// pruneSkillUpdateBackups keeps only the 3 most recent backups per skill.
func (s *Service) pruneSkillUpdateBackups(skillName string) {
	entries, err := os.ReadDir(s.skillUpdateBackupDir)
	if err != nil {
		return
	}
	prefix := skillName + "-"
	var matches []os.DirEntry
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), prefix) {
			matches = append(matches, entry)
		}
	}
	if len(matches) <= 3 {
		return
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].Name() < matches[j].Name() })
	for _, entry := range matches[:len(matches)-3] {
		_ = os.RemoveAll(filepath.Join(s.skillUpdateBackupDir, entry.Name()))
	}
}

type AutoUpdateInstalledSkillsCommand struct {
	// RepoURLs limits the check to skills from these repos; empty means all.
	RepoURLs      []string
	AgentProfiles []agentdomain.AgentProfile
	Trigger       string
}

type AutoUpdateFailure struct {
	SkillID string
	Name    string
	Reason  string
}

type AutoUpdateInstalledSkillsResult struct {
	Updated []*skilldomain.InstalledSkill
	// LocalEditsBackedUp lists skill IDs whose edited library copy was backed
	// up before the forced overwrite.
	LocalEditsBackedUp []string
	Failed             []AutoUpdateFailure
}

// AutoUpdateInstalledSkills force-updates every GitHub-backed library skill
// whose cached source SHA is ahead of its installed SourceSHA. There is no
// opt-out: detection immediately applies the update to the library and all
// managed agent installs (issue #104 items 3-4).
func (s *Service) AutoUpdateInstalledSkills(ctx context.Context, cmd AutoUpdateInstalledSkillsCommand) (AutoUpdateInstalledSkillsResult, error) {
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return AutoUpdateInstalledSkillsResult{}, err
	}
	if err := requireDependency(s.skillSource, "skill source resolver"); err != nil {
		return AutoUpdateInstalledSkillsResult{}, err
	}
	source := strings.TrimSpace(cmd.Trigger)
	if source == "" {
		source = "skill.auto_update"
	}
	repoSources := map[string]struct{}{}
	for _, repoURL := range cmd.RepoURLs {
		if repoSource, err := git.RepoSource(repoURL); err == nil && strings.TrimSpace(repoSource) != "" {
			repoSources[repoSource] = struct{}{}
		}
	}
	skills, err := s.skillCatalog.ListAll()
	if err != nil {
		return AutoUpdateInstalledSkillsResult{}, err
	}

	s.logger.Infof("orchestration auto update started: source=%s repos=%d", source, len(repoSources))
	result := AutoUpdateInstalledSkillsResult{}
	type cachedSource struct {
		dir       string
		latestSHA string
		err       error
	}
	resolvedByLogicalKey := map[string]cachedSource{}
	for _, skill := range skills {
		if skill == nil || !skill.IsGitHub() {
			continue
		}
		if len(repoSources) > 0 {
			repoSource, err := git.RepoSource(skill.SourceURL)
			if err != nil {
				continue
			}
			if _, ok := repoSources[repoSource]; !ok {
				continue
			}
		}
		logicalKey, _ := skilldomain.LogicalKey(skill)
		resolved, ok := resolvedByLogicalKey[logicalKey]
		if !ok {
			dir, latestSHA, resolveErr := s.skillSource.ResolveCachedSource(coalesceContext(ctx), skill)
			resolved = cachedSource{dir: dir, latestSHA: latestSHA, err: resolveErr}
			resolvedByLogicalKey[logicalKey] = resolved
		}
		if resolved.err != nil {
			result.Failed = append(result.Failed, AutoUpdateFailure{SkillID: skill.ID, Name: skill.Name, Reason: resolved.err.Error()})
			s.recordUpdateFailure(skill, resolved.err.Error())
			s.logger.Errorf("orchestration auto update failed: source=%s skillID=%s name=%s resolve source err=%v", source, skill.ID, skill.Name, resolved.err)
			continue
		}
		if resolved.latestSHA == "" || resolved.latestSHA == skill.SourceSHA {
			continue
		}
		updated, err := s.UpdateInstalledSkill(ctx, UpdateInstalledSkillCommand{
			SkillID:           skill.ID,
			AgentProfiles:     cmd.AgentProfiles,
			TriggerAutoBackup: true,
			Trigger:           source,
		})
		if err != nil {
			result.Failed = append(result.Failed, AutoUpdateFailure{SkillID: skill.ID, Name: skill.Name, Reason: err.Error()})
			s.recordUpdateFailure(skill, err.Error())
			continue
		}
		result.Updated = append(result.Updated, updated.Skill)
		if updated.LocalEditsBackedUp {
			result.LocalEditsBackedUp = append(result.LocalEditsBackedUp, skill.ID)
		}
	}
	s.logger.Infof("orchestration auto update completed: source=%s updated=%d failed=%d", source, len(result.Updated), len(result.Failed))
	return result, nil
}

type RestoreSkillSnapshot struct {
	SourceSHA string
	UpdatedAt time.Time
}

type RestoreState struct {
	InstalledSkills map[string]RestoreSkillSnapshot
	StarredRepoURLs map[string]struct{}
}

type RestoreCompensationCommand struct {
	Before   RestoreState
	Source   string
	ProxyURL string
}

type RestoreCompensationResult struct {
	RestoredSkills []*skilldomain.InstalledSkill
	ClonedRepos    int
	FailedRepos    int
}

func (s *Service) CaptureRestoreState(context.Context) (RestoreState, error) {
	state := RestoreState{
		InstalledSkills: map[string]RestoreSkillSnapshot{},
		StarredRepoURLs: map[string]struct{}{},
	}

	if s.skillCatalog != nil {
		skills, err := s.skillCatalog.ListAll()
		if err != nil {
			return RestoreState{}, err
		}
		for _, skill := range skills {
			if key := restoreSkillKey(skill); key != "" {
				state.InstalledSkills[key] = RestoreSkillSnapshot{
					SourceSHA: strings.TrimSpace(skill.SourceSHA),
					UpdatedAt: skill.UpdatedAt,
				}
			}
		}
	}

	if s.starRepoStore != nil {
		repos, err := s.starRepoStore.Load()
		if err != nil {
			return RestoreState{}, err
		}
		for _, repo := range repos {
			if key := restoreRepoKey(repo.URL); key != "" {
				state.StarredRepoURLs[key] = struct{}{}
			}
		}
	}
	return state, nil
}

func (s *Service) CompensateRestore(ctx context.Context, cmd RestoreCompensationCommand) (RestoreCompensationResult, error) {
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return RestoreCompensationResult{}, err
	}
	source := strings.TrimSpace(cmd.Source)
	if source == "" {
		source = defaultRestoreSourceName
	}

	s.logger.Infof("orchestration restore compensation started: source=%s", source)
	restoredSkills, err := s.restoredOrUpdatedSkillsSince(cmd.Before)
	if err != nil {
		s.logger.Errorf("orchestration restore compensation failed: source=%s load restored skills failed: %v", source, err)
		return RestoreCompensationResult{}, err
	}
	result := RestoreCompensationResult{
		RestoredSkills: restoredSkills,
	}
	// Restored skills are not auto-installed: install records are device-local
	// and installation is an explicit per-skill action (issue #104).

	cloned, failed, err := s.cloneNewlyRestoredStarredRepos(ctx, cmd.Before, cmd.ProxyURL, source)
	if err != nil {
		s.logger.Errorf("orchestration restore compensation failed: source=%s clone restored repos failed: %v", source, err)
		return RestoreCompensationResult{}, err
	}
	result.ClonedRepos = cloned
	result.FailedRepos = failed
	s.logger.Infof("orchestration restore compensation completed: source=%s restoredSkills=%d clonedRepos=%d failedRepos=%d", source, len(restoredSkills), cloned, failed)
	return result, nil
}

func (s *Service) restoredOrUpdatedSkillsSince(before RestoreState) ([]*skilldomain.InstalledSkill, error) {
	skills, err := s.skillCatalog.ListAll()
	if err != nil {
		return nil, err
	}
	restored := make([]*skilldomain.InstalledSkill, 0, len(skills))
	for _, skill := range skills {
		key := restoreSkillKey(skill)
		if key == "" {
			continue
		}
		snapshot, existed := before.InstalledSkills[key]
		if existed && snapshot.SourceSHA == strings.TrimSpace(skill.SourceSHA) && snapshot.UpdatedAt.Equal(skill.UpdatedAt) {
			continue
		}
		restored = append(restored, skill)
	}
	return restored, nil
}

func (s *Service) cloneNewlyRestoredStarredRepos(ctx context.Context, before RestoreState, proxyURL, source string) (int, int, error) {
	if s.starRepoStore == nil {
		return 0, 0, nil
	}
	repos, err := s.starRepoStore.Load()
	if err != nil {
		return 0, 0, err
	}

	cloned := 0
	failed := 0
	changed := false
	for i := range repos {
		if !sourcedomain.NormalizeStarRepoKind(repos[i].Kind).IsBuiltin() || strings.TrimSpace(repos[i].LocalDir) == "" {
			continue
		}
		repoKey := restoreRepoKey(repos[i].URL)
		if repoKey == "" {
			continue
		}
		if _, existed := before.StarredRepoURLs[repoKey]; existed {
			continue
		}
		if hasClonedRepo(repos[i].LocalDir) {
			continue
		}
		if s.repoCloner == nil {
			failed++
			changed = true
			repos[i].SyncError = "repo cloner is not configured"
			continue
		}
		s.logger.Infof("orchestration restore repo clone started: source=%s repo=%s localDir=%s", source, repos[i].URL, repos[i].LocalDir)
		if err := s.repoCloner.CloneOrUpdate(coalesceContext(ctx), repos[i].URL, repos[i].LocalDir, proxyURL); err != nil {
			failed++
			changed = true
			repos[i].SyncError = err.Error()
			s.logger.Errorf("orchestration restore repo clone failed: source=%s repo=%s localDir=%s err=%v", source, repos[i].URL, repos[i].LocalDir, err)
			continue
		}
		cloned++
		changed = true
		repos[i].SyncError = ""
		repos[i].LastSync = s.now()
		s.logger.Infof("orchestration restore repo clone completed: source=%s repo=%s localDir=%s", source, repos[i].URL, repos[i].LocalDir)
	}

	if changed {
		if err := s.starRepoStore.Save(repos); err != nil {
			return cloned, failed, err
		}
	}
	return cloned, failed, nil
}

func restoreSkillKey(skill *skilldomain.InstalledSkill) string {
	if skill == nil {
		return ""
	}
	if logicalKey, err := skilldomain.LogicalKey(skill); err == nil && strings.TrimSpace(logicalKey) != "" {
		return "logical:" + logicalKey
	}
	id := strings.TrimSpace(skill.ID)
	if id == "" {
		return ""
	}
	return "instance:" + id
}

func restoreRepoKey(repoURL string) string {
	if normalized, err := git.CanonicalRepoURL(repoURL); err == nil && strings.TrimSpace(normalized) != "" {
		return normalized
	}
	return strings.TrimSpace(repoURL)
}

func hasClonedRepo(localDir string) bool {
	if strings.TrimSpace(localDir) == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(localDir, ".git")); err == nil {
		return true
	}
	return false
}
