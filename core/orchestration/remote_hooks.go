package orchestration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	hookapp "github.com/shinerio/skillflow/core/hookcatalog/app"
	hookgw "github.com/shinerio/skillflow/core/hookcatalog/app/port/gateway"
	hookdomain "github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
	"github.com/shinerio/skillflow/core/platform/hostfs"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

type RemoteHooksOps struct {
	hosts     *remotehostapp.Service
	backupDir string
}

func NewRemoteHooksOps(hosts *remotehostapp.Service, backupDir string) *RemoteHooksOps {
	return &RemoteHooksOps{hosts: hosts, backupDir: backupDir}
}

func (r *RemoteHooksOps) ListTargetStatuses(svc *hookapp.Service) []*hookapp.TargetStatusView {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	var out []*hookapp.TargetStatusView
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		hostState := string(r.hosts.RuntimeState(h.ID))
		cached, _ := r.hosts.CachedManagedState(h.ID)
		for _, ag := range h.Agents {
			if !ag.Enabled {
				continue
			}
			hooksPath := effectiveRemoteHooksPath(h, ag)
			adapter := svc.AdapterFor(ag.Kind, ag.Custom)
			capInfo := adapter.Capability()
			var st remotehostdomain.RemoteHookState
			if cached != nil {
				st = cached.HookStates[ag.Name]
			}
			status := svc.EvaluateTargetStatus(
				capInfo.SupportsHooks,
				hooksPath,
				st.SelectedHookIDs,
				st.LastPushedAt,
				st.LastPushedHash,
				st.LastError,
				st.SecretPushAllowed(),
			)
			lastPushed := ""
			if !st.LastPushedAt.IsZero() {
				lastPushed = st.LastPushedAt.UTC().Format(time.RFC3339)
			}
			out = append(out, &hookapp.TargetStatusView{
				AgentName:         targetkey.Remote(h.ID, ag.Name).Key(),
				DisplayName:       ag.Name,
				AgentKind:         capInfo.AgentKind,
				HostID:            h.ID,
				HostName:          h.Name,
				IsLocal:           false,
				HostState:         hostState,
				HooksConfigPath:   hooksPath,
				Custom:            ag.Custom,
				Maturity:          capInfo.Maturity,
				SupportsHooks:     capInfo.SupportsHooks,
				BlockingSemantics: capInfo.BlockingSemantics,
				AutoPush:          st.AutoPush,
				AllowSecretPush:   st.SecretPushAllowed(),
				SelectedHookIDs:   append([]string(nil), st.SelectedHookIDs...),
				PushedHookIDs:     remoteManagedHookIDs(st.ManagedSignatures),
				Status:            status,
				ManagedCount:      len(st.ManagedSignatures),
				LastPushedAt:      lastPushed,
				LastError:         st.LastError,
				Warnings:          fromRemoteHookWarnings(st.Warnings),
			})
		}
	}
	return out
}

func (r *RemoteHooksOps) EnrichHookSummaries(summaries []*hookapp.HookSummary) {
	if r == nil || r.hosts == nil || len(summaries) == 0 {
		return
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return
	}
	byID := make(map[string]*hookapp.HookSummary, len(summaries))
	for _, s := range summaries {
		byID[s.ID] = s
	}
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		cached, _ := r.hosts.CachedManagedState(h.ID)
		if cached == nil {
			continue
		}
		for agName, st := range cached.HookStates {
			tkey := targetkey.Remote(h.ID, agName).Key()
			for _, hid := range st.SelectedHookIDs {
				if sum, ok := byID[hid]; ok {
					sum.SelectedAgents = mergeUniqueStrings(sum.SelectedAgents, []string{tkey})
				}
			}
			for _, sig := range st.ManagedSignatures {
				if sum, ok := byID[sig.HookID]; ok {
					sum.PushedAgents = mergeUniqueStrings(sum.PushedAgents, []string{tkey})
				}
			}
		}
	}
}

func (r *RemoteHooksOps) SaveTargetConfig(
	ctx context.Context,
	svc *hookapp.Service,
	targetKey string,
	autoPush, allowSecretPush bool,
	selectedHookIDs []string,
) error {
	ref := targetkey.Parse(targetKey)
	host, ag, err := r.hosts.ResolveTarget(ref.Key())
	if err != nil {
		return err
	}
	canonKey := targetkey.Remote(host.ID, ag.Name).Key()
	if _, err := r.hosts.UpdateManagedState(ctx, host.ID, func(st *remotehostdomain.RemoteManagedState) error {
		cur := st.HookStates[ag.Name]
		cur.AutoPush = autoPush
		allow := allowSecretPush
		cur.AllowSecretPush = &allow
		if selectedHookIDs != nil {
			cur.SelectedHookIDs = uniqueSortedStrings(selectedHookIDs)
		}
		st.HookStates[ag.Name] = cur
		return nil
	}); err != nil {
		return err
	}
	if autoPush {
		_, err := r.PushTarget(ctx, svc, canonKey, false)
		return err
	}
	return nil
}

