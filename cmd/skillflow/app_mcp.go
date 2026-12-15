package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	agentapp "github.com/shinerio/skillflow/core/agentintegration/app"
	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	mcpapp "github.com/shinerio/skillflow/core/mcpcatalog/app"
	mcpdomain "github.com/shinerio/skillflow/core/mcpcatalog/domain"
	mcpadapters "github.com/shinerio/skillflow/core/mcpcatalog/infra/adapters"
	mcprepo "github.com/shinerio/skillflow/core/mcpcatalog/infra/repository"
	"github.com/shinerio/skillflow/core/orchestration"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

type MCPDistributionResultDTO struct {
	Results   []*mcpapp.PushAgentResult `json:"results"`
	Conflicts []mcpdomain.PushConflict  `json:"conflicts,omitempty"`
}

func (a *App) mcpServiceAndTargets() (*mcpapp.Service, []mcpapp.AgentTarget, error) {
	cfg, err := a.config.Load()
	if err != nil {
		return nil, nil, err
	}
	root := a.newBackupService().BackupRootDir(a.backupProfile(cfg))
	backupDir := filepath.Join(a.dataDir(), "runtime", "mcp-backups")
	svc := mcpapp.NewService(
		mcprepo.NewFilesystemRepository(root),
		mcpadapters.NewRegistry(),
		backupDir,
	)
	targets := toMCPAgentTargets(cfg.Agents)
	return svc, targets, nil
}

func toMCPAgentTargets(profiles []agentdomain.AgentProfile) []mcpapp.AgentTarget {
	targets := make([]mcpapp.AgentTarget, 0, len(profiles))
	for _, p := range profiles {
		targets = append(targets, mcpapp.AgentTarget{
			Name:          p.Name,
			MCPConfigPath: p.MCPConfigPath,
			Enabled:       p.Enabled,
			Custom:        p.Custom,
		})
	}
	return targets
}

func (a *App) syncMCPAutoPushAgents() {
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("mcp auto sync failed: load config failed: %v", err)
		return
	}
	results, err := svc.SyncAutoPushAgents(targets)
	if err != nil {
		a.logErrorf("mcp auto sync failed: %v", err)
		return
	}
	for _, r := range results {
		if !r.Success {
			a.logErrorf("mcp auto sync agent failed: agent=%s err=%s", r.AgentName, r.Error)
		} else {
			a.logInfof("mcp auto sync agent completed: agent=%s conflicts=%d warnings=%d", r.AgentName, len(r.Conflicts), len(r.Warnings))
		}
	}
	// Also sync connected remote hosts whose MCP targets have AutoPush enabled (non-blocking for offline hosts).
	ctx, cancel := a.remoteOpContext(30 * time.Second)
	defer cancel()
	for _, r := range a.remoteMCPOps().SyncConnectedAutoPushTargets(ctx, svc) {
		if !r.Success {
			a.logErrorf("mcp remote auto sync agent failed: agent=%s err=%s", r.AgentName, r.Error)
		} else {
			a.logInfof("mcp remote auto sync agent completed: agent=%s conflicts=%d warnings=%d", r.AgentName, len(r.Conflicts), len(r.Warnings))
		}
	}
}

func (a *App) remoteMCPOps() *orchestration.RemoteMCPOps {
	backupDir := filepath.Join(a.dataDir(), "runtime", "mcp-backups")
	return orchestration.NewRemoteMCPOps(a.ensureRemoteHosts(), backupDir)
}

func (a *App) ListMCPServers() ([]*mcpapp.ServerSummary, error) {
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("list mcp servers failed: %v", err)
		return nil, err
	}
	list, err := svc.ListServers(targets)
	if err != nil {
		return nil, err
	}
	a.remoteMCPOps().EnrichServerSummaries(list)
	return list, nil
}

func (a *App) GetMCPServerDetail(name string) (*mcpapp.ServerDetail, error) {
	svc, _, err := a.mcpServiceAndTargets()
	if err != nil {
		return nil, err
	}
	return svc.GetServerDetail(name)
}

