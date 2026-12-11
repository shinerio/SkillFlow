package main

import (
	"os"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/shinerio/skillflow/core/config"
	"github.com/shinerio/skillflow/core/orchestration"
)

// SkillInstallTarget is one agent row of the manage-install dialog.
type SkillInstallTarget struct {
	AgentName string `json:"agentName"`
	Dir       string `json:"dir"`
	DirExists bool   `json:"dirExists"`
}

// ListSkillInstallTargets returns every enabled agent with a configured push
// directory (built-in defaults included), mirroring ListSubagentInstallTargets.
func (a *App) ListSkillInstallTargets() ([]SkillInstallTarget, error) {
	if shouldProxyAppMethodsToDaemon() {
		var targets []SkillInstallTarget
		if err := a.invokeDaemonService("ListSkillInstallTargets", nil, &targets); err != nil {
			return nil, err
		}
		return targets, nil
	}
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	targets := make([]SkillInstallTarget, 0, len(cfg.Agents))
	for _, profile := range cfg.Agents {
		if !profile.Enabled || profile.PushDir == "" {
			continue
		}
		target := SkillInstallTarget{AgentName: profile.Name, Dir: profile.PushDir}
		if info, statErr := os.Stat(profile.PushDir); statErr == nil && info.IsDir() {
			target.DirExists = true
		}
		targets = append(targets, target)
	}
	return targets, nil
}

// GetSkillInstallStatus returns the reconciled per-agent install state of one
// skill, including same-name conflict flags for the manage-install dialog.
func (a *App) GetSkillInstallStatus(skillID string) ([]orchestration.SkillInstallStatusEntry, error) {
	if shouldProxyAppMethodsToDaemon() {
		var entries []orchestration.SkillInstallStatusEntry
		if err := a.invokeDaemonService("GetSkillInstallStatus", skillID, &entries); err != nil {
			return nil, err
		}
		return entries, nil
	}
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	return a.newOrchestrationService().GetSkillInstallStatus(a.ctx, skillID, cfg.Agents)
}

// InstallSkillToAgents installs (or refreshes) one skill into the selected
// agents using the global install mode. Same-name conflicts are returned
// structured instead of installed.
func (a *App) InstallSkillToAgents(skillID string, agentNames []string) (orchestration.InstallSkillResult, error) {
	if shouldProxyAppMethodsToDaemon() {
		var result orchestration.InstallSkillResult
		if err := a.invokeDaemonService("InstallSkillToAgents", []any{skillID, agentNames}, &result); err != nil {
			return result, err
		}
		return result, nil
	}
	cfg, err := a.config.Load()
	if err != nil {
		return orchestration.InstallSkillResult{}, err
	}
	mode := agentdomain.InstallMode(config.NormalizeSkillInstallMode(cfg.SkillInstallMode))
	a.logInfof("install skill to agents started: skillID=%s agents=%d mode=%s", skillID, len(agentNames), mode)
	result, err := a.newOrchestrationService().InstallSkillToAgents(a.ctx, orchestration.InstallSkillCommand{
		SkillID:       skillID,
		AgentNames:    agentNames,
		Mode:          mode,
		AgentProfiles: cfg.Agents,
	})
	if err != nil {
		a.logErrorf("install skill to agents failed: skillID=%s err=%v", skillID, err)
		return orchestration.InstallSkillResult{}, err
	}
	a.logInfof("install skill to agents completed: skillID=%s installed=%d conflicts=%d", skillID, len(result.Results), len(result.Conflicts))
	return result, nil
}

// UninstallSkillFromAgents removes one skill's managed installs from the
// selected agents (links removed without touching library content).
func (a *App) UninstallSkillFromAgents(skillID string, agentNames []string) error {
	if shouldProxyAppMethodsToDaemon() {
		return a.invokeDaemonService("UninstallSkillFromAgents", []any{skillID, agentNames}, nil)
	}
	cfg, err := a.config.Load()
	if err != nil {
		return err
	}
	a.logInfof("uninstall skill from agents started: skillID=%s agents=%d", skillID, len(agentNames))
	if err := a.newOrchestrationService().UninstallSkillFromAgents(a.ctx, orchestration.UninstallSkillCommand{
		SkillID:       skillID,
		AgentNames:    agentNames,
		AgentProfiles: cfg.Agents,
	}); err != nil {
		a.logErrorf("uninstall skill from agents failed: skillID=%s err=%v", skillID, err)
		return err
	}
	a.logInfof("uninstall skill from agents completed: skillID=%s", skillID)
	return nil
}