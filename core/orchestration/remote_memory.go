package orchestration

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	memoryapp "github.com/shinerio/skillflow/core/memorycatalog/app"
	memorydomain "github.com/shinerio/skillflow/core/memorycatalog/domain"
	"github.com/shinerio/skillflow/core/platform/hostfs"
	"github.com/shinerio/skillflow/core/readmodel/agentmemory"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

type RemoteMemoryOps struct {
	hosts *remotehostapp.Service
}

func NewRemoteMemoryOps(hosts *remotehostapp.Service) *RemoteMemoryOps {
	return &RemoteMemoryOps{hosts: hosts}
}

func (r *RemoteMemoryOps) PushToTarget(
	ctx context.Context,
	pushSvc *memoryapp.PushService,
	targetKey string,
	moduleNames []string,
	mode memorydomain.PushMode,
) error {
	ref := targetkey.Parse(targetKey)
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return err
	}
	var ag *remotehostdomain.RemoteAgentProfile
	for i := range host.Agents {
		if strings.EqualFold(host.Agents[i].Name, ref.AgentName) {
			cp := host.Agents[i]
			ag = &cp
			break
		}
	}
	if ag == nil {
		return fmt.Errorf("agent %s not found on host %s", ref.AgentName, host.Name)
	}
	if strings.TrimSpace(ag.MemoryPath) == "" {
		return fmt.Errorf("agent %s on host %s has no memoryPath configured", ag.Name, host.Name)
	}

	tmpDir, err := os.MkdirTemp("", "sf-remote-mem-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	stagedMem := filepath.Join(tmpDir, "MEMORY.md")
	stagedRules := ""
	remoteMemPath := rfs.ExpandPath(ag.MemoryPath)
	if data, readErr := rfs.ReadFile(ctx, remoteMemPath); readErr == nil {
		if wErr := os.WriteFile(stagedMem, data, 0644); wErr != nil {
			return wErr
		}
	} else if !hostfs.IsNotExist(readErr) {
		return readErr
	}

	// Track existing managed sf-*.md files on remote so removals propagate cleanly.
	prevRemoteManaged := map[string]struct{}{}
	remoteRulesDir := ""
	if strings.TrimSpace(ag.RulesDir) != "" {
		remoteRulesDir = rfs.ExpandPath(ag.RulesDir)
		stagedRules = filepath.Join(tmpDir, "rules")
		if err := os.MkdirAll(stagedRules, 0755); err != nil {
			return err
		}
		if entries, dirErr := rfs.ReadDir(ctx, remoteRulesDir); dirErr == nil {
			for _, e := range entries {
				if !e.IsDir && strings.HasPrefix(e.Name, "sf-") && strings.HasSuffix(e.Name, ".md") {
					prevRemoteManaged[e.Name] = struct{}{}
					// Touch placeholder in staging so PushService detects removals.
					_ = os.WriteFile(filepath.Join(stagedRules, e.Name), []byte(""), 0644)
				}
			}
		}
	}

	adapterKind := ag.Kind
	if adapterKind == "" || ag.Custom {
		adapterKind = "custom"
	}
	hash, err := pushSvc.PushToStagedFiles(adapterKind, stagedMem, stagedRules, moduleNames, mode)
	if err != nil {
		return err
	}

	// Upload rendered main memory file atomically.
	newMemBytes, err := os.ReadFile(stagedMem)
	if err != nil {
		return err
	}
	if err := rfs.WriteFileAtomic(ctx, remoteMemPath, newMemBytes, 0644); err != nil {
		return fmt.Errorf("write remote memory %s: %w", remoteMemPath, err)
	}

	// Sync rendered sf-*.md files and delete removed ones.
	if remoteRulesDir != "" && stagedRules != "" {
		stagedEntries, err := os.ReadDir(stagedRules)
		if err != nil {
			return err
		}
		kept := map[string]struct{}{}
		for _, e := range stagedEntries {
			if e.IsDir() || !strings.HasPrefix(e.Name(), "sf-") || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			kept[e.Name()] = struct{}{}
			data, rErr := os.ReadFile(filepath.Join(stagedRules, e.Name()))
			if rErr != nil {
				return rErr
			}
			if wErr := rfs.WriteFileAtomic(ctx, rfs.Join(remoteRulesDir, e.Name()), data, 0644); wErr != nil {
				return fmt.Errorf("write remote rule %s: %w", e.Name(), wErr)
			}
		}
		for oldName := range prevRemoteManaged {
			if _, ok := kept[oldName]; !ok {
				if rmErr := rfs.Remove(ctx, rfs.Join(remoteRulesDir, oldName)); rmErr != nil && !hostfs.IsNotExist(rmErr) {
					return rmErr
				}
			}
		}
	}

	_, err = r.hosts.UpdateManagedState(ctx, ref.HostID, func(st *remotehostdomain.RemoteManagedState) error {
		prev := st.MemoryStates[ag.Name]
		prev.Mode = string(mode)
		prev.LastPushedAt = time.Now().UTC()
		prev.LastPushedHash = hash
		st.MemoryStates[ag.Name] = prev
		return nil
	})
	return err
}

