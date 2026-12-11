package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/shinerio/skillflow/core/platform/fscopy"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
)

// Install records are the source of truth for "installed to agent" state.
// Filesystem reconciliation keeps records honest: dead records are dropped,
// stale managed links are repaired, and links pointing into the library are
// adopted. Real directories are never adopted at runtime — only the one-time
// startup cutover does that (see core/platform/upgrade).

func (s *Service) installReady() error {
	if s.installs == nil || s.links == nil {
		return fmt.Errorf("skill install repository is not configured")
	}
	return nil
}

func (s *Service) loadRegistry() (domain.InstallRegistry, error) {
	registry, err := s.installs.Load()
	if err != nil {
		return registry, err
	}
	if registry.Installs == nil {
		registry.Installs = map[string]map[string]domain.SkillInstall{}
	}
	return registry, nil
}

func setInstallRecord(registry domain.InstallRegistry, skillID, agentName string, mode domain.InstallMode) {
	if registry.Installs == nil {
		registry.Installs = map[string]map[string]domain.SkillInstall{}
	}
	if registry.Installs[skillID] == nil {
		registry.Installs[skillID] = map[string]domain.SkillInstall{}
	}
	registry.Installs[skillID][agentName] = domain.SkillInstall{Mode: mode, InstalledAt: time.Now()}
}

func dropInstallRecord(registry domain.InstallRegistry, skillID, agentName string) {
	agents := registry.Installs[skillID]
	if agents == nil {
		return
	}
	delete(agents, agentName)
	if len(agents) == 0 {
		delete(registry.Installs, skillID)
	}
}

// removeInstallTarget removes a link without touching its target content, or
// removes a real directory tree.
func (s *Service) removeInstallTarget(target string) error {
	if s.links.IsLink(target) {
		return os.Remove(target)
	}
	return os.RemoveAll(target)
}

// InstallSkillToAgents installs (or refreshes) one skill into the selected
// agents using the given global mode. Agents verified not to follow links are
// downgraded to copy; link creation failures also fall back to copy. Existing
// unmanaged same-name content is overwritten (the UI warns before confirming).
func (s *Service) InstallSkillToAgents(ctx context.Context, profiles []domain.AgentProfile, skill *skilldomain.InstalledSkill, agentNames []string, mode domain.InstallMode) ([]domain.InstallResult, error) {
	if err := s.installReady(); err != nil {
		return nil, err
	}
	if skill == nil || strings.TrimSpace(skill.ID) == "" || strings.TrimSpace(skill.Path) == "" {
		return nil, fmt.Errorf("invalid skill for install")
	}
	if len(agentNames) == 0 {
		return nil, fmt.Errorf("no agents selected for install")
	}
	s.installMu.Lock()
	defer s.installMu.Unlock()

	registry, err := s.loadRegistry()
	if err != nil {
		return nil, err
	}
	mode = domain.NormalizeInstallMode(mode)

	results := make([]domain.InstallResult, 0, len(agentNames))
	for _, agentName := range agentNames {
		profile, ok := FindProfile(profiles, agentName)
		if !ok {
			return nil, fmt.Errorf("unknown agent: %s", agentName)
		}
		if strings.TrimSpace(profile.PushDir) == "" {
			return nil, fmt.Errorf("智能体 %s 未配置推送路径", agentName)
		}
		result, err := s.installOne(ctx, registry, profile, skill, mode)
		if err != nil {
			return nil, fmt.Errorf("install skill %s to agent %s: %w", skill.Name, agentName, err)
		}
		results = append(results, result)
	}
	if err := s.installs.Save(registry); err != nil {
		return nil, err
	}
	return results, nil
}