// SetHookTargets updates remote target selection for hookID in one batched
// managed_state update per affected host. Offline hosts that are not explicitly
// targeted are skipped rather than blocking or aborting online hosts.
func (r *RemoteHooksOps) SetHookTargets(
	ctx context.Context,
	svc *hookapp.Service,
	hookID string,
	desiredRemoteKeys []string,
) error {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return err
	}
	wantByHost := map[string]map[string]bool{}
	for _, k := range desiredRemoteKeys {
		ref := targetkey.Parse(k)
		if ref.IsLocal() {
			continue
		}
		if wantByHost[ref.HostID] == nil {
			wantByHost[ref.HostID] = map[string]bool{}
		}
		wantByHost[ref.HostID][ref.AgentName] = true
	}

	var errs []error
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		_, _, isConnected := r.hosts.OpenHostFSIfConnected(h.ID)
		cached, _ := r.hosts.CachedManagedState(h.ID)
		explicitWant := len(wantByHost[h.ID]) > 0
		cachedHasHook := false
		if cached != nil {
			for _, st := range cached.HookStates {
				for _, id := range st.SelectedHookIDs {
					if id == hookID {
						cachedHasHook = true
						break
					}
				}
			}
		}
		// Skip offline hosts unless explicitly requested by caller.
		if !isConnected && !explicitWant && !cachedHasHook {
			continue
		}
		if !isConnected && !explicitWant {
			// Offline host previously had hookID in cache; don't block other hosts.
			continue
		}

		var autoPushTargets []string
		changedAny := false
		_, updErr := r.hosts.UpdateManagedState(ctx, h.ID, func(st *remotehostdomain.RemoteManagedState) error {
			autoPushTargets = nil
			changedAny = false
			for _, ag := range h.Agents {
				if !ag.Enabled {
					continue
				}
				want := wantByHost[h.ID][ag.Name]
				cur := st.HookStates[ag.Name]
				had := false
				for _, id := range cur.SelectedHookIDs {
					if id == hookID {
						had = true
						break
					}
				}
				if had == want {
					continue
				}
				changedAny = true
				if want {
					cur.SelectedHookIDs = uniqueSortedStrings(append(cur.SelectedHookIDs, hookID))
				} else {
					next := make([]string, 0, len(cur.SelectedHookIDs))
					for _, id := range cur.SelectedHookIDs {
						if id != hookID {
							next = append(next, id)
						}
					}
					cur.SelectedHookIDs = next
				}
				st.HookStates[ag.Name] = cur
				if cur.AutoPush {
					autoPushTargets = append(autoPushTargets, targetkey.Remote(h.ID, ag.Name).Key())
				}
			}
			return nil
		})
		if updErr != nil {
			errs = append(errs, fmt.Errorf("host %s: %w", h.Name, updErr))
			continue
		}
		if changedAny {
			for _, tkey := range autoPushTargets {
				if _, pErr := r.PushTarget(ctx, svc, tkey, false); pErr != nil {
					errs = append(errs, fmt.Errorf("push %s: %w", tkey, pErr))
				}
			}
		}
	}
	return errors.Join(errs...)
}

