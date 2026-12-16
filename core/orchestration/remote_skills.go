package orchestration

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/shinerio/skillflow/core/platform/eventbus"
	"github.com/shinerio/skillflow/core/platform/hostfs"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
	skillquery "github.com/shinerio/skillflow/core/skillcatalog/app/query"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
)

// RemoteSkillOps orchestrates skill installation, uninstallation, outdated sync,
// scanning, and pulling against remote SSH hosts while persisting managed state
// into each remote host's ~/.skillflow/managed_state.json.
type RemoteSkillOps struct {
	hosts *remotehostapp.Service
}

func NewRemoteSkillOps(hosts *remotehostapp.Service) *RemoteSkillOps {
	return &RemoteSkillOps{hosts: hosts}
}

func (r *RemoteSkillOps) ListInstallTargets() []RemoteSkillTarget {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	var out []RemoteSkillTarget
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		state := string(r.hosts.RuntimeState(h.ID))
		for _, ag := range h.Agents {
			if !ag.Enabled || strings.TrimSpace(ag.PushDir) == "" {
				continue
			}
			key := targetkey.Remote(h.ID, ag.Name).Key()
			out = append(out, RemoteSkillTarget{
				AgentName:       key,
				DisplayName:     ag.Name,
				AgentKind:       ag.Kind,
				HostID:          h.ID,
				HostName:        h.Name,
				IsLocal:         false,
				HostState:       state,
				SupportsSymlink: false,
				Dir:             ag.PushDir,
				DirExists:       state == string(remotehostdomain.StateConnected),
			})
		}
	}
	return out
}

type RemoteSkillTarget struct {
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

func (r *RemoteSkillOps) GetInstallStatus(skill *skilldomain.InstalledSkill, allSkills []*skilldomain.InstalledSkill) []SkillInstallStatusEntry {
	if r == nil || r.hosts == nil || skill == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	sameNameIDs := map[string]struct{}{}
	for _, other := range allSkills {
		if other != nil && other.ID != skill.ID && other.Name == skill.Name {
			sameNameIDs[other.ID] = struct{}{}
		}
	}

	var entries []SkillInstallStatusEntry
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		hostState := string(r.hosts.RuntimeState(h.ID))
		cached, _ := r.hosts.CachedManagedState(h.ID)
		for _, ag := range h.Agents {
			if !ag.Enabled || strings.TrimSpace(ag.PushDir) == "" {
				continue
			}
			tkey := targetkey.Remote(h.ID, ag.Name).Key()
			entry := SkillInstallStatusEntry{
				AgentInstallState: agentdomain.AgentInstallState{
					AgentName: tkey,
					Dir:       ag.PushDir,
					DirExists: hostState == string(remotehostdomain.StateConnected),
				},
				DisplayName: ag.Name,
				AgentKind:   ag.Kind,
				HostID:      h.ID,
				HostName:    h.Name,
				HostState:   hostState,
				IsLocal:     false,
			}
			if cached != nil {
				if rec, ok := cached.SkillInstalls[skill.ID][ag.Name]; ok {
					entry.Installed = true
					entry.Mode = agentdomain.InstallModeCopy
					if skill.ContentHash != "" && rec.ContentHash != "" && rec.ContentHash != skill.ContentHash {
						entry.Outdated = true
					}
				}
				for otherID := range sameNameIDs {
					if _, conflict := cached.SkillInstalls[otherID][ag.Name]; conflict {
						entry.NameConflict = true
						entry.ConflictSkillID = otherID
						break
					}
				}
			}
			entries = append(entries, entry)
		}
	}
	return entries
}

