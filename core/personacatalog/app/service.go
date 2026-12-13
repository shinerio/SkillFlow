package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shinerio/skillflow/core/agentintegration/infra/link"
	"github.com/shinerio/skillflow/core/personacatalog/domain"
	"github.com/shinerio/skillflow/core/personacatalog/infra/adapters"
	"github.com/shinerio/skillflow/core/personacatalog/infra/repository"
	"github.com/shinerio/skillflow/core/platform/fscopy"
	"github.com/shinerio/skillflow/core/platform/vault"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
)

type SkillSourceProvider interface {
	ResolveSkillDir(skillID string) (skillName string, skillDir string, err error)
}

type AdoptPersonaCommand struct {
	Platform  domain.Platform `json:"platform"`
	LocalPath string          `json:"localPath"`
	Name      string          `json:"name,omitempty"`
	Slug      string          `json:"slug,omitempty"`
}

type BindPersonaCommand struct {
	PersonaID string `json:"personaId"`
	LocalPath string `json:"localPath"`
}

type ResolveConflictCommand struct {
	PersonaID     string `json:"personaId"`
	RelPath       string `json:"relPath"`
	Resolution    string `json:"resolution"` // keep_local | use_mirror | manual_merge
	MergedContent string `json:"mergedContent,omitempty"`
}

type Service struct {
	repo         *repository.FilesystemRepository
	vault        *vault.Manager
	skillSources SkillSourceProvider

	locksMu sync.Mutex
	locks   map[string]*sync.Mutex
}

func NewService(repo *repository.FilesystemRepository, vaultMgr *vault.Manager, skillSources SkillSourceProvider) *Service {
	return &Service{
		repo:         repo,
		vault:        vaultMgr,
		skillSources: skillSources,
		locks:        map[string]*sync.Mutex{},
	}
}

func (s *Service) lockPersona(personaID string) func() {
	s.locksMu.Lock()
	mu, ok := s.locks[personaID]
	if !ok {
		mu = &sync.Mutex{}
		s.locks[personaID] = mu
	}
	s.locksMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// --- Platform Roots & Discovery ---

func (s *Service) GetPlatformRoots() (domain.PlatformRoots, error) {
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return domain.PlatformRoots{}, err
	}
	return state.PlatformRoots, nil
}

func (s *Service) SavePlatformRoots(roots domain.PlatformRoots) (domain.PlatformRoots, error) {
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return domain.PlatformRoots{}, err
	}
	defaults := adapters.DefaultPlatformRoots()
	state.PlatformRoots.Orca = nonEmptyOr(strings.TrimSpace(roots.Orca), defaults.Orca)
	state.PlatformRoots.OpenClaw = nonEmptyOr(strings.TrimSpace(roots.OpenClaw), defaults.OpenClaw)
	state.PlatformRoots.Hermes = nonEmptyOr(strings.TrimSpace(roots.Hermes), defaults.Hermes)
	if err := s.repo.SaveLocalState(state); err != nil {
		return domain.PlatformRoots{}, err
	}
	return state.PlatformRoots, nil
}

func (s *Service) DiscoverPersonas() ([]domain.DiscoveredPersona, error) {
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	existingPersonas, _ := s.repo.ListPersonas()
	boundPaths := make([]string, 0, len(state.Bindings))
	activeBindings := make(map[string]bool, len(state.Bindings))
	for _, p := range existingPersonas {
		if b, ok := state.Bindings[p.ID]; ok && strings.TrimSpace(b.LocalPath) != "" {
			lp := filepath.Clean(adapters.ExpandPath(b.LocalPath))
			if info, serr := os.Stat(lp); serr == nil && info.IsDir() {
				if p.Platform != domain.PlatformOrca || fileExists(filepath.Join(lp, "bot.json")) {
					boundPaths = append(boundPaths, lp)
					activeBindings[p.ID] = true
				}
			}
		}
	}

	type rootSpec struct {
		platform domain.Platform
		root     string
	}
	specs := []rootSpec{
		{domain.PlatformOrca, state.PlatformRoots.Orca},
		{domain.PlatformOpenClaw, state.PlatformRoots.OpenClaw},
		{domain.PlatformHermes, state.PlatformRoots.Hermes},
	}

	out := make([]domain.DiscoveredPersona, 0)
	for _, spec := range specs {
		adapter := adapters.Resolve(spec.platform)
		found, err := adapter.Discover(spec.root)
		if err != nil {
			continue
		}
		for i := range found {
			cleaned := filepath.Clean(adapters.ExpandPath(found[i].LocalPath))
			for _, bp := range boundPaths {
				if link.SamePath(bp, cleaned) {
					found[i].AlreadyManaged = true
					break
				}
			}
			if !found[i].AlreadyManaged {
				for _, p := range existingPersonas {
					if activeBindings[p.ID] || p.Platform != found[i].Platform {
						continue
					}
					if strings.EqualFold(p.Slug, found[i].Slug) || strings.EqualFold(p.Name, found[i].Name) {
						found[i].MatchedPersonaID = p.ID
						found[i].MatchedPersonaName = p.Name
						break
					}
				}
			}
			out = append(out, found[i])
		}
	}
	return out, nil
}

// --- Adopt, Bind, Delete ---

func (s *Service) AdoptPersona(cmd AdoptPersonaCommand) (*domain.PersonaSummary, *domain.SyncReport, error) {
	localPath := adapters.ExpandPath(cmd.LocalPath)
	if localPath == "" {
		return nil, nil, domain.ErrInvalidLocalPath
	}
	info, err := os.Stat(localPath)
	if err != nil || !info.IsDir() {
		return nil, nil, domain.ErrInvalidLocalPath
	}

	platform := domain.ParsePlatform(string(cmd.Platform))
	adapter := adapters.Resolve(platform)

	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, nil, err
	}
	for _, existing := range state.Bindings {
		if link.SamePath(adapters.ExpandPath(existing.LocalPath), localPath) {
			return nil, nil, domain.ErrPersonaAlreadyBound
		}
	}

	detectedName, detectedSlug, agent, avatar := adapter.ReadMetadata(localPath)
	name := nonEmptyOr(strings.TrimSpace(cmd.Name), detectedName)
	slug := nonEmptyOr(strings.TrimSpace(cmd.Slug), detectedSlug)
	now := time.Now().UTC()

	persona := &domain.Persona{
		ID:        uuid.NewString(),
		Platform:  platform,
		Slug:      slug,
		Name:      name,
		Agent:     agent,
		Avatar:    avatar,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.SavePersona(persona); err != nil {
		return nil, nil, err
	}

	defaultAutoSync := true
	hostBotID := ""
	if platform == domain.PlatformOrca {
		hostBotID = adapters.ReadOrcaBotID(localPath)
	}
	state.Bindings[persona.ID] = domain.LocalBinding{
		PersonaID: persona.ID,
		LocalPath: localPath,
		HostBotID: hostBotID,
		AutoSync:  &defaultAutoSync,
	}
	if err := s.repo.SaveLocalState(state); err != nil {
		return nil, nil, err
	}

	report, err := s.SyncPersona(persona.ID)
	if err != nil {
		return nil, nil, err
	}
	summary, err := s.buildSummary(persona, state)
	if err != nil {
		return nil, report, err
	}
	return summary, report, nil
}

