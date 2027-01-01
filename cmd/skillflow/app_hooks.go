package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	agentapp "github.com/shinerio/skillflow/core/agentintegration/app"
	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	hookapp "github.com/shinerio/skillflow/core/hookcatalog/app"
	hookdomain "github.com/shinerio/skillflow/core/hookcatalog/domain"
	hookadapters "github.com/shinerio/skillflow/core/hookcatalog/infra/adapters"
	hookrepo "github.com/shinerio/skillflow/core/hookcatalog/infra/repository"
	"github.com/shinerio/skillflow/core/orchestration"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

func (a *App) ensureHookDryRunSem() chan struct{} {
	a.hookDryRunMu.Lock()
	defer a.hookDryRunMu.Unlock()
	if a.hookDryRunSem == nil {
		a.hookDryRunSem = make(chan struct{}, 4)
	}
	return a.hookDryRunSem
}

func (a *App) hookServiceAndTargets() (*hookapp.Service, []hookapp.AgentTarget, error) {
	cfg, err := a.config.Load()
	if err != nil {
		return nil, nil, err
	}
	root := a.newBackupService().BackupRootDir(a.backupProfile(cfg))
	backupDir := filepath.Join(a.dataDir(), "runtime", "hooks-backups")
	svc := hookapp.NewService(
		hookrepo.NewFilesystemRepository(root, a.ensureVault()),
		hookadapters.NewRegistry(),
		backupDir,
	).WithMinDryRunInterval(0).WithDryRunSemaphore(a.ensureHookDryRunSem())
	return svc, toHookAgentTargets(cfg.Agents), nil
}

func toHookAgentTargets(profiles []agentdomain.AgentProfile) []hookapp.AgentTarget {
	targets := make([]hookapp.AgentTarget, 0, len(profiles))
	for _, p := range profiles {
		targets = append(targets, hookapp.AgentTarget{
			Name:            p.Name,
			HooksConfigPath: p.HooksConfigPath,
			Enabled:         p.Enabled,
			Custom:          p.Custom,
		})
	}
	return targets
}

func (a *App) remoteHooksOps() *orchestration.RemoteHooksOps {
	backupDir := filepath.Join(a.dataDir(), "runtime", "hooks-backups")
	return orchestration.NewRemoteHooksOps(a.ensureRemoteHosts(), backupDir)
}

func (a *App) syncHooksAutoPushAgents() {
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("hooks auto sync failed: load config failed: %v", err)
		return
	}
	results, err := svc.SyncAutoPushTargets(targets)
	if err != nil {
		a.logErrorf("hooks auto sync failed: %v", err)
		return
	}
	for _, r := range results {
		if !r.Success {
			a.logErrorf("hooks auto sync agent failed: agent=%s conflicts=%d err=%s", r.AgentName, len(r.Conflicts), r.Error)
		} else {
			a.logInfof("hooks auto sync agent completed: agent=%s managed=%d warnings=%d", r.AgentName, r.ManagedCount, len(r.Warnings))
		}
	}
	ctx, cancel := a.remoteOpContext(30 * time.Second)
	defer cancel()
	for _, r := range a.remoteHooksOps().SyncConnectedAutoPushTargets(ctx, svc) {
		if !r.Success {
			a.logErrorf("hooks remote auto sync agent failed: agent=%s conflicts=%d err=%s", r.AgentName, len(r.Conflicts), r.Error)
		} else {
			a.logInfof("hooks remote auto sync agent completed: agent=%s managed=%d warnings=%d", r.AgentName, r.ManagedCount, len(r.Warnings))
		}
	}
}

func (a *App) ListHooks() ([]*hookapp.HookSummary, error) {
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("list hooks failed: %v", err)
		return nil, err
	}
	list, err := svc.ListHooks(targets)
	if err != nil {
		a.logErrorf("list hooks failed: %v", err)
		return nil, err
	}
	a.remoteHooksOps().EnrichHookSummaries(list)
	return list, nil
}

