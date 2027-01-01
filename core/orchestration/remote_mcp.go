package orchestration

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	mcpapp "github.com/shinerio/skillflow/core/mcpcatalog/app"
	mcpgw "github.com/shinerio/skillflow/core/mcpcatalog/app/port/gateway"
	mcpdomain "github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
	"github.com/shinerio/skillflow/core/platform/hostfs"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

type RemoteMCPOps struct {
	hosts     *remotehostapp.Service
	backupDir string // controller-local runtime/mcp-backups
}

func NewRemoteMCPOps(hosts *remotehostapp.Service, backupDir string) *RemoteMCPOps {
	return &RemoteMCPOps{hosts: hosts, backupDir: backupDir}
}

func (r *RemoteMCPOps) ListTargetStatuses(svc *mcpapp.Service) []*mcpapp.TargetStatusView {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	var out []*mcpapp.TargetStatusView
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		hostState := string(r.hosts.RuntimeState(h.ID))
		cached, _ := r.hosts.CachedManagedState(h.ID)
		for _, ag := range h.Agents {
			if !ag.Enabled || strings.TrimSpace(ag.MCPConfigPath) == "" {
				continue
			}
			var st remotehostdomain.RemoteMCPState
			if cached != nil {
				st = cached.MCPStates[ag.Name]
			}
			mode := mcpdomain.NormalizePushMode(st.Mode)
			status, _ := svc.EvaluateRemoteTargetStatus(st.AutoPush, st.ManagedServers, st.LastPushedAt, st.LastPushedHash)
			lastPushed := ""
			if !st.LastPushedAt.IsZero() {
				lastPushed = st.LastPushedAt.UTC().Format(time.RFC3339)
			}
			out = append(out, &mcpapp.TargetStatusView{
				AgentName:     targetkey.Remote(h.ID, ag.Name).Key(),
				DisplayName:   ag.Name,
				AgentKind:     ag.Kind,
				HostID:        h.ID,
				HostName:      h.Name,
				IsLocal:       false,
				HostState:     hostState,
				MCPConfigPath: ag.MCPConfigPath,
				Custom:        ag.Custom,
				Mode:          string(mode),
				AutoPush:      st.AutoPush,
				Status:        status,
				ManagedCount:  len(st.ManagedServers),
				LastPushedAt:  lastPushed,
			})
		}
	}
	return out
}

func (r *RemoteMCPOps) EnrichServerSummaries(summaries []*mcpapp.ServerSummary) {
	if r == nil || r.hosts == nil || len(summaries) == 0 {
		return
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return
	}
	byName := map[string]*mcpapp.ServerSummary{}
	for _, s := range summaries {
		byName[s.Name] = s
	}
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		cached, _ := r.hosts.CachedManagedState(h.ID)
		if cached == nil {
			continue
		}
		for agName, st := range cached.MCPStates {
			tkey := targetkey.Remote(h.ID, agName).Key()
			for _, srvName := range st.ManagedServers {
				if summary, ok := byName[srvName]; ok {
					summary.ManagedAgents = mergeUniqueStrings(summary.ManagedAgents, []string{tkey})
					summary.PushedAgents = mergeUniqueStrings(summary.PushedAgents, []string{tkey})
				}
			}
		}
	}
}

func (r *RemoteMCPOps) SavePushConfig(ctx context.Context, svc *mcpapp.Service, targetKey, mode string, autoPush bool) error {
	ref := targetkey.Parse(targetKey)
	host, ag, err := r.hosts.ResolveTarget(ref.Key())
	if err != nil {
		return err
	}
	canonKey := targetkey.Remote(host.ID, ag.Name).Key()
	normMode := string(mcpdomain.NormalizePushMode(mode))
	if _, err := r.hosts.UpdateManagedState(ctx, host.ID, func(st *remotehostdomain.RemoteManagedState) error {
		prev := st.MCPStates[ag.Name]
		prev.Mode = normMode
		prev.AutoPush = autoPush
		st.MCPStates[ag.Name] = prev
		return nil
	}); err != nil {
		return err
	}
	if autoPush {
		_, err := r.SyncTarget(ctx, svc, canonKey)
		return err
	}
	return nil
}