// DeleteHook prunes a deleted hookID from all connected remote hosts' managed state,
// reconciles their configs when removeFromAgents is true, and removes orphaned
// remote bundle directories under <remoteHome>/.skillflow/hooks/<hookID>.
func (r *RemoteHooksOps) DeleteHook(ctx context.Context, svc *hookapp.Service, hookID string, removeFromAgents bool) error {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return err
	}
	var errs []error
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		rfs, _, connected := r.hosts.OpenHostFSIfConnected(h.ID)
		if !connected {
			continue
		}
		var affectedAgents []string
		_, updErr := r.hosts.UpdateManagedState(ctx, h.ID, func(st *remotehostdomain.RemoteManagedState) error {
			affectedAgents = nil
			for agName, cur := range st.HookStates {
				changed := false
				nextSel := make([]string, 0, len(cur.SelectedHookIDs))
				for _, id := range cur.SelectedHookIDs {
					if id == hookID {
						changed = true
						continue
					}
					nextSel = append(nextSel, id)
				}
				hasSig := false
				nextSigs := make([]remotehostdomain.RemoteHookSignature, 0, len(cur.ManagedSignatures))
				for _, sig := range cur.ManagedSignatures {
					if sig.HookID == hookID {
						hasSig = true
						changed = true
						// When removeFromAgents is false, detach from ManagedSignatures so later
						// AutoPush syncs do not remove the retained remote entry.
						if !removeFromAgents {
							continue
						}
					}
					nextSigs = append(nextSigs, sig)
				}
				if changed || hasSig {
					cur.SelectedHookIDs = nextSel
					if !removeFromAgents {
						cur.ManagedSignatures = nextSigs
					}
					st.HookStates[agName] = cur
					if hasSig || removeFromAgents {
						affectedAgents = append(affectedAgents, agName)
					}
				}
			}
			return nil
		})
		if updErr != nil {
			errs = append(errs, fmt.Errorf("host %s: %w", h.Name, updErr))
			continue
		}
		if removeFromAgents {
			allRemovedCleanly := true
			for _, agName := range affectedAgents {
				tkey := targetkey.Remote(h.ID, agName).Key()
				pRes, pErr := r.PushTarget(ctx, svc, tkey, false)
				if pErr != nil {
					allRemovedCleanly = false
					errs = append(errs, fmt.Errorf("remove hook on %s: %w", tkey, pErr))
				} else if pRes != nil && (!pRes.Success || len(pRes.Conflicts) > 0) {
					allRemovedCleanly = false
				}
			}
			// Only delete remote bundle scripts once every affected agent cleanly removed the hook.
			if allRemovedCleanly {
				remoteHookDir := hostfs.JoinForOS(rfs.RemoteOS(), rfs.HomeDir(), ".skillflow", "hooks", hookID)
				if rmErr := rfs.RemoveAll(ctx, remoteHookDir); rmErr != nil && !hostfs.IsNotExist(rmErr) {
					errs = append(errs, fmt.Errorf("cleanup remote hook dir %s: %w", remoteHookDir, rmErr))
				}
			}
		}
	}
	return errors.Join(errs...)
}

// RenameHook propagates a hook ID rename to connected remote hosts' managed_state.json.
func (r *RemoteHooksOps) RenameHook(ctx context.Context, oldID, newID string) error {
	if r == nil || r.hosts == nil || oldID == "" || newID == "" || oldID == newID {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	var errs []error
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		if _, _, connected := r.hosts.OpenHostFSIfConnected(h.ID); !connected {
			continue
		}
		_, updErr := r.hosts.UpdateManagedState(ctx, h.ID, func(st *remotehostdomain.RemoteManagedState) error {
			for agName, cur := range st.HookStates {
				for i, id := range cur.SelectedHookIDs {
					if id == oldID {
						cur.SelectedHookIDs[i] = newID
					}
				}
				cur.SelectedHookIDs = uniqueSortedStrings(cur.SelectedHookIDs)
				for i, sig := range cur.ManagedSignatures {
					if sig.HookID == oldID {
						cur.ManagedSignatures[i].HookID = newID
					}
				}
				st.HookStates[agName] = cur
			}
			return nil
		})
		if updErr != nil {
			errs = append(errs, fmt.Errorf("host %s: %w", h.Name, updErr))
		}
	}
	return errors.Join(errs...)
}

// SyncConnectedAutoPushTargets reconciles hooks on currently connected remote
// hosts whose agents have AutoPush enabled (never dials offline hosts).
func (r *RemoteHooksOps) SyncConnectedAutoPushTargets(ctx context.Context, svc *hookapp.Service) []*hookapp.PushTargetResult {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	var results []*hookapp.PushTargetResult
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
			if !ag.Enabled {
				continue
			}
			st, ok := cached.HookStates[ag.Name]
			if !ok || !st.AutoPush {
				continue
			}
			tkey := targetkey.Remote(h.ID, ag.Name).Key()
			res, _ := r.PushTarget(ctx, svc, tkey, false)
			if res != nil {
				results = append(results, res)
			}
		}
	}
	return results
}

func (r *RemoteHooksOps) PreviewPushTarget(ctx context.Context, svc *hookapp.Service, targetKey string) (*hookapp.PushTargetResult, error) {
	return r.applyRemoteTarget(ctx, svc, targetKey, false, true)
}