func (r *RemoteSkillOps) InstallSkill(ctx context.Context, skill *skilldomain.InstalledSkill, allSkills []*skilldomain.InstalledSkill, targetKeys []string) (InstallSkillResult, error) {
	result := InstallSkillResult{}
	if r == nil || r.hosts == nil || skill == nil || len(targetKeys) == 0 {
		return result, nil
	}

	byID := make(map[string]*skilldomain.InstalledSkill, len(allSkills))
	for _, s := range allSkills {
		if s != nil {
			byID[s.ID] = s
		}
	}

	// Group targets by hostID so each host updates managed_state.json once per batch.
	byHost := map[string][]string{}
	hostOrder := []string{}
	for _, tk := range targetKeys {
		ref := targetkey.Parse(tk)
		if ref.IsLocal() {
			continue
		}
		if _, seen := byHost[ref.HostID]; !seen {
			hostOrder = append(hostOrder, ref.HostID)
		}
		byHost[ref.HostID] = append(byHost[ref.HostID], ref.AgentName)
	}

	var firstErr error
	for _, hostID := range hostOrder {
		agentNames := byHost[hostID]
		rfs, host, err := r.hosts.OpenHostFS(ctx, hostID)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("connect remote host %s: %w", hostID, err)
			}
			continue
		}
		st, err := r.hosts.LoadManagedState(ctx, hostID)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		agentByName := map[string]remotehostdomain.RemoteAgentProfile{}
		for _, ag := range host.Agents {
			agentByName[strings.ToLower(ag.Name)] = ag
		}

		installedNow := map[string]remotehostdomain.RemoteSkillInstall{}
		for _, agName := range agentNames {
			ag, ok := agentByName[strings.ToLower(agName)]
			if !ok || strings.TrimSpace(ag.PushDir) == "" {
				continue
			}
			canonName := ag.Name
			tkey := targetkey.Remote(hostID, canonName).Key()

			// Same-name conflict check in remote managed state
			var conflictSkill *skilldomain.InstalledSkill
			for otherID, otherAgents := range st.SkillInstalls {
				if otherID == skill.ID {
					continue
				}
				if rec, ok := otherAgents[canonName]; ok && strings.EqualFold(rec.SkillName, skill.Name) {
					if s, exists := byID[otherID]; exists {
						conflictSkill = s
					} else {
						conflictSkill = &skilldomain.InstalledSkill{ID: otherID}
					}
					break
				}
			}
			if conflictSkill != nil {
				result.Conflicts = append(result.Conflicts, InstallNameConflict{
					AgentName:        tkey,
					ExistingSkillID:  conflictSkill.ID,
					ExistingCategory: conflictSkill.Category,
				})
				continue
			}

			remoteDst := rfs.Join(rfs.ExpandPath(ag.PushDir), skill.Name)
			overwroteUnmanaged := false
			if _, statErr := rfs.Stat(ctx, remoteDst); statErr == nil {
				if _, wasManaged := st.SkillInstalls[skill.ID][canonName]; !wasManaged {
					overwroteUnmanaged = true
				}
			}
			if err := rfs.SyncLocalDirToRemote(ctx, skill.Path, remoteDst); err != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf("sync skill %s to %s:%s: %w", skill.Name, host.Name, canonName, err)
				}
				continue
			}
			installedNow[canonName] = remotehostdomain.RemoteSkillInstall{
				Mode:        string(agentdomain.InstallModeCopy),
				SkillName:   skill.Name,
				ContentHash: skill.ContentHash,
				InstalledAt: time.Now().UTC(),
			}
			result.Results = append(result.Results, agentdomain.InstallResult{
				AgentName:          tkey,
				Mode:               agentdomain.InstallModeCopy,
				OverwroteUnmanaged: overwroteUnmanaged,
			})
		}

		if len(installedNow) > 0 {
			_, updErr := r.hosts.UpdateManagedState(ctx, hostID, func(st *remotehostdomain.RemoteManagedState) error {
				if st.SkillInstalls[skill.ID] == nil {
					st.SkillInstalls[skill.ID] = map[string]remotehostdomain.RemoteSkillInstall{}
				}
				for agName, rec := range installedNow {
					st.SkillInstalls[skill.ID][agName] = rec
				}
				return nil
			})
			if updErr != nil && firstErr == nil {
				firstErr = updErr
			}
		}
	}

	return result, firstErr
}

func (r *RemoteSkillOps) UninstallSkill(ctx context.Context, skill *skilldomain.InstalledSkill, targetKeys []string) error {
	if r == nil || r.hosts == nil || skill == nil || len(targetKeys) == 0 {
		return nil
	}
	byHost := map[string][]string{}
	for _, tk := range targetKeys {
		ref := targetkey.Parse(tk)
		if ref.IsLocal() {
			continue
		}
		byHost[ref.HostID] = append(byHost[ref.HostID], ref.AgentName)
	}

	var firstErr error
	for hostID, agentNames := range byHost {
		rfs, host, err := r.hosts.OpenHostFS(ctx, hostID)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		st, err := r.hosts.LoadManagedState(ctx, hostID)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		agentByName := map[string]remotehostdomain.RemoteAgentProfile{}
		for _, ag := range host.Agents {
			agentByName[strings.ToLower(ag.Name)] = ag
		}
		removed := []string{}
		for _, agName := range agentNames {
			canonName := agName
			ag, ok := agentByName[strings.ToLower(agName)]
			if ok {
				canonName = ag.Name
			}
			rec, recOK := st.SkillInstalls[skill.ID][canonName]
			if !recOK {
				rec, recOK = st.SkillInstalls[skill.ID][agName]
				if !recOK {
					continue
				}
				canonName = agName
			}
			if ok && strings.TrimSpace(ag.PushDir) != "" {
				dirName := rec.SkillName
				if dirName == "" {
					dirName = skill.Name
				}
				remoteDir := rfs.Join(rfs.ExpandPath(ag.PushDir), dirName)
				if rmErr := rfs.RemoveAll(ctx, remoteDir); rmErr != nil && firstErr == nil {
					firstErr = rmErr
					continue
				}
			}
			removed = append(removed, canonName)
		}
		if len(removed) > 0 {
			_, updErr := r.hosts.UpdateManagedState(ctx, hostID, func(st *remotehostdomain.RemoteManagedState) error {
				if m, ok := st.SkillInstalls[skill.ID]; ok {
					for _, agName := range removed {
						delete(m, agName)
					}
					if len(m) == 0 {
						delete(st.SkillInstalls, skill.ID)
					}
				}
				return nil
			})
			if updErr != nil && firstErr == nil {
				firstErr = updErr
			}
		}
	}
	return firstErr
}

