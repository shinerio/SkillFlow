package main

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"time"

	"github.com/shinerio/skillflow/core/orchestration"
	"github.com/shinerio/skillflow/core/platform/sshclient"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	remotehostrepo "github.com/shinerio/skillflow/core/remotehost/infra/repository"
	"github.com/shinerio/skillflow/core/shared/targetkey"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
	skillrepo "github.com/shinerio/skillflow/core/skillcatalog/infra/repository"
)

func (a *App) ensureRemoteHosts() *remotehostapp.Service {
	a.remoteHostsMu.Lock()
	defer a.remoteHostsMu.Unlock()
	if a.remoteHosts != nil {
		return a.remoteHosts
	}
	syncRoot := a.dataDir()
	if a.config != nil {
		if cfg, err := a.config.Load(); err == nil {
			syncRoot = a.newBackupService().BackupRootDir(a.backupProfile(cfg))
		}
	}
	store := remotehostrepo.NewStore(syncRoot, a.dataDir(), a.ensureVault())
	svc := remotehostapp.NewService(store, a.ensureVault(), sshclient.NewPool(sshclient.DefaultIdleTTL), a.hub)
	svc.SetSkillHashProvider(func() map[string]string {
		if a.storage == nil {
			return nil
		}
		skills, err := a.storage.ListAll()
		if err != nil {
			return nil
		}
		hashes := make(map[string]string, len(skills))
		for _, sk := range skills {
			if sk != nil && sk.ContentHash != "" {
				hashes[sk.ID] = sk.ContentHash
			}
		}
		return hashes
	})
	a.remoteHosts = svc
	return svc
}

func (a *App) closeRemoteHosts() {
	a.remoteHostsMu.Lock()
	svc := a.remoteHosts
	a.remoteHosts = nil
	a.remoteHostsMu.Unlock()
	if svc != nil {
		svc.Close()
	}
}

func (a *App) remoteOpContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	base := a.cloneContext()
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return context.WithTimeout(base, timeout)
}

func (a *App) ListRemoteHosts() ([]remotehostdomain.RemoteHostSummary, error) {
	ctx, cancel := a.remoteOpContext(10 * time.Second)
	defer cancel()
	return a.ensureRemoteHosts().ListHosts(ctx)
}

func (a *App) GetRemoteHostDetail(hostID string) (*remotehostdomain.RemoteHostDetail, error) {
	ctx, cancel := a.remoteOpContext(10 * time.Second)
	defer cancel()
	return a.ensureRemoteHosts().GetHostDetail(ctx, hostID)
}

