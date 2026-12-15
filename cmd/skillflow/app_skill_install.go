package main

import (
	"os"
	"time"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/shinerio/skillflow/core/config"
	"github.com/shinerio/skillflow/core/orchestration"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

// SkillInstallTarget is one agent row of the manage-install dialog.
type SkillInstallTarget struct {
	AgentName       string `json:"agentName"`
	DisplayName     string `json:"displayName,omitempty"`
	AgentKind       string `json:"agentKind,omitempty"`
	HostID          string `json:"hostId,omitempty"`
	HostName        string `json:"hostName,omitempty"`
	IsLocal         bool   `json:"isLocal"`
	HostState       string `json:"hostState,omitempty"`
	SupportsSymlink bool   `json:"supportsSymlink"`
	Dir             string `json:"dir"`
	DirExists       bool   `json:"dirExists"`
}

func splitTargetKeys(keys []string) (localKeys, remoteKeys []string) {
	for _, k := range keys {
		ref := targetkey.Parse(k)
		if !ref.IsValid() {
			continue
		}
		if ref.IsLocal() {
			localKeys = append(localKeys, ref.AgentName)
		} else {
			remoteKeys = append(remoteKeys, ref.Key())
		}
	}
	return localKeys, remoteKeys
}

// ListSkillInstallTargets returns every enabled local and remote agent with a
// configured push directory.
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
		target := SkillInstallTarget{
			AgentName:       profile.Name,
			DisplayName:     profile.Name,
			AgentKind:       profile.Name,
			HostID:          targetkey.LocalHostID,
			IsLocal:         true,
			HostState:       string(remotehostdomain.StateConnected),
			SupportsSymlink: true,
			Dir:             profile.PushDir,
		}
		if info, statErr := os.Stat(profile.PushDir); statErr == nil && info.IsDir() {
			target.DirExists = true
		}
		targets = append(targets, target)
	}

	for _, rt := range orchestration.NewRemoteSkillOps(a.ensureRemoteHosts()).ListInstallTargets() {
		targets = append(targets, SkillInstallTarget{
			AgentName:       rt.AgentName,
			DisplayName:     rt.DisplayName,
			AgentKind:       rt.AgentKind,
			HostID:          rt.HostID,
			HostName:        rt.HostName,
			IsLocal:         false,
			HostState:       rt.HostState,
			SupportsSymlink: false,
			Dir:             rt.Dir,
			DirExists:       rt.DirExists,
		})
	}
	return targets, nil
}

// GetSkillInstallStatus returns the reconciled per-agent install state of one
// skill across both local and remote hosts.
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
	entries, err := a.newOrchestrationService().GetSkillInstallStatus(a.ctx, skillID, cfg.Agents)
	if err != nil {
		return nil, err
	}
	if a.storage != nil {
		if skill, getErr := a.storage.Get(skillID); getErr == nil {
			allSkills, _ := a.storage.ListAll()
			remoteEntries := orchestration.NewRemoteSkillOps(a.ensureRemoteHosts()).GetInstallStatus(skill, allSkills)
			entries = append(entries, remoteEntries...)
		}
	}
	return entries, nil
}

// InstallSkillToAgents installs (or refreshes) one skill into the selected
// local and/or remote agents. Remote agents always install via copy mode.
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
	localKeys, remoteKeys := splitTargetKeys(agentNames)
	mode := agentdomain.InstallMode(config.NormalizeSkillInstallMode(cfg.SkillInstallMode))
	a.logInfof("install skill to agents started: skillID=%s local=%d remote=%d mode=%s", skillID, len(localKeys), len(remoteKeys), mode)

	combined := orchestration.InstallSkillResult{}
	var firstErr error

	if len(localKeys) > 0 {
		res, lErr := a.newOrchestrationService().InstallSkillToAgents(a.ctx, orchestration.InstallSkillCommand{
			SkillID:       skillID,
			AgentNames:    localKeys,
			Mode:          mode,
			AgentProfiles: cfg.Agents,
		})
		if lErr != nil {
			firstErr = lErr
		} else {
			combined.Results = append(combined.Results, res.Results...)
			combined.Conflicts = append(combined.Conflicts, res.Conflicts...)
		}
	}

	if len(remoteKeys) > 0 {
		skill, getErr := a.storage.Get(skillID)
		if getErr != nil {
			if firstErr == nil {
				firstErr = getErr
			}
		} else {
			allSkills, _ := a.storage.ListAll()
			ctx, cancel := a.remoteOpContext(60 * time.Second)
			defer cancel()
			rRes, rErr := orchestration.NewRemoteSkillOps(a.ensureRemoteHosts()).InstallSkill(ctx, skill, allSkills, remoteKeys)
			combined.Results = append(combined.Results, rRes.Results...)
			combined.Conflicts = append(combined.Conflicts, rRes.Conflicts...)
			if rErr != nil && firstErr == nil {
				firstErr = rErr
			}
		}
	}

	if firstErr != nil && len(combined.Results) == 0 && len(combined.Conflicts) == 0 {
		a.logErrorf("install skill to agents failed: skillID=%s err=%v", skillID, firstErr)
		return combined, firstErr
	}
	a.logInfof("install skill to agents completed: skillID=%s installed=%d conflicts=%d", skillID, len(combined.Results), len(combined.Conflicts))
	return combined, firstErr
}