// SyncOutdatedSkillsToHost refreshes every remote managed skill on hostID whose
// installed ContentHash lags behind the current library skill ContentHash.
func (r *RemoteSkillOps) SyncOutdatedSkillsToHost(ctx context.Context, hostID string, allSkills []*skilldomain.InstalledSkill) ([]remotehostdomain.BatchTargetOpResult, error) {
	if r == nil || r.hosts == nil {
		return nil, nil
	}
	rfs, host, err := r.hosts.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	st, err := r.hosts.LoadManagedState(ctx, hostID)
	if err != nil {
		return nil, err
	}
	skillByID := map[string]*skilldomain.InstalledSkill{}
	for _, s := range allSkills {
		if s != nil {
			skillByID[s.ID] = s
		}
	}
	agentByName := map[string]remotehostdomain.RemoteAgentProfile{}
	for _, ag := range host.Agents {
		agentByName[ag.Name] = ag
	}

	type syncItem struct {
		skill     *skilldomain.InstalledSkill
		agentName string
		pushDir   string
	}
	var todo []syncItem
	for skillID, byAgent := range st.SkillInstalls {
		sk, ok := skillByID[skillID]
		if !ok || sk.ContentHash == "" {
			continue
		}
		for agName, rec := range byAgent {
			if rec.ContentHash == "" || rec.ContentHash == sk.ContentHash {
				continue
			}
			ag, exists := agentByName[agName]
			if !exists || !ag.Enabled || strings.TrimSpace(ag.PushDir) == "" {
				continue
			}
			todo = append(todo, syncItem{skill: sk, agentName: agName, pushDir: ag.PushDir})
		}
	}

	jobID := fmt.Sprintf("sync-%s-%d", hostID, time.Now().UnixNano())
	results := make([]remotehostdomain.BatchTargetOpResult, 0, len(todo))
	updated := make([]syncItem, 0, len(todo))
	succeeded, failed := 0, 0

	for i, item := range todo {
		tkey := targetkey.Remote(hostID, item.agentName).Key()
		r.hosts.EmitOpProgress(eventbus.RemoteOpProgressPayload{
			JobID:       jobID,
			HostID:      hostID,
			Resource:    "skill",
			TargetKey:   tkey,
			Completed:   i,
			Total:       len(todo),
			CurrentItem: item.skill.Name,
		})
		dst := rfs.Join(rfs.ExpandPath(item.pushDir), item.skill.Name)
		if syncErr := rfs.SyncLocalDirToRemote(ctx, item.skill.Path, dst); syncErr != nil {
			failed++
			results = append(results, remotehostdomain.BatchTargetOpResult{
				TargetKey:    tkey,
				HostID:       hostID,
				AgentName:    item.agentName,
				OK:           false,
				ErrorCode:    "io_error",
				ErrorMessage: syncErr.Error(),
			})
			continue
		}
		succeeded++
		updated = append(updated, item)
		results = append(results, remotehostdomain.BatchTargetOpResult{
			TargetKey: tkey,
			HostID:    hostID,
			AgentName: item.agentName,
			OK:        true,
		})
	}

	if len(updated) > 0 {
		_, _ = r.hosts.UpdateManagedState(ctx, hostID, func(st *remotehostdomain.RemoteManagedState) error {
			for _, item := range updated {
				if st.SkillInstalls[item.skill.ID] == nil {
					st.SkillInstalls[item.skill.ID] = map[string]remotehostdomain.RemoteSkillInstall{}
				}
				st.SkillInstalls[item.skill.ID][item.agentName] = remotehostdomain.RemoteSkillInstall{
					Mode:        string(agentdomain.InstallModeCopy),
					SkillName:   item.skill.Name,
					ContentHash: item.skill.ContentHash,
					InstalledAt: time.Now().UTC(),
				}
			}
			return nil
		})
	}
	r.hosts.EmitOpCompleted(eventbus.RemoteOpCompletedPayload{
		JobID:     jobID,
		HostID:    hostID,
		Resource:  "skill",
		Succeeded: succeeded,
		Failed:    failed,
	})
	return results, nil
}