func (s *Service) DefaultRestorePath(personaID string) (string, error) {
	persona, err := s.repo.GetPersona(personaID)
	if err != nil {
		return "", err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return "", err
	}
	switch persona.Platform {
	case domain.PlatformOrca:
		return filepath.Join(adapters.ExpandPath(state.PlatformRoots.Orca), persona.Slug), nil
	case domain.PlatformOpenClaw:
		if persona.Slug == "openclaw-default" {
			return adapters.ExpandPath(state.PlatformRoots.OpenClaw), nil
		}
		return filepath.Join(filepath.Dir(adapters.ExpandPath(state.PlatformRoots.OpenClaw)), "workspace-"+persona.Slug), nil
	case domain.PlatformHermes:
		if persona.Slug == "hermes-default" {
			return adapters.ExpandPath(state.PlatformRoots.Hermes), nil
		}
		return filepath.Join(adapters.ExpandPath(state.PlatformRoots.Hermes), "profiles", persona.Slug), nil
	default:
		return "", nil
	}
}

func (s *Service) BindRestoredPersona(cmd BindPersonaCommand) (*domain.PersonaSummary, *domain.SyncReport, error) {
	persona, err := s.repo.GetPersona(cmd.PersonaID)
	if err != nil {
		return nil, nil, err
	}
	localPath := adapters.ExpandPath(cmd.LocalPath)
	if localPath == "" {
		def, err := s.DefaultRestorePath(persona.ID)
		if err != nil || def == "" {
			return nil, nil, domain.ErrInvalidLocalPath
		}
		localPath = def
	}

	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, nil, err
	}
	for id, existing := range state.Bindings {
		if id != persona.ID && link.SamePath(adapters.ExpandPath(existing.LocalPath), localPath) {
			return nil, nil, domain.ErrPersonaAlreadyBound
		}
	}
	if persona.Platform == domain.PlatformOrca {
		// Orca registers bots in host-local profile-state.db and refuses to reuse
		// pre-existing folders. Never create an empty Orca folder on disk before
		// the user creates the Bot in Orca (which writes bot.json).
		if _, err := os.Stat(filepath.Join(localPath, "bot.json")); err != nil {
			return nil, nil, domain.ErrOrcaBotNotRegistered
		}
	} else {
		if err := os.MkdirAll(localPath, 0755); err != nil {
			return nil, nil, err
		}
	}

	// Reset any stale local sync base before binding/restoring so a fresh or
	// recreated local directory is never mistaken for local file deletions that
	// would wipe the cloud mirror.
	if err := s.repo.DeleteSyncBase(persona.ID); err != nil {
		return nil, nil, err
	}

	defaultAutoSync := true
	hostBotID := ""
	if persona.Platform == domain.PlatformOrca {
		hostBotID = adapters.ReadOrcaBotID(localPath)
	}
	state.Bindings[persona.ID] = domain.LocalBinding{
		PersonaID: persona.ID,
		LocalPath: localPath,
		HostBotID: hostBotID,
		AutoSync:  &defaultAutoSync,
	}
	if err := s.repo.SaveLocalState(state); err != nil {
		return nil, nil, err
	}

	report, err := s.SyncPersona(persona.ID)
	if err != nil {
		return nil, nil, err
	}
	summary, err := s.buildSummary(persona, state)
	if err != nil {
		return nil, report, err
	}
	return summary, report, nil
}

func (s *Service) DeletePersona(personaID string, deleteMirror, deleteLocal bool) error {
	unlock := s.lockPersona(personaID)
	defer unlock()

	state, err := s.repo.LoadLocalState()
	if err != nil {
		return err
	}
	binding, hasBinding := state.Bindings[personaID]
	delete(state.Bindings, personaID)
	if err := s.repo.SaveLocalState(state); err != nil {
		return err
	}
	_ = s.repo.DeleteSyncBase(personaID)
	if deleteMirror {
		if err := s.repo.DeletePersonaMirror(personaID); err != nil {
			return err
		}
	}
	if deleteLocal && hasBinding && strings.TrimSpace(binding.LocalPath) != "" {
		if err := os.RemoveAll(adapters.ExpandPath(binding.LocalPath)); err != nil {
			return err
		}
	}
	return nil
}

// SetAutoSync enables or disables automatic sync for a bound persona on this
// host only (persisted in local-only personas_local.json). Manual SyncPersona
// remains available regardless of this setting.
func (s *Service) SetAutoSync(personaID string, enabled bool) (*domain.PersonaSummary, error) {
	unlock := s.lockPersona(personaID)
	defer unlock()

	persona, err := s.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	binding, ok := state.Bindings[personaID]
	if !ok || strings.TrimSpace(binding.LocalPath) == "" {
		return nil, domain.ErrPersonaNotBound
	}
	val := enabled
	binding.AutoSync = &val
	state.Bindings[personaID] = binding
	if err := s.repo.SaveLocalState(state); err != nil {
		return nil, err
	}
	return s.buildSummary(persona, state)
}

// --- List & Detail Inspection ---