func (r *RemoteHooksOps) PushTarget(ctx context.Context, svc *hookapp.Service, targetKey string, forceOverwrite bool) (*hookapp.PushTargetResult, error) {
	return r.applyRemoteTarget(ctx, svc, targetKey, forceOverwrite, false)
}

func (r *RemoteHooksOps) PushHookToTarget(ctx context.Context, svc *hookapp.Service, hookID, targetKey string, forceOverwrite bool) (*hookapp.PushTargetResult, error) {
	cleanID := strings.TrimSpace(hookID)
	if cleanID == "" {
		return nil, fmt.Errorf("hook id is required")
	}
	detail, err := svc.GetHookDetail(cleanID)
	if err != nil {
		return nil, err
	}
	if !detail.Hook.Enabled {
		return nil, fmt.Errorf("hook %q is disabled; enable it before pushing", detail.Hook.ID)
	}
	ref := targetkey.Parse(targetKey)
	host, ag, err := r.hosts.ResolveTarget(ref.Key())
	if err != nil {
		return nil, err
	}
	canonKey := targetkey.Remote(host.ID, ag.Name).Key()
	if !svc.AdapterFor(ag.Kind, ag.Custom).Capability().SupportsHooks {
		return &hookapp.PushTargetResult{AgentName: canonKey, Success: false, Error: hookdomain.ErrUnsupportedAgent.Error()}, hookdomain.ErrUnsupportedAgent
	}
	if strings.TrimSpace(effectiveRemoteHooksPath(*host, *ag)) == "" {
		err := fmt.Errorf("agent %s has no hooksConfigPath on host %s", ag.Name, host.Name)
		return &hookapp.PushTargetResult{AgentName: canonKey, Success: false, Error: err.Error()}, err
	}

	added := false
	if _, err := r.hosts.UpdateManagedState(ctx, host.ID, func(st *remotehostdomain.RemoteManagedState) error {
		cur := st.HookStates[ag.Name]
		for _, id := range cur.SelectedHookIDs {
			if id == detail.Hook.ID {
				return nil
			}
		}
		cur.SelectedHookIDs = uniqueSortedStrings(append(cur.SelectedHookIDs, detail.Hook.ID))
		st.HookStates[ag.Name] = cur
		added = true
		return nil
	}); err != nil {
		return nil, err
	}

	res, err := r.PushTarget(ctx, svc, canonKey, forceOverwrite)
	if err != nil && added {
		_, _ = r.hosts.UpdateManagedState(ctx, host.ID, func(st *remotehostdomain.RemoteManagedState) error {
			cur := st.HookStates[ag.Name]
			next := make([]string, 0, len(cur.SelectedHookIDs))
			for _, id := range cur.SelectedHookIDs {
				if id != detail.Hook.ID {
					next = append(next, id)
				}
			}
			cur.SelectedHookIDs = next
			st.HookStates[ag.Name] = cur
			return nil
		})
	}
	return res, err
}

