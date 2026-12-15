package orchestration

import (
	"context"
	"fmt"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
)

// InstallNameConflict reports an agent rejected because another library skill
// with the same name is already installed there (PushDir/<name> is unique).
type InstallNameConflict struct {
	AgentName       string `json:"agentName"`
	ExistingSkillID string `json:"existingSkillId"`
	ExistingCategory string `json:"existingCategory"`
}

type InstallSkillCommand struct {
	SkillID       string
	AgentNames    []string
	Mode          agentdomain.InstallMode
	AgentProfiles []agentdomain.AgentProfile
}

type InstallSkillResult struct {
	Results   []agentdomain.InstallResult
	Conflicts []InstallNameConflict
}

// InstallSkillToAgents coordinates one skill's install across contexts: the
// skill comes from skillcatalog, same-name conflicts are checked against the
// install registry, and agentintegration performs the install.
func (s *Service) InstallSkillToAgents(ctx context.Context, cmd InstallSkillCommand) (InstallSkillResult, error) {
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return InstallSkillResult{}, err
	}
	if err := requireDependency(s.agentIntegration, "agent integration service"); err != nil {
		return InstallSkillResult{}, err
	}
	unlock := s.lockSkill(cmd.SkillID)
	defer unlock()

	skill, err := s.skillCatalog.Get(cmd.SkillID)
	if err != nil {
		return InstallSkillResult{}, err
	}
	eligible, conflicts, err := s.filterSameNameConflicts(skill, cmd.AgentNames)
	if err != nil {
		return InstallSkillResult{}, err
	}
	result := InstallSkillResult{Conflicts: conflicts}
	if len(eligible) == 0 {
		return result, nil
	}
	s.logger.Infof("orchestration install skill started: skillID=%s name=%s agents=%d mode=%s", skill.ID, skill.Name, len(eligible), cmd.Mode)
	results, err := s.agentIntegration.InstallSkillToAgents(coalesceContext(ctx), cmd.AgentProfiles, skill, eligible, cmd.Mode)
	if err != nil {
		s.logger.Errorf("orchestration install skill failed: skillID=%s name=%s err=%v", skill.ID, skill.Name, err)
		return InstallSkillResult{}, err
	}
	result.Results = results
	s.logger.Infof("orchestration install skill completed: skillID=%s name=%s installed=%d conflicts=%d", skill.ID, skill.Name, len(results), len(conflicts))
	return result, nil
}

type UninstallSkillCommand struct {
	SkillID       string
	AgentNames    []string
	AgentProfiles []agentdomain.AgentProfile
}

func (s *Service) UninstallSkillFromAgents(ctx context.Context, cmd UninstallSkillCommand) error {
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return err
	}
	if err := requireDependency(s.agentIntegration, "agent integration service"); err != nil {
		return err
	}
	unlock := s.lockSkill(cmd.SkillID)
	defer unlock()

	skill, err := s.skillCatalog.Get(cmd.SkillID)
	if err != nil {
		return err
	}
	s.logger.Infof("orchestration uninstall skill started: skillID=%s name=%s agents=%d", skill.ID, skill.Name, len(cmd.AgentNames))
	if err := s.agentIntegration.UninstallSkillFromAgents(cmd.AgentProfiles, skill, cmd.AgentNames); err != nil {
		s.logger.Errorf("orchestration uninstall skill failed: skillID=%s name=%s err=%v", skill.ID, skill.Name, err)
		return err
	}
	s.logger.Infof("orchestration uninstall skill completed: skillID=%s name=%s", skill.ID, skill.Name)
	return nil
}

// SkillInstallStatusEntry is one agent row of the manage-install dialog.
type SkillInstallStatusEntry struct {
	agentdomain.AgentInstallState
	NameConflict    bool   `json:"nameConflict"`
	ConflictSkillID string `json:"conflictSkillId,omitempty"`
	Outdated        bool   `json:"outdated,omitempty"`
	DisplayName     string `json:"displayName,omitempty"`
	AgentKind       string `json:"agentKind,omitempty"`
	HostID          string `json:"hostId,omitempty"`
	HostName        string `json:"hostName,omitempty"`
	HostState       string `json:"hostState,omitempty"`
	IsLocal         bool   `json:"isLocal"`
}