func (s *Service) installOne(_ context.Context, registry domain.InstallRegistry, profile domain.AgentProfile, skill *skilldomain.InstalledSkill, mode domain.InstallMode) (domain.InstallResult, error) {
	result := domain.InstallResult{AgentName: profile.Name, Mode: mode}
	effective := mode
	if domain.AgentLinkSupport(profile.Name) == domain.LinkSupportNever {
		effective = domain.InstallModeCopy
	}
	target := filepath.Join(profile.PushDir, skill.Name)

	if _, err := os.Lstat(target); err == nil {
		_, managed := registry.Installs[skill.ID][profile.Name]
		ownedLink := s.links.IsLink(target) && s.links.PointsTo(target, skill.Path)
		if !managed && !ownedLink {
			result.OverwroteUnmanaged = true
		}
		if err := s.removeInstallTarget(target); err != nil {
			return result, err
		}
	} else if !os.IsNotExist(err) {
		return result, err
	}

	if err := os.MkdirAll(profile.PushDir, 0o755); err != nil {
		return result, err
	}

	actual := effective
	if effective == domain.InstallModeSymlink {
		if err := s.links.Create(skill.Path, target); err != nil {
			result.Downgraded = true
			actual = domain.InstallModeCopy
		}
	}
	if actual == domain.InstallModeCopy {
		if err := fscopy.Dir(skill.Path, target); err != nil {
			if result.Downgraded {
				return result, fmt.Errorf("symlink creation failed and copy fallback failed: %w", err)
			}
			return result, err
		}
	}
	result.Mode = actual
	setInstallRecord(registry, skill.ID, profile.Name, actual)
	return result, nil
}