func (a *App) SaveMCPServer(input mcpapp.SaveServerCommand) (*mcpapp.ServerSummary, error) {
	a.logInfof("save mcp server started: name=%s originalName=%s transport=%s enabled=%t", strings.TrimSpace(input.Name), strings.TrimSpace(input.OriginalName), strings.TrimSpace(input.Transport), input.Enabled)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("save mcp server failed: name=%s err=%v", strings.TrimSpace(input.Name), err)
		return nil, err
	}
	saved, err := svc.SaveServer(input)
	if err != nil {
		a.logErrorf("save mcp server failed: name=%s err=%v", strings.TrimSpace(input.Name), err)
		return nil, err
	}
	a.syncMCPAutoPushAgents()
	a.scheduleAutoBackup()

	// Reload summary so pushedAgents reflects any immediate local + remote auto-sync changes.
	if list, listErr := svc.ListServers(targets); listErr == nil {
		a.remoteMCPOps().EnrichServerSummaries(list)
		for _, item := range list {
			if item.Name == saved.Name {
				saved = item
				break
			}
		}
	}
	a.logInfof("save mcp server completed: name=%s readyToPush=%t", saved.Name, saved.ReadyToPush)
	return saved, nil
}

func (a *App) BatchSaveMCPServers(inputs []mcpapp.SaveServerCommand) (*mcpapp.ImportResult, error) {
	a.logInfof("batch save mcp servers started: count=%d", len(inputs))
	svc, _, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("batch save mcp servers failed: %v", err)
		return nil, err
	}
	res := &mcpapp.ImportResult{}
	for _, cmd := range inputs {
		saved, saveErr := svc.SaveServer(cmd)
		if saveErr != nil {
			if !cmd.AllowOverwrite {
				res.Skipped++
				continue
			}
			a.logErrorf("batch save mcp server failed: name=%s err=%v", strings.TrimSpace(cmd.Name), saveErr)
			return nil, saveErr
		}
		res.Imported++
		res.Names = append(res.Names, saved.Name)
	}
	if res.Imported > 0 {
		a.syncMCPAutoPushAgents()
		a.scheduleAutoBackup()
	}
	a.logInfof("batch save mcp servers completed: imported=%d skipped=%d", res.Imported, res.Skipped)
	return res, nil
}

func (a *App) DeleteMCPServer(name string, removeFromAgents bool) error {
	trimmed := strings.TrimSpace(name)
	a.logInfof("delete mcp server started: name=%s removeFromAgents=%t", trimmed, removeFromAgents)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("delete mcp server failed: name=%s err=%v", trimmed, err)
		return err
	}
	if err := svc.DeleteServer(trimmed, removeFromAgents, targets); err != nil {
		a.logErrorf("delete mcp server failed: name=%s err=%v", trimmed, err)
		return err
	}
	a.syncMCPAutoPushAgents()
	a.scheduleAutoBackup()
	a.logInfof("delete mcp server completed: name=%s", trimmed)
	return nil
}

func (a *App) SetMCPServerEnabled(name string, enabled bool) (*mcpapp.ServerSummary, error) {
	trimmed := strings.TrimSpace(name)
	a.logInfof("set mcp server enabled started: name=%s enabled=%t", trimmed, enabled)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("set mcp server enabled failed: name=%s err=%v", trimmed, err)
		return nil, err
	}
	updated, err := svc.SetServerEnabled(trimmed, enabled)
	if err != nil {
		a.logErrorf("set mcp server enabled failed: name=%s err=%v", trimmed, err)
		return nil, err
	}
	a.syncMCPAutoPushAgents()
	a.scheduleAutoBackup()

	if list, listErr := svc.ListServers(targets); listErr == nil {
		a.remoteMCPOps().EnrichServerSummaries(list)
		for _, item := range list {
			if item.Name == updated.Name {
				updated = item
				break
			}
		}
	}
	a.logInfof("set mcp server enabled completed: name=%s enabled=%t", trimmed, enabled)
	return updated, nil
}

func (a *App) ParseMCPJSONSnippet(rawJSON string) ([]*mcpapp.ParsedSnippetCandidate, error) {
	svc, _, err := a.mcpServiceAndTargets()
	if err != nil {
		return nil, err
	}
	candidates, err := svc.ParseSnippet(rawJSON)
	if err != nil {
		a.logErrorf("parse mcp json snippet failed: %v", err)
		return nil, err
	}
	a.logInfof("parse mcp json snippet completed: candidates=%d", len(candidates))
	return candidates, nil
}