// SyncConnectedAutoPushTargets reconciles MCP servers on currently connected
// remote hosts whose agents have AutoPush enabled (never dials offline hosts).
func (r *RemoteMCPOps) SyncConnectedAutoPushTargets(ctx context.Context, svc *mcpapp.Service) []*mcpapp.PushAgentResult {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	var results []*mcpapp.PushAgentResult
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		if _, _, connected := r.hosts.OpenHostFSIfConnected(h.ID); !connected {
			continue
		}
		cached, _ := r.hosts.CachedManagedState(h.ID)
		if cached == nil {
			continue
		}
		for _, ag := range h.Agents {
			if !ag.Enabled || strings.TrimSpace(ag.MCPConfigPath) == "" {
				continue
			}
			st, ok := cached.MCPStates[ag.Name]
			if !ok || !st.AutoPush {
				continue
			}
			tkey := targetkey.Remote(h.ID, ag.Name).Key()
			res, _ := r.SyncTarget(ctx, svc, tkey)
			if res != nil {
				results = append(results, res)
			}
		}
	}
	return results
}

func (r *RemoteMCPOps) PreviewPush(ctx context.Context, svc *mcpapp.Service, cmd mcpapp.PushCommand, remoteKeys []string) (*mcpapp.PushPreview, error) {
	preview := &mcpapp.PushPreview{}
	if len(remoteKeys) == 0 {
		return preview, nil
	}
	desired, err := svc.ResolveServersForPush(cmd.ServerNames)
	if err != nil {
		return nil, err
	}
	mode := mcpdomain.NormalizePushMode(cmd.Mode)
	op := mcpgw.ApplyOperationUpsert
	if mode == mcpdomain.PushModeTakeover {
		op = mcpgw.ApplyOperationTakeover
	}

	for _, tkey := range remoteKeys {
		ref := targetkey.Parse(tkey)
		res, err := r.applyToRemoteTarget(ctx, svc, ref, desired, op, nil, nil, cmd.ForceAll, true)
		if err != nil {
			preview.Warnings = append(preview.Warnings, fmt.Sprintf("%s: %v", tkey, err))
			continue
		}
		for _, c := range res.Conflicts {
			preview.Conflicts = append(preview.Conflicts, mcpdomain.PushConflict{
				AgentName:  tkey,
				ServerName: c,
			})
		}
		preview.Warnings = append(preview.Warnings, res.Warnings...)
	}
	return preview, nil
}

func (r *RemoteMCPOps) PushServers(ctx context.Context, svc *mcpapp.Service, cmd mcpapp.PushCommand, remoteKeys []string) ([]*mcpapp.PushAgentResult, error) {
	if len(remoteKeys) == 0 {
		return nil, nil
	}
	desired, err := svc.ResolveServersForPush(cmd.ServerNames)
	if err != nil {
		return nil, err
	}
	mode := mcpdomain.NormalizePushMode(cmd.Mode)
	op := mcpgw.ApplyOperationUpsert
	if mode == mcpdomain.PushModeTakeover {
		op = mcpgw.ApplyOperationTakeover
	}

	results := make([]*mcpapp.PushAgentResult, 0, len(remoteKeys))
	for _, tkey := range remoteKeys {
		ref := targetkey.Parse(tkey)
		forceList := cmd.ForceConflicts[tkey]
		applyRes, applyErr := r.applyToRemoteTarget(ctx, svc, ref, desired, op, nil, forceList, cmd.ForceAll, false)
		if applyErr != nil {
			results = append(results, &mcpapp.PushAgentResult{
				AgentName: tkey,
				Success:   false,
				Error:     applyErr.Error(),
			})
			continue
		}
		results = append(results, &mcpapp.PushAgentResult{
			AgentName: tkey,
			Success:   true,
			Conflicts: applyRes.Conflicts,
			Warnings:  applyRes.Warnings,
		})
	}
	return results, nil
}