// ListAgentSkills scans pushDir and scanDirs on a remote host agent.
func (r *RemoteSkillOps) ListAgentSkills(ctx context.Context, targetKey string, installedIndex *skillquery.InstalledIndex, maxDepth int) ([]agentdomain.AgentSkillEntry, error) {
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

	if maxDepth < 0 {
		maxDepth = 0
	}

	byPath := map[string]*agentdomain.AgentSkillEntry{}
	var order []string

	if strings.TrimSpace(ag.PushDir) != "" {
		pushRoot := rfs.ExpandPath(ag.PushDir)
		for _, found := range walkRemoteSkillDirs(ctx, rfs, pushRoot, maxDepth) {
			entry := &agentdomain.AgentSkillEntry{
				Name:         found.Name,
				Path:         found.Path,
				Source:       string(skilldomain.SourceManual),
				Pushed:       true,
				PushedAgents: []string{ref.Key()},
			}
			if installedIndex != nil {
				status := installedIndex.Resolve(found.Name, "")
				if status.Installed {
					entry.Installed = true
					entry.Imported = true
					if status.Source != "" {
						entry.Source = status.Source
					}
					entry.LogicalKey = status.LogicalKey
				}
			}
			byPath[found.Path] = entry
			order = append(order, found.Path)
		}
	}

	for _, scanDir := range ag.ScanDirs {
		scanRoot := rfs.ExpandPath(scanDir)
		if scanRoot == "" {
			continue
		}
		for _, found := range walkRemoteSkillDirs(ctx, rfs, scanRoot, maxDepth) {
			if existing, ok := byPath[found.Path]; ok {
				existing.SeenInAgentScan = true
				continue
			}
			entry := &agentdomain.AgentSkillEntry{
				Name:            found.Name,
				Path:            found.Path,
				Source:          string(skilldomain.SourceManual),
				SeenInAgentScan: true,
			}
			if installedIndex != nil {
				status := installedIndex.Resolve(found.Name, "")
				if status.Installed {
					entry.Installed = true
					entry.Imported = true
					if status.Source != "" {
						entry.Source = status.Source
					}
					entry.LogicalKey = status.LogicalKey
				}
			}
			byPath[found.Path] = entry
			order = append(order, found.Path)
		}
	}

	entries := make([]agentdomain.AgentSkillEntry, 0, len(order))
	for _, p := range order {
		entries = append(entries, *byPath[p])
	}
	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries, nil
}

func (r *RemoteSkillOps) ScanAgentSkills(ctx context.Context, targetKey string, installedIndex *skillquery.InstalledIndex, maxDepth int) ([]agentdomain.AgentSkillCandidate, error) {
	entries, err := r.ListAgentSkills(ctx, targetKey, installedIndex, maxDepth)
	if err != nil {
		return nil, err
	}
	out := make([]agentdomain.AgentSkillCandidate, 0, len(entries))
	for _, e := range entries {
		out = append(out, agentdomain.AgentSkillCandidate{
			Name:         e.Name,
			Path:         e.Path,
			Source:       e.Source,
			LogicalKey:   e.LogicalKey,
			Installed:    e.Installed,
			Imported:     e.Imported,
			Pushed:       e.Pushed,
			PushedAgents: e.PushedAgents,
		})
	}
	return out, nil
}