func (a *App) ListMCPPushTargets() ([]*mcpapp.TargetStatusView, error) {
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		return nil, err
	}
	localViews, err := svc.ListTargetStatuses(targets)
	if err != nil {
		return nil, err
	}
	remoteViews := a.remoteMCPOps().ListTargetStatuses(svc)
	return append(localViews, remoteViews...), nil
}

func (a *App) SaveMCPPushConfig(agentName string, mode string, autoPush bool) error {
	trimmed := strings.TrimSpace(agentName)
	a.logInfof("save mcp push config started: agent=%s mode=%s autoPush=%t", trimmed, mode, autoPush)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("save mcp push config failed: agent=%s err=%v", trimmed, err)
		return err
	}
	if ref := targetkey.Parse(trimmed); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(45 * time.Second)
		defer cancel()
		if err := a.remoteMCPOps().SavePushConfig(ctx, svc, ref.Key(), mode, autoPush); err != nil {
			a.logErrorf("save mcp push config failed: agent=%s err=%v", trimmed, err)
			return err
		}
		a.logInfof("save mcp push config completed: agent=%s mode=%s autoPush=%t", trimmed, mode, autoPush)
		return nil
	}
	if err := svc.SavePushConfig(trimmed, mode, autoPush, targets); err != nil {
		a.logErrorf("save mcp push config failed: agent=%s err=%v", trimmed, err)
		return err
	}
	a.logInfof("save mcp push config completed: agent=%s mode=%s autoPush=%t", trimmed, mode, autoPush)
	return nil
}

func (a *App) PreviewPushMCPServers(cmd mcpapp.PushCommand) (*mcpapp.PushPreview, error) {
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		return nil, err
	}
	localKeys, remoteKeys := splitTargetKeys(cmd.AgentNames)
	combined := &mcpapp.PushPreview{}
	if len(localKeys) > 0 {
		localCmd := cmd
		localCmd.AgentNames = localKeys
		lp, lErr := svc.PreviewPush(localCmd, targets)
		if lErr != nil {
			return nil, lErr
		}
		combined.Conflicts = append(combined.Conflicts, lp.Conflicts...)
		combined.Warnings = append(combined.Warnings, lp.Warnings...)
	}
	if len(remoteKeys) > 0 {
		ctx, cancel := a.remoteOpContext(45 * time.Second)
		defer cancel()
		rp, rErr := a.remoteMCPOps().PreviewPush(ctx, svc, cmd, remoteKeys)
		if rErr != nil {
			return nil, rErr
		}
		combined.Conflicts = append(combined.Conflicts, rp.Conflicts...)
		combined.Warnings = append(combined.Warnings, rp.Warnings...)
	}
	return combined, nil
}

func (a *App) PushMCPServers(cmd mcpapp.PushCommand) ([]*mcpapp.PushAgentResult, error) {
	a.logInfof("push mcp servers started: servers=%d agents=%d mode=%s", len(cmd.ServerNames), len(cmd.AgentNames), cmd.Mode)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("push mcp servers failed: %v", err)
		return nil, err
	}
	localKeys, remoteKeys := splitTargetKeys(cmd.AgentNames)
	var results []*mcpapp.PushAgentResult
	if len(localKeys) > 0 {
		localCmd := cmd
		localCmd.AgentNames = localKeys
		lRes, lErr := svc.PushServers(localCmd, targets)
		if lErr != nil {
			a.logErrorf("push mcp servers failed: %v", lErr)
			return nil, lErr
		}
		results = append(results, lRes...)
	}
	if len(remoteKeys) > 0 {
		ctx, cancel := a.remoteOpContext(60 * time.Second)
		defer cancel()
		rRes, rErr := a.remoteMCPOps().PushServers(ctx, svc, cmd, remoteKeys)
		if rErr != nil {
			a.logErrorf("push mcp servers (remote) failed: %v", rErr)
			return results, rErr
		}
		results = append(results, rRes...)
	}
	a.logInfof("push mcp servers completed: agents=%d", len(results))
	return results, nil
}