func (a *App) GetHookDetail(id string) (*hookapp.HookDetail, error) {
	svc, _, err := a.hookServiceAndTargets()
	if err != nil {
		return nil, err
	}
	return svc.GetHookDetail(id)
}

func (a *App) SaveHook(input hookapp.SaveHookCommand) (*hookapp.HookSummary, error) {
	a.logInfof("save hook started: id=%s name=%s event=%s handler=%s enabled=%t updateSecrets=%t",
		strings.TrimSpace(input.Hook.ID), strings.TrimSpace(input.Hook.Name), input.Hook.Event, input.Hook.Handler.Type, input.Hook.Enabled, input.UpdateSecrets)
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("save hook failed: name=%s err=%v", strings.TrimSpace(input.Hook.Name), err)
		return nil, err
	}
	saved, err := svc.SaveHook(input)
	if err != nil {
		a.logErrorf("save hook failed: name=%s err=%v", strings.TrimSpace(input.Hook.Name), err)
		return nil, err
	}
	if origID := hookdomain.SanitizeHookID(input.OriginalID); origID != "" && origID != saved.ID {
		ctx, cancel := a.remoteOpContext(20 * time.Second)
		if rErr := a.remoteHooksOps().RenameHook(ctx, origID, saved.ID); rErr != nil {
			a.logErrorf("rename hook on remote hosts failed: oldId=%s newId=%s err=%v", origID, saved.ID, rErr)
		}
		cancel()
	}
	a.syncHooksAutoPushAgents()
	a.scheduleAutoBackup()
	if list, listErr := svc.ListHooks(targets); listErr == nil {
		a.remoteHooksOps().EnrichHookSummaries(list)
		for _, item := range list {
			if item.ID == saved.ID {
				saved = item
				break
			}
		}
	}
	a.logInfof("save hook completed: id=%s event=%s", saved.ID, saved.Event)
	return saved, nil
}

func (a *App) DeleteHook(id string, removeFromAgents bool) error {
	trimmed := strings.TrimSpace(id)
	a.logInfof("delete hook started: id=%s removeFromAgents=%t", trimmed, removeFromAgents)
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("delete hook failed: id=%s err=%v", trimmed, err)
		return err
	}
	if err := svc.DeleteHook(trimmed, removeFromAgents, targets); err != nil {
		a.logErrorf("delete hook failed: id=%s err=%v", trimmed, err)
		return err
	}
	ctx, cancel := a.remoteOpContext(45 * time.Second)
	if rErr := a.remoteHooksOps().DeleteHook(ctx, svc, trimmed, removeFromAgents); rErr != nil {
		a.logErrorf("delete hook on remote hosts failed: id=%s err=%v", trimmed, rErr)
	}
	cancel()
	if removeFromAgents {
		a.syncHooksAutoPushAgents()
	}
	a.scheduleAutoBackup()
	a.logInfof("delete hook completed: id=%s", trimmed)
	return nil
}

func (a *App) SetHookEnabled(id string, enabled bool) (*hookapp.HookSummary, error) {
	trimmed := strings.TrimSpace(id)
	a.logInfof("set hook enabled started: id=%s enabled=%t", trimmed, enabled)
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("set hook enabled failed: id=%s err=%v", trimmed, err)
		return nil, err
	}
	updated, err := svc.SetHookEnabled(trimmed, enabled)
	if err != nil {
		a.logErrorf("set hook enabled failed: id=%s err=%v", trimmed, err)
		return nil, err
	}
	a.syncHooksAutoPushAgents()
	a.scheduleAutoBackup()
	if list, listErr := svc.ListHooks(targets); listErr == nil {
		a.remoteHooksOps().EnrichHookSummaries(list)
		for _, item := range list {
			if item.ID == updated.ID {
				updated = item
				break
			}
		}
	}
	a.logInfof("set hook enabled completed: id=%s enabled=%t", trimmed, enabled)
	return updated, nil
}