func (r *RemoteSkillOps) DeleteAgentSkill(ctx context.Context, targetKey, skillPath string) error {
	ref := targetkey.Parse(targetKey)
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return err
	}
	var pushDir string
	canonAgentName := ref.AgentName
	for _, ag := range host.Agents {
		if strings.EqualFold(ag.Name, ref.AgentName) {
			pushDir = rfs.ExpandPath(ag.PushDir)
			canonAgentName = ag.Name
			break
		}
	}
	if pushDir == "" {
		return fmt.Errorf("agent %s has no pushDir on host %s", ref.AgentName, host.Name)
	}
	cleanTarget := rfs.ExpandPath(skillPath)
	prefix := strings.TrimSuffix(pushDir, "/") + "/"
	if !strings.HasPrefix(cleanTarget, prefix) || cleanTarget == pushDir {
		return fmt.Errorf("skill path %q is outside agent push directory %q", skillPath, pushDir)
	}
	if err := rfs.RemoveAll(ctx, cleanTarget); err != nil {
		return err
	}
	skillName := rfs.Base(cleanTarget)
	_, _ = r.hosts.UpdateManagedState(ctx, ref.HostID, func(st *remotehostdomain.RemoteManagedState) error {
		for sid, byAgent := range st.SkillInstalls {
			if rec, ok := byAgent[canonAgentName]; ok && strings.EqualFold(rec.SkillName, skillName) {
				delete(byAgent, canonAgentName)
				if len(byAgent) == 0 {
					delete(st.SkillInstalls, sid)
				}
			}
		}
		return nil
	})
	return nil
}

// ForgetSkillOnConnectedHosts removes managed state records for a deleted
// library skill on currently connected remote hosts without deleting the remote
// copy files (matching local copy-mode delete semantics).
func (r *RemoteSkillOps) ForgetSkillOnConnectedHosts(ctx context.Context, skillID string) {
	if r == nil || r.hosts == nil || strings.TrimSpace(skillID) == "" {
		return
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return
	}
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
		if _, exists := cached.SkillInstalls[skillID]; !exists {
			continue
		}
		_, _ = r.hosts.UpdateManagedState(ctx, h.ID, func(st *remotehostdomain.RemoteManagedState) error {
			delete(st.SkillInstalls, skillID)
			return nil
		})
	}
}

// PullFromRemoteAgent downloads selected remote skill directories into a temp
// folder and delegates import into the local library.
func (r *RemoteSkillOps) PullFromRemoteAgent(
	ctx context.Context,
	targetKey string,
	remotePaths []string,
	category string,
	force bool,
	importFn func(localDir, category string, force bool) (conflict bool, err error),
) ([]string, error) {
	ref := targetkey.Parse(targetKey)
	rfs, _, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return nil, err
	}
	tmpRoot, err := os.MkdirTemp("", "sf-remote-pull-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpRoot)

	var conflicts []string
	for _, rp := range remotePaths {
		name := rfs.Base(rp)
		if name == "" || name == "." || name == "/" {
			continue
		}
		localStage := filepath.Join(tmpRoot, name)
		if err := rfs.PullRemoteDirToLocal(ctx, rp, localStage); err != nil {
			return conflicts, fmt.Errorf("pull remote skill %s: %w", rp, err)
		}
		isConflict, impErr := importFn(localStage, category, force)
		if impErr != nil {
			return conflicts, impErr
		}
		if isConflict {
			conflicts = append(conflicts, name)
		}
	}
	return conflicts, nil
}

func (r *RemoteSkillOps) ReadRemoteSkillFile(ctx context.Context, targetKey, remoteSkillDir string) (string, error) {
	ref := targetkey.Parse(targetKey)
	rfs, _, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return "", err
	}
	dir := rfs.ExpandPath(remoteSkillDir)
	entries, err := rfs.ReadDir(ctx, dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if !e.IsDir && strings.EqualFold(e.Name, "skill.md") {
			data, err := rfs.ReadFile(ctx, rfs.Join(dir, e.Name))
			if err != nil {
				return "", err
			}
			return string(data), nil
		}
	}
	return "", fmt.Errorf("skill.md not found in %s", dir)
}

type remoteFoundSkill struct {
	Name string
	Path string
}

func walkRemoteSkillDirs(ctx context.Context, rfs hostfs.FS, rootDir string, maxDepth int) []remoteFoundSkill {
	entries, err := rfs.ReadDir(ctx, rootDir)
	if err != nil {
		return nil
	}
	var results []remoteFoundSkill
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		items, err := rfs.ReadDir(ctx, dir)
		if err != nil {
			return
		}
		for _, item := range items {
			if !item.IsDir && strings.EqualFold(item.Name, "skill.md") {
				results = append(results, remoteFoundSkill{
					Name: path.Base(strings.ReplaceAll(dir, "\\", "/")),
					Path: dir,
				})
				return
			}
		}
		if depth >= maxDepth {
			return
		}
		for _, item := range items {
			if item.IsDir && !strings.HasPrefix(item.Name, ".") {
				walk(rfs.Join(dir, item.Name), depth+1)
			}
		}
	}
	for _, entry := range entries {
		if entry.IsDir && !strings.HasPrefix(entry.Name, ".") {
			walk(rfs.Join(rootDir, entry.Name), 0)
		}
	}
	return results
}