func (a *App) UpdateMCPServerAgents(serverName string, agentNames []string, forceOverwrite bool) (*MCPDistributionResultDTO, error) {
	trimmed := strings.TrimSpace(serverName)
	a.logInfof("update mcp server agents started: server=%s targetAgents=%d force=%t", trimmed, len(agentNames), forceOverwrite)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("update mcp server agents failed: server=%s err=%v", trimmed, err)
		return nil, err
	}
	localKeys, remoteKeys := splitTargetKeys(agentNames)
	results, conflicts, err := svc.UpdateServerAgents(trimmed, localKeys, forceOverwrite, targets)
	if err != nil {
		a.logErrorf("update mcp server agents failed: server=%s err=%v", trimmed, err)
		return nil, err
	}
	ctx, cancel := a.remoteOpContext(60 * time.Second)
	defer cancel()
	rResults, rConflicts, rErr := a.remoteMCPOps().UpdateServerAgents(ctx, svc, trimmed, remoteKeys, forceOverwrite)
	if rErr != nil {
		a.logErrorf("update mcp server agents (remote) failed: server=%s err=%v", trimmed, rErr)
		return nil, rErr
	}
	results = append(results, rResults...)
	conflicts = append(conflicts, rConflicts...)
	a.logInfof("update mcp server agents completed: server=%s results=%d conflicts=%d", trimmed, len(results), len(conflicts))
	return &MCPDistributionResultDTO{
		Results:   results,
		Conflicts: conflicts,
	}, nil
}

func (a *App) ScanAllAgentMCPServers() ([]*mcpapp.ScannedAgentServer, error) {
	a.logInfof("scan all agent mcp servers started")
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("scan all agent mcp servers failed: %v", err)
		return nil, err
	}
	scanned, err := svc.ScanAllAgents(targets)
	if err != nil {
		a.logErrorf("scan all agent mcp servers failed: %v", err)
		return nil, err
	}
	a.logInfof("scan all agent mcp servers completed: discovered=%d", len(scanned))
	return scanned, nil
}

func (a *App) ImportMCPFromAgents(cmd mcpapp.ImportFromAgentCommand) (*mcpapp.ImportResult, error) {
	a.logInfof("import mcp from agents started: items=%d overwrite=%t", len(cmd.Items), cmd.Overwrite)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("import mcp from agents failed: %v", err)
		return nil, err
	}
	var localItems, remoteItems []mcpapp.ImportFromAgentItem
	for _, it := range cmd.Items {
		if targetkey.Parse(it.AgentName).IsLocal() {
			localItems = append(localItems, it)
		} else {
			remoteItems = append(remoteItems, it)
		}
	}
	combined := &mcpapp.ImportResult{}
	if len(localItems) > 0 {
		res, lErr := svc.ImportFromAgents(mcpapp.ImportFromAgentCommand{Items: localItems, Overwrite: cmd.Overwrite}, targets)
		if lErr != nil {
			a.logErrorf("import mcp from agents failed: %v", lErr)
			return nil, lErr
		}
		combined.Imported += res.Imported
		combined.Skipped += res.Skipped
		combined.Names = append(combined.Names, res.Names...)
	}
	if len(remoteItems) > 0 {
		ctx, cancel := a.remoteOpContext(45 * time.Second)
		defer cancel()
		res, rErr := a.remoteMCPOps().ImportFromRemoteAgents(ctx, svc, remoteItems, cmd.Overwrite)
		if rErr != nil {
			a.logErrorf("import mcp from remote agents failed: %v", rErr)
			return nil, rErr
		}
		combined.Imported += res.Imported
		combined.Skipped += res.Skipped
		combined.Names = append(combined.Names, res.Names...)
	}
	if combined.Imported > 0 {
		a.syncMCPAutoPushAgents()
		a.scheduleAutoBackup()
	}
	a.logInfof("import mcp from agents completed: imported=%d skipped=%d", combined.Imported, combined.Skipped)
	return combined, nil
}