func (s *Service) ListPersonas() ([]*domain.PersonaSummary, error) {
	personas, err := s.repo.ListPersonas()
	if err != nil {
		return nil, err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	out := make([]*domain.PersonaSummary, 0, len(personas))
	for _, p := range personas {
		summary, err := s.buildSummary(p, state)
		if err != nil {
			continue
		}
		out = append(out, summary)
	}
	return out, nil
}

func (s *Service) GetPersonaDetail(personaID string) (*domain.PersonaDetail, error) {
	persona, err := s.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	summary, files, conflicts, err := s.inspectPersona(persona, state)
	if err != nil {
		return nil, err
	}
	skills := s.listPersonaSkillsLocked(persona, state)
	return &domain.PersonaDetail{
		PersonaSummary: *summary,
		Files:          files,
		Skills:         skills,
		Conflicts:      conflicts,
	}, nil
}

func (s *Service) ReadPersonaFile(personaID, relPath string) (string, error) {
	cleaned, err := domain.CleanRelPath(relPath)
	if err != nil {
		return "", err
	}
	persona, err := s.repo.GetPersona(personaID)
	if err != nil {
		return "", err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return "", err
	}
	policy := domain.EffectivePolicy(persona.Platform, persona.SyncRules)
	encrypted := policy.IsEncrypted(cleaned)

	// Prefer local file only when genuinely bound (dir & Orca bot.json exist and
	// hostBotId matches) and not an untouched Orca starter template masking real
	// mirror content.
	if binding, ok := state.Bindings[personaID]; ok && s.isActiveBinding(persona, binding) {
		localRoot := adapters.ExpandPath(binding.LocalPath)
		hostBotChanged := persona.Platform == domain.PlatformOrca &&
			binding.HostBotID != "" &&
			adapters.ReadOrcaBotID(localRoot) != "" &&
			adapters.ReadOrcaBotID(localRoot) != binding.HostBotID
		if !hostBotChanged {
			localFile := filepath.Join(localRoot, filepath.FromSlash(cleaned))
			if data, err := os.ReadFile(localFile); err == nil {
				if encrypted && !s.vaultUnlocked() {
					return "", s.vaultLockedErr()
				}
				if persona.Platform == domain.PlatformOrca && adapters.IsOrcaStarterSeed(cleaned, data) {
					if mirrorFiles, merr := s.repo.ListMirrorFiles(personaID); merr == nil {
						if ref, hasMirror := mirrorFiles[cleaned]; hasMirror {
							if mirrorData, rerr := s.readMirrorPlaintext(personaID, ref); rerr == nil && !adapters.IsOrcaStarterSeed(cleaned, mirrorData) {
								return string(mirrorData), nil
							}
						}
					}
				}
				return string(data), nil
			}
		}
	}

	// Fallback to Mirror.
	mirrorFiles, err := s.repo.ListMirrorFiles(personaID)
	if err != nil {
		return "", err
	}
	ref, ok := mirrorFiles[cleaned]
	if !ok {
		return "", os.ErrNotExist
	}
	data, err := s.readMirrorPlaintext(personaID, ref)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *Service) SavePersonaFile(personaID, relPath, content string) (*domain.PersonaDetail, error) {
	unlock := s.lockPersona(personaID)
	defer unlock()

	cleaned, err := domain.CleanRelPath(relPath)
	if err != nil {
		return nil, err
	}
	persona, err := s.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	policy := domain.EffectivePolicy(persona.Platform, persona.SyncRules)
	if !policy.ShouldInclude(cleaned) {
		return nil, fmt.Errorf("file %s is excluded by persona sync policy", cleaned)
	}
	encrypted := policy.IsEncrypted(cleaned)
	if encrypted && !s.vaultUnlocked() {
		return nil, s.vaultLockedErr()
	}

	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	base, err := s.repo.LoadSyncBase(personaID)
	if err != nil {
		return nil, err
	}

	newBytes := []byte(content)
	newHash := sha256Hex(newBytes)

	binding, bound := state.Bindings[personaID]
	localRoot := adapters.ExpandPath(binding.LocalPath)

	// Drift guard: if bound and local file changed externally since last sync, refuse silent overwrite.
	if bound && localRoot != "" {
		localFile := filepath.Join(localRoot, filepath.FromSlash(cleaned))
		if localBytes, err := os.ReadFile(localFile); err == nil {
			localHash := sha256Hex(localBytes)
			if rec, hasBase := base.Files[cleaned]; hasBase && localHash != rec.Hash && localHash != newHash {
				base.Conflicts[cleaned] = domain.ConflictRecord{
					RelPath:    cleaned,
					Kind:       domain.ConflictBothModified,
					Encrypted:  encrypted,
					DetectedAt: time.Now().UTC(),
				}
				_ = s.repo.SaveSyncBase(personaID, base)
				return nil, domain.ErrFileConflict
			}
		}
	}

	if err := s.writeMirrorPlaintext(personaID, cleaned, newBytes, encrypted); err != nil {
		return nil, err
	}
	if bound && localRoot != "" {
		localFile := filepath.Join(localRoot, filepath.FromSlash(cleaned))
		perm := os.FileMode(0644)
		if encrypted {
			perm = 0600
		}
		if err := repository.WriteFileAtomic(localFile, newBytes, perm); err != nil {
			return nil, err
		}
	}

	now := time.Now().UTC()
	base.Files[cleaned] = domain.FileBaseRecord{
		Hash:      newHash,
		Encrypted: encrypted,
		UpdatedAt: now,
	}
	delete(base.Conflicts, cleaned)
	if err := s.repo.SaveSyncBase(personaID, base); err != nil {
		return nil, err
	}

	s.refreshMetadataIfNeeded(persona, localRoot, cleaned, now)
	if bound && localRoot != "" && strings.HasPrefix(cleaned, "skills/") {
		_ = adapters.Resolve(persona.Platform).ReconcileLocalArtifacts(localRoot)
	}

	return s.GetPersonaDetail(personaID)
}

func (s *Service) DeletePersonaFile(personaID, relPath string) (*domain.PersonaDetail, error) {
	unlock := s.lockPersona(personaID)
	defer unlock()

	cleaned, err := domain.CleanRelPath(relPath)
	if err != nil {
		return nil, err
	}
	persona, err := s.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	base, err := s.repo.LoadSyncBase(personaID)
	if err != nil {
		return nil, err
	}

	if err := s.repo.RemoveMirrorFile(personaID, cleaned); err != nil {
		return nil, err
	}
	if binding, ok := state.Bindings[personaID]; ok && strings.TrimSpace(binding.LocalPath) != "" {
		localRoot := adapters.ExpandPath(binding.LocalPath)
		localFile := filepath.Join(localRoot, filepath.FromSlash(cleaned))
		if existing, rerr := os.ReadFile(localFile); rerr == nil {
			s.repo.BackupLocalFile(personaID, cleaned, existing)
		}
		_ = os.Remove(localFile)
		repository.PruneEmptyParents(filepath.Dir(localFile), localRoot)
		if strings.HasPrefix(cleaned, "skills/") {
			_ = adapters.Resolve(persona.Platform).ReconcileLocalArtifacts(localRoot)
		}
	}
	delete(base.Files, cleaned)
	delete(base.Conflicts, cleaned)
	if err := s.repo.SaveSyncBase(personaID, base); err != nil {
		return nil, err
	}
	return s.GetPersonaDetail(personaID)
}

// --- Bot-Scoped Skills (Self-Contained, Add from Skill Library) ---

func (s *Service) AddSkillsFromLibrary(personaID string, skillIDs []string) (*domain.PersonaDetail, error) {
	if s.skillSources == nil {
		return nil, domain.ErrUnsupportedOperation
	}
	unlock := s.lockPersona(personaID)
	defer unlock()

	persona, err := s.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	base, err := s.repo.LoadSyncBase(personaID)
	if err != nil {
		return nil, err
	}
	binding, bound := state.Bindings[personaID]
	localRoot := adapters.ExpandPath(binding.LocalPath)
	policy := domain.EffectivePolicy(persona.Platform, persona.SyncRules)
	now := time.Now().UTC()

	for _, id := range skillIDs {
		skillName, srcDir, err := s.skillSources.ResolveSkillDir(id)
		if err != nil {
			return nil, err
		}
		safeName := strings.TrimSpace(filepath.Base(skillName))
		if safeName == "" || safeName == "." || safeName == ".." {
			continue
		}
		if bound && localRoot != "" {
			dstLocal := filepath.Join(localRoot, "skills", safeName)
			_ = os.RemoveAll(dstLocal)
			if err := fscopy.Dir(srcDir, dstLocal); err != nil {
				return nil, fmt.Errorf("copy skill %s to persona local dir: %w", safeName, err)
			}
		}

		// Mirror all included files from srcDir under skills/<safeName>/...
		resolvedSrc, err := filepath.EvalSymlinks(srcDir)
		if err != nil {
			resolvedSrc = srcDir
		}
		prefix := "skills/" + safeName + "/"
		// Clear old mirror files under this skill name first.
		mirrorFiles, _ := s.repo.ListMirrorFiles(personaID)
		for rel := range mirrorFiles {
			if strings.HasPrefix(rel, prefix) {
				_ = s.repo.RemoveMirrorFile(personaID, rel)
				delete(base.Files, rel)
				delete(base.Conflicts, rel)
			}
		}

		if err := filepath.WalkDir(resolvedSrc, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return walkErr
			}
			relFromSkill, err := filepath.Rel(resolvedSrc, p)
			if err != nil {
				return err
			}
			relPath, err := domain.CleanRelPath(filepath.ToSlash(filepath.Join("skills", safeName, relFromSkill)))
			if err != nil || !policy.ShouldInclude(relPath) {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if err := s.repo.WriteMirrorFile(personaID, relPath, data, false); err != nil {
				return err
			}
			base.Files[relPath] = domain.FileBaseRecord{
				Hash:      sha256Hex(data),
				Encrypted: false,
				UpdatedAt: now,
			}
			delete(base.Conflicts, relPath)
			return nil
		}); err != nil {
			return nil, err
		}
	}

	if err := s.repo.SaveSyncBase(personaID, base); err != nil {
		return nil, err
	}
	if bound && localRoot != "" {
		if err := adapters.Resolve(persona.Platform).ReconcileLocalArtifacts(localRoot); err != nil {
			return nil, err
		}
	}
	persona.UpdatedAt = now
	_ = s.repo.SavePersona(persona)

	return s.GetPersonaDetail(personaID)
}