func (r *RemoteHooksOps) RemoveHookFromTarget(ctx context.Context, svc *hookapp.Service, hookID, targetKey string, forceOverwrite bool) (*hookapp.PushTargetResult, error) {
	cleanID := strings.TrimSpace(hookID)
	if cleanID == "" {
		return nil, fmt.Errorf("hook id is required")
	}
	ref := targetkey.Parse(targetKey)
	host, ag, err := r.hosts.ResolveTarget(ref.Key())
	if err != nil {
		return nil, err
	}
	canonKey := targetkey.Remote(host.ID, ag.Name).Key()
	if !svc.AdapterFor(ag.Kind, ag.Custom).Capability().SupportsHooks {
		return &hookapp.PushTargetResult{AgentName: canonKey, Success: false, Error: hookdomain.ErrUnsupportedAgent.Error()}, hookdomain.ErrUnsupportedAgent
	}
	if strings.TrimSpace(effectiveRemoteHooksPath(*host, *ag)) == "" {
		err := fmt.Errorf("agent %s has no hooksConfigPath on host %s", ag.Name, host.Name)
		return &hookapp.PushTargetResult{AgentName: canonKey, Success: false, Error: err.Error()}, err
	}

	wasSelected := false
	if _, err := r.hosts.UpdateManagedState(ctx, host.ID, func(st *remotehostdomain.RemoteManagedState) error {
		cur := st.HookStates[ag.Name]
		next := make([]string, 0, len(cur.SelectedHookIDs))
		for _, id := range cur.SelectedHookIDs {
			if id == cleanID {
				wasSelected = true
				continue
			}
			next = append(next, id)
		}
		if wasSelected {
			cur.SelectedHookIDs = next
			st.HookStates[ag.Name] = cur
		}
		return nil
	}); err != nil {
		return nil, err
	}

	res, err := r.PushTarget(ctx, svc, canonKey, forceOverwrite)
	if err != nil && wasSelected {
		_, _ = r.hosts.UpdateManagedState(ctx, host.ID, func(st *remotehostdomain.RemoteManagedState) error {
			cur := st.HookStates[ag.Name]
			cur.SelectedHookIDs = uniqueSortedStrings(append(cur.SelectedHookIDs, cleanID))
			st.HookStates[ag.Name] = cur
			return nil
		})
		return res, err
	}

	// If cleanly removed and no agent on this host references cleanID anymore, clean up remote bundle scripts.
	if err == nil && res != nil && res.Success && len(res.Conflicts) == 0 {
		if st, loadErr := r.hosts.LoadManagedState(ctx, host.ID); loadErr == nil && st != nil {
			stillUsed := false
			for _, hs := range st.HookStates {
				for _, id := range hs.SelectedHookIDs {
					if id == cleanID {
						stillUsed = true
						break
					}
				}
				for _, sig := range hs.ManagedSignatures {
					if sig.HookID == cleanID {
						stillUsed = true
						break
					}
				}
				if stillUsed {
					break
				}
			}
			if !stillUsed {
				if rfs, _, openErr := r.hosts.OpenHostFS(ctx, host.ID); openErr == nil && rfs != nil {
					remoteHookDir := hostfs.JoinForOS(rfs.RemoteOS(), rfs.HomeDir(), ".skillflow", "hooks", cleanID)
					_ = rfs.RemoveAll(ctx, remoteHookDir)
				}
			}
		}
	}
	return res, err
}

func remoteManagedHookIDs(sigs []remotehostdomain.RemoteHookSignature) []string {
	if len(sigs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(sigs))
	for _, sig := range sigs {
		if id := strings.TrimSpace(sig.HookID); id != "" {
			ids = append(ids, id)
		}
	}
	return uniqueSortedStrings(ids)
}