func (a *App) SyncMCPTarget(agentName string) (*mcpapp.PushAgentResult, error) {
	trimmed := strings.TrimSpace(agentName)
	a.logInfof("sync mcp target started: agent=%s", trimmed)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("sync mcp target failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	if ref := targetkey.Parse(trimmed); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(45 * time.Second)
		defer cancel()
		res, rErr := a.remoteMCPOps().SyncTarget(ctx, svc, ref.Key())
		if rErr != nil {
			a.logErrorf("sync mcp target failed: agent=%s err=%v", trimmed, rErr)
			return res, rErr
		}
		a.logInfof("sync mcp target completed: agent=%s success=%t", trimmed, res != nil && res.Success)
		return res, nil
	}
	res, err := svc.ReconcileManagedAgent(trimmed, targets)
	if err != nil {
		a.logErrorf("sync mcp target failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("sync mcp target completed: agent=%s success=%t", trimmed, res != nil && res.Success)
	return res, nil
}

func (a *App) GetAgentMCPPreview(agentName string) (*mcpapp.AgentMCPPreview, error) {
	trimmed := strings.TrimSpace(agentName)
	a.logInfof("agent mcp preview load started: agent=%s", trimmed)
	svc, _, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("agent mcp preview load failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	if ref := targetkey.Parse(trimmed); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(25 * time.Second)
		defer cancel()
		preview, rErr := a.remoteMCPOps().GetAgentPreview(ctx, svc, ref.Key())
		if rErr != nil {
			a.logErrorf("agent mcp preview load failed: agent=%s err=%v", trimmed, rErr)
			return nil, rErr
		}
		a.logInfof("agent mcp preview load completed: agent=%s fileExists=%t servers=%d", trimmed, preview.FileExists, len(preview.Servers))
		return preview, nil
	}
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("agent mcp preview load failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	profile, ok := agentapp.FindProfile(cfg.Agents, trimmed)
	if !ok {
		err := fmt.Errorf("agent %s not found", trimmed)
		a.logErrorf("agent mcp preview load failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	preview, err := svc.GetAgentPreview(mcpapp.AgentTarget{
		Name:          profile.Name,
		MCPConfigPath: profile.MCPConfigPath,
		Enabled:       profile.Enabled,
		Custom:        profile.Custom,
	})
	if err != nil {
		a.logErrorf("agent mcp preview load failed: agent=%s err=%v", trimmed, err)
		return nil, err
	}
	a.logInfof("agent mcp preview load completed: agent=%s fileExists=%t servers=%d", trimmed, preview.FileExists, len(preview.Servers))
	return preview, nil
}

func (a *App) RemoveAgentMCPServer(agentName string, serverName string) error {
	trimmedAgent := strings.TrimSpace(agentName)
	trimmedServer := strings.TrimSpace(serverName)
	a.logInfof("remove agent mcp server started: agent=%s server=%s", trimmedAgent, trimmedServer)
	svc, _, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("remove agent mcp server failed: agent=%s server=%s err=%v", trimmedAgent, trimmedServer, err)
		return err
	}
	if ref := targetkey.Parse(trimmedAgent); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(30 * time.Second)
		defer cancel()
		if err := a.remoteMCPOps().RemoveAgentServer(ctx, svc, ref.Key(), trimmedServer); err != nil {
			a.logErrorf("remove agent mcp server failed: agent=%s server=%s err=%v", trimmedAgent, trimmedServer, err)
			return err
		}
		a.logInfof("remove agent mcp server completed: agent=%s server=%s", trimmedAgent, trimmedServer)
		return nil
	}
	cfg, err := a.config.Load()
	if err != nil {
		a.logErrorf("remove agent mcp server failed: agent=%s server=%s err=%v", trimmedAgent, trimmedServer, err)
		return err
	}
	profile, ok := agentapp.FindProfile(cfg.Agents, trimmedAgent)
	if !ok {
		err := fmt.Errorf("agent %s not found", trimmedAgent)
		a.logErrorf("remove agent mcp server failed: agent=%s server=%s err=%v", trimmedAgent, trimmedServer, err)
		return err
	}
	if err := svc.RemoveAgentServer(mcpapp.AgentTarget{
		Name:          profile.Name,
		MCPConfigPath: profile.MCPConfigPath,
		Enabled:       profile.Enabled,
		Custom:        profile.Custom,
	}, trimmedServer); err != nil {
		a.logErrorf("remove agent mcp server failed: agent=%s server=%s err=%v", trimmedAgent, trimmedServer, err)
		return err
	}
	a.logInfof("remove agent mcp server completed: agent=%s server=%s", trimmedAgent, trimmedServer)
	return nil
}
