package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/shinerio/skillflow/core/orchestration"
	personaapp "github.com/shinerio/skillflow/core/personacatalog/app"
	personadomain "github.com/shinerio/skillflow/core/personacatalog/domain"
	personarepo "github.com/shinerio/skillflow/core/personacatalog/infra/repository"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

type PersonaAdoptResultDTO struct {
	Persona *personadomain.PersonaSummary `json:"persona"`
	Report  *personadomain.SyncReport     `json:"report"`
}

type appPersonaSkillProvider struct {
	app *App
}

func (p appPersonaSkillProvider) ResolveSkillDir(skillID string) (string, string, error) {
	if p.app == nil || p.app.storage == nil {
		return "", "", fmt.Errorf("skill storage unavailable")
	}
	sk, err := p.app.storage.Get(skillID)
	if err != nil {
		return "", "", err
	}
	return sk.Name, sk.Path, nil
}

func (a *App) personaService() (*personaapp.Service, error) {
	root := a.dataDir()
	if a.config != nil {
		if cfg, err := a.config.Load(); err == nil {
			root = a.newBackupService().BackupRootDir(a.backupProfile(cfg))
		}
	}
	backupDir := filepath.Join(a.dataDir(), "runtime", "persona-backups")
	repo := personarepo.NewFilesystemRepository(root, backupDir)
	return personaapp.NewService(repo, a.ensureVault(), appPersonaSkillProvider{app: a}), nil
}

func (a *App) collectPersonasForBackup() {
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("persona pre-backup sync failed: init service err=%v", err)
		return
	}
	reports := svc.CollectAllForBackup()
	var synced, conflicts, locked int
	for _, r := range reports {
		synced += len(r.LocalToMirror) + len(r.MirrorToLocal) + len(r.DeletedFromMirror) + len(r.DeletedFromLocal)
		conflicts += len(r.Conflicts)
		locked += len(r.LockedSecrets)
	}
	if len(reports) > 0 {
		a.logInfof("persona pre-backup sync completed: personas=%d fileOps=%d conflicts=%d lockedSecrets=%d", len(reports), synced, conflicts, locked)
	}
}

func (a *App) applyPersonasAfterRestore() {
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("persona post-restore sync failed: init service err=%v", err)
		return
	}
	reports := svc.ApplyAfterRestore()
	var synced, conflicts, locked int
	for _, r := range reports {
		synced += len(r.LocalToMirror) + len(r.MirrorToLocal) + len(r.DeletedFromMirror) + len(r.DeletedFromLocal)
		conflicts += len(r.Conflicts)
		locked += len(r.LockedSecrets)
	}
	if len(reports) > 0 {
		a.logInfof("persona post-restore sync completed: personas=%d fileOps=%d conflicts=%d lockedSecrets=%d", len(reports), synced, conflicts, locked)
	}
}

func (a *App) GetPersonaPlatformRoots() (personadomain.PlatformRoots, error) {
	svc, err := a.personaService()
	if err != nil {
		return personadomain.PlatformRoots{}, err
	}
	return svc.GetPlatformRoots()
}

func (a *App) SavePersonaPlatformRoots(roots personadomain.PlatformRoots) (personadomain.PlatformRoots, error) {
	a.logInfof("save persona platform roots started: orca=%s openclaw=%s hermes=%s", roots.Orca, roots.OpenClaw, roots.Hermes)
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("save persona platform roots failed: err=%v", err)
		return personadomain.PlatformRoots{}, err
	}
	saved, err := svc.SavePlatformRoots(roots)
	if err != nil {
		a.logErrorf("save persona platform roots failed: err=%v", err)
		return personadomain.PlatformRoots{}, err
	}
	a.logInfof("save persona platform roots completed")
	return saved, nil
}

func (a *App) DiscoverPersonas() ([]personadomain.DiscoveredPersona, error) {
	svc, err := a.personaService()
	if err != nil {
		return nil, err
	}
	return svc.DiscoverPersonas()
}