// UninstallSkillFromAgents removes one skill's managed installs from the
// selected local and/or remote agents.
func (a *App) UninstallSkillFromAgents(skillID string, agentNames []string) error {
	if shouldProxyAppMethodsToDaemon() {
		return a.invokeDaemonService("UninstallSkillFromAgents", []any{skillID, agentNames}, nil)
	}
	cfg, err := a.config.Load()
	if err != nil {
		return err
	}
	localKeys, remoteKeys := splitTargetKeys(agentNames)
	a.logInfof("uninstall skill from agents started: skillID=%s local=%d remote=%d", skillID, len(localKeys), len(remoteKeys))

	var firstErr error
	if len(localKeys) > 0 {
		if err := a.newOrchestrationService().UninstallSkillFromAgents(a.ctx, orchestration.UninstallSkillCommand{
			SkillID:       skillID,
			AgentNames:    localKeys,
			AgentProfiles: cfg.Agents,
		}); err != nil {
			firstErr = err
		}
	}
	if len(remoteKeys) > 0 {
		skill, getErr := a.storage.Get(skillID)
		if getErr != nil {
			if firstErr == nil {
				firstErr = getErr
			}
		} else {
			ctx, cancel := a.remoteOpContext(45 * time.Second)
			defer cancel()
			if err := orchestration.NewRemoteSkillOps(a.ensureRemoteHosts()).UninstallSkill(ctx, skill, remoteKeys); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	if firstErr != nil {
		a.logErrorf("uninstall skill from agents failed: skillID=%s err=%v", skillID, firstErr)
		return firstErr
	}
	a.logInfof("uninstall skill from agents completed: skillID=%s", skillID)
	return nil
}

// SyncOutdatedSkillsToHost pushes all library skills whose ContentHash has
// advanced past what is currently installed on hostID.
func (a *App) SyncOutdatedSkillsToHost(hostID string) ([]remotehostdomain.BatchTargetOpResult, error) {
	a.logInfof("sync outdated skills to remote host started: hostId=%s", hostID)
	skills, err := a.storage.ListAll()
	if err != nil {
		a.logErrorf("sync outdated skills failed: hostId=%s err=%v", hostID, err)
		return nil, err
	}
	ctx, cancel := a.remoteOpContext(120 * time.Second)
	defer cancel()
	results, err := orchestration.NewRemoteSkillOps(a.ensureRemoteHosts()).SyncOutdatedSkillsToHost(ctx, hostID, skills)
	if err != nil {
		a.logErrorf("sync outdated skills failed: hostId=%s err=%v", hostID, err)
		return nil, err
	}
	a.logInfof("sync outdated skills completed: hostId=%s count=%d", hostID, len(results))
	return results, nil
}

// ReadAgentSkillFile reads SKILL.md for either a local or remote agent skill path.
func (a *App) ReadAgentSkillFile(agentName, skillPath string) (string, error) {
	ref := targetkey.Parse(agentName)
	if ref.IsLocal() {
		return a.ReadSkillFileContent(skillPath)
	}
	ctx, cancel := a.remoteOpContext(20 * time.Second)
	defer cancel()
	return orchestration.NewRemoteSkillOps(a.ensureRemoteHosts()).ReadRemoteSkillFile(ctx, ref.Key(), skillPath)
}