func (s *Service) RemovePersonaSkill(personaID, skillName string) (*domain.PersonaDetail, error) {
	unlock := s.lockPersona(personaID)
	defer unlock()

	safeName := strings.TrimSpace(filepath.Base(skillName))
	if safeName == "" || safeName == "." || safeName == ".." {
		return nil, domain.ErrSkillNotFound
	}
	persona, err := s.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	base, err := s.repo.LoadSyncBase(personaID)
	if err != nil {
		return nil, err
	}

	prefix := "skills/" + safeName + "/"
	mirrorFiles, _ := s.repo.ListMirrorFiles(personaID)
	for rel := range mirrorFiles {
		if strings.HasPrefix(rel, prefix) {
			_ = s.repo.RemoveMirrorFile(personaID, rel)
			delete(base.Files, rel)
			delete(base.Conflicts, rel)
		}
	}
	for rel := range base.Files {
		if strings.HasPrefix(rel, prefix) {
			delete(base.Files, rel)
			delete(base.Conflicts, rel)
		}
	}

	if binding, ok := state.Bindings[personaID]; ok && strings.TrimSpace(binding.LocalPath) != "" {
		localRoot := adapters.ExpandPath(binding.LocalPath)
		_ = os.RemoveAll(filepath.Join(localRoot, "skills", safeName))
		if err := adapters.Resolve(persona.Platform).ReconcileLocalArtifacts(localRoot); err != nil {
			return nil, err
		}
	}
	if err := s.repo.SaveSyncBase(personaID, base); err != nil {
		return nil, err
	}
	persona.UpdatedAt = time.Now().UTC()
	_ = s.repo.SavePersona(persona)

	return s.GetPersonaDetail(personaID)
}

// --- Three-Way Bidirectional Sync ---

func (s *Service) SyncPersona(personaID string) (*domain.SyncReport, error) {
	unlock := s.lockPersona(personaID)
	defer unlock()
	return s.syncPersonaLocked(personaID)
}

