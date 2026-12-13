package main

import (
	"fmt"
	"path/filepath"
	"strings"

	agentapp "github.com/shinerio/skillflow/core/agentintegration/app"
	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	mcpapp "github.com/shinerio/skillflow/core/mcpcatalog/app"
	mcpdomain "github.com/shinerio/skillflow/core/mcpcatalog/domain"
	mcpadapters "github.com/shinerio/skillflow/core/mcpcatalog/infra/adapters"
	mcprepo "github.com/shinerio/skillflow/core/mcpcatalog/infra/repository"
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
}

func (a *App) ListMCPServers() ([]*mcpapp.ServerSummary, error) {
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("list mcp servers failed: %v", err)
		return nil, err
	}
	return svc.ListServers(targets)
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

	// Reload summary so pushedAgents reflects any immediate auto-sync changes.
	if list, listErr := svc.ListServers(targets); listErr == nil {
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
	return svc.ListTargetStatuses(targets)
}

func (a *App) SaveMCPPushConfig(agentName string, mode string, autoPush bool) error {
	trimmed := strings.TrimSpace(agentName)
	a.logInfof("save mcp push config started: agent=%s mode=%s autoPush=%t", trimmed, mode, autoPush)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("save mcp push config failed: agent=%s err=%v", trimmed, err)
		return err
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
	return svc.PreviewPush(cmd, targets)
}

func (a *App) PushMCPServers(cmd mcpapp.PushCommand) ([]*mcpapp.PushAgentResult, error) {
	a.logInfof("push mcp servers started: servers=%d agents=%d mode=%s", len(cmd.ServerNames), len(cmd.AgentNames), cmd.Mode)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("push mcp servers failed: %v", err)
		return nil, err
	}
	results, err := svc.PushServers(cmd, targets)
	if err != nil {
		a.logErrorf("push mcp servers failed: %v", err)
		return nil, err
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
	results, conflicts, err := svc.UpdateServerAgents(trimmed, agentNames, forceOverwrite, targets)
	if err != nil {
		a.logErrorf("update mcp server agents failed: server=%s err=%v", trimmed, err)
		return nil, err
	}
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
	res, err := svc.ImportFromAgents(cmd, targets)
	if err != nil {
		a.logErrorf("import mcp from agents failed: %v", err)
		return nil, err
	}
	if res.Imported > 0 {
		a.syncMCPAutoPushAgents()
		a.scheduleAutoBackup()
	}
	a.logInfof("import mcp from agents completed: imported=%d skipped=%d", res.Imported, res.Skipped)
	return res, nil
}

func (a *App) SyncMCPTarget(agentName string) (*mcpapp.PushAgentResult, error) {
	trimmed := strings.TrimSpace(agentName)
	a.logInfof("sync mcp target started: agent=%s", trimmed)
	svc, targets, err := a.mcpServiceAndTargets()
	if err != nil {
		a.logErrorf("sync mcp target failed: agent=%s err=%v", trimmed, err)
		return nil, err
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
	svc, _, err := a.mcpServiceAndTargets()
	if err != nil {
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
	svc, _, err := a.mcpServiceAndTargets()
	if err != nil {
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