func (s *Service) GetSkillInstallStatus(ctx context.Context, skillID string, profiles []agentdomain.AgentProfile) ([]SkillInstallStatusEntry, error) {
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return nil, err
	}
	if err := requireDependency(s.agentIntegration, "agent integration service"); err != nil {
		return nil, err
	}
	skill, err := s.skillCatalog.Get(skillID)
	if err != nil {
		return nil, err
	}
	states, err := s.agentIntegration.SkillInstallStatus(profiles, skill)
	if err != nil {
		return nil, err
	}
	allSkills, err := s.skillCatalog.ListAll()
	if err != nil {
		return nil, err
	}
	records, err := s.agentIntegration.InstallRecords()
	if err != nil {
		return nil, err
	}
	entries := make([]SkillInstallStatusEntry, 0, len(states))
	for _, state := range states {
		entry := SkillInstallStatusEntry{
			AgentInstallState: state,
			DisplayName:       state.AgentName,
			AgentKind:         state.AgentName,
			HostID:            "local",
			HostState:         "connected",
			IsLocal:           true,
		}
		for _, other := range allSkills {
			if other == nil || other.ID == skill.ID || other.Name != skill.Name {
				continue
			}
			if _, ok := records[other.ID][state.AgentName]; ok {
				entry.NameConflict = true
				entry.ConflictSkillID = other.ID
				break
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// filterSameNameConflicts splits requested agents into eligible ones and
// conflicts where a different library skill with the same name is installed.
func (s *Service) filterSameNameConflicts(skill *skilldomain.InstalledSkill, agentNames []string) ([]string, []InstallNameConflict, error) {
	allSkills, err := s.skillCatalog.ListAll()
	if err != nil {
		return nil, nil, err
	}
	records, err := s.agentIntegration.InstallRecords()
	if err != nil {
		return nil, nil, err
	}
	sameName := make([]*skilldomain.InstalledSkill, 0)
	for _, other := range allSkills {
		if other != nil && other.ID != skill.ID && other.Name == skill.Name {
			sameName = append(sameName, other)
		}
	}
	eligible := make([]string, 0, len(agentNames))
	conflicts := make([]InstallNameConflict, 0)
	for _, agentName := range agentNames {
		conflict := false
		for _, other := range sameName {
			if _, ok := records[other.ID][agentName]; ok {
				conflicts = append(conflicts, InstallNameConflict{
					AgentName:        agentName,
					ExistingSkillID:  other.ID,
					ExistingCategory: other.Category,
				})
				conflict = true
				break
			}
		}
		if !conflict {
			eligible = append(eligible, agentName)
		}
	}
	return eligible, conflicts, nil
}

// DeleteSkillWithInstalls deletes a library skill and cleans up its managed
// symlinks and records first (copy installs are kept, subagent-parity).
func (s *Service) DeleteSkillWithInstalls(ctx context.Context, skillID string, profiles []agentdomain.AgentProfile) error {
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return err
	}
	unlock := s.lockSkill(skillID)
	defer unlock()

	skill, err := s.skillCatalog.Get(skillID)
	if err != nil {
		return err
	}
	if s.agentIntegration != nil {
		if err := s.agentIntegration.CleanupSkillInstalls(profiles, skill); err != nil {
			s.logger.Errorf("orchestration delete skill cleanup failed: skillID=%s name=%s err=%v", skillID, skill.Name, err)
			return err
		}
	}
	if err := s.skillCatalog.Delete(skillID); err != nil {
		s.logger.Errorf("orchestration delete skill failed: skillID=%s name=%s err=%v", skillID, skill.Name, err)
		return err
	}
	s.logger.Infof("orchestration delete skill completed: skillID=%s name=%s", skillID, skill.Name)
	return nil
}

// MoveSkillCategory moves a skill and repairs managed symlinks whose absolute
// target changed with the library path.
func (s *Service) MoveSkillCategory(ctx context.Context, skillID, category string, profiles []agentdomain.AgentProfile) error {
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return err
	}
	unlock := s.lockSkill(skillID)
	defer unlock()

	if err := s.skillCatalog.MoveCategory(skillID, category); err != nil {
		return err
	}
	return s.repairSkillLinksAfterPathChange(skillID, profiles)
}

// RenameSkillCategory renames a category directory and repairs managed
// symlinks for every skill whose path changed.
func (s *Service) RenameSkillCategory(ctx context.Context, oldName, newName string, profiles []agentdomain.AgentProfile) error {
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return err
	}
	if err := s.skillCatalog.RenameCategory(oldName, newName); err != nil {
		return err
	}
	if s.agentIntegration == nil {
		return nil
	}
	skills, err := s.skillCatalog.ListAll()
	if err != nil {
		return err
	}
	for _, skill := range skills {
		if skill == nil || skill.Category != newName {
			continue
		}
		if err := s.agentIntegration.RepairSkillLinks(profiles, skill); err != nil {
			s.logger.Errorf("orchestration rename category link repair failed: category=%s skillID=%s err=%v", newName, skill.ID, err)
			return err
		}
	}
	return nil
}

func (s *Service) repairSkillLinksAfterPathChange(skillID string, profiles []agentdomain.AgentProfile) error {
	if s.agentIntegration == nil {
		return nil
	}
	skill, err := s.skillCatalog.Get(skillID)
	if err != nil {
		return err
	}
	if err := s.agentIntegration.RepairSkillLinks(profiles, skill); err != nil {
		s.logger.Errorf("orchestration move skill link repair failed: skillID=%s err=%v", skillID, err)
		return err
	}
	return nil
}

// ReconcileSkillInstalls aligns install records with the filesystem at startup.
func (s *Service) ReconcileSkillInstalls(profiles []agentdomain.AgentProfile) error {
	if s.agentIntegration == nil {
		return nil
	}
	if err := requireDependency(s.skillCatalog, "skill catalog service"); err != nil {
		return err
	}
	skills, err := s.skillCatalog.ListAll()
	if err != nil {
		return err
	}
	if err := s.agentIntegration.ReconcileInstalls(profiles, skills); err != nil {
		return fmt.Errorf("reconcile skill installs: %w", err)
	}
	return nil
}

