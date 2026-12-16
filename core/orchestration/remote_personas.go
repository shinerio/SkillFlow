package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	personadomain "github.com/shinerio/skillflow/core/personacatalog/domain"
	personarepo "github.com/shinerio/skillflow/core/personacatalog/infra/repository"
	"github.com/shinerio/skillflow/core/platform/hostfs"
	"github.com/shinerio/skillflow/core/platform/vault"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

// RemotePersonaOps implements remote persona discovery, multi-host binding,
// and 3-way bidirectional sync over SSH/SFTP using the remote host's
// ~/.skillflow/managed_state.json as the shared sync base across controllers.
type RemotePersonaOps struct {
	hosts     *remotehostapp.Service
	repo      *personarepo.FilesystemRepository
	vault     *vault.Manager
	backupDir string // controller-local runtime/persona-backups
}

func NewRemotePersonaOps(
	hosts *remotehostapp.Service,
	repo *personarepo.FilesystemRepository,
	vaultMgr *vault.Manager,
	backupDir string,
) *RemotePersonaOps {
	return &RemotePersonaOps{
		hosts:     hosts,
		repo:      repo,
		vault:     vaultMgr,
		backupDir: backupDir,
	}
}

func (r *RemotePersonaOps) EnrichSummaries(summaries []*personadomain.PersonaSummary) {
	if r == nil || r.hosts == nil || len(summaries) == 0 {
		return
	}
	allBindings, err := r.hosts.ListAllPersonaBindings()
	if err != nil {
		return
	}

	for _, s := range summaries {
		if s == nil {
			continue
		}
		bindings := make([]personadomain.PersonaHostBindingView, 0, 1+len(allBindings[s.ID]))
		if s.Bound && strings.TrimSpace(s.LocalPath) != "" {
			bindings = append(bindings, personadomain.PersonaHostBindingView{
				HostID:        targetkey.LocalHostID,
				HostName:      "Local",
				IsLocal:       true,
				HostState:     string(remotehostdomain.StateConnected),
				TargetPath:    s.LocalPath,
				AutoSync:      s.AutoSync,
				SyncStatus:    s.SyncStatus,
				LocalAhead:    s.LocalAhead,
				MirrorAhead:   s.MirrorAhead,
				ConflictCount: s.ConflictCount,
				LockedCount:   s.LockedCount,
				LastSyncedAt:  s.LastSyncedAt,
				LastSyncError: s.LastSyncError,
			})
		}

		for _, rb := range allBindings[s.ID] {
			hostState := string(r.hosts.RuntimeState(rb.HostID))
			cached, _ := r.hosts.CachedManagedState(rb.HostID)
			view := personadomain.PersonaHostBindingView{
				HostID:     rb.HostID,
				HostName:   rb.HostName,
				IsLocal:    false,
				HostState:  hostState,
				TargetPath: rb.Binding.RemotePath,
				AutoSync:   rb.Binding.AutoSync,
				SyncStatus: personadomain.SyncStatusUnbound,
			}
			stateKey := remotehostdomain.PersonaStateKey(s.ID, rb.Binding.RemotePath)
			if cached != nil {
				if ps, ok := cached.PersonaStates[stateKey]; ok {
					view.ConflictCount = len(ps.Conflicts)
					if !ps.LastSyncedAt.IsZero() {
						view.LastSyncedAt = ps.LastSyncedAt.UTC().Format(time.RFC3339)
						view.SyncStatus = personadomain.SyncStatusSynced
					}
					view.LastSyncError = ps.LastSyncError
					if len(ps.Conflicts) > 0 {
						view.SyncStatus = personadomain.SyncStatusConflict
					}
				}
			}
			if view.SyncStatus == personadomain.SyncStatusUnbound {
				// Bound on host, but remote state has not been synced/cached on this controller yet.
				view.SyncStatus = personadomain.SyncStatusMirrorAhead
			}
			bindings = append(bindings, view)
		}

		s.HostBindings = bindings
		// If unbound locally but bound on remote host(s), reflect aggregate binding state across all remote hosts.
		if !s.Bound && len(bindings) > 0 {
			s.Bound = true
			totalConflicts := 0
			aggStatus := personadomain.SyncStatusSynced
			latestSync := ""
			for _, b := range bindings {
				totalConflicts += b.ConflictCount
				if b.SyncStatus == personadomain.SyncStatusConflict {
					aggStatus = personadomain.SyncStatusConflict
				} else if b.SyncStatus == personadomain.SyncStatusMirrorAhead && aggStatus != personadomain.SyncStatusConflict {
					aggStatus = personadomain.SyncStatusMirrorAhead
				}
				if b.LastSyncedAt > latestSync {
					latestSync = b.LastSyncedAt
				}
			}
			s.SyncStatus = aggStatus
			s.ConflictCount = totalConflicts
			s.LastSyncedAt = latestSync
		}
	}
}