func (a *App) remotePersonaOps() *orchestration.RemotePersonaOps {
	root := a.dataDir()
	if a.config != nil {
		if cfg, err := a.config.Load(); err == nil {
			root = a.newBackupService().BackupRootDir(a.backupProfile(cfg))
		}
	}
	backupDir := filepath.Join(a.dataDir(), "runtime", "persona-backups")
	repo := personarepo.NewFilesystemRepository(root, backupDir)
	return orchestration.NewRemotePersonaOps(a.ensureRemoteHosts(), repo, a.ensureVault(), backupDir)
}

func (a *App) ListPersonas() ([]*personadomain.PersonaSummary, error) {
	svc, err := a.personaService()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListPersonas()
	if err != nil {
		return nil, err
	}
	a.remotePersonaOps().EnrichSummaries(list)
	return list, nil
}

func (a *App) GetPersonaDetail(personaID string) (*personadomain.PersonaDetail, error) {
	svc, err := a.personaService()
	if err != nil {
		return nil, err
	}
	detail, err := svc.GetPersonaDetail(personaID)
	if err != nil {
		return nil, err
	}
	a.remotePersonaOps().EnrichSummaries([]*personadomain.PersonaSummary{&detail.PersonaSummary})
	return detail, nil
}

func (a *App) AdoptPersona(cmd personaapp.AdoptPersonaCommand) (*PersonaAdoptResultDTO, error) {
	a.logInfof("adopt persona started: platform=%s path=%s", cmd.Platform, strings.TrimSpace(cmd.LocalPath))
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("adopt persona failed: err=%v", err)
		return nil, err
	}
	summary, report, err := svc.AdoptPersona(cmd)
	if err != nil {
		a.logErrorf("adopt persona failed: platform=%s path=%s err=%v", cmd.Platform, strings.TrimSpace(cmd.LocalPath), err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("adopt persona completed: id=%s name=%s platform=%s", summary.ID, summary.Name, summary.Platform)
	return &PersonaAdoptResultDTO{Persona: summary, Report: report}, nil
}

func (a *App) GetPersonaDefaultRestorePath(personaID string) (string, error) {
	svc, err := a.personaService()
	if err != nil {
		return "", err
	}
	return svc.DefaultRestorePath(personaID)
}

func (a *App) BindRestoredPersona(cmd personaapp.BindPersonaCommand) (*PersonaAdoptResultDTO, error) {
	a.logInfof("bind restored persona started: id=%s path=%s", cmd.PersonaID, strings.TrimSpace(cmd.LocalPath))
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("bind restored persona failed: id=%s err=%v", cmd.PersonaID, err)
		return nil, err
	}
	summary, report, err := svc.BindRestoredPersona(cmd)
	if err != nil {
		a.logErrorf("bind restored persona failed: id=%s err=%v", cmd.PersonaID, err)
		return nil, err
	}
	a.logInfof("bind restored persona completed: id=%s localPath=%s", summary.ID, summary.LocalPath)
	return &PersonaAdoptResultDTO{Persona: summary, Report: report}, nil
}

func (a *App) DeletePersona(personaID string, deleteMirror, deleteLocal bool) error {
	a.logInfof("delete persona started: id=%s deleteMirror=%t deleteLocal=%t", personaID, deleteMirror, deleteLocal)
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("delete persona failed: id=%s err=%v", personaID, err)
		return err
	}
	if err := svc.DeletePersona(personaID, deleteMirror, deleteLocal); err != nil {
		a.logErrorf("delete persona failed: id=%s err=%v", personaID, err)
		return err
	}
	if deleteMirror {
		ctx, cancel := a.remoteOpContext(20 * time.Second)
		defer cancel()
		a.remotePersonaOps().CleanupDeletedPersona(ctx, personaID)
		a.scheduleAutoBackup()
	}
	a.logInfof("delete persona completed: id=%s", personaID)
	return nil
}

func (a *App) SetPersonaAutoSync(personaID string, enabled bool) (*personadomain.PersonaSummary, error) {
	a.logInfof("set persona auto sync started: id=%s enabled=%t", personaID, enabled)
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("set persona auto sync failed: id=%s err=%v", personaID, err)
		return nil, err
	}
	summary, err := svc.SetAutoSync(personaID, enabled)
	if err != nil {
		a.logErrorf("set persona auto sync failed: id=%s err=%v", personaID, err)
		return nil, err
	}
	a.logInfof("set persona auto sync completed: id=%s enabled=%t", personaID, enabled)
	return summary, nil
}