func (r *RemoteMCPOps) SyncTarget(ctx context.Context, svc *mcpapp.Service, targetKey string) (*mcpapp.PushAgentResult, error) {
	ref := targetkey.Parse(targetKey)
	host, ag, err := r.hosts.ResolveTarget(ref.Key())
	if err != nil {
		return &mcpapp.PushAgentResult{AgentName: targetKey, Success: false, Error: err.Error()}, err
	}
	canonRef := targetkey.Remote(host.ID, ag.Name)
	ready, _, err := svc.ResolveAllReadyEnabledServers()
	if err != nil {
		return nil, err
	}
	st, err := r.hosts.LoadManagedState(ctx, host.ID)
	if err != nil {
		return &mcpapp.PushAgentResult{AgentName: canonRef.Key(), Success: false, Error: err.Error()}, err
	}
	mcpState := st.MCPStates[ag.Name]
	mode := mcpdomain.NormalizePushMode(mcpState.Mode)
	op := mcpgw.ApplyOperationReconcile
	if mode == mcpdomain.PushModeTakeover {
		op = mcpgw.ApplyOperationTakeover
	}

	// If not autoPush, reconcile only the currently managed servers.
	desired := ready
	if !mcpState.AutoPush {
		if len(mcpState.ManagedServers) == 0 {
			return &mcpapp.PushAgentResult{AgentName: canonRef.Key(), Success: true}, nil
		}
		desired, err = svc.ResolveServersForPush(mcpState.ManagedServers)
		if err != nil {
			return &mcpapp.PushAgentResult{AgentName: canonRef.Key(), Success: false, Error: err.Error()}, err
		}
	}

	res, applyErr := r.applyToRemoteTarget(ctx, svc, canonRef, desired, op, nil, nil, false, false)
	if applyErr != nil {
		return &mcpapp.PushAgentResult{AgentName: canonRef.Key(), Success: false, Error: applyErr.Error()}, applyErr
	}
	return &mcpapp.PushAgentResult{
		AgentName: canonRef.Key(),
		Success:   true,
		Conflicts: res.Conflicts,
		Warnings:  res.Warnings,
	}, nil
}

func (r *RemoteMCPOps) UpdateServerAgents(
	ctx context.Context,
	svc *mcpapp.Service,
	serverName string,
	desiredRemoteKeys []string,
	forceOverwrite bool,
) ([]*mcpapp.PushAgentResult, []mcpdomain.PushConflict, error) {
	if r == nil || r.hosts == nil {
		return nil, nil, nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil, nil, err
	}
	desiredSet := map[string]bool{}
	for _, k := range desiredRemoteKeys {
		desiredSet[k] = true
	}

	var results []*mcpapp.PushAgentResult
	var conflicts []mcpdomain.PushConflict

	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		cached, _ := r.hosts.CachedManagedState(h.ID)
		for _, ag := range h.Agents {
			if !ag.Enabled || strings.TrimSpace(ag.MCPConfigPath) == "" {
				continue
			}
			tkey := targetkey.Remote(h.ID, ag.Name).Key()
			want := desiredSet[tkey]
			wasManaged := false
			if cached != nil {
				for _, m := range cached.MCPStates[ag.Name].ManagedServers {
					if m == serverName {
						wasManaged = true
						break
					}
				}
			}
			if !want && !wasManaged {
				continue
			}

			ref := targetkey.Remote(h.ID, ag.Name)
			if want {
				desired, resErr := svc.ResolveServersForPush([]string{serverName})
				if resErr != nil {
					return results, conflicts, resErr
				}
				var forceList []string
				if forceOverwrite {
					forceList = []string{serverName}
				}
				applyRes, applyErr := r.applyToRemoteTarget(ctx, svc, ref, desired, mcpgw.ApplyOperationUpsert, nil, forceList, forceOverwrite, false)
				if applyErr != nil {
					results = append(results, &mcpapp.PushAgentResult{AgentName: tkey, Success: false, Error: applyErr.Error()})
					continue
				}
				for _, c := range applyRes.Conflicts {
					conflicts = append(conflicts, mcpdomain.PushConflict{AgentName: tkey, ServerName: c})
				}
				results = append(results, &mcpapp.PushAgentResult{
					AgentName: tkey,
					Success:   len(applyRes.Conflicts) == 0,
					Conflicts: applyRes.Conflicts,
					Warnings:  applyRes.Warnings,
				})
			} else {
				if rmErr := r.RemoveAgentServer(ctx, svc, tkey, serverName); rmErr != nil {
					results = append(results, &mcpapp.PushAgentResult{AgentName: tkey, Success: false, Error: rmErr.Error()})
				} else {
					results = append(results, &mcpapp.PushAgentResult{AgentName: tkey, Success: true})
				}
			}
		}
	}
	return results, conflicts, nil
}