func (r *RemoteMemoryOps) SavePushConfig(ctx context.Context, pushSvc *memoryapp.PushService, targetKey, mode string, autoPush bool) error {
	ref := targetkey.Parse(targetKey)
	host, ag, err := r.hosts.ResolveTarget(ref.Key())
	if err != nil {
		return err
	}
	canonKey := targetkey.Remote(host.ID, ag.Name).Key()
	if _, err := r.hosts.UpdateManagedState(ctx, host.ID, func(st *remotehostdomain.RemoteManagedState) error {
		prev := st.MemoryStates[ag.Name]
		prev.Mode = mode
		prev.AutoPush = autoPush
		st.MemoryStates[ag.Name] = prev
		return nil
	}); err != nil {
		return err
	}
	if autoPush {
		return r.PushToTarget(ctx, pushSvc, canonKey, nil, memorydomain.PushMode(mode))
	}
	return nil
}

func (r *RemoteMemoryOps) GetAllPushConfigs() []memorydomain.MemoryPushConfig {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	var out []memorydomain.MemoryPushConfig
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		cached, _ := r.hosts.CachedManagedState(h.ID)
		for _, ag := range h.Agents {
			if !ag.Enabled || strings.TrimSpace(ag.MemoryPath) == "" {
				continue
			}
			mode := memorydomain.PushModeMerge
			autoPush := false
			if cached != nil {
				if st, ok := cached.MemoryStates[ag.Name]; ok {
					if st.Mode != "" {
						mode = memorydomain.PushMode(st.Mode)
					}
					autoPush = st.AutoPush
				}
			}
			out = append(out, memorydomain.MemoryPushConfig{
				AgentType: targetkey.Remote(h.ID, ag.Name).Key(),
				Mode:      mode,
				AutoPush:  autoPush,
			})
		}
	}
	return out
}

func (r *RemoteMemoryOps) GetAllPushStatuses(currentHash string) map[string]string {
	out := map[string]string{}
	if r == nil || r.hosts == nil {
		return out
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return out
	}
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		cached, _ := r.hosts.CachedManagedState(h.ID)
		for _, ag := range h.Agents {
			if !ag.Enabled || strings.TrimSpace(ag.MemoryPath) == "" {
				continue
			}
			key := targetkey.Remote(h.ID, ag.Name).Key()
			status := "neverPushed"
			if cached != nil {
				if st, ok := cached.MemoryStates[ag.Name]; ok && !st.LastPushedAt.IsZero() {
					if currentHash != "" && st.LastPushedHash == currentHash {
						status = "synced"
					} else {
						status = "pendingPush"
					}
				}
			}
			out[key] = status
		}
	}
	return out
}

func (r *RemoteMemoryOps) GetAgentMemoryPreview(ctx context.Context, targetKey string) (*agentmemory.Preview, error) {
	ref := targetkey.Parse(targetKey)
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return nil, err
	}
	var ag *remotehostdomain.RemoteAgentProfile
	for i := range host.Agents {
		if strings.EqualFold(host.Agents[i].Name, ref.AgentName) {
			cp := host.Agents[i]
			ag = &cp
			break
		}
	}
	if ag == nil {
		return nil, fmt.Errorf("agent %s not found on host %s", ref.AgentName, host.Name)
	}

	preview := &agentmemory.Preview{
		AgentName:  ref.Key(),
		MemoryPath: ag.MemoryPath,
		RulesDir:   ag.RulesDir,
		Rules:      []agentmemory.RuleFile{},
	}
	if strings.TrimSpace(ag.MemoryPath) != "" {
		memPath := rfs.ExpandPath(ag.MemoryPath)
		preview.MemoryPath = memPath
		if data, readErr := rfs.ReadFile(ctx, memPath); readErr == nil {
			preview.MainExists = true
			preview.MainContent = string(data)
		} else if !hostfs.IsNotExist(readErr) {
			return nil, readErr
		}
	}
	if strings.TrimSpace(ag.RulesDir) != "" {
		rulesDir := rfs.ExpandPath(ag.RulesDir)
		preview.RulesDir = rulesDir
		if entries, dirErr := rfs.ReadDir(ctx, rulesDir); dirErr == nil {
			preview.RulesDirExists = true
			sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
			for _, e := range entries {
				if e.IsDir || !strings.HasSuffix(strings.ToLower(e.Name), ".md") {
					continue
				}
				rp := rfs.Join(rulesDir, e.Name)
				data, rErr := rfs.ReadFile(ctx, rp)
				if rErr != nil {
					continue
				}
				preview.Rules = append(preview.Rules, agentmemory.RuleFile{
					Name:    e.Name,
					Path:    rp,
					Content: string(data),
					Managed: strings.HasPrefix(e.Name, "sf-"),
				})
			}
		} else if !hostfs.IsNotExist(dirErr) {
			return nil, dirErr
		}
	}
	return preview, nil
}

// SyncConnectedAutoPushTargets pushes memory to connected remote hosts whose
// agents have AutoPush enabled (never blocks dialing offline hosts).
func (r *RemoteMemoryOps) SyncConnectedAutoPushTargets(ctx context.Context, pushSvc *memoryapp.PushService) error {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return err
	}
	var firstErr error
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
			if !ag.Enabled || strings.TrimSpace(ag.MemoryPath) == "" {
				continue
			}
			st, ok := cached.MemoryStates[ag.Name]
			if !ok || !st.AutoPush {
				continue
			}
			mode := memorydomain.PushModeMerge
			if st.Mode != "" {
				mode = memorydomain.PushMode(st.Mode)
			}
			tkey := targetkey.Remote(h.ID, ag.Name).Key()
			if err := r.PushToTarget(ctx, pushSvc, tkey, nil, mode); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}