func (r *RemoteHooksOps) applyRemoteTarget(
	ctx context.Context,
	svc *hookapp.Service,
	targetKey string,
	forceOverwrite bool,
	dryRun bool,
) (*hookapp.PushTargetResult, error) {
	ref := targetkey.Parse(targetKey)
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: err.Error()}, err
	}
	ag, err := findRemoteAgent(host, ref.AgentName)
	if err != nil {
		return &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: err.Error()}, err
	}
	adapter := svc.AdapterFor(ag.Kind, ag.Custom)
	capInfo := adapter.Capability()
	if !capInfo.SupportsHooks {
		return &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: hookdomain.ErrUnsupportedAgent.Error()}, hookdomain.ErrUnsupportedAgent
	}
	hooksPath := effectiveRemoteHooksPath(*host, *ag)
	if strings.TrimSpace(hooksPath) == "" {
		err := fmt.Errorf("agent %s has no hooksConfigPath on host %s", ag.Name, host.Name)
		return &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: err.Error()}, err
	}

	remoteConfigPath := rfs.ExpandPath(hooksPath)
	lockKey := "remote-host:" + ref.HostID + ":" + remoteConfigPath

	var finalRes *hookapp.PushTargetResult
	lockErr := configfile.WithPathLock(lockKey, func() error {
		st, err := r.hosts.LoadManagedState(ctx, ref.HostID)
		if err != nil {
			finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: err.Error()}
			return err
		}
		curState := st.HookStates[ag.Name]

		allowSecretPush := curState.SecretPushAllowed()
		remoteHookDirFn := func(hookID string) string {
			return hostfs.JoinForOS(rfs.RemoteOS(), rfs.HomeDir(), ".skillflow", "hooks", hookID)
		}
		resolved, vaultLockedIDs, vaultWarnings, appliedHash, err := svc.ResolveHooksForPushWithPolicy(curState.SelectedHookIDs, allowSecretPush, remoteHookDirFn)
		if err != nil {
			finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: err.Error(), Warnings: vaultWarnings}
			return err
		}

		// Mirror bundle scripts to <remoteHome>/.skillflow/hooks/<id>/scripts/ with stale-file pruning.
		if !dryRun {
			isWindowsRemote := strings.EqualFold(strings.TrimSpace(rfs.RemoteOS()), "windows")
			for _, rh := range resolved {
				remoteScriptsDir := hostfs.JoinForOS(rfs.RemoteOS(), rh.HookDir, "scripts")
				if len(rh.Scripts) == 0 {
					if rmErr := rfs.RemoveAll(ctx, remoteScriptsDir); rmErr != nil && !hostfs.IsNotExist(rmErr) {
						finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: rmErr.Error()}
						return rmErr
					}
					continue
				}
				perm := os.FileMode(0o755)
				if isWindowsRemote {
					perm = 0o644
				}
				desiredNames := make(map[string]bool, len(rh.Scripts))
				for _, scriptName := range rh.Scripts {
					desiredNames[scriptName] = true
					content, readErr := svc.ReadScript(rh.Hook.ID, scriptName)
					if readErr != nil {
						finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: readErr.Error()}
						return readErr
					}
					remoteFile := hostfs.JoinForOS(rfs.RemoteOS(), remoteScriptsDir, scriptName)
					if writeErr := rfs.WriteFileAtomic(ctx, remoteFile, []byte(content), perm); writeErr != nil {
						finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: writeErr.Error()}
						return writeErr
					}
				}
				// Prune stale scripts no longer present in local bundle; propagate non-not-found errors.
				if existingEntries, rdErr := rfs.ReadDir(ctx, remoteScriptsDir); rdErr == nil {
					for _, e := range existingEntries {
						if !e.IsDir && !desiredNames[e.Name] {
							stalePath := hostfs.JoinForOS(rfs.RemoteOS(), remoteScriptsDir, e.Name)
							if rmErr := rfs.Remove(ctx, stalePath); rmErr != nil && !hostfs.IsNotExist(rmErr) {
								finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: rmErr.Error()}
								return rmErr
							}
						}
					}
				} else if !hostfs.IsNotExist(rdErr) {
					finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: rdErr.Error()}
					return rdErr
				}
			}
		}

		tmpDir, err := os.MkdirTemp("", "sf-remote-hooks-apply-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmpDir)

		stagedPath := filepath.Join(tmpDir, rfs.Base(remoteConfigPath))
		if data, readErr := rfs.ReadFile(ctx, remoteConfigPath); readErr == nil {
			if err := os.WriteFile(stagedPath, data, 0o600); err != nil {
				return err
			}
		} else if !hostfs.IsNotExist(readErr) {
			return readErr
		}
		// For OpenCode remote targets, stage existing manifest so PreserveHookIDs and diffing work accurately.
		// Propagate non-not-found read errors and staging errors so a failed read never wipes locked rules.
		if strings.EqualFold(ag.Kind, "opencode") && !ag.Custom {
			remoteManifest := hostfs.JoinForOS(rfs.RemoteOS(), rfs.Dir(remoteConfigPath), "plugins", "sf-hooks-manifest.json")
			mData, mErr := rfs.ReadFile(ctx, remoteManifest)
			if mErr == nil {
				if mkErr := os.MkdirAll(filepath.Join(tmpDir, "plugins"), 0o755); mkErr != nil {
					return mkErr
				}
				if wErr := os.WriteFile(filepath.Join(tmpDir, "plugins", "sf-hooks-manifest.json"), mData, 0o600); wErr != nil {
					return wErr
				}
			} else if !hostfs.IsNotExist(mErr) {
				finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: mErr.Error(), Warnings: vaultWarnings}
				return fmt.Errorf("read remote opencode manifest %s: %w", remoteManifest, mErr)
			}
		}

		hostBackupDir := filepath.Join(r.backupDir, ref.HostID)
		applyRes, applyErr := adapter.ApplyHooks(hookgw.ApplyRequest{
			ConfigPath:      stagedPath,
			BackupDir:       hostBackupDir,
			AgentName:       ag.Name, // Clean agent name (never targetKey containing ':') for Windows-safe backups
			TargetOS:        rfs.RemoteOS(),
			Desired:         resolved,
			PrevManaged:     fromRemoteHookSignatures(curState.ManagedSignatures),
			PreserveHookIDs: vaultLockedIDs,
			ForceOverwrite:  forceOverwrite,
			DryRun:          dryRun,
			AllowSecretPush: allowSecretPush,
		})
		if applyErr != nil {
			if !dryRun {
				_, _ = r.hosts.UpdateManagedState(ctx, ref.HostID, func(st *remotehostdomain.RemoteManagedState) error {
					cur := st.HookStates[ag.Name]
					cur.LastError = applyErr.Error()
					cur.Warnings = toRemoteHookWarnings(vaultWarnings)
					st.HookStates[ag.Name] = cur
					return nil
				})
			}
			finalRes = &hookapp.PushTargetResult{
				AgentName: targetKey,
				Success:   false,
				Error:     applyErr.Error(),
				Warnings:  vaultWarnings,
			}
			return applyErr
		}

		allWarnings := append(vaultWarnings, applyRes.Warnings...)
		if dryRun {
			finalRes = &hookapp.PushTargetResult{
				AgentName:    targetKey,
				Success:      len(applyRes.Conflicts) == 0,
				Conflicts:    applyRes.Conflicts,
				Warnings:     allWarnings,
				ManagedCount: len(applyRes.ManagedSignatures),
			}
			return nil
		}

		// Only upload remote config when changes occurred.
		if applyRes.HasFileChanges {
			if updatedBytes, readErr := os.ReadFile(stagedPath); readErr == nil {
				if err := rfs.WriteFileAtomic(ctx, remoteConfigPath, updatedBytes, 0o600); err != nil {
					finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: err.Error()}
					return err
				}
			}
		}

		remoteConfigDir := rfs.Dir(remoteConfigPath)
		for relPath, content := range applyRes.SidecarFiles {
			parts := append([]string{remoteConfigDir}, strings.Split(filepath.ToSlash(relPath), "/")...)
			dest := hostfs.JoinForOS(rfs.RemoteOS(), parts...)
			perm := os.FileMode(0o644)
			if strings.HasSuffix(relPath, ".json") {
				perm = 0o600
			}
			if err := rfs.WriteFileAtomic(ctx, dest, content, perm); err != nil {
				finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: err.Error()}
				return err
			}
		}
		for _, relPath := range applyRes.SidecarDeletes {
			parts := append([]string{remoteConfigDir}, strings.Split(filepath.ToSlash(relPath), "/")...)
			dest := hostfs.JoinForOS(rfs.RemoteOS(), parts...)
			if rmErr := rfs.Remove(ctx, dest); rmErr != nil && !hostfs.IsNotExist(rmErr) {
				finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: rmErr.Error()}
				return rmErr
			}
		}

		// Record the hash of the exact snapshot resolved and applied above.
		pushedHash := appliedHash
		if len(applyRes.Conflicts) > 0 || len(vaultLockedIDs) > 0 {
			pushedHash = "incomplete:" + appliedHash
		}
		_, err = r.hosts.UpdateManagedState(ctx, ref.HostID, func(st *remotehostdomain.RemoteManagedState) error {
			cur := st.HookStates[ag.Name]
			cur.ManagedSignatures = toRemoteHookSignatures(applyRes.ManagedSignatures)
			cur.LastPushedAt = time.Now().UTC()
			cur.LastPushedHash = pushedHash
			cur.LastError = ""
			cur.Warnings = toRemoteHookWarnings(allWarnings)
			st.HookStates[ag.Name] = cur
			return nil
		})
		if err != nil {
			finalRes = &hookapp.PushTargetResult{AgentName: targetKey, Success: false, Error: err.Error()}
			return err
		}

		finalRes = &hookapp.PushTargetResult{
			AgentName:    targetKey,
			Success:      len(applyRes.Conflicts) == 0,
			Conflicts:    applyRes.Conflicts,
			Warnings:     allWarnings,
			ManagedCount: len(applyRes.ManagedSignatures),
		}
		return nil
	})
	return finalRes, lockErr
}