func (r *RemoteMCPOps) GetAgentPreview(ctx context.Context, svc *mcpapp.Service, targetKey string) (*mcpapp.AgentMCPPreview, error) {
	ref := targetkey.Parse(targetKey)
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return nil, err
	}
	ag, err := findRemoteAgent(host, ref.AgentName)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ag.MCPConfigPath) == "" {
		return svc.BuildAgentPreviewFromObserved(ref.Key(), "", false, nil, nil, "")
	}

	remotePath := rfs.ExpandPath(ag.MCPConfigPath)
	data, readErr := rfs.ReadFile(ctx, remotePath)
	if readErr != nil {
		if hostfs.IsNotExist(readErr) {
			return svc.BuildAgentPreviewFromObserved(ref.Key(), remotePath, false, nil, nil, "")
		}
		return nil, readErr
	}

	tmpDir, err := os.MkdirTemp("", "sf-remote-mcp-preview-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	stagedPath := filepath.Join(tmpDir, rfs.Base(remotePath))
	if err := os.WriteFile(stagedPath, data, 0600); err != nil {
		return nil, err
	}

	adapter := svc.AdapterFor(ag.Kind, ag.Custom)
	observed, parseErr := adapter.ReadServers(stagedPath)
	parseErrStr := ""
	if parseErr != nil {
		parseErrStr = parseErr.Error()
	}

	var managed []string
	if st, stErr := r.hosts.LoadManagedState(ctx, ref.HostID); stErr == nil && st != nil {
		managed = st.MCPStates[ag.Name].ManagedServers
	}
	return svc.BuildAgentPreviewFromObserved(ref.Key(), remotePath, true, observed, managed, parseErrStr)
}

func (r *RemoteMCPOps) RemoveAgentServer(ctx context.Context, svc *mcpapp.Service, targetKey, serverName string) error {
	ref := targetkey.Parse(targetKey)
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return err
	}
	ag, err := findRemoteAgent(host, ref.AgentName)
	if err != nil {
		return err
	}
	if strings.TrimSpace(ag.MCPConfigPath) == "" {
		return fmt.Errorf("agent %s has no mcpConfigPath on host %s", ag.Name, host.Name)
	}

	remotePath := rfs.ExpandPath(ag.MCPConfigPath)
	lockKey := "remote-host:" + ref.HostID + ":" + remotePath
	return configfile.WithPathLock(lockKey, func() error {
		data, err := rfs.ReadFile(ctx, remotePath)
		if err != nil {
			if hostfs.IsNotExist(err) {
				return nil
			}
			return err
		}

		tmpDir, err := os.MkdirTemp("", "sf-remote-mcp-rm-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmpDir)

		stagedPath := filepath.Join(tmpDir, rfs.Base(remotePath))
		if err := os.WriteFile(stagedPath, data, 0600); err != nil {
			return err
		}
		hostBackupDir := filepath.Join(r.backupDir, ref.HostID)
		adapter := svc.AdapterFor(ag.Kind, ag.Custom)
		removed, err := adapter.RemoveServer(stagedPath, hostBackupDir, ag.Name, serverName)
		if err != nil {
			return err
		}
		if removed {
			updated, err := os.ReadFile(stagedPath)
			if err != nil {
				return err
			}
			if err := rfs.WriteFileAtomic(ctx, remotePath, updated, 0600); err != nil {
				return err
			}
		}

		_, err = r.hosts.UpdateManagedState(ctx, ref.HostID, func(st *remotehostdomain.RemoteManagedState) error {
			cur := st.MCPStates[ag.Name]
			next := make([]string, 0, len(cur.ManagedServers))
			for _, m := range cur.ManagedServers {
				if m != serverName {
					next = append(next, m)
				}
			}
			cur.ManagedServers = next
			st.MCPStates[ag.Name] = cur
			return nil
		})
		return err
	})
}

func (r *RemoteMCPOps) ImportFromRemoteAgents(ctx context.Context, svc *mcpapp.Service, items []mcpapp.ImportFromAgentItem, overwrite bool) (*mcpapp.ImportResult, error) {
	if len(items) == 0 {
		return &mcpapp.ImportResult{}, nil
	}
	observedCache := map[string]map[string]mcpdomain.ObservedAgentServer{}
	entries := make([]mcpapp.ObservedImportEntry, 0, len(items))

	for _, item := range items {
		obsMap, ok := observedCache[item.AgentName]
		if !ok {
			ref := targetkey.Parse(item.AgentName)
			rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
			if err != nil {
				return nil, err
			}
			ag, err := findRemoteAgent(host, ref.AgentName)
			if err != nil {
				return nil, err
			}
			remotePath := rfs.ExpandPath(ag.MCPConfigPath)
			data, err := rfs.ReadFile(ctx, remotePath)
			if err != nil {
				return nil, err
			}
			tmpDir, err := os.MkdirTemp("", "sf-remote-mcp-imp-*")
			if err != nil {
				return nil, err
			}
			staged := filepath.Join(tmpDir, rfs.Base(remotePath))
			_ = os.WriteFile(staged, data, 0600)
			obsList, readErr := svc.AdapterFor(ag.Kind, ag.Custom).ReadServers(staged)
			_ = os.RemoveAll(tmpDir)
			if readErr != nil {
				return nil, readErr
			}
			obsMap = map[string]mcpdomain.ObservedAgentServer{}
			for _, o := range obsList {
				obsMap[o.Name] = o
			}
			observedCache[item.AgentName] = obsMap
		}
		obs, exists := obsMap[item.ServerName]
		if !exists {
			continue
		}
		entries = append(entries, mcpapp.ObservedImportEntry{
			Observed:         obs,
			TargetName:       item.TargetName,
			SecretEnvKeys:    item.SecretEnvKeys,
			SecretHeaderKeys: item.SecretHeaderKeys,
		})
	}
	return svc.ImportObservedServers(entries, overwrite)
}