func (a *App) ListHookPresets() []hookdomain.HookPreset {
	return hookdomain.BuiltinPresets()
}

func (a *App) ImportHookPreset(presetID string, overwrite bool) (*hookapp.HookSummary, error) {
	trimmed := strings.TrimSpace(presetID)
	a.logInfof("import hook preset started: preset=%s overwrite=%t", trimmed, overwrite)
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("import hook preset failed: preset=%s err=%v", trimmed, err)
		return nil, err
	}
	saved, err := svc.ImportPreset(trimmed, overwrite)
	if err != nil {
		a.logErrorf("import hook preset failed: preset=%s err=%v", trimmed, err)
		return nil, err
	}
	a.syncHooksAutoPushAgents()
	a.scheduleAutoBackup()
	if list, listErr := svc.ListHooks(targets); listErr == nil {
		a.remoteHooksOps().EnrichHookSummaries(list)
		for _, item := range list {
			if item.ID == saved.ID {
				saved = item
				break
			}
		}
	}
	a.logInfof("import hook preset completed: preset=%s hookId=%s", trimmed, saved.ID)
	return saved, nil
}

func (a *App) ListHookCapabilities() []hookdomain.AgentCapability {
	return hookadapters.NewRegistry().ListCapabilities()
}

func (a *App) ListHookScripts(hookID string) ([]string, error) {
	svc, _, err := a.hookServiceAndTargets()
	if err != nil {
		return nil, err
	}
	return svc.ListScripts(hookID)
}

func (a *App) ReadHookScript(hookID string, scriptName string) (string, error) {
	svc, _, err := a.hookServiceAndTargets()
	if err != nil {
		return "", err
	}
	return svc.ReadScript(hookID, scriptName)
}

func (a *App) SaveHookScript(hookID string, scriptName string, content string) error {
	trimmedID := strings.TrimSpace(hookID)
	trimmedName := strings.TrimSpace(scriptName)
	a.logInfof("save hook script started: hookId=%s script=%s bytes=%d", trimmedID, trimmedName, len(content))
	svc, _, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("save hook script failed: hookId=%s script=%s err=%v", trimmedID, trimmedName, err)
		return err
	}
	if err := svc.SaveScript(trimmedID, trimmedName, content); err != nil {
		a.logErrorf("save hook script failed: hookId=%s script=%s err=%v", trimmedID, trimmedName, err)
		return err
	}
	a.syncHooksAutoPushAgents()
	a.scheduleAutoBackup()
	a.logInfof("save hook script completed: hookId=%s script=%s", trimmedID, trimmedName)
	return nil
}

func (a *App) DeleteHookScript(hookID string, scriptName string) error {
	trimmedID := strings.TrimSpace(hookID)
	trimmedName := strings.TrimSpace(scriptName)
	a.logInfof("delete hook script started: hookId=%s script=%s", trimmedID, trimmedName)
	svc, _, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("delete hook script failed: hookId=%s script=%s err=%v", trimmedID, trimmedName, err)
		return err
	}
	if err := svc.DeleteScript(trimmedID, trimmedName); err != nil {
		a.logErrorf("delete hook script failed: hookId=%s script=%s err=%v", trimmedID, trimmedName, err)
		return err
	}
	a.syncHooksAutoPushAgents()
	a.scheduleAutoBackup()
	a.logInfof("delete hook script completed: hookId=%s script=%s", trimmedID, trimmedName)
	return nil
}

func (a *App) GetHookDir(hookID string) (string, error) {
	svc, _, err := a.hookServiceAndTargets()
	if err != nil {
		return "", err
	}
	return svc.GetHookDir(hookID)
}

func (a *App) ListHookPushTargets() ([]*hookapp.TargetStatusView, error) {
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		return nil, err
	}
	localViews, err := svc.ListTargetStatuses(targets)
	if err != nil {
		return nil, err
	}
	remoteViews := a.remoteHooksOps().ListTargetStatuses(svc)
	return append(localViews, remoteViews...), nil
}