func (r *RemoteHooksOps) GetAgentPreview(ctx context.Context, svc *hookapp.Service, targetKey string) (*hookapp.AgentHooksPreview, error) {
	ref := targetkey.Parse(targetKey)
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return nil, err
	}
	ag, err := findRemoteAgent(host, ref.AgentName)
	if err != nil {
		return nil, err
	}
	adapter := svc.AdapterFor(ag.Kind, ag.Custom)
	capInfo := adapter.Capability()
	hooksPath := effectiveRemoteHooksPath(*host, *ag)
	if !capInfo.SupportsHooks || strings.TrimSpace(hooksPath) == "" {
		return svc.BuildAgentPreviewFromObserved(ref.Key(), hooksPath, false, capInfo, nil, nil, ""), nil
	}

	remotePath := rfs.ExpandPath(hooksPath)
	readRemotePath := remotePath
	if strings.EqualFold(ag.Kind, "opencode") && !ag.Custom {
		readRemotePath = hostfs.JoinForOS(rfs.RemoteOS(), rfs.Dir(remotePath), "plugins", "sf-hooks-manifest.json")
	}
	data, readErr := rfs.ReadFile(ctx, readRemotePath)
	if readErr != nil {
		if hostfs.IsNotExist(readErr) {
			return svc.BuildAgentPreviewFromObserved(ref.Key(), remotePath, false, capInfo, nil, nil, ""), nil
		}
		return nil, readErr
	}

	tmpDir, err := os.MkdirTemp("", "sf-remote-hooks-preview-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	var stagedReadTarget string
	if strings.EqualFold(ag.Kind, "opencode") && !ag.Custom {
		pluginsDir := filepath.Join(tmpDir, "plugins")
		if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(pluginsDir, "sf-hooks-manifest.json"), data, 0o600); err != nil {
			return nil, err
		}
		stagedReadTarget = filepath.Join(tmpDir, "opencode.json")
	} else {
		stagedReadTarget = filepath.Join(tmpDir, rfs.Base(remotePath))
		if err := os.WriteFile(stagedReadTarget, data, 0o600); err != nil {
			return nil, err
		}
	}

	observed, parseErr := adapter.ReadHooks(stagedReadTarget)
	parseErrStr := ""
	if parseErr != nil {
		parseErrStr = parseErr.Error()
	}

	managedBySig := map[string]string{}
	if st, stErr := r.hosts.LoadManagedState(ctx, ref.HostID); stErr == nil && st != nil {
		for _, sig := range st.HookStates[ag.Name].ManagedSignatures {
			managedBySig[sig.Signature] = sig.HookID
		}
	}
	return svc.BuildAgentPreviewFromObserved(ref.Key(), remotePath, true, capInfo, observed, managedBySig, parseErrStr), nil
}