func (s *Service) SyncAllPersonas() ([]*domain.SyncReport, error) {
	personas, err := s.repo.ListPersonas()
	if err != nil {
		return nil, err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	reports := make([]*domain.SyncReport, 0, len(personas))
	for _, p := range personas {
		b, ok := state.Bindings[p.ID]
		if !ok || strings.TrimSpace(b.LocalPath) == "" || !b.AutoSyncEnabled() {
			continue
		}
		report, err := s.SyncPersona(p.ID)
		if err != nil {
			continue
		}
		reports = append(reports, report)
	}
	return reports, nil
}

// CollectAllForBackup runs safe bidirectional sync before cloud backup so
// bot-generated changes (MEMORY.md, memory/, skills/, encrypted configs) are
// mirrored into <AppDataDir>/personas before backup runs.
func (s *Service) CollectAllForBackup() []*domain.SyncReport {
	reports, _ := s.SyncAllPersonas()
	return reports
}

// ApplyAfterRestore runs safe bidirectional sync after cloud restore / git pull
// so non-conflicting remote changes flow into bound local persona directories,
// while conflicts are preserved and flagged for user resolution.
func (s *Service) ApplyAfterRestore() []*domain.SyncReport {
	reports, _ := s.SyncAllPersonas()
	return reports
}

func (s *Service) ResolveConflict(cmd ResolveConflictCommand) (*domain.PersonaDetail, error) {
	unlock := s.lockPersona(cmd.PersonaID)
	defer unlock()

	cleaned, err := domain.CleanRelPath(cmd.RelPath)
	if err != nil {
		return nil, err
	}
	persona, err := s.repo.GetPersona(cmd.PersonaID)
	if err != nil {
		return nil, err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	binding, ok := state.Bindings[cmd.PersonaID]
	if !ok || strings.TrimSpace(binding.LocalPath) == "" {
		return nil, domain.ErrPersonaNotBound
	}
	localRoot := adapters.ExpandPath(binding.LocalPath)
	localFile := filepath.Join(localRoot, filepath.FromSlash(cleaned))

	policy := domain.EffectivePolicy(persona.Platform, persona.SyncRules)
	encrypted := policy.IsEncrypted(cleaned)
	if encrypted && !s.vaultUnlocked() {
		return nil, s.vaultLockedErr()
	}

	base, err := s.repo.LoadSyncBase(cmd.PersonaID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	perm := os.FileMode(0644)
	if encrypted {
		perm = 0600
	}

	switch cmd.Resolution {
	case "keep_local":
		localBytes, rerr := os.ReadFile(localFile)
		if rerr != nil {
			if os.IsNotExist(rerr) {
				_ = s.repo.RemoveMirrorFile(cmd.PersonaID, cleaned)
				delete(base.Files, cleaned)
			} else {
				return nil, rerr
			}
		} else {
			if err := s.writeMirrorPlaintext(cmd.PersonaID, cleaned, localBytes, encrypted); err != nil {
				return nil, err
			}
			base.Files[cleaned] = domain.FileBaseRecord{
				Hash:      sha256Hex(localBytes),
				Encrypted: encrypted,
				UpdatedAt: now,
			}
		}
	case "use_mirror":
		mirrorFiles, err := s.repo.ListMirrorFiles(cmd.PersonaID)
		if err != nil {
			return nil, err
		}
		if existing, rerr := os.ReadFile(localFile); rerr == nil {
			s.repo.BackupLocalFile(cmd.PersonaID, cleaned, existing)
		}
		ref, hasMirror := mirrorFiles[cleaned]
		if !hasMirror {
			_ = os.Remove(localFile)
			repository.PruneEmptyParents(filepath.Dir(localFile), localRoot)
			delete(base.Files, cleaned)
		} else {
			plain, err := s.readMirrorPlaintext(cmd.PersonaID, ref)
			if err != nil {
				return nil, err
			}
			if err := repository.WriteFileAtomic(localFile, plain, perm); err != nil {
				return nil, err
			}
			base.Files[cleaned] = domain.FileBaseRecord{
				Hash:      sha256Hex(plain),
				Encrypted: encrypted,
				UpdatedAt: now,
			}
		}
	case "manual_merge":
		if existing, rerr := os.ReadFile(localFile); rerr == nil {
			s.repo.BackupLocalFile(cmd.PersonaID, cleaned, existing)
		}
		mergedBytes := []byte(cmd.MergedContent)
		if err := s.writeMirrorPlaintext(cmd.PersonaID, cleaned, mergedBytes, encrypted); err != nil {
			return nil, err
		}
		if err := repository.WriteFileAtomic(localFile, mergedBytes, perm); err != nil {
			return nil, err
		}
		base.Files[cleaned] = domain.FileBaseRecord{
			Hash:      sha256Hex(mergedBytes),
			Encrypted: encrypted,
			UpdatedAt: now,
		}
	default:
		return nil, fmt.Errorf("unknown conflict resolution strategy: %s", cmd.Resolution)
	}

	delete(base.Conflicts, cleaned)
	if err := s.repo.SaveSyncBase(cmd.PersonaID, base); err != nil {
		return nil, err
	}
	s.refreshMetadataIfNeeded(persona, localRoot, cleaned, now)
	if strings.HasPrefix(cleaned, "skills/") {
		_ = adapters.Resolve(persona.Platform).ReconcileLocalArtifacts(localRoot)
	}
	return s.GetPersonaDetail(cmd.PersonaID)
}

func (s *Service) syncPersonaLocked(personaID string) (*domain.SyncReport, error) {
	persona, err := s.repo.GetPersona(personaID)
	if err != nil {
		return nil, err
	}
	state, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	binding, ok := state.Bindings[personaID]
	if !ok || strings.TrimSpace(binding.LocalPath) == "" {
		return nil, domain.ErrPersonaNotBound
	}
	localRoot := adapters.ExpandPath(binding.LocalPath)
	info, err := os.Stat(localRoot)
	if err != nil || !info.IsDir() {
		// Never recreate a deleted local directory and propagate missing files as
		// mirror deletions. Require explicit re-bind/restore instead.
		return nil, domain.ErrLocalDirMissing
	}
	if persona.Platform == domain.PlatformOrca {
		if _, err := os.Stat(filepath.Join(localRoot, "bot.json")); err != nil {
			return nil, domain.ErrOrcaBotNotRegistered
		}
	}

	policy := domain.EffectivePolicy(persona.Platform, persona.SyncRules)
	localFiles, err := scanLocalFiles(localRoot, policy)
	if err != nil {
		return nil, err
	}
	mirrorFiles, err := s.repo.ListMirrorFiles(personaID)
	if err != nil {
		return nil, err
	}
	base, err := s.repo.LoadSyncBase(personaID)
	if err != nil {
		return nil, err
	}
	if persona.Platform == domain.PlatformOrca {
		currentBotID := adapters.ReadOrcaBotID(localRoot)
		if binding.HostBotID != "" && currentBotID != "" && currentBotID != binding.HostBotID {
			// The user deleted and recreated this Orca bot at the same folder path.
			// Drop the stale base hashes so the cloud mirror restores cleanly into
			// the recreated bot instead of treating starter templates as local edits.
			base = &domain.SyncBaseState{
				Files:     map[string]domain.FileBaseRecord{},
				Conflicts: map[string]domain.ConflictRecord{},
			}
		}
		if currentBotID != "" {
			binding.HostBotID = currentBotID
		}
	}

	allPaths := unionKeys(localFiles, mirrorFiles, base.Files)
	report := &domain.SyncReport{
		PersonaID:         personaID,
		LocalToMirror:     []string{},
		MirrorToLocal:     []string{},
		DeletedFromMirror: []string{},
		DeletedFromLocal:  []string{},
		Conflicts:         []string{},
		LockedSecrets:     []string{},
	}

	now := time.Now().UTC()
	localMutated := false
	mirrorMutated := false
	var syncErr error

	for _, rel := range allPaths {
		if !policy.ShouldInclude(rel) {
			continue
		}
		localFull, hasLocal := localFiles[rel]
		mirrorRef, hasMirror := mirrorFiles[rel]
		baseRec, hasBase := base.Files[rel]

		encrypted := policy.IsEncrypted(rel) || (hasMirror && mirrorRef.Encrypted)
		if encrypted && !s.vaultUnlocked() {
			if hasLocal || hasMirror {
				report.LockedSecrets = append(report.LockedSecrets, rel)
			}
			continue
		}

		var localBytes []byte
		var localHash string
		if hasLocal {
			b, rerr := os.ReadFile(localFull)
			if rerr != nil {
				if syncErr == nil {
					syncErr = fmt.Errorf("read local file %s: %w", rel, rerr)
				}
				continue
			}
			localBytes = b
			localHash = sha256Hex(b)
		}

		var mirrorBytes []byte
		var mirrorHash string
		if hasMirror {
			b, rerr := s.readMirrorPlaintext(personaID, mirrorRef)
			if rerr != nil {
				if errors.Is(rerr, vault.ErrVaultLocked) || errors.Is(rerr, vault.ErrVaultNotInitialized) {
					report.LockedSecrets = append(report.LockedSecrets, rel)
					continue
				}
				if syncErr == nil {
					syncErr = fmt.Errorf("read mirror file %s: %w", rel, rerr)
				}
				continue
			}
			mirrorBytes = b
			mirrorHash = sha256Hex(b)
		}

		// Case 0: absent on both sides -> prune base record.
		if !hasLocal && !hasMirror {
			delete(base.Files, rel)
			delete(base.Conflicts, rel)
			continue
		}

		// Case 1: identical on both sides -> synced.
		if hasLocal && hasMirror && localHash == mirrorHash {
			base.Files[rel] = domain.FileBaseRecord{
				Hash:      localHash,
				Encrypted: encrypted,
				UpdatedAt: now,
			}
			delete(base.Conflicts, rel)
			continue
		}

		perm := os.FileMode(0644)
		if encrypted {
			perm = 0600
		}

		// Case 2: no base record yet (initial adopt, initial restore, or concurrent new file).
		if !hasBase {
			if hasLocal && !hasMirror {
				if err := s.writeMirrorPlaintext(personaID, rel, localBytes, encrypted); err != nil {
					return nil, err
				}
				base.Files[rel] = domain.FileBaseRecord{Hash: localHash, Encrypted: encrypted, UpdatedAt: now}
				delete(base.Conflicts, rel)
				report.LocalToMirror = append(report.LocalToMirror, rel)
				mirrorMutated = true
				continue
			}
			if !hasLocal && hasMirror {
				dst := filepath.Join(localRoot, filepath.FromSlash(rel))
				if err := repository.WriteFileAtomic(dst, mirrorBytes, perm); err != nil {
					return nil, err
				}
				base.Files[rel] = domain.FileBaseRecord{Hash: mirrorHash, Encrypted: encrypted, UpdatedAt: now}
				delete(base.Conflicts, rel)
				report.MirrorToLocal = append(report.MirrorToLocal, rel)
				localMutated = true
				continue
			}
			// First-time restore onto a freshly created Orca bot: replace untouched
			// Orca starter placeholders (SOUL.md / MEMORY.md) with the backed-up
			// mirror content instead of raising false conflicts.
			if persona.Platform == domain.PlatformOrca && adapters.IsOrcaStarterSeed(rel, localBytes) {
				dst := filepath.Join(localRoot, filepath.FromSlash(rel))
				s.repo.BackupLocalFile(personaID, rel, localBytes)
				if err := repository.WriteFileAtomic(dst, mirrorBytes, perm); err != nil {
					return nil, err
				}
				base.Files[rel] = domain.FileBaseRecord{Hash: mirrorHash, Encrypted: encrypted, UpdatedAt: now}
				delete(base.Conflicts, rel)
				report.MirrorToLocal = append(report.MirrorToLocal, rel)
				localMutated = true
				continue
			}
			// Both exist without base and differ -> conflict.
			base.Conflicts[rel] = domain.ConflictRecord{
				RelPath:    rel,
				Kind:       domain.ConflictBothModified,
				Encrypted:  encrypted,
				DetectedAt: now,
			}
			report.Conflicts = append(report.Conflicts, rel)
			continue
		}

		// Case 3: three-way diff against baseHash.
		localChanged := !hasLocal || localHash != baseRec.Hash
		mirrorChanged := !hasMirror || mirrorHash != baseRec.Hash

		switch {
		case !localChanged && !mirrorChanged:
			delete(base.Conflicts, rel)
		case localChanged && !mirrorChanged:
			if hasLocal {
				// Never let an untouched Orca starter template (SOUL.md / MEMORY.md)
				// overwrite real user-authored content in the cloud mirror.
				if persona.Platform == domain.PlatformOrca && hasMirror && adapters.IsOrcaStarterSeed(rel, localBytes) && !adapters.IsOrcaStarterSeed(rel, mirrorBytes) {
					dst := filepath.Join(localRoot, filepath.FromSlash(rel))
					s.repo.BackupLocalFile(personaID, rel, localBytes)
					if err := repository.WriteFileAtomic(dst, mirrorBytes, perm); err != nil {
						return nil, err
					}
					base.Files[rel] = domain.FileBaseRecord{Hash: mirrorHash, Encrypted: encrypted, UpdatedAt: now}
					delete(base.Conflicts, rel)
					report.MirrorToLocal = append(report.MirrorToLocal, rel)
					localMutated = true
				} else {
					if err := s.writeMirrorPlaintext(personaID, rel, localBytes, encrypted); err != nil {
						return nil, err
					}
					base.Files[rel] = domain.FileBaseRecord{Hash: localHash, Encrypted: encrypted, UpdatedAt: now}
					delete(base.Conflicts, rel)
					report.LocalToMirror = append(report.LocalToMirror, rel)
					mirrorMutated = true
				}
			} else {
				_ = s.repo.RemoveMirrorFile(personaID, rel)
				delete(base.Files, rel)
				delete(base.Conflicts, rel)
				report.DeletedFromMirror = append(report.DeletedFromMirror, rel)
				mirrorMutated = true
			}
		case !localChanged && mirrorChanged:
			dst := filepath.Join(localRoot, filepath.FromSlash(rel))
			if hasLocal {
				s.repo.BackupLocalFile(personaID, rel, localBytes)
			}
			if hasMirror {
				if err := repository.WriteFileAtomic(dst, mirrorBytes, perm); err != nil {
					return nil, err
				}
				base.Files[rel] = domain.FileBaseRecord{Hash: mirrorHash, Encrypted: encrypted, UpdatedAt: now}
				delete(base.Conflicts, rel)
				report.MirrorToLocal = append(report.MirrorToLocal, rel)
				localMutated = true
			} else {
				_ = os.Remove(dst)
				repository.PruneEmptyParents(filepath.Dir(dst), localRoot)
				delete(base.Files, rel)
				delete(base.Conflicts, rel)
				report.DeletedFromLocal = append(report.DeletedFromLocal, rel)
				localMutated = true
			}
		default:
			// Both changed differently -> conflict!
			kind := domain.ConflictBothModified
			if hasLocal && !hasMirror {
				kind = domain.ConflictLocalModifiedMirrorDel
			} else if !hasLocal && hasMirror {
				kind = domain.ConflictMirrorModifiedLocalDel
			}
			base.Conflicts[rel] = domain.ConflictRecord{
				RelPath:    rel,
				Kind:       kind,
				Encrypted:  encrypted,
				DetectedAt: now,
			}
			report.Conflicts = append(report.Conflicts, rel)
		}
	}

	if err := s.repo.SaveSyncBase(personaID, base); err != nil {
		return nil, err
	}

	if localMutated || len(report.LocalToMirror) > 0 {
		if err := adapters.Resolve(persona.Platform).ReconcileLocalArtifacts(localRoot); err != nil {
			if syncErr == nil {
				syncErr = err
			}
		}
	}
	if syncErr != nil {
		binding.LastSyncError = syncErr.Error()
	} else {
		binding.LastSyncError = ""
	}
	binding.LastSyncedAt = now
	state.Bindings[personaID] = binding
	_ = s.repo.SaveLocalState(state)

	s.syncLocalMetadata(persona, localRoot, now, mirrorMutated || localMutated)

	if syncErr != nil {
		return report, syncErr
	}
	return report, nil
}

// --- Read-Only Inspection Helpers ---

func (s *Service) buildSummary(persona *domain.Persona, state *domain.LocalState) (*domain.PersonaSummary, error) {
	summary, _, _, err := s.inspectPersona(persona, state)
	return summary, err
}

func (s *Service) inspectPersona(persona *domain.Persona, state *domain.LocalState) (*domain.PersonaSummary, []domain.PersonaFileEntry, []domain.ConflictView, error) {
	binding, hasBinding := state.Bindings[persona.ID]
	localRoot := adapters.ExpandPath(binding.LocalPath)
	bound := hasBinding && s.isActiveBinding(persona, binding)

	policy := domain.EffectivePolicy(persona.Platform, persona.SyncRules)
	mirrorFiles, err := s.repo.ListMirrorFiles(persona.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	localFiles := map[string]string{}
	if bound {
		if lf, lerr := scanLocalFiles(localRoot, policy); lerr == nil {
			localFiles = lf
		}
	}
	base, err := s.repo.LoadSyncBase(persona.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	if bound && persona.Platform == domain.PlatformOrca {
		currentBotID := adapters.ReadOrcaBotID(localRoot)
		if binding.HostBotID != "" && currentBotID != "" && currentBotID != binding.HostBotID {
			base = &domain.SyncBaseState{
				Files:     map[string]domain.FileBaseRecord{},
				Conflicts: map[string]domain.ConflictRecord{},
			}
		}
	}

	allPaths := unionKeys(localFiles, mirrorFiles, base.Files)
	files := make([]domain.PersonaFileEntry, 0, len(allPaths))
	conflicts := make([]domain.ConflictView, 0)
	skillSet := map[string]struct{}{}

	var memoryCount, secretCount, localAhead, mirrorAhead, lockedCount int
	inspectErr := ""

	for _, rel := range allPaths {
		if !policy.ShouldInclude(rel) {
			continue
		}
		localFull, hasLocal := localFiles[rel]
		mirrorRef, hasMirror := mirrorFiles[rel]
		baseRec, hasBase := base.Files[rel]

		if !hasLocal && !hasMirror {
			continue
		}

		encrypted := policy.IsEncrypted(rel) || (hasMirror && mirrorRef.Encrypted)
		group := domain.ClassifyFileGroup(rel, encrypted)
		if group == domain.FileGroupMemory {
			memoryCount++
		}
		if encrypted {
			secretCount++
		}
		if strings.HasPrefix(rel, "skills/") {
			parts := strings.Split(rel, "/")
			if len(parts) >= 3 {
				skillSet[parts[1]] = struct{}{}
			}
		}

		var size int64
		if hasLocal {
			if info, serr := os.Stat(localFull); serr == nil {
				size = info.Size()
			}
		} else if hasMirror {
			size = mirrorRef.Size
		}

		entry := domain.PersonaFileEntry{
			RelPath:   rel,
			Group:     group,
			Encrypted: encrypted,
			InLocal:   hasLocal,
			InMirror:  hasMirror,
			Size:      size,
			Status:    string(domain.SyncStatusSynced),
		}

		if !bound {
			entry.Locked = encrypted && !s.vaultUnlocked()
			if entry.Locked {
				lockedCount++
				entry.Status = string(domain.SyncStatusLockedSecret)
			} else {
				entry.Status = string(domain.SyncStatusUnbound)
			}
			files = append(files, entry)
			continue
		}

		if encrypted && !s.vaultUnlocked() {
			entry.Locked = true
			entry.Status = string(domain.SyncStatusLockedSecret)
			lockedCount++
			if c, hasConflict := base.Conflicts[rel]; hasConflict {
				conflicts = append(conflicts, domain.ConflictView{
					RelPath:      rel,
					Kind:         c.Kind,
					Encrypted:    true,
					Locked:       true,
					LocalExists:  hasLocal,
					MirrorExists: hasMirror,
				})
			}
			files = append(files, entry)
			continue
		}

		var localBytes []byte
		var localHash string
		if hasLocal {
			b, rerr := os.ReadFile(localFull)
			if rerr != nil {
				if inspectErr == "" {
					inspectErr = fmt.Errorf("read local file %s: %w", rel, rerr).Error()
				}
				files = append(files, entry)
				continue
			}
			localBytes = b
			localHash = sha256Hex(b)
		}
		var mirrorBytes []byte
		var mirrorHash string
		if hasMirror {
			b, rerr := s.readMirrorPlaintext(persona.ID, mirrorRef)
			if rerr != nil {
				if errors.Is(rerr, vault.ErrVaultLocked) || errors.Is(rerr, vault.ErrVaultNotInitialized) {
					entry.Locked = true
					entry.Status = string(domain.SyncStatusLockedSecret)
					lockedCount++
				} else {
					if encrypted {
						entry.Locked = true
						entry.Status = string(domain.SyncStatusLockedSecret)
						lockedCount++
					}
					if inspectErr == "" {
						inspectErr = fmt.Errorf("read mirror file %s: %w", rel, rerr).Error()
					}
				}
				files = append(files, entry)
				continue
			}
			mirrorBytes = b
			mirrorHash = sha256Hex(b)
		}

		if hasLocal && hasMirror && localHash == mirrorHash {
			entry.Status = string(domain.SyncStatusSynced)
		} else if !hasBase {
			if hasLocal && !hasMirror {
				entry.Status = string(domain.SyncStatusLocalAhead)
				localAhead++
			} else if !hasLocal && hasMirror {
				entry.Status = string(domain.SyncStatusMirrorAhead)
				mirrorAhead++
			} else if persona.Platform == domain.PlatformOrca && adapters.IsOrcaStarterSeed(rel, localBytes) {
				entry.Status = string(domain.SyncStatusMirrorAhead)
				mirrorAhead++
			} else {
				entry.Status = string(domain.SyncStatusConflict)
				conflicts = append(conflicts, domain.ConflictView{
					RelPath:       rel,
					Kind:          domain.ConflictBothModified,
					Encrypted:     encrypted,
					LocalExists:   true,
					MirrorExists:  true,
					LocalContent:  string(localBytes),
					MirrorContent: string(mirrorBytes),
				})
			}
		} else {
			localChanged := !hasLocal || localHash != baseRec.Hash
			mirrorChanged := !hasMirror || mirrorHash != baseRec.Hash
			switch {
			case localChanged && !mirrorChanged:
				if persona.Platform == domain.PlatformOrca && hasLocal && hasMirror && adapters.IsOrcaStarterSeed(rel, localBytes) && !adapters.IsOrcaStarterSeed(rel, mirrorBytes) {
					entry.Status = string(domain.SyncStatusMirrorAhead)
					mirrorAhead++
				} else {
					entry.Status = string(domain.SyncStatusLocalAhead)
					localAhead++
				}
			case !localChanged && mirrorChanged:
				entry.Status = string(domain.SyncStatusMirrorAhead)
				mirrorAhead++
			case localChanged && mirrorChanged:
				kind := domain.ConflictBothModified
				if hasLocal && !hasMirror {
					kind = domain.ConflictLocalModifiedMirrorDel
				} else if !hasLocal && hasMirror {
					kind = domain.ConflictMirrorModifiedLocalDel
				}
				entry.Status = string(domain.SyncStatusConflict)
				conflicts = append(conflicts, domain.ConflictView{
					RelPath:       rel,
					Kind:          kind,
					Encrypted:     encrypted,
					LocalExists:   hasLocal,
					MirrorExists:  hasMirror,
					LocalContent:  string(localBytes),
					MirrorContent: string(mirrorBytes),
				})
			default:
				entry.Status = string(domain.SyncStatusSynced)
			}
		}

		files = append(files, entry)
	}

	syncStatus := domain.SyncStatusSynced
	switch {
	case !bound:
		syncStatus = domain.SyncStatusUnbound
	case len(conflicts) > 0:
		syncStatus = domain.SyncStatusConflict
	case lockedCount > 0 && localAhead == 0 && mirrorAhead == 0:
		syncStatus = domain.SyncStatusLockedSecret
	case localAhead > 0 && mirrorAhead > 0:
		syncStatus = domain.SyncStatusDiverged
	case localAhead > 0:
		syncStatus = domain.SyncStatusLocalAhead
	case mirrorAhead > 0:
		syncStatus = domain.SyncStatusMirrorAhead
	}

	lastSynced := ""
	if !binding.LastSyncedAt.IsZero() {
		lastSynced = binding.LastSyncedAt.Format(time.RFC3339)
	}
	updatedAt := ""
	if !persona.UpdatedAt.IsZero() {
		updatedAt = persona.UpdatedAt.Format(time.RFC3339)
	}

	lastSyncErr := binding.LastSyncError
	if lastSyncErr == "" && inspectErr != "" {
		lastSyncErr = inspectErr
	}

	summary := &domain.PersonaSummary{
		ID:            persona.ID,
		Platform:      persona.Platform,
		Slug:          persona.Slug,
		Name:          persona.Name,
		Description:   persona.Description,
		Avatar:        persona.Avatar,
		Agent:         persona.Agent,
		Bound:         bound,
		AutoSync:      bound && binding.AutoSyncEnabled(),
		LocalPath:     localRoot,
		SyncStatus:    syncStatus,
		FileCount:     len(files),
		MemoryCount:   memoryCount,
		SkillCount:    len(skillSet),
		SecretCount:   secretCount,
		ConflictCount: len(conflicts),
		LockedCount:   lockedCount,
		LocalAhead:    localAhead,
		MirrorAhead:   mirrorAhead,
		LastSyncedAt:  lastSynced,
		LastSyncError: lastSyncErr,
		UpdatedAt:     updatedAt,
	}
	return summary, files, conflicts, nil
}

func (s *Service) listPersonaSkillsLocked(persona *domain.Persona, state *domain.LocalState) []domain.PersonaSkillEntry {
	skillRoot := filepath.Join(s.repo.MirrorFilesDir(persona.ID), "skills")
	if binding, ok := state.Bindings[persona.ID]; ok && strings.TrimSpace(binding.LocalPath) != "" {
		localSkills := filepath.Join(adapters.ExpandPath(binding.LocalPath), "skills")
		if info, err := os.Stat(localSkills); err == nil && info.IsDir() {
			skillRoot = localSkills
		}
	}
	entries, err := os.ReadDir(skillRoot)
	if err != nil {
		return []domain.PersonaSkillEntry{}
	}
	out := make([]domain.PersonaSkillEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(skillRoot, entry.Name())
		desc := ""
		if meta, err := skilldomain.ReadMeta(dir); err == nil && meta != nil {
			desc = strings.TrimSpace(meta.Description)
		}
		out = append(out, domain.PersonaSkillEntry{
			Name:        entry.Name(),
			Description: desc,
			RelDir:      "skills/" + entry.Name(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// --- Crypto & Low-level Helpers ---

func (s *Service) vaultUnlocked() bool {
	return s.vault != nil && s.vault.Status().Unlocked
}

func (s *Service) vaultLockedErr() error {
	if s.vault == nil || !s.vault.Status().Initialized {
		return vault.ErrVaultNotInitialized
	}
	return vault.ErrVaultLocked
}

func fileAAD(personaID, relPath string) string {
	return "persona:" + personaID + ":" + relPath
}

func (s *Service) writeMirrorPlaintext(personaID, relPath string, plaintext []byte, encrypted bool) error {
	if !encrypted {
		return s.repo.WriteMirrorFile(personaID, relPath, plaintext, false)
	}
	if !s.vaultUnlocked() {
		return s.vaultLockedErr()
	}
	blob, err := s.vault.Encrypt(plaintext, fileAAD(personaID, relPath))
	if err != nil {
		return err
	}
	return s.repo.WriteMirrorFile(personaID, relPath, blob, true)
}

func (s *Service) readMirrorPlaintext(personaID string, ref repository.MirrorFileRef) ([]byte, error) {
	raw, err := os.ReadFile(ref.FullPath)
	if err != nil {
		return nil, err
	}
	if !ref.Encrypted {
		return raw, nil
	}
	if !s.vaultUnlocked() {
		return nil, s.vaultLockedErr()
	}
	return s.vault.Decrypt(raw, fileAAD(personaID, ref.RelPath))
}

func (s *Service) syncLocalMetadata(persona *domain.Persona, localRoot string, now time.Time, forceSave bool) {
	if persona == nil {
		return
	}
	changed := false
	if localRoot != "" {
		canRead := true
		if persona.Platform == domain.PlatformOrca {
			_, err := os.Stat(filepath.Join(localRoot, "bot.json"))
			canRead = err == nil
		}
		if canRead {
			name, _, agent, avatar := adapters.Resolve(persona.Platform).ReadMetadata(localRoot)
			// Only backfill empty metadata fields during sync/restore; never let
			// another host's local bot.json overwrite the synced display name or
			// agent/avatar chosen on the originating machine.
			if strings.TrimSpace(persona.Name) == "" && name != "" {
				persona.Name = name
				changed = true
			}
			if strings.TrimSpace(persona.Agent) == "" && agent != "" {
				persona.Agent = agent
				changed = true
			}
			if strings.TrimSpace(persona.Avatar) == "" && avatar != "" {
				persona.Avatar = avatar
				changed = true
			}
		}
	}
	if changed || forceSave {
		persona.UpdatedAt = now
		_ = s.repo.SavePersona(persona)
	}
}

func (s *Service) isActiveBinding(persona *domain.Persona, binding domain.LocalBinding) bool {
	localRoot := adapters.ExpandPath(binding.LocalPath)
	if localRoot == "" {
		return false
	}
	info, err := os.Stat(localRoot)
	if err != nil || !info.IsDir() {
		return false
	}
	if persona != nil && persona.Platform == domain.PlatformOrca {
		return fileExists(filepath.Join(localRoot, "bot.json"))
	}
	return true
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (s *Service) refreshMetadataIfNeeded(persona *domain.Persona, localRoot, changedRel string, now time.Time) {
	if persona == nil {
		return
	}
	if changedRel == "bot.json" {
		s.syncLocalMetadata(persona, localRoot, now, true)
		return
	}
	persona.UpdatedAt = now
	_ = s.repo.SavePersona(persona)
}

func scanLocalFiles(localRoot string, policy domain.FilePolicy) (map[string]string, error) {
	out := map[string]string{}
	if _, err := os.Stat(localRoot); os.IsNotExist(err) {
		return out, nil
	}
	err := filepath.WalkDir(localRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || p == localRoot {
			return nil
		}
		rel, err := filepath.Rel(localRoot, p)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == ".agents" || d.Name() == ".claude" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if info, serr := os.Stat(p); serr == nil && info.IsDir() {
				return nil
			}
		}
		if !policy.ShouldInclude(relSlash) {
			return nil
		}
		cleaned, err := domain.CleanRelPath(relSlash)
		if err != nil {
			return nil
		}
		out[cleaned] = p
		return nil
	})
	return out, err
}

func unionKeys(localFiles map[string]string, mirrorFiles map[string]repository.MirrorFileRef, baseFiles map[string]domain.FileBaseRecord) []string {
	set := map[string]struct{}{}
	for k := range localFiles {
		set[k] = struct{}{}
	}
	for k := range mirrorFiles {
		set[k] = struct{}{}
	}
	for k := range baseFiles {
		set[k] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sha256Hex computes a cross-OS canonical content hash.
// For valid UTF-8 text without NUL bytes, CRLF is normalized to LF so Windows
// Git checkouts (core.autocrlf=true) do not cause false conflicts with macOS/Linux.
func sha256Hex(b []byte) string {
	normalized := b
	if bytes.IndexByte(b, 0) == -1 && utf8.Valid(b) && bytes.Contains(b, []byte("\r\n")) {
		normalized = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	}
	sum := sha256.Sum256(normalized)
	return hex.EncodeToString(sum[:])
}

func nonEmptyOr(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}