func (a *App) SaveHookTargetConfig(agentName string, autoPush bool, allowSecretPush bool, selectedHookIDs []string) error {
	trimmed := strings.TrimSpace(agentName)
	a.logInfof("save hook target config started: agent=%s autoPush=%t allowSecretPush=%t selected=%d", trimmed, autoPush, allowSecretPush, len(selectedHookIDs))
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("save hook target config failed: agent=%s err=%v", trimmed, err)
		return err
	}
	if ref := targetkey.Parse(trimmed); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(45 * time.Second)
		defer cancel()
		if err := a.remoteHooksOps().SaveTargetConfig(ctx, svc, ref.Key(), autoPush, allowSecretPush, selectedHookIDs); err != nil {
			a.logErrorf("save hook target config failed: agent=%s err=%v", trimmed, err)
			return err
		}
		a.logInfof("save hook target config completed: agent=%s", trimmed)
		return nil
	}
	if err := svc.SaveTargetConfig(trimmed, autoPush, allowSecretPush, selectedHookIDs, targets); err != nil {
		a.logErrorf("save hook target config failed: agent=%s err=%v", trimmed, err)
		return err
	}
	a.logInfof("save hook target config completed: agent=%s", trimmed)
	return nil
}

func (a *App) SetHookTargets(hookID string, agentNames []string) error {
	trimmed := strings.TrimSpace(hookID)
	a.logInfof("set hook targets started: hookId=%s targets=%d", trimmed, len(agentNames))
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("set hook targets failed: hookId=%s err=%v", trimmed, err)
		return err
	}
	localKeys, remoteKeys := splitTargetKeys(agentNames)
	if err := svc.SetHookTargets(trimmed, localKeys, targets); err != nil {
		a.logErrorf("set hook targets failed: hookId=%s err=%v", trimmed, err)
		return err
	}
	if len(remoteKeys) > 0 || a.ensureRemoteHosts() != nil {
		ctx, cancel := a.remoteOpContext(45 * time.Second)
		defer cancel()
		if err := a.remoteHooksOps().SetHookTargets(ctx, svc, trimmed, remoteKeys); err != nil {
			a.logErrorf("set hook targets (remote) failed: hookId=%s err=%v", trimmed, err)
			return err
		}
	}
	a.logInfof("set hook targets completed: hookId=%s", trimmed)
	return nil
}

func (a *App) PreviewPushHooksTarget(agentName string) (*hookapp.PushTargetResult, error) {
	trimmed := strings.TrimSpace(agentName)
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("preview push hooks target failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	if ref := targetkey.Parse(trimmed); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(45 * time.Second)
		defer cancel()
		res, rErr := a.remoteHooksOps().PreviewPushTarget(ctx, svc, ref.Key())
		if rErr != nil {
			a.logErrorf("preview push hooks target failed: agent=%s err=%v", trimmed, rErr)
		}
		return res, rErr
	}
	res, err := svc.PreviewPushTarget(trimmed, targets)
	if err != nil {
		a.logErrorf("preview push hooks target failed: agent=%s err=%v", trimmed, err)
	}
	return res, err
}

func (a *App) PushHooksTarget(agentName string, forceOverwrite bool) (*hookapp.PushTargetResult, error) {
	trimmed := strings.TrimSpace(agentName)
	a.logInfof("push hooks target started: agent=%s forceOverwrite=%t", trimmed, forceOverwrite)
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("push hooks target failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	if ref := targetkey.Parse(trimmed); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(60 * time.Second)
		defer cancel()
		res, rErr := a.remoteHooksOps().PushTarget(ctx, svc, ref.Key(), forceOverwrite)
		if rErr != nil {
			a.logErrorf("push hooks target failed: agent=%s err=%v", trimmed, rErr)
			return res, rErr
		}
		a.logInfof("push hooks target completed: agent=%s managed=%d conflicts=%d warnings=%d", trimmed, res.ManagedCount, len(res.Conflicts), len(res.Warnings))
		return res, nil
	}
	res, err := svc.PushTarget(trimmed, forceOverwrite, targets)
	if err != nil {
		a.logErrorf("push hooks target failed: agent=%s err=%v", trimmed, err)
		return res, err
	}
	a.logInfof("push hooks target completed: agent=%s managed=%d conflicts=%d warnings=%d", trimmed, res.ManagedCount, len(res.Conflicts), len(res.Warnings))
	return res, nil
}