func (a *App) SyncPersona(personaID string) (*personadomain.SyncReport, error) {
	a.logInfof("sync persona started: id=%s", personaID)
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("sync persona failed: id=%s err=%v", personaID, err)
		return nil, err
	}
	report, err := svc.SyncPersona(personaID)
	if err != nil {
		a.logErrorf("sync persona failed: id=%s err=%v", personaID, err)
		return nil, err
	}
	if len(report.LocalToMirror) > 0 || len(report.DeletedFromMirror) > 0 {
		a.scheduleAutoBackup()
	}
	a.logInfof("sync persona completed: id=%s localToMirror=%d mirrorToLocal=%d conflicts=%d lockedSecrets=%d",
		personaID, len(report.LocalToMirror), len(report.MirrorToLocal), len(report.Conflicts), len(report.LockedSecrets))
	return report, nil
}

func (a *App) SyncAllPersonas() ([]*personadomain.SyncReport, error) {
	a.logInfof("sync all personas started")
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("sync all personas failed: err=%v", err)
		return nil, err
	}
	reports, err := svc.SyncAllPersonas()
	if err != nil {
		a.logErrorf("sync all personas failed: err=%v", err)
		return nil, err
	}
	// Also sync auto-sync bindings on currently connected remote hosts (non-blocking for offline hosts).
	ctx, cancel := a.remoteOpContext(90 * time.Second)
	defer cancel()
	remoteReports := a.remotePersonaOps().SyncConnectedAutoSyncBindings(ctx)
	reports = append(reports, remoteReports...)
	mirrorChanged := false
	for _, r := range reports {
		if len(r.LocalToMirror) > 0 || len(r.DeletedFromMirror) > 0 {
			mirrorChanged = true
			break
		}
	}
	if mirrorChanged {
		a.scheduleAutoBackup()
	}
	a.logInfof("sync all personas completed: count=%d", len(reports))
	return reports, nil
}

func (a *App) ReadPersonaFile(personaID, relPath string) (string, error) {
	svc, err := a.personaService()
	if err != nil {
		return "", err
	}
	return svc.ReadPersonaFile(personaID, relPath)
}