func (r *RemoteMCPOps) applyToRemoteTarget(
	ctx context.Context,
	svc *mcpapp.Service,
	ref targetkey.TargetRef,
	desired []mcpdomain.ResolvedMCPServer,
	op mcpgw.ApplyOperation,
	preserveManaged []string,
	forceOverwrite []string,
	forceAll bool,
	dryRun bool,
) (*mcpgw.ApplyResult, error) {
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return nil, err
	}
	ag, err := findRemoteAgent(host, ref.AgentName)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ag.MCPConfigPath) == "" {
		return nil, fmt.Errorf("agent %s has no mcpConfigPath on host %s", ag.Name, host.Name)
	}

	remotePath := rfs.ExpandPath(ag.MCPConfigPath)
	lockKey := "remote-host:" + ref.HostID + ":" + remotePath

	var finalRes *mcpgw.ApplyResult
	lockErr := configfile.WithPathLock(lockKey, func() error {
		st, err := r.hosts.LoadManagedState(ctx, ref.HostID)
		if err != nil {
			return err
		}
		prevManaged := st.MCPStates[ag.Name].ManagedServers

		tmpDir, err := os.MkdirTemp("", "sf-remote-mcp-apply-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmpDir)

		stagedPath := filepath.Join(tmpDir, rfs.Base(remotePath))
		if data, readErr := rfs.ReadFile(ctx, remotePath); readErr == nil {
			if err := os.WriteFile(stagedPath, data, 0o600); err != nil {
				return err
			}
		} else if !hostfs.IsNotExist(readErr) {
			return readErr
		}

		hostBackupDir := filepath.Join(r.backupDir, ref.HostID)
		adapter := svc.AdapterFor(ag.Kind, ag.Custom)
		res, err := adapter.ApplyServers(mcpgw.ApplyRequest{
			ConfigPath:      stagedPath,
			BackupDir:       hostBackupDir,
			AgentName:       ag.Name,
			Operation:       op,
			Desired:         desired,
			PrevManaged:     prevManaged,
			PreserveManaged: preserveManaged,
			ForceOverwrite:  forceOverwrite,
			ForceAll:        forceAll,
			DryRun:          dryRun,
		})
		if err != nil {
			return err
		}
		finalRes = res
		if dryRun {
			return nil
		}

		if updatedBytes, readErr := os.ReadFile(stagedPath); readErr == nil {
			if err := rfs.WriteFileAtomic(ctx, remotePath, updatedBytes, 0o600); err != nil {
				return fmt.Errorf("write remote mcp config %s: %w", remotePath, err)
			}
		}

		managed := append([]string(nil), res.ManagedServers...)
		sort.Strings(managed)
		hash, _ := svc.ComputeManagedHash(managed)

		_, err = r.hosts.UpdateManagedState(ctx, ref.HostID, func(st *remotehostdomain.RemoteManagedState) error {
			cur := st.MCPStates[ag.Name]
			if op == mcpgw.ApplyOperationTakeover {
				cur.Mode = string(mcpdomain.PushModeTakeover)
			} else if cur.Mode == "" {
				cur.Mode = string(mcpdomain.PushModeMerge)
			}
			cur.ManagedServers = managed
			cur.LastPushedAt = time.Now().UTC()
			cur.LastPushedHash = hash
			st.MCPStates[ag.Name] = cur
			return nil
		})
		return err
	})
	return finalRes, lockErr
}

func findRemoteAgent(host *remotehostdomain.RemoteHost, agentName string) (*remotehostdomain.RemoteAgentProfile, error) {
	for i := range host.Agents {
		if strings.EqualFold(host.Agents[i].Name, agentName) {
			cp := host.Agents[i]
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("agent %s not found on host %s", agentName, host.Name)
}