func (a *App) PushHookToTarget(hookID string, agentName string, forceOverwrite bool) (*hookapp.PushTargetResult, error) {
	trimmedHook := strings.TrimSpace(hookID)
	trimmedAgent := strings.TrimSpace(agentName)
	a.logInfof("push hook to target started: hookId=%s agent=%s forceOverwrite=%t", trimmedHook, trimmedAgent, forceOverwrite)
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("push hook to target failed: hookId=%s agent=%s err=%v", trimmedHook, trimmedAgent, err)
		return nil, err
	}
	if ref := targetkey.Parse(trimmedAgent); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(60 * time.Second)
		defer cancel()
		res, rErr := a.remoteHooksOps().PushHookToTarget(ctx, svc, trimmedHook, ref.Key(), forceOverwrite)
		if rErr != nil {
			a.logErrorf("push hook to target failed: hookId=%s agent=%s err=%v", trimmedHook, trimmedAgent, rErr)
			return res, rErr
		}
		a.logInfof("push hook to target completed: hookId=%s agent=%s managed=%d conflicts=%d warnings=%d", trimmedHook, trimmedAgent, res.ManagedCount, len(res.Conflicts), len(res.Warnings))
		return res, nil
	}
	res, err := svc.PushHookToTarget(trimmedHook, trimmedAgent, forceOverwrite, targets)
	if err != nil {
		a.logErrorf("push hook to target failed: hookId=%s agent=%s err=%v", trimmedHook, trimmedAgent, err)
		return res, err
	}
	a.logInfof("push hook to target completed: hookId=%s agent=%s managed=%d conflicts=%d warnings=%d", trimmedHook, trimmedAgent, res.ManagedCount, len(res.Conflicts), len(res.Warnings))
	return res, nil
}

func (a *App) RemoveHookFromTarget(hookID string, agentName string, forceOverwrite bool) (*hookapp.PushTargetResult, error) {
	trimmedHook := strings.TrimSpace(hookID)
	trimmedAgent := strings.TrimSpace(agentName)
	a.logInfof("remove hook from target started: hookId=%s agent=%s forceOverwrite=%t", trimmedHook, trimmedAgent, forceOverwrite)
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("remove hook from target failed: hookId=%s agent=%s err=%v", trimmedHook, trimmedAgent, err)
		return nil, err
	}
	if ref := targetkey.Parse(trimmedAgent); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(60 * time.Second)
		defer cancel()
		res, rErr := a.remoteHooksOps().RemoveHookFromTarget(ctx, svc, trimmedHook, ref.Key(), forceOverwrite)
		if rErr != nil {
			a.logErrorf("remove hook from target failed: hookId=%s agent=%s err=%v", trimmedHook, trimmedAgent, rErr)
			return res, rErr
		}
		a.logInfof("remove hook from target completed: hookId=%s agent=%s managed=%d conflicts=%d warnings=%d", trimmedHook, trimmedAgent, res.ManagedCount, len(res.Conflicts), len(res.Warnings))
		return res, nil
	}
	res, err := svc.RemoveHookFromTarget(trimmedHook, trimmedAgent, forceOverwrite, targets)
	if err != nil {
		a.logErrorf("remove hook from target failed: hookId=%s agent=%s err=%v", trimmedHook, trimmedAgent, err)
		return res, err
	}
	a.logInfof("remove hook from target completed: hookId=%s agent=%s managed=%d conflicts=%d warnings=%d", trimmedHook, trimmedAgent, res.ManagedCount, len(res.Conflicts), len(res.Warnings))
	return res, nil
}