func (a *App) SaveRemoteHost(cmd remotehostdomain.SaveRemoteHostCommand) (*remotehostdomain.RemoteHostSummary, error) {
	a.logInfof("save remote host started: id=%s name=%s host=%s auth=%s", cmd.ID, cmd.Name, cmd.SSH.Host, cmd.SSH.AuthMethod)
	ctx, cancel := a.remoteOpContext(15 * time.Second)
	defer cancel()
	summary, err := a.ensureRemoteHosts().SaveHost(ctx, cmd)
	if err != nil {
		a.logErrorf("save remote host failed: name=%s err=%v", cmd.Name, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("save remote host completed: id=%s name=%s", summary.ID, summary.Name)
	return summary, nil
}

func (a *App) DeleteRemoteHost(hostID string, cleanupRemoteState bool) error {
	a.logInfof("delete remote host started: hostId=%s cleanupRemoteState=%t", hostID, cleanupRemoteState)
	ctx, cancel := a.remoteOpContext(20 * time.Second)
	defer cancel()
	if err := a.ensureRemoteHosts().DeleteHost(ctx, hostID, cleanupRemoteState); err != nil {
		a.logErrorf("delete remote host failed: hostId=%s err=%v", hostID, err)
		return err
	}
	a.scheduleAutoBackup()
	a.logInfof("delete remote host completed: hostId=%s", hostID)
	return nil
}

func (a *App) TestRemoteHostConnection(cmd remotehostdomain.TestHostConnectionCommand) remotehostdomain.HostConnectionTestResult {
	a.logInfof("test remote host connection started: hostId=%s host=%s auth=%s", cmd.HostID, cmd.SSH.Host, cmd.SSH.AuthMethod)
	ctx, cancel := a.remoteOpContext(20 * time.Second)
	defer cancel()
	res := a.ensureRemoteHosts().TestConnection(ctx, cmd)
	if !res.OK {
		a.logErrorf("test remote host connection failed: host=%s needsTrust=%t mismatch=%t err=%s", cmd.SSH.Host, res.NeedsHostKeyTrust, res.HostKeyMismatch, res.Error)
	} else {
		a.logInfof("test remote host connection completed: host=%s os=%s latencyMs=%d", cmd.SSH.Host, res.RemoteOS, res.LatencyMs)
	}
	return res
}

func (a *App) TrustRemoteHostKey(hostID, fingerprint string) error {
	a.logInfof("trust remote host key started: hostId=%s", hostID)
	if err := a.ensureRemoteHosts().TrustHostKey(hostID, fingerprint); err != nil {
		a.logErrorf("trust remote host key failed: hostId=%s err=%v", hostID, err)
		return err
	}
	a.logInfof("trust remote host key completed: hostId=%s", hostID)
	return nil
}

func (a *App) ConnectRemoteHost(hostID string) (*remotehostdomain.RemoteHostSummary, error) {
	a.logInfof("connect remote host started: hostId=%s", hostID)
	ctx, cancel := a.remoteOpContext(25 * time.Second)
	defer cancel()
	summary, err := a.ensureRemoteHosts().Connect(ctx, hostID)
	if err != nil {
		a.logErrorf("connect remote host failed: hostId=%s err=%v", hostID, err)
		return nil, err
	}
	a.logInfof("connect remote host completed: hostId=%s os=%s latencyMs=%d", hostID, summary.RemoteOS, summary.LatencyMs)
	return summary, nil
}

func (a *App) DisconnectRemoteHost(hostID string) error {
	a.logInfof("disconnect remote host started: hostId=%s", hostID)
	if err := a.ensureRemoteHosts().Disconnect(hostID); err != nil {
		a.logErrorf("disconnect remote host failed: hostId=%s err=%v", hostID, err)
		return err
	}
	a.logInfof("disconnect remote host completed: hostId=%s", hostID)
	return nil
}

func (a *App) RefreshRemoteHostState(hostID string) (*remotehostdomain.RemoteHostSummary, error) {
	a.logInfof("refresh remote host state started: hostId=%s", hostID)
	ctx, cancel := a.remoteOpContext(25 * time.Second)
	defer cancel()
	summary, err := a.ensureRemoteHosts().RefreshHostState(ctx, hostID)
	if err != nil {
		a.logErrorf("refresh remote host state failed: hostId=%s err=%v", hostID, err)
		return nil, err
	}
	a.logInfof("refresh remote host state completed: hostId=%s", hostID)
	return summary, nil
}

func (a *App) ProbeRemoteHostAgents(hostID string) ([]remotehostdomain.DiscoveredRemoteAgent, error) {
	a.logInfof("probe remote host agents started: hostId=%s", hostID)
	ctx, cancel := a.remoteOpContext(25 * time.Second)
	defer cancel()
	items, err := a.ensureRemoteHosts().ProbeAgents(ctx, hostID)
	if err != nil {
		a.logErrorf("probe remote host agents failed: hostId=%s err=%v", hostID, err)
		return nil, err
	}
	a.logInfof("probe remote host agents completed: hostId=%s count=%d", hostID, len(items))
	return items, nil
}

func (a *App) SaveRemoteHostAgents(hostID string, agents []remotehostdomain.RemoteAgentProfile) (*remotehostdomain.RemoteHostSummary, error) {
	a.logInfof("save remote host agents started: hostId=%s count=%d", hostID, len(agents))
	ctx, cancel := a.remoteOpContext(15 * time.Second)
	defer cancel()
	summary, err := a.ensureRemoteHosts().SaveHostAgents(ctx, hostID, agents)
	if err != nil {
		a.logErrorf("save remote host agents failed: hostId=%s err=%v", hostID, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("save remote host agents completed: hostId=%s agents=%d", hostID, summary.AgentCount)
	return summary, nil
}

func (a *App) SetRemoteHostHidden(hostID string, hidden bool) (*remotehostdomain.RemoteHostSummary, error) {
	a.logInfof("set remote host hidden started: hostId=%s hidden=%v", hostID, hidden)
	ctx, cancel := a.remoteOpContext(10 * time.Second)
	defer cancel()
	summary, err := a.ensureRemoteHosts().SetHostHidden(ctx, hostID, hidden)
	if err != nil {
		a.logErrorf("set remote host hidden failed: hostId=%s err=%v", hostID, err)
		return nil, err
	}
	a.logInfof("set remote host hidden completed: hostId=%s hidden=%v", hostID, summary.Hidden)
	return summary, nil
}

func (a *App) enrichInstalledSkillsWithRemote(entries []InstalledSkillEntry) {
	if len(entries) == 0 {
		return
	}
	rh := a.ensureRemoteHosts()
	hosts, err := rh.ListVisibleRawHosts()
	if err != nil || len(hosts) == 0 {
		return
	}
	skillHashes := map[string]string{}
	if a.storage != nil {
		if all, lErr := a.storage.ListAll(); lErr == nil {
			for _, sk := range all {
				if sk != nil {
					skillHashes[sk.ID] = sk.ContentHash
				}
			}
		}
	}

	idxByID := make(map[string]int, len(entries))
	for i := range entries {
		idxByID[entries[i].ID] = i
	}

	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		cached, _ := rh.CachedManagedState(h.ID)
		if cached == nil || len(cached.SkillInstalls) == 0 {
			continue
		}
		for skillID, byAgent := range cached.SkillInstalls {
			idx, ok := idxByID[skillID]
			if !ok {
				continue
			}
			entry := &entries[idx]
			// Clone slice/map to avoid mutating cached readmodel snapshots in place.
			agentsSet := make(map[string]struct{}, len(entry.InstalledAgents)+len(byAgent))
			mergedAgents := make([]string, 0, len(entry.InstalledAgents)+len(byAgent))
			for _, existing := range entry.InstalledAgents {
				if _, dup := agentsSet[existing]; !dup {
					agentsSet[existing] = struct{}{}
					mergedAgents = append(mergedAgents, existing)
				}
			}
			mergedModes := make(map[string]string, len(entry.InstalledModes)+len(byAgent))
			for k, v := range entry.InstalledModes {
				mergedModes[k] = v
			}
			outdatedSet := make(map[string]struct{}, len(entry.OutdatedRemoteTargets))
			mergedOutdated := make([]string, 0, len(entry.OutdatedRemoteTargets))
			for _, existing := range entry.OutdatedRemoteTargets {
				if _, dup := outdatedSet[existing]; !dup {
					outdatedSet[existing] = struct{}{}
					mergedOutdated = append(mergedOutdated, existing)
				}
			}
			curHash := skillHashes[skillID]
			for agName, rec := range byAgent {
				tkey := targetkey.Remote(h.ID, agName).Key()
				if _, dup := agentsSet[tkey]; !dup {
					agentsSet[tkey] = struct{}{}
					mergedAgents = append(mergedAgents, tkey)
				}
				mergedModes[tkey] = rec.Mode
				if curHash != "" && rec.ContentHash != "" && rec.ContentHash != curHash {
					if _, dup := outdatedSet[tkey]; !dup {
						outdatedSet[tkey] = struct{}{}
						mergedOutdated = append(mergedOutdated, tkey)
					}
				}
			}
			sort.Strings(mergedAgents)
			sort.Strings(mergedOutdated)
			entry.InstalledAgents = mergedAgents
			entry.InstalledModes = mergedModes
			entry.OutdatedRemoteTargets = mergedOutdated
		}
	}
}

func (a *App) pullFromRemoteAgent(targetKey string, skillPaths []string, category string, force bool) ([]string, error) {
	cat := normalizeCategoryName(category)
	a.logInfof("pull from remote agent started: target=%s count=%d category=%s force=%t", targetKey, len(skillPaths), cat, force)
	ctx, cancel := a.remoteOpContext(60 * time.Second)
	defer cancel()
	conflicts, err := orchestration.NewRemoteSkillOps(a.ensureRemoteHosts()).PullFromRemoteAgent(
		ctx,
		targetKey,
		skillPaths,
		cat,
		force,
		func(localDir, catName string, forceOverwrite bool) (bool, error) {
			if forceOverwrite {
				name := filepath.Base(localDir)
				if existing, lErr := a.storage.ListAll(); lErr == nil {
					for _, sk := range existing {
						if sk != nil && sk.Name == name {
							_ = a.storage.Delete(sk.ID)
							break
						}
					}
				}
			}
			_, impErr := a.storage.Import(localDir, catName, skilldomain.SourceManual, "", "")
			if impErr != nil {
				if errors.Is(impErr, skillrepo.ErrSkillExists) {
					return true, nil
				}
				return false, impErr
			}
			return false, nil
		},
	)
	if err != nil {
		a.logErrorf("pull from remote agent failed: target=%s err=%v", targetKey, err)
		return conflicts, err
	}
	a.scheduleAutoBackup()
	a.logInfof("pull from remote agent completed: target=%s conflicts=%d", targetKey, len(conflicts))
	return conflicts, nil
}