func (r *RemotePersonaOps) DiscoverOnHost(ctx context.Context, hostID string) ([]personadomain.DiscoveredPersona, error) {
	rfs, host, err := r.hosts.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	roots, err := r.hosts.GetPersonaRoots(hostID)
	if err != nil {
		return nil, err
	}
	existingPersonas, _ := r.repo.ListPersonas()
	boundByPath := map[string]*personadomain.Persona{}
	byPlatformSlug := map[string]*personadomain.Persona{}
	personaByID := map[string]*personadomain.Persona{}
	for _, p := range existingPersonas {
		personaByID[p.ID] = p
		byPlatformSlug[string(p.Platform)+":"+strings.ToLower(p.Slug)] = p
	}
	for _, b := range host.PersonaBindings {
		if p, ok := personaByID[b.PersonaID]; ok {
			boundByPath[rfs.ExpandPath(b.RemotePath)] = p
		}
	}

	var out []personadomain.DiscoveredPersona
	addCandidate := func(platform personadomain.Platform, dir, name, slug, agent, avatar string) {
		expanded := rfs.ExpandPath(dir)
		policy := personadomain.DefaultPolicy(platform)
		files, _ := walkRemotePersonaFiles(ctx, rfs, expanded, policy)
		skillSet := map[string]struct{}{}
		hasSecrets := false
		for _, f := range files {
			if policy.IsEncrypted(f.relPath) {
				hasSecrets = true
			}
			if strings.HasPrefix(strings.ToLower(f.relPath), "skills/") {
				parts := strings.Split(f.relPath, "/")
				if len(parts) >= 2 {
					skillSet[parts[1]] = struct{}{}
				}
			}
		}
		item := personadomain.DiscoveredPersona{
			Platform:   platform,
			Slug:       slug,
			Name:       name,
			Agent:      agent,
			Avatar:     avatar,
			LocalPath:  expanded,
			FileCount:  len(files),
			SkillCount: len(skillSet),
			HasSecrets: hasSecrets,
		}
		if p, ok := boundByPath[expanded]; ok {
			item.AlreadyManaged = true
			item.MatchedPersonaID = p.ID
			item.MatchedPersonaName = p.Name
		} else if p, ok := byPlatformSlug[string(platform)+":"+strings.ToLower(slug)]; ok {
			item.MatchedPersonaID = p.ID
			item.MatchedPersonaName = p.Name
		}
		out = append(out, item)
	}

	// 1. Orca bots (<orcaRoot>/<bot>/bot.json or SOUL.md)
	if orcaRoot := rfs.ExpandPath(roots.Orca); orcaRoot != "" {
		if entries, dErr := rfs.ReadDir(ctx, orcaRoot); dErr == nil {
			for _, e := range entries {
				if !e.IsDir || strings.HasPrefix(e.Name, ".") {
					continue
				}
				botDir := rfs.Join(orcaRoot, e.Name)
				name, slug, agent, avatar := e.Name, e.Name, "", ""
				hasMarker := false
				if data, rErr := rfs.ReadFile(ctx, rfs.Join(botDir, "bot.json")); rErr == nil {
					hasMarker = true
					var meta struct {
						Name   string `json:"name"`
						Slug   string `json:"slug"`
						Agent  string `json:"agent"`
						Avatar string `json:"avatar"`
					}
					if json.Unmarshal(data, &meta) == nil {
						if strings.TrimSpace(meta.Name) != "" {
							name = strings.TrimSpace(meta.Name)
						}
						if strings.TrimSpace(meta.Slug) != "" {
							slug = strings.TrimSpace(meta.Slug)
						}
						agent = strings.TrimSpace(meta.Agent)
						avatar = strings.TrimSpace(meta.Avatar)
					}
				} else if _, sErr := rfs.Stat(ctx, rfs.Join(botDir, "SOUL.md")); sErr == nil {
					hasMarker = true
				}
				if hasMarker {
					addCandidate(personadomain.PlatformOrca, botDir, name, slug, agent, avatar)
				}
			}
		}
	}

	// 2. OpenClaw workspace
	if ocRoot := rfs.ExpandPath(roots.OpenClaw); ocRoot != "" {
		if _, sErr := rfs.Stat(ctx, ocRoot); sErr == nil {
			if _, m1 := rfs.Stat(ctx, rfs.Join(ocRoot, "AGENTS.md")); m1 == nil {
				addCandidate(personadomain.PlatformOpenClaw, ocRoot, "OpenClaw Workspace", "openclaw-workspace", "openclaw", "")
			} else if _, m2 := rfs.Stat(ctx, rfs.Join(ocRoot, "SOUL.md")); m2 == nil {
				addCandidate(personadomain.PlatformOpenClaw, ocRoot, "OpenClaw Workspace", "openclaw-workspace", "openclaw", "")
			}
		}
	}

	// 3. Hermes home
	if hRoot := rfs.ExpandPath(roots.Hermes); hRoot != "" {
		if _, sErr := rfs.Stat(ctx, hRoot); sErr == nil {
			for _, marker := range []string{"SOUL.md", "AGENTS.md", "config.yaml", "memories"} {
				if _, mErr := rfs.Stat(ctx, rfs.Join(hRoot, marker)); mErr == nil {
					addCandidate(personadomain.PlatformHermes, hRoot, "Hermes Profile", "hermes-default", "hermes", "")
					break
				}
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Platform != out[j].Platform {
			return out[i].Platform < out[j].Platform
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (r *RemotePersonaOps) AdoptOnHost(
	ctx context.Context,
	hostID string,
	platform personadomain.Platform,
	remotePath, name, slug string,
) (*personadomain.Persona, *personadomain.SyncReport, error) {
	rfs, _, err := r.hosts.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, nil, err
	}
	expanded := rfs.ExpandPath(remotePath)
	if expanded == "" {
		return nil, nil, personadomain.ErrInvalidLocalPath
	}
	info, err := rfs.Stat(ctx, expanded)
	if err != nil || !info.IsDir {
		return nil, nil, personadomain.ErrLocalDirMissing
	}

	normPlatform := personadomain.ParsePlatform(string(platform))
	baseName := rfs.Base(expanded)
	if strings.TrimSpace(slug) == "" {
		slug = sanitizeSlug(baseName)
	}
	if strings.TrimSpace(name) == "" {
		name = baseName
	}

	now := time.Now().UTC()
	p := &personadomain.Persona{
		ID:        uuid.NewString(),
		Platform:  normPlatform,
		Slug:      slug,
		Name:      name,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := r.repo.SavePersona(p); err != nil {
		return nil, nil, err
	}
	if err := r.hosts.UpsertPersonaBinding(hostID, remotehostdomain.RemotePersonaBinding{
		PersonaID:  p.ID,
		RemotePath: expanded,
		AutoSync:   true,
	}); err != nil {
		return nil, nil, err
	}

	report, err := r.SyncOnHost(ctx, p.ID, hostID)
	if err != nil {
		return nil, nil, err
	}
	return p, report, nil
}

func (r *RemotePersonaOps) BindToHost(ctx context.Context, personaID, hostID, remotePath string) (*personadomain.Persona, *personadomain.SyncReport, error) {
	p, err := r.repo.GetPersona(personaID)
	if err != nil {
		return nil, nil, err
	}
	rfs, _, err := r.hosts.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, nil, err
	}
	targetPath := strings.TrimSpace(remotePath)
	if targetPath == "" {
		roots, rErr := r.hosts.GetPersonaRoots(hostID)
		if rErr != nil {
			return nil, nil, rErr
		}
		switch p.Platform {
		case personadomain.PlatformOrca:
			targetPath = rfs.Join(roots.Orca, p.Slug)
		case personadomain.PlatformOpenClaw:
			targetPath = roots.OpenClaw
		case personadomain.PlatformHermes:
			targetPath = roots.Hermes
		default:
			targetPath = rfs.Join("~", ".skillflow", "personas", p.Slug)
		}
	}
	expanded := rfs.ExpandPath(targetPath)
	if err := rfs.MkdirAll(ctx, expanded, 0755); err != nil {
		return nil, nil, err
	}
	if err := r.hosts.UpsertPersonaBinding(hostID, remotehostdomain.RemotePersonaBinding{
		PersonaID:  p.ID,
		RemotePath: expanded,
		AutoSync:   true,
	}); err != nil {
		return nil, nil, err
	}
	report, err := r.SyncOnHost(ctx, p.ID, hostID)
	if err != nil {
		return nil, nil, err
	}
	return p, report, nil
}

func (r *RemotePersonaOps) UnbindFromHost(ctx context.Context, personaID, hostID string, deleteRemoteFiles bool) error {
	host, err := r.hosts.GetHost(hostID)
	if err != nil {
		return err
	}
	var remotePath string
	for _, b := range host.PersonaBindings {
		if b.PersonaID == personaID {
			remotePath = b.RemotePath
			break
		}
	}
	if remotePath != "" {
		stateKey := remotehostdomain.PersonaStateKey(personaID, remotePath)
		if rfs, _, openErr := r.hosts.OpenHostFS(ctx, hostID); openErr == nil {
			if deleteRemoteFiles {
				_ = rfs.RemoveAll(ctx, rfs.ExpandPath(remotePath))
			}
			_, _ = r.hosts.UpdateManagedState(ctx, hostID, func(st *remotehostdomain.RemoteManagedState) error {
				delete(st.PersonaStates, stateKey)
				return nil
			})
		}
	}
	return r.hosts.RemovePersonaBinding(hostID, personaID)
}

func (r *RemotePersonaOps) SetAutoSyncOnHost(personaID, hostID string, enabled bool) error {
	host, err := r.hosts.GetHost(hostID)
	if err != nil {
		return err
	}
	for _, b := range host.PersonaBindings {
		if b.PersonaID == personaID {
			b.AutoSync = enabled
			return r.hosts.UpsertPersonaBinding(hostID, b)
		}
	}
	return personadomain.ErrPersonaNotBound
}

// SyncConnectedAutoSyncBindings syncs all auto-sync persona bindings on
// currently connected remote hosts without blocking on offline hosts.
func (r *RemotePersonaOps) SyncConnectedAutoSyncBindings(ctx context.Context) []*personadomain.SyncReport {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	var reports []*personadomain.SyncReport
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		if _, _, connected := r.hosts.OpenHostFSIfConnected(h.ID); !connected {
			continue
		}
		for _, b := range h.PersonaBindings {
			if !b.AutoSync {
				continue
			}
			if rep, syncErr := r.SyncOnHost(ctx, b.PersonaID, h.ID); syncErr == nil && rep != nil {
				reports = append(reports, rep)
			}
		}
	}
	return reports
}

// CleanupDeletedPersona removes dangling remote bindings from hosts.json (and
// cleans managed_state.json on currently connected hosts) when a persona's
// Mirror is deleted.
func (r *RemotePersonaOps) CleanupDeletedPersona(ctx context.Context, personaID string) {
	if r == nil || r.hosts == nil || strings.TrimSpace(personaID) == "" {
		return
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return
	}
	for _, h := range hosts {
		var matchedPath string
		for _, b := range h.PersonaBindings {
			if b.PersonaID == personaID {
				matchedPath = b.RemotePath
				break
			}
		}
		if matchedPath == "" {
			continue
		}
		if _, _, connected := r.hosts.OpenHostFSIfConnected(h.ID); connected {
			stateKey := remotehostdomain.PersonaStateKey(personaID, matchedPath)
			_, _ = r.hosts.UpdateManagedState(ctx, h.ID, func(st *remotehostdomain.RemoteManagedState) error {
				delete(st.PersonaStates, stateKey)
				return nil
			})
		}
		_ = r.hosts.RemovePersonaBinding(h.ID, personaID)
	}
}

// SyncOnHost performs 3-way bidirectional sync between the controller Mirror and
// the bound remote directory on hostID, persisting base hashes and conflicts into
// remote ~/.skillflow/managed_state.json#personaStates so all controllers share
// the exact same 3-way merge baseline.
func (r *RemotePersonaOps) SyncOnHost(ctx context.Context, personaID, hostID string) (*personadomain.SyncReport, error) {
	p, err := r.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	rfs, host, err := r.hosts.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	var binding *remotehostdomain.RemotePersonaBinding
	for i := range host.PersonaBindings {
		if host.PersonaBindings[i].PersonaID == personaID {
			cp := host.PersonaBindings[i]
			binding = &cp
			break
		}
	}
	if binding == nil {
		return nil, personadomain.ErrPersonaNotBound
	}

	remoteRoot := rfs.ExpandPath(binding.RemotePath)
	if err := rfs.MkdirAll(ctx, remoteRoot, 0755); err != nil {
		return nil, err
	}

	policy := personadomain.EffectivePolicy(p.Platform, p.SyncRules)
	remoteState, err := r.hosts.LoadManagedState(ctx, hostID)
	if err != nil {
		return nil, err
	}
	stateKey := remotehostdomain.PersonaStateKey(personaID, binding.RemotePath)
	baseState := remoteState.PersonaStates[stateKey]
	if baseState.Files == nil {
		baseState.Files = map[string]remotehostdomain.PersonaFileBaseRecord{}
	}
	if baseState.Conflicts == nil {
		baseState.Conflicts = map[string]remotehostdomain.PersonaConflictRecord{}
	}

	// 1. Enumerate remote files and batch-hash via SSHFS.HashTree.
	remoteFilesList, err := walkRemotePersonaFiles(ctx, rfs, remoteRoot, policy)
	if err != nil {
		return nil, err
	}
	remoteRels := make([]string, 0, len(remoteFilesList))
	for _, f := range remoteFilesList {
		remoteRels = append(remoteRels, f.relPath)
	}
	remoteHashes, err := rfs.HashTree(ctx, remoteRoot, remoteRels)
	if err != nil {
		return nil, err
	}

	// 2. Enumerate Mirror files.
	mirrorFiles, err := r.repo.ListMirrorFiles(personaID)
	if err != nil {
		return nil, err
	}

	// Union of all managed relative paths across remote, mirror, and base.
	allRelSet := map[string]struct{}{}
	for rel := range remoteHashes {
		allRelSet[rel] = struct{}{}
	}
	for rel := range mirrorFiles {
		if policy.ShouldInclude(rel) {
			allRelSet[rel] = struct{}{}
		}
	}
	for rel := range baseState.Files {
		if policy.ShouldInclude(rel) {
			allRelSet[rel] = struct{}{}
		}
	}
	allRels := make([]string, 0, len(allRelSet))
	for rel := range allRelSet {
		allRels = append(allRels, rel)
	}
	sort.Strings(allRels)

	report := &personadomain.SyncReport{PersonaID: personaID}
	now := time.Now().UTC()

	for _, rel := range allRels {
		encrypted := policy.IsEncrypted(rel)
		rHash, inRemote := remoteHashes[rel]
		mRef, inMirror := mirrorFiles[rel]
		baseRec, inBase := baseState.Files[rel]

		var (
			mPlain  []byte
			mHash   string
			mLocked bool
		)
		if inMirror {
			plain, locked, rErr := r.readMirrorPlaintext(personaID, rel, mRef)
			if rErr != nil {
				return nil, rErr
			}
			if locked {
				mLocked = true
			} else {
				mPlain = plain
				mHash = hostfs.SHA256Hex(plain)
			}
		}

		// Vault locked -> never write plaintext into Mirror or overwrite secret.
		if encrypted && (mLocked || r.vault == nil || !r.vault.Status().Unlocked) {
			report.LockedSecrets = append(report.LockedSecrets, rel)
			continue
		}

		remoteChanged := (!inBase && inRemote) || (inBase && (!inRemote || rHash != baseRec.Hash))
		mirrorChanged := (!inBase && inMirror) || (inBase && (!inMirror || mHash != baseRec.Hash))

		switch {
		case !inRemote && !inMirror:
			delete(baseState.Files, rel)
			delete(baseState.Conflicts, rel)

		case inRemote && inMirror && rHash == mHash:
			// Already identical on both sides -> converge base.
			baseState.Files[rel] = remotehostdomain.PersonaFileBaseRecord{
				Hash:      rHash,
				Encrypted: encrypted,
				UpdatedAt: now,
			}
			delete(baseState.Conflicts, rel)

		case remoteChanged && !mirrorChanged:
			if inRemote {
				// Remote -> Mirror
				data, rErr := rfs.ReadFile(ctx, rfs.Join(remoteRoot, rel))
				if rErr != nil {
					return nil, rErr
				}
				if wErr := r.writeMirrorPlaintext(personaID, rel, encrypted, data); wErr != nil {
					if errors.Is(wErr, vault.ErrVaultLocked) || errors.Is(wErr, vault.ErrVaultNotInitialized) {
						report.LockedSecrets = append(report.LockedSecrets, rel)
						continue
					}
					return nil, wErr
				}
				baseState.Files[rel] = remotehostdomain.PersonaFileBaseRecord{
					Hash:      hostfs.SHA256Hex(data),
					Encrypted: encrypted,
					UpdatedAt: now,
				}
				delete(baseState.Conflicts, rel)
				report.LocalToMirror = append(report.LocalToMirror, rel)
			} else {
				// Deleted on remote -> delete from Mirror
				_ = r.deleteMirrorFile(personaID, rel)
				delete(baseState.Files, rel)
				delete(baseState.Conflicts, rel)
				report.DeletedFromMirror = append(report.DeletedFromMirror, rel)
			}

		case mirrorChanged && !remoteChanged:
			remoteFilePath := rfs.Join(remoteRoot, rel)
			if inMirror {
				// Backup remote file locally before overwriting.
				if inRemote {
					if oldBytes, rErr := rfs.ReadFile(ctx, remoteFilePath); rErr == nil {
						r.saveRemoteBackup(hostID, personaID, rel, oldBytes)
					}
				}
				if wErr := rfs.WriteFileAtomic(ctx, remoteFilePath, mPlain, 0644); wErr != nil {
					return nil, wErr
				}
				baseState.Files[rel] = remotehostdomain.PersonaFileBaseRecord{
					Hash:      mHash,
					Encrypted: encrypted,
					UpdatedAt: now,
				}
				delete(baseState.Conflicts, rel)
				report.MirrorToLocal = append(report.MirrorToLocal, rel)
			} else {
				// Deleted in Mirror -> backup & delete on remote
				if inRemote {
					if oldBytes, rErr := rfs.ReadFile(ctx, remoteFilePath); rErr == nil {
						r.saveRemoteBackup(hostID, personaID, rel, oldBytes)
					}
					if rmErr := rfs.Remove(ctx, remoteFilePath); rmErr != nil && !hostfs.IsNotExist(rmErr) {
						return nil, rmErr
					}
				}
				delete(baseState.Files, rel)
				delete(baseState.Conflicts, rel)
				report.DeletedFromLocal = append(report.DeletedFromLocal, rel)
			}

		default:
			// Both changed differently -> conflict!
			kind := string(personadomain.ConflictBothModified)
			if inRemote && !inMirror {
				kind = string(personadomain.ConflictLocalModifiedMirrorDel)
			} else if !inRemote && inMirror {
				kind = string(personadomain.ConflictMirrorModifiedLocalDel)
			}
			baseState.Conflicts[rel] = remotehostdomain.PersonaConflictRecord{
				RelPath:    rel,
				Kind:       kind,
				Encrypted:  encrypted,
				DetectedAt: now,
			}
			report.Conflicts = append(report.Conflicts, rel)
		}
	}

	baseState.PersonaID = personaID
	baseState.RemotePath = binding.RemotePath
	baseState.LastSyncedAt = now
	baseState.LastSyncError = ""

	_, err = r.hosts.UpdateManagedState(ctx, hostID, func(st *remotehostdomain.RemoteManagedState) error {
		st.PersonaStates[stateKey] = baseState
		return nil
	})
	if err != nil {
		return nil, err
	}

	p.UpdatedAt = now
	_ = r.repo.SavePersona(p)
	return report, nil
}

func (r *RemotePersonaOps) GetDetailOnHost(ctx context.Context, personaID, hostID string) (*personadomain.PersonaDetail, error) {
	p, err := r.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	rfs, host, err := r.hosts.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	var binding *remotehostdomain.RemotePersonaBinding
	for i := range host.PersonaBindings {
		if host.PersonaBindings[i].PersonaID == personaID {
			cp := host.PersonaBindings[i]
			binding = &cp
			break
		}
	}
	if binding == nil {
		return nil, personadomain.ErrPersonaNotBound
	}

	remoteRoot := rfs.ExpandPath(binding.RemotePath)
	policy := personadomain.EffectivePolicy(p.Platform, p.SyncRules)
	remoteState, _ := r.hosts.LoadManagedState(ctx, hostID)
	stateKey := remotehostdomain.PersonaStateKey(personaID, binding.RemotePath)
	var baseState remotehostdomain.RemotePersonaSyncState
	if remoteState != nil {
		baseState = remoteState.PersonaStates[stateKey]
	}

	remoteFilesList, _ := walkRemotePersonaFiles(ctx, rfs, remoteRoot, policy)
	remoteByRel := map[string]remotePersonaFile{}
	for _, f := range remoteFilesList {
		remoteByRel[f.relPath] = f
	}
	mirrorFiles, _ := r.repo.ListMirrorFiles(personaID)

	relSet := map[string]struct{}{}
	for rel := range remoteByRel {
		relSet[rel] = struct{}{}
	}
	for rel := range mirrorFiles {
		relSet[rel] = struct{}{}
	}
	rels := make([]string, 0, len(relSet))
	for rel := range relSet {
		rels = append(rels, rel)
	}
	sort.Strings(rels)

	detail := &personadomain.PersonaDetail{
		PersonaSummary: personadomain.PersonaSummary{
			ID:            p.ID,
			Platform:      p.Platform,
			Slug:          p.Slug,
			Name:          p.Name,
			Description:   p.Description,
			Avatar:        p.Avatar,
			Agent:         p.Agent,
			Bound:         true,
			AutoSync:      binding.AutoSync,
			LocalPath:     remoteRoot,
			SyncStatus:    personadomain.SyncStatusSynced,
			ConflictCount: len(baseState.Conflicts),
			UpdatedAt:     p.UpdatedAt.UTC().Format(time.RFC3339),
		},
		Files:     []personadomain.PersonaFileEntry{},
		Skills:    []personadomain.PersonaSkillEntry{},
		Conflicts: []personadomain.ConflictView{},
	}
	if !baseState.LastSyncedAt.IsZero() {
		detail.LastSyncedAt = baseState.LastSyncedAt.UTC().Format(time.RFC3339)
	}
	if len(baseState.Conflicts) > 0 {
		detail.SyncStatus = personadomain.SyncStatusConflict
	}

	for _, rel := range rels {
		rf, inRemote := remoteByRel[rel]
		mf, inMirror := mirrorFiles[rel]
		enc := policy.IsEncrypted(rel) || mf.Encrypted
		locked := enc && (r.vault == nil || !r.vault.Status().Unlocked)
		status := "synced"
		if _, isConflict := baseState.Conflicts[rel]; isConflict {
			status = "conflict"
		} else if locked {
			status = "locked_secret"
			detail.LockedCount++
		} else if inRemote && !inMirror {
			status = "local_ahead"
			detail.LocalAhead++
		} else if !inRemote && inMirror {
			status = "mirror_ahead"
			detail.MirrorAhead++
		}
		size := rf.size
		if size == 0 {
			size = mf.Size
		}
		grp := personadomain.ClassifyFileGroup(rel, enc)
		if grp == personadomain.FileGroupMemory {
			detail.MemoryCount++
		}
		if enc {
			detail.SecretCount++
		}
		detail.Files = append(detail.Files, personadomain.PersonaFileEntry{
			RelPath:   rel,
			Group:     grp,
			Encrypted: enc,
			Locked:    locked,
			InLocal:   inRemote,
			InMirror:  inMirror,
			Status:    status,
			Size:      size,
		})
	}
	detail.FileCount = len(detail.Files)

	for _, c := range baseState.Conflicts {
		cv := personadomain.ConflictView{
			RelPath:   c.RelPath,
			Kind:      personadomain.ConflictKind(c.Kind),
			Encrypted: c.Encrypted,
		}
		if rData, rErr := rfs.ReadFile(ctx, rfs.Join(remoteRoot, c.RelPath)); rErr == nil {
			cv.LocalExists = true
			if utf8.Valid(rData) {
				cv.LocalContent = string(rData)
			}
		}
		if mf, ok := mirrorFiles[c.RelPath]; ok {
			cv.MirrorExists = true
			if plain, locked, mErr := r.readMirrorPlaintext(personaID, c.RelPath, mf); mErr == nil {
				cv.Locked = locked
				if !locked && utf8.Valid(plain) {
					cv.MirrorContent = string(plain)
				}
			}
		}
		detail.Conflicts = append(detail.Conflicts, cv)
	}
	return detail, nil
}

func (r *RemotePersonaOps) ResolveConflictOnHost(
	ctx context.Context,
	personaID, hostID, relPath, resolution, mergedContent string,
) (*personadomain.PersonaDetail, error) {
	p, err := r.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	cleaned, err := personadomain.CleanRelPath(relPath)
	if err != nil {
		return nil, err
	}
	rfs, host, err := r.hosts.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	var binding *remotehostdomain.RemotePersonaBinding
	for i := range host.PersonaBindings {
		if host.PersonaBindings[i].PersonaID == personaID {
			cp := host.PersonaBindings[i]
			binding = &cp
			break
		}
	}
	if binding == nil {
		return nil, personadomain.ErrPersonaNotBound
	}

	remoteRoot := rfs.ExpandPath(binding.RemotePath)
	remoteFile := rfs.Join(remoteRoot, cleaned)
	policy := personadomain.EffectivePolicy(p.Platform, p.SyncRules)
	encrypted := policy.IsEncrypted(cleaned)
	stateKey := remotehostdomain.PersonaStateKey(personaID, binding.RemotePath)

	var finalHash string
	var deleted bool

	switch strings.ToLower(strings.TrimSpace(resolution)) {
	case "keep_local", "keep_target":
		data, rErr := rfs.ReadFile(ctx, remoteFile)
		if rErr != nil {
			if hostfs.IsNotExist(rErr) {
				_ = r.deleteMirrorFile(personaID, cleaned)
				deleted = true
			} else {
				return nil, rErr
			}
		} else {
			if err := r.writeMirrorPlaintext(personaID, cleaned, encrypted, data); err != nil {
				return nil, err
			}
			finalHash = hostfs.SHA256Hex(data)
		}

	case "use_mirror":
		mirrorFiles, _ := r.repo.ListMirrorFiles(personaID)
		mf, ok := mirrorFiles[cleaned]
		if !ok {
			if rmErr := rfs.Remove(ctx, remoteFile); rmErr != nil && !hostfs.IsNotExist(rmErr) {
				return nil, rmErr
			}
			deleted = true
		} else {
			plain, locked, mErr := r.readMirrorPlaintext(personaID, cleaned, mf)
			if mErr != nil {
				return nil, mErr
			}
			if locked {
				return nil, vault.ErrVaultLocked
			}
			if err := rfs.WriteFileAtomic(ctx, remoteFile, plain, 0644); err != nil {
				return nil, err
			}
			finalHash = hostfs.SHA256Hex(plain)
		}

	case "manual_merge":
		data := []byte(mergedContent)
		if err := rfs.WriteFileAtomic(ctx, remoteFile, data, 0644); err != nil {
			return nil, err
		}
		if err := r.writeMirrorPlaintext(personaID, cleaned, encrypted, data); err != nil {
			return nil, err
		}
		finalHash = hostfs.SHA256Hex(data)

	default:
		return nil, fmt.Errorf("unknown conflict resolution %q", resolution)
	}

	now := time.Now().UTC()
	_, err = r.hosts.UpdateManagedState(ctx, hostID, func(st *remotehostdomain.RemoteManagedState) error {
		ps := st.PersonaStates[stateKey]
		if ps.Files == nil {
			ps.Files = map[string]remotehostdomain.PersonaFileBaseRecord{}
		}
		if ps.Conflicts == nil {
			ps.Conflicts = map[string]remotehostdomain.PersonaConflictRecord{}
		}
		delete(ps.Conflicts, cleaned)
		if deleted {
			delete(ps.Files, cleaned)
		} else {
			ps.Files[cleaned] = remotehostdomain.PersonaFileBaseRecord{
				Hash:      finalHash,
				Encrypted: encrypted,
				UpdatedAt: now,
			}
		}
		ps.PersonaID = personaID
		ps.RemotePath = binding.RemotePath
		ps.LastSyncedAt = now
		st.PersonaStates[stateKey] = ps
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r.GetDetailOnHost(ctx, personaID, hostID)
}

// --- Internal Helpers ---

type remotePersonaFile struct {
	relPath string
	size    int64
}

func walkRemotePersonaFiles(ctx context.Context, rfs hostfs.FS, rootDir string, policy personadomain.FilePolicy) ([]remotePersonaFile, error) {
	var out []remotePersonaFile
	var walk func(dir, relPrefix string, depth int) error
	walk = func(dir, relPrefix string, depth int) error {
		if depth > 8 {
			return nil
		}
		entries, err := rfs.ReadDir(ctx, dir)
		if err != nil {
			if hostfs.IsNotExist(err) {
				return nil
			}
			return err
		}
		for _, e := range entries {
			rel := e.Name
			if relPrefix != "" {
				rel = path.Join(relPrefix, e.Name)
			}
			if e.IsDir {
				if e.Name == ".git" || e.Name == "node_modules" || e.Name == "sessions" || e.Name == "logs" {
					continue
				}
				if err := walk(rfs.Join(dir, e.Name), rel, depth+1); err != nil {
					return err
				}
				continue
			}
			cleaned, err := personadomain.CleanRelPath(rel)
			if err != nil {
				continue
			}
			if !policy.ShouldInclude(cleaned) {
				continue
			}
			out = append(out, remotePersonaFile{relPath: cleaned, size: e.Size})
		}
		return nil
	}
	if err := walk(rootDir, "", 0); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *RemotePersonaOps) personaVaultAAD(personaID, rel string) string {
	return "personas/" + personaID + "/files/" + rel
}

func (r *RemotePersonaOps) readMirrorPlaintext(personaID, rel string, ref personarepo.MirrorFileRef) ([]byte, bool, error) {
	raw, err := os.ReadFile(ref.FullPath)
	if err != nil {
		return nil, false, err
	}
	if !ref.Encrypted {
		return raw, false, nil
	}
	if r.vault == nil || !r.vault.Status().Unlocked {
		return nil, true, nil
	}
	plain, err := r.vault.Decrypt(raw, r.personaVaultAAD(personaID, rel))
	if err != nil {
		if errors.Is(err, vault.ErrVaultLocked) || errors.Is(err, vault.ErrVaultNotInitialized) {
			return nil, true, nil
		}
		return nil, false, err
	}
	return plain, false, nil
}

func (r *RemotePersonaOps) writeMirrorPlaintext(personaID, rel string, encrypted bool, plain []byte) error {
	dst := r.repo.MirrorFilePath(personaID, rel, encrypted)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	payload := plain
	if encrypted {
		if r.vault == nil {
			return vault.ErrVaultNotInitialized
		}
		enc, err := r.vault.Encrypt(plain, r.personaVaultAAD(personaID, rel))
		if err != nil {
			return err
		}
		payload = enc
		// Remove any stale plaintext sibling if switching to encrypted.
		_ = os.Remove(r.repo.MirrorFilePath(personaID, rel, false))
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, payload, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func (r *RemotePersonaOps) deleteMirrorFile(personaID, rel string) error {
	_ = os.Remove(r.repo.MirrorFilePath(personaID, rel, false))
	_ = os.Remove(r.repo.MirrorFilePath(personaID, rel, true))
	return nil
}

func (r *RemotePersonaOps) saveRemoteBackup(hostID, personaID, rel string, data []byte) {
	if strings.TrimSpace(r.backupDir) == "" {
		return
	}
	ts := time.Now().UTC().Format("20060102-150405")
	dst := filepath.Join(r.backupDir, hostID, personaID, ts, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return
	}
	_ = os.WriteFile(dst, data, 0600)
}

func sanitizeSlug(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' {
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "persona"
	}
	return s
}