func (a *App) ScanAllAgentHooks() ([]hookdomain.ObservedNativeHook, error) {
	a.logInfof("scan all agent hooks started")
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("scan all agent hooks failed: %v", err)
		return nil, err
	}
	list, err := svc.ScanAllAgents(targets)
	if err != nil {
		a.logErrorf("scan all agent hooks failed: %v", err)
		return nil, err
	}
	a.logInfof("scan all agent hooks completed: unmanaged=%d", len(list))
	return list, nil
}

func (a *App) AdoptAgentHooks(items []hookapp.AdoptHookItem) (*hookapp.AdoptResult, error) {
	a.logInfof("adopt agent hooks started: items=%d", len(items))
	svc, targets, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("adopt agent hooks failed: %v", err)
		return nil, err
	}
	res, err := svc.AdoptAgentHooks(items, targets)
	if err != nil {
		a.logErrorf("adopt agent hooks failed: %v", err)
		return res, err
	}
	if res.Imported > 0 {
		a.scheduleAutoBackup()
	}
	a.logInfof("adopt agent hooks completed: imported=%d skipped=%d", res.Imported, res.Skipped)
	return res, nil
}

func (a *App) GetAgentHooksPreview(agentName string) (*hookapp.AgentHooksPreview, error) {
	trimmed := strings.TrimSpace(agentName)
	svc, _, err := a.hookServiceAndTargets()
	if err != nil {
		return nil, err
	}
	if ref := targetkey.Parse(trimmed); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(25 * time.Second)
		defer cancel()
		return a.remoteHooksOps().GetAgentPreview(ctx, svc, ref.Key())
	}
	cfg, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	profile, ok := agentapp.FindProfile(cfg.Agents, trimmed)
	if !ok {
		return nil, fmt.Errorf("agent %s not found", trimmed)
	}
	return svc.GetAgentPreview(hookapp.AgentTarget{
		Name:            profile.Name,
		HooksConfigPath: profile.HooksConfigPath,
		Enabled:         profile.Enabled,
		Custom:          profile.Custom,
	})
}

func (a *App) DryRunHook(req hookdomain.DryRunRequest) (*hookdomain.DryRunResult, error) {
	a.logInfof("dry-run hook started: hookId=%s executeHttp=%t timeoutSec=%d", strings.TrimSpace(req.HookID), req.ExecuteHTTP, req.TimeoutSec)
	svc, _, err := a.hookServiceAndTargets()
	if err != nil {
		a.logErrorf("dry-run hook failed: hookId=%s err=%v", strings.TrimSpace(req.HookID), err)
		return nil, err
	}
	if _, getErr := svc.GetHookDetail(req.HookID); getErr != nil {
		a.logErrorf("dry-run hook failed: hookId=%s err=%v", strings.TrimSpace(req.HookID), getErr)
		return nil, getErr
	}
	a.hookDryRunMu.Lock()
	if !a.hookLastDryRunAt.IsZero() && time.Since(a.hookLastDryRunAt) < 400*time.Millisecond {
		a.hookDryRunMu.Unlock()
		a.logErrorf("dry-run hook failed: hookId=%s err=%v", strings.TrimSpace(req.HookID), hookdomain.ErrRateLimited)
		return nil, hookdomain.ErrRateLimited
	}
	a.hookLastDryRunAt = time.Now()
	a.hookDryRunMu.Unlock()

	res, err := svc.DryRunHook(a.cloneContext(), req)
	if err != nil {
		a.logErrorf("dry-run hook failed: hookId=%s err=%v", strings.TrimSpace(req.HookID), err)
		return nil, err
	}
	a.logInfof("dry-run hook completed: hookId=%s exitCode=%d blocked=%t simulated=%t durationMs=%d maskedSecrets=%d",
		strings.TrimSpace(req.HookID), res.ExitCode, res.Blocked, res.Simulated, res.DurationMs, res.MaskedSecretsCount)
	return res, nil
}