func effectiveRemoteHooksPath(h remotehostdomain.RemoteHost, ag remotehostdomain.RemoteAgentProfile) string {
	if p := strings.TrimSpace(ag.HooksConfigPath); p != "" {
		return p
	}
	if ag.Custom {
		return ""
	}
	return remotehostdomain.DefaultRemoteAgentProfile(ag.Kind, h.RemoteOS, h.RemoteHome).HooksConfigPath
}

func toRemoteHookSignatures(in []hookdomain.ManagedSignature) []remotehostdomain.RemoteHookSignature {
	if len(in) == 0 {
		return nil
	}
	out := make([]remotehostdomain.RemoteHookSignature, 0, len(in))
	for _, s := range in {
		out = append(out, remotehostdomain.RemoteHookSignature{
			HookID:      s.HookID,
			NativeEvent: s.NativeEvent,
			Matcher:     s.Matcher,
			HandlerType: s.HandlerType,
			Target:      s.Target,
			Signature:   s.Signature,
		})
	}
	return out
}

func fromRemoteHookSignatures(in []remotehostdomain.RemoteHookSignature) []hookdomain.ManagedSignature {
	if len(in) == 0 {
		return nil
	}
	out := make([]hookdomain.ManagedSignature, 0, len(in))
	for _, s := range in {
		out = append(out, hookdomain.ManagedSignature{
			HookID:      s.HookID,
			NativeEvent: s.NativeEvent,
			Matcher:     s.Matcher,
			HandlerType: s.HandlerType,
			Target:      s.Target,
			Signature:   s.Signature,
		})
	}
	return out
}

func toRemoteHookWarnings(in []hookdomain.CompatibilityWarning) []remotehostdomain.RemoteHookWarning {
	if len(in) == 0 {
		return nil
	}
	out := make([]remotehostdomain.RemoteHookWarning, 0, len(in))
	for _, w := range in {
		out = append(out, remotehostdomain.RemoteHookWarning{
			HookID:   w.HookID,
			HookName: w.HookName,
			Code:     w.Code,
			Message:  w.Message,
		})
	}
	return out
}

func fromRemoteHookWarnings(in []remotehostdomain.RemoteHookWarning) []hookdomain.CompatibilityWarning {
	if len(in) == 0 {
		return nil
	}
	out := make([]hookdomain.CompatibilityWarning, 0, len(in))
	for _, w := range in {
		out = append(out, hookdomain.CompatibilityWarning{
			HookID:   w.HookID,
			HookName: w.HookName,
			Code:     w.Code,
			Message:  w.Message,
		})
	}
	return out
}

func uniqueSortedStrings(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(items))
	for _, s := range items {
		v := strings.TrimSpace(s)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