func (a *App) SavePersonaFile(personaID, relPath, content string) (*personadomain.PersonaDetail, error) {
	a.logInfof("save persona file started: id=%s relPath=%s", personaID, relPath)
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("save persona file failed: id=%s relPath=%s err=%v", personaID, relPath, err)
		return nil, err
	}
	detail, err := svc.SavePersonaFile(personaID, relPath, content)
	if err != nil {
		a.logErrorf("save persona file failed: id=%s relPath=%s err=%v", personaID, relPath, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("save persona file completed: id=%s relPath=%s", personaID, relPath)
	return detail, nil
}

func (a *App) DeletePersonaFile(personaID, relPath string) (*personadomain.PersonaDetail, error) {
	a.logInfof("delete persona file started: id=%s relPath=%s", personaID, relPath)
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("delete persona file failed: id=%s relPath=%s err=%v", personaID, relPath, err)
		return nil, err
	}
	detail, err := svc.DeletePersonaFile(personaID, relPath)
	if err != nil {
		a.logErrorf("delete persona file failed: id=%s relPath=%s err=%v", personaID, relPath, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("delete persona file completed: id=%s relPath=%s", personaID, relPath)
	return detail, nil
}

func (a *App) ResolvePersonaConflict(cmd personaapp.ResolveConflictCommand) (*personadomain.PersonaDetail, error) {
	a.logInfof("resolve persona conflict started: id=%s relPath=%s strategy=%s", cmd.PersonaID, cmd.RelPath, cmd.Resolution)
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("resolve persona conflict failed: id=%s relPath=%s err=%v", cmd.PersonaID, cmd.RelPath, err)
		return nil, err
	}
	detail, err := svc.ResolveConflict(cmd)
	if err != nil {
		a.logErrorf("resolve persona conflict failed: id=%s relPath=%s err=%v", cmd.PersonaID, cmd.RelPath, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("resolve persona conflict completed: id=%s relPath=%s strategy=%s", cmd.PersonaID, cmd.RelPath, cmd.Resolution)
	return detail, nil
}

func (a *App) AddLibrarySkillsToPersona(personaID string, skillIDs []string) (*personadomain.PersonaDetail, error) {
	a.logInfof("add library skills to persona started: id=%s count=%d", personaID, len(skillIDs))
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("add library skills to persona failed: id=%s err=%v", personaID, err)
		return nil, err
	}
	detail, err := svc.AddSkillsFromLibrary(personaID, skillIDs)
	if err != nil {
		a.logErrorf("add library skills to persona failed: id=%s err=%v", personaID, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("add library skills to persona completed: id=%s skillCount=%d", personaID, detail.SkillCount)
	return detail, nil
}

func (a *App) RemovePersonaSkill(personaID, skillName string) (*personadomain.PersonaDetail, error) {
	a.logInfof("remove persona skill started: id=%s skill=%s", personaID, skillName)
	svc, err := a.personaService()
	if err != nil {
		a.logErrorf("remove persona skill failed: id=%s skill=%s err=%v", personaID, skillName, err)
		return nil, err
	}
	detail, err := svc.RemovePersonaSkill(personaID, skillName)
	if err != nil {
		a.logErrorf("remove persona skill failed: id=%s skill=%s err=%v", personaID, skillName, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("remove persona skill completed: id=%s skill=%s", personaID, skillName)
	return detail, nil
}

// --- Remote Host Persona Methods ---

type AdoptPersonaOnHostCommand struct {
	HostID     string                 `json:"hostId"`
	Platform   personadomain.Platform `json:"platform"`
	TargetPath string                 `json:"targetPath"`
	Name       string                 `json:"name,omitempty"`
	Slug       string                 `json:"slug,omitempty"`
}

type BindPersonaToHostCommand struct {
	PersonaID  string `json:"personaId"`
	HostID     string `json:"hostId"`
	TargetPath string `json:"targetPath,omitempty"`
}

type ResolvePersonaConflictOnHostCommand struct {
	PersonaID     string `json:"personaId"`
	HostID        string `json:"hostId"`
	RelPath       string `json:"relPath"`
	Resolution    string `json:"resolution"`
	MergedContent string `json:"mergedContent,omitempty"`
}

func (a *App) GetPersonaPlatformRootsOnHost(hostID string) (personadomain.PlatformRoots, error) {
	if strings.TrimSpace(hostID) == "" || hostID == targetkey.LocalHostID {
		return a.GetPersonaPlatformRoots()
	}
	roots, err := a.ensureRemoteHosts().GetPersonaRoots(hostID)
	if err != nil {
		return personadomain.PlatformRoots{}, err
	}
	return personadomain.PlatformRoots{
		Orca:     roots.Orca,
		OpenClaw: roots.OpenClaw,
		Hermes:   roots.Hermes,
	}, nil
}

func (a *App) SavePersonaPlatformRootsOnHost(hostID string, roots personadomain.PlatformRoots) (personadomain.PlatformRoots, error) {
	if strings.TrimSpace(hostID) == "" || hostID == targetkey.LocalHostID {
		return a.SavePersonaPlatformRoots(roots)
	}
	saved, err := a.ensureRemoteHosts().SavePersonaRoots(hostID, remotehostdomain.PersonaPlatformRoots{
		Orca:     roots.Orca,
		OpenClaw: roots.OpenClaw,
		Hermes:   roots.Hermes,
	})
	if err != nil {
		return personadomain.PlatformRoots{}, err
	}
	a.scheduleAutoBackup()
	return personadomain.PlatformRoots{
		Orca:     saved.Orca,
		OpenClaw: saved.OpenClaw,
		Hermes:   saved.Hermes,
	}, nil
}

func (a *App) DiscoverPersonasOnHost(hostID string) ([]personadomain.DiscoveredPersona, error) {
	if strings.TrimSpace(hostID) == "" || hostID == targetkey.LocalHostID {
		return a.DiscoverPersonas()
	}
	a.logInfof("discover remote personas started: hostId=%s", hostID)
	ctx, cancel := a.remoteOpContext(45 * time.Second)
	defer cancel()
	items, err := a.remotePersonaOps().DiscoverOnHost(ctx, hostID)
	if err != nil {
		a.logErrorf("discover remote personas failed: hostId=%s err=%v", hostID, err)
		return nil, err
	}
	a.logInfof("discover remote personas completed: hostId=%s count=%d", hostID, len(items))
	return items, nil
}

func (a *App) AdoptPersonaOnHost(cmd AdoptPersonaOnHostCommand) (*PersonaAdoptResultDTO, error) {
	if strings.TrimSpace(cmd.HostID) == "" || cmd.HostID == targetkey.LocalHostID {
		return a.AdoptPersona(personaapp.AdoptPersonaCommand{
			Platform:  cmd.Platform,
			LocalPath: cmd.TargetPath,
			Name:      cmd.Name,
			Slug:      cmd.Slug,
		})
	}
	a.logInfof("adopt remote persona started: hostId=%s platform=%s path=%s", cmd.HostID, cmd.Platform, cmd.TargetPath)
	ctx, cancel := a.remoteOpContext(90 * time.Second)
	defer cancel()
	p, report, err := a.remotePersonaOps().AdoptOnHost(ctx, cmd.HostID, cmd.Platform, cmd.TargetPath, cmd.Name, cmd.Slug)
	if err != nil {
		a.logErrorf("adopt remote persona failed: hostId=%s err=%v", cmd.HostID, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	detail, dErr := a.GetPersonaDetail(p.ID)
	var summary *personadomain.PersonaSummary
	if dErr == nil && detail != nil {
		s := detail.PersonaSummary
		summary = &s
	} else {
		summary = &personadomain.PersonaSummary{ID: p.ID, Platform: p.Platform, Slug: p.Slug, Name: p.Name, Bound: true}
	}
	a.logInfof("adopt remote persona completed: id=%s hostId=%s", p.ID, cmd.HostID)
	return &PersonaAdoptResultDTO{Persona: summary, Report: report}, nil
}

func (a *App) BindPersonaToHost(cmd BindPersonaToHostCommand) (*PersonaAdoptResultDTO, error) {
	if strings.TrimSpace(cmd.HostID) == "" || cmd.HostID == targetkey.LocalHostID {
		return a.BindRestoredPersona(personaapp.BindPersonaCommand{
			PersonaID: cmd.PersonaID,
			LocalPath: cmd.TargetPath,
		})
	}
	a.logInfof("bind persona to remote host started: personaId=%s hostId=%s path=%s", cmd.PersonaID, cmd.HostID, cmd.TargetPath)
	ctx, cancel := a.remoteOpContext(90 * time.Second)
	defer cancel()
	p, report, err := a.remotePersonaOps().BindToHost(ctx, cmd.PersonaID, cmd.HostID, cmd.TargetPath)
	if err != nil {
		a.logErrorf("bind persona to remote host failed: personaId=%s hostId=%s err=%v", cmd.PersonaID, cmd.HostID, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	detail, dErr := a.GetPersonaDetail(p.ID)
	var summary *personadomain.PersonaSummary
	if dErr == nil && detail != nil {
		s := detail.PersonaSummary
		summary = &s
	} else {
		summary = &personadomain.PersonaSummary{ID: p.ID, Platform: p.Platform, Slug: p.Slug, Name: p.Name, Bound: true}
	}
	a.logInfof("bind persona to remote host completed: personaId=%s hostId=%s", p.ID, cmd.HostID)
	return &PersonaAdoptResultDTO{Persona: summary, Report: report}, nil
}

func (a *App) UnbindPersonaFromHost(personaID, hostID string, deleteRemoteFiles bool) (*personadomain.PersonaDetail, error) {
	a.logInfof("unbind persona from host started: personaId=%s hostId=%s deleteRemote=%t", personaID, hostID, deleteRemoteFiles)
	ctx, cancel := a.remoteOpContext(45 * time.Second)
	defer cancel()
	if err := a.remotePersonaOps().UnbindFromHost(ctx, personaID, hostID, deleteRemoteFiles); err != nil {
		a.logErrorf("unbind persona from host failed: personaId=%s hostId=%s err=%v", personaID, hostID, err)
		return nil, err
	}
	a.scheduleAutoBackup()
	a.logInfof("unbind persona from host completed: personaId=%s hostId=%s", personaID, hostID)
	return a.GetPersonaDetail(personaID)
}

func (a *App) GetPersonaDetailOnHost(personaID, hostID string) (*personadomain.PersonaDetail, error) {
	if strings.TrimSpace(hostID) == "" || hostID == targetkey.LocalHostID {
		return a.GetPersonaDetail(personaID)
	}
	ctx, cancel := a.remoteOpContext(45 * time.Second)
	defer cancel()
	detail, err := a.remotePersonaOps().GetDetailOnHost(ctx, personaID, hostID)
	if err != nil {
		return nil, err
	}
	a.remotePersonaOps().EnrichSummaries([]*personadomain.PersonaSummary{&detail.PersonaSummary})
	return detail, nil
}

func (a *App) SyncPersonaOnHost(personaID, hostID string) (*personadomain.SyncReport, error) {
	if strings.TrimSpace(hostID) == "" || hostID == targetkey.LocalHostID {
		return a.SyncPersona(personaID)
	}
	a.logInfof("sync remote persona started: personaId=%s hostId=%s", personaID, hostID)
	ctx, cancel := a.remoteOpContext(90 * time.Second)
	defer cancel()
	report, err := a.remotePersonaOps().SyncOnHost(ctx, personaID, hostID)
	if err != nil {
		a.logErrorf("sync remote persona failed: personaId=%s hostId=%s err=%v", personaID, hostID, err)
		return nil, err
	}
	if len(report.LocalToMirror) > 0 || len(report.DeletedFromMirror) > 0 {
		a.scheduleAutoBackup()
	}
	a.logInfof("sync remote persona completed: personaId=%s hostId=%s toMirror=%d toRemote=%d conflicts=%d",
		personaID, hostID, len(report.LocalToMirror), len(report.MirrorToLocal), len(report.Conflicts))
	return report, nil
}

func (a *App) SetPersonaAutoSyncOnHost(personaID, hostID string, enabled bool) (*personadomain.PersonaDetail, error) {
	if strings.TrimSpace(hostID) == "" || hostID == targetkey.LocalHostID {
		if _, err := a.SetPersonaAutoSync(personaID, enabled); err != nil {
			return nil, err
		}
		return a.GetPersonaDetail(personaID)
	}
	if err := a.remotePersonaOps().SetAutoSyncOnHost(personaID, hostID, enabled); err != nil {
		return nil, err
	}
	a.scheduleAutoBackup()
	return a.GetPersonaDetail(personaID)
}

func (a *App) ResolvePersonaConflictOnHost(cmd ResolvePersonaConflictOnHostCommand) (*personadomain.PersonaDetail, error) {
	if strings.TrimSpace(cmd.HostID) == "" || cmd.HostID == targetkey.LocalHostID {
		return a.ResolvePersonaConflict(personaapp.ResolveConflictCommand{
			PersonaID:     cmd.PersonaID,
			RelPath:       cmd.RelPath,
			Resolution:    cmd.Resolution,
			MergedContent: cmd.MergedContent,
		})
	}
	a.logInfof("resolve remote persona conflict started: personaId=%s hostId=%s relPath=%s strategy=%s", cmd.PersonaID, cmd.HostID, cmd.RelPath, cmd.Resolution)
	ctx, cancel := a.remoteOpContext(45 * time.Second)
	defer cancel()
	detail, err := a.remotePersonaOps().ResolveConflictOnHost(ctx, cmd.PersonaID, cmd.HostID, cmd.RelPath, cmd.Resolution, cmd.MergedContent)
	if err != nil {
		a.logErrorf("resolve remote persona conflict failed: personaId=%s hostId=%s err=%v", cmd.PersonaID, cmd.HostID, err)
		return nil, err
	}
	a.remotePersonaOps().EnrichSummaries([]*personadomain.PersonaSummary{&detail.PersonaSummary})
	a.scheduleAutoBackup()
	a.logInfof("resolve remote persona conflict completed: personaId=%s hostId=%s", cmd.PersonaID, cmd.HostID)
	return detail, nil
}