// UninstallSkillFromAgents removes the skill from the selected agents. Links
// are removed without touching library content; copy directories are removed
// only when a managed install record exists, so unmanaged user content is
// never deleted by uninstall.
func (s *Service) UninstallSkillFromAgents(profiles []domain.AgentProfile, skill *skilldomain.InstalledSkill, agentNames []string) error {
	if err := s.installReady(); err != nil {
		return err
	}
	if skill == nil || strings.TrimSpace(skill.ID) == "" {
		return fmt.Errorf("invalid skill for uninstall")
	}
	s.installMu.Lock()
	defer s.installMu.Unlock()

	registry, err := s.loadRegistry()
	if err != nil {
		return err
	}
	for _, agentName := range agentNames {
		profile, ok := FindProfile(profiles, agentName)
		if !ok {
			return fmt.Errorf("unknown agent: %s", agentName)
		}
		if strings.TrimSpace(profile.PushDir) == "" {
			return fmt.Errorf("智能体 %s 未配置推送路径", agentName)
		}
		target := filepath.Join(profile.PushDir, skill.Name)
		_, hasRecord := registry.Installs[skill.ID][profile.Name]
		if info, err := os.Lstat(target); err == nil {
			switch {
			case s.links.IsLink(target):
				if hasRecord || s.links.PointsTo(target, skill.Path) {
					if err := os.Remove(target); err != nil {
						return err
					}
				}
			case info.IsDir():
				if hasRecord {
					if err := os.RemoveAll(target); err != nil {
						return err
					}
				}
			default:
				if hasRecord {
					if err := os.Remove(target); err != nil {
						return err
					}
				}
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		dropInstallRecord(registry, skill.ID, profile.Name)
	}
	return s.installs.Save(registry)
}

// SkillInstallStatus returns the reconciled install state of one skill across
// all agents with a configured push dir. It repairs stale managed links and
// adopts owned links as a side effect.
func (s *Service) SkillInstallStatus(profiles []domain.AgentProfile, skill *skilldomain.InstalledSkill) ([]domain.AgentInstallState, error) {
	if err := s.installReady(); err != nil {
		return nil, err
	}
	if skill == nil || strings.TrimSpace(skill.ID) == "" {
		return nil, fmt.Errorf("invalid skill for install status")
	}
	s.installMu.Lock()
	defer s.installMu.Unlock()

	registry, err := s.loadRegistry()
	if err != nil {
		return nil, err
	}
	changed := false
	states := make([]domain.AgentInstallState, 0, len(profiles))
	for _, profile := range profiles {
		if strings.TrimSpace(profile.PushDir) == "" {
			continue
		}
		if s.reconcileOne(registry, profile, skill) {
			changed = true
		}
		state := domain.AgentInstallState{AgentName: profile.Name, Dir: profile.PushDir}
		if info, err := os.Stat(profile.PushDir); err == nil && info.IsDir() {
			state.DirExists = true
		}
		target := filepath.Join(profile.PushDir, skill.Name)
		record, hasRecord := registry.Installs[skill.ID][profile.Name]
		if info, err := os.Lstat(target); err == nil {
			switch {
			case s.links.IsLink(target):
				if s.links.PointsTo(target, skill.Path) {
					state.Installed = true
					state.Mode = domain.InstallModeSymlink
				} else {
					state.ForeignLink = true
					state.UnmanagedExists = true
				}
			case info.IsDir():
				if hasRecord {
					state.Installed = true
					state.Mode = record.Mode
				} else {
					state.UnmanagedExists = true
				}
			}
		}
		if state.Installed && hasRecord {
			state.Mode = record.Mode
		}
		states = append(states, state)
	}
	if changed {
		if err := s.installs.Save(registry); err != nil {
			return nil, err
		}
	}
	return states, nil
}

// InstallRecords exposes the raw registry for cross-context read composition
// (card installed-agent icons, same-name conflict checks).
func (s *Service) InstallRecords() (map[string]map[string]domain.SkillInstall, error) {
	if err := s.installReady(); err != nil {
		return nil, err
	}
	registry, err := s.loadRegistry()
	if err != nil {
		return nil, err
	}
	return registry.Installs, nil
}

// ReconcileInstalls reconciles every installed skill against every configured
// agent and prunes records whose skill or agent no longer exists. Intended for
// startup.
func (s *Service) ReconcileInstalls(profiles []domain.AgentProfile, skills []*skilldomain.InstalledSkill) error {
	if err := s.installReady(); err != nil {
		return err
	}
	s.installMu.Lock()
	defer s.installMu.Unlock()

	registry, err := s.loadRegistry()
	if err != nil {
		return err
	}
	skillByID := make(map[string]*skilldomain.InstalledSkill, len(skills))
	for _, skill := range skills {
		if skill != nil {
			skillByID[skill.ID] = skill
		}
	}
	changed := false
	for skillID, agents := range registry.Installs {
		if _, ok := skillByID[skillID]; !ok {
			delete(registry.Installs, skillID)
			changed = true
			continue
		}
		for agentName := range agents {
			if _, ok := FindProfile(profiles, agentName); !ok {
				dropInstallRecord(registry, skillID, agentName)
				changed = true
			}
		}
	}
	for _, skill := range skills {
		if skill == nil {
			continue
		}
		for _, profile := range profiles {
			if s.reconcileOne(registry, profile, skill) {
				changed = true
			}
		}
	}
	if changed {
		return s.installs.Save(registry)
	}
	return nil
}

// reconcileOne aligns one skill x agent record with the filesystem. It never
// adopts real directories (only the one-time cutover does) and never drops
// records while the push dir root is missing (unmounted drive guard).
func (s *Service) reconcileOne(registry domain.InstallRegistry, profile domain.AgentProfile, skill *skilldomain.InstalledSkill) bool {
	if skill == nil || strings.TrimSpace(profile.PushDir) == "" {
		return false
	}
	if _, err := os.Stat(profile.PushDir); err != nil {
		return false
	}
	target := filepath.Join(profile.PushDir, skill.Name)
	record, hasRecord := registry.Installs[skill.ID][profile.Name]
	info, err := os.Lstat(target)
	if err != nil {
		if hasRecord {
			dropInstallRecord(registry, skill.ID, profile.Name)
			return true
		}
		return false
	}

	if s.links.IsLink(target) {
		if hasRecord {
			if !s.links.PointsTo(target, skill.Path) {
				// Stale managed link (category move / storage relocation): repair.
				_ = os.Remove(target)
				if err := s.links.Create(skill.Path, target); err != nil {
					if fscopy.Dir(skill.Path, target) == nil {
						setInstallRecord(registry, skill.ID, profile.Name, domain.InstallModeCopy)
						return true
					}
					return false
				}
			}
			if record.Mode != domain.InstallModeSymlink {
				setInstallRecord(registry, skill.ID, profile.Name, domain.InstallModeSymlink)
				return true
			}
			return false
		}
		if s.links.PointsTo(target, skill.Path) {
			setInstallRecord(registry, skill.ID, profile.Name, domain.InstallModeSymlink)
			return true
		}
		return false
	}

	if info.IsDir() {
		if hasRecord && record.Mode != domain.InstallModeCopy {
			setInstallRecord(registry, skill.ID, profile.Name, domain.InstallModeCopy)
			return true
		}
		return false
	}

	if hasRecord {
		dropInstallRecord(registry, skill.ID, profile.Name)
		return true
	}
	return false
}

// RefreshManagedInstalls force-refreshes recorded installs after a library
// skill update: copy installs are recopied, symlink installs only need a
// health check because library content propagates through the link.
func (s *Service) RefreshManagedInstalls(ctx context.Context, profiles []domain.AgentProfile, skill *skilldomain.InstalledSkill) error {
	if err := s.installReady(); err != nil {
		return err
	}
	if skill == nil || strings.TrimSpace(skill.ID) == "" {
		return fmt.Errorf("invalid skill for install refresh")
	}
	s.installMu.Lock()
	defer s.installMu.Unlock()

	registry, err := s.loadRegistry()
	if err != nil {
		return err
	}
	changed := false
	for agentName, record := range registry.Installs[skill.ID] {
		profile, ok := FindProfile(profiles, agentName)
		if !ok {
			dropInstallRecord(registry, skill.ID, agentName)
			changed = true
			continue
		}
		if strings.TrimSpace(profile.PushDir) == "" {
			continue
		}
		if _, err := os.Stat(profile.PushDir); err != nil {
			continue
		}
		target := filepath.Join(profile.PushDir, skill.Name)
		if record.Mode == domain.InstallModeSymlink {
			if s.links.IsLink(target) && s.links.PointsTo(target, skill.Path) {
				continue
			}
			if _, err := os.Lstat(target); err == nil {
				if err := s.removeInstallTarget(target); err != nil {
					return err
				}
			}
			if err := s.links.Create(skill.Path, target); err != nil {
				if err := fscopy.Dir(skill.Path, target); err != nil {
					return err
				}
				setInstallRecord(registry, skill.ID, agentName, domain.InstallModeCopy)
				changed = true
			}
			continue
		}
		if _, err := os.Lstat(target); err == nil {
			if err := s.removeInstallTarget(target); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := fscopy.Dir(skill.Path, target); err != nil {
			return err
		}
	}
	if changed {
		return s.installs.Save(registry)
	}
	return nil
}

// RepairSkillLinks recreates managed symlinks whose target no longer matches
// the library path (after category move/rename or storage relocation). Copy
// installs are left untouched.
func (s *Service) RepairSkillLinks(profiles []domain.AgentProfile, skill *skilldomain.InstalledSkill) error {
	if err := s.installReady(); err != nil {
		return err
	}
	if skill == nil || strings.TrimSpace(skill.ID) == "" {
		return fmt.Errorf("invalid skill for link repair")
	}
	s.installMu.Lock()
	defer s.installMu.Unlock()

	registry, err := s.loadRegistry()
	if err != nil {
		return err
	}
	changed := false
	for agentName, record := range registry.Installs[skill.ID] {
		if record.Mode != domain.InstallModeSymlink {
			continue
		}
		profile, ok := FindProfile(profiles, agentName)
		if !ok || strings.TrimSpace(profile.PushDir) == "" {
			continue
		}
		target := filepath.Join(profile.PushDir, skill.Name)
		if s.links.IsLink(target) && s.links.PointsTo(target, skill.Path) {
			continue
		}
		if _, err := os.Lstat(target); err == nil {
			if err := s.removeInstallTarget(target); err != nil {
				return err
			}
		}
		if err := s.links.Create(skill.Path, target); err != nil {
			if err := fscopy.Dir(skill.Path, target); err != nil {
				return err
			}
			setInstallRecord(registry, skill.ID, agentName, domain.InstallModeCopy)
			changed = true
		}
	}
	if changed {
		return s.installs.Save(registry)
	}
	return nil
}

// CleanupSkillInstalls removes managed symlinks pointing at the skill and all
// install records when a library skill is deleted. Copy installs are kept on
// disk (subagent-parity delete semantics) but become unmanaged.
func (s *Service) CleanupSkillInstalls(profiles []domain.AgentProfile, skill *skilldomain.InstalledSkill) error {
	if err := s.installReady(); err != nil {
		return err
	}
	if skill == nil || strings.TrimSpace(skill.ID) == "" {
		return fmt.Errorf("invalid skill for install cleanup")
	}
	s.installMu.Lock()
	defer s.installMu.Unlock()

	registry, err := s.loadRegistry()
	if err != nil {
		return err
	}
	for _, profile := range profiles {
		if strings.TrimSpace(profile.PushDir) == "" {
			continue
		}
		target := filepath.Join(profile.PushDir, skill.Name)
		if s.links.IsLink(target) && s.links.PointsTo(target, skill.Path) {
			if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	delete(registry.Installs, skill.ID)
	return s.installs.Save(registry)
}