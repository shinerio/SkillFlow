package repository

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/shinerio/skillflow/core/personacatalog/domain"
	"github.com/shinerio/skillflow/core/personacatalog/infra/adapters"
	"github.com/shinerio/skillflow/core/platform/vault"
)

const (
	personasDirName     = "personas"
	personaMetaFileName = "persona.json"
	filesSubdirName     = "files"
	syncStateFileName   = "sync_state_local.json"
	localStateFileName  = "personas_local.json"
	maxBackupSnapshots  = 5
)

type FilesystemRepository struct {
	syncRoot  string
	backupDir string
}

func NewFilesystemRepository(syncRoot, backupDir string) *FilesystemRepository {
	return &FilesystemRepository{
		syncRoot:  filepath.Clean(syncRoot),
		backupDir: filepath.Clean(backupDir),
	}
}

func (r *FilesystemRepository) PersonasRoot() string {
	return filepath.Join(r.syncRoot, personasDirName)
}

func (r *FilesystemRepository) PersonaDir(personaID string) string {
	return filepath.Join(r.PersonasRoot(), personaID)
}

func (r *FilesystemRepository) MirrorFilesDir(personaID string) string {
	return filepath.Join(r.PersonaDir(personaID), filesSubdirName)
}

func (r *FilesystemRepository) MirrorFilePath(personaID, relPath string, encrypted bool) string {
	p := filepath.Join(r.MirrorFilesDir(personaID), filepath.FromSlash(relPath))
	if encrypted {
		return p + vault.EncryptedFileSuffix
	}
	return p
}

// --- Persona synced metadata ---

func (r *FilesystemRepository) ListPersonas() ([]*domain.Persona, error) {
	root := r.PersonasRoot()
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]*domain.Persona, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		p, err := r.GetPersona(entry.Name())
		if err != nil {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Platform != out[j].Platform {
			return out[i].Platform < out[j].Platform
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (r *FilesystemRepository) GetPersona(personaID string) (*domain.Persona, error) {
	metaPath := filepath.Join(r.PersonaDir(personaID), personaMetaFileName)
	data, err := os.ReadFile(metaPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, domain.ErrPersonaNotFound
		}
		return nil, err
	}
	var p domain.Persona
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parse persona metadata %s: %w", personaID, err)
	}
	return &p, nil
}

func (r *FilesystemRepository) SavePersona(p *domain.Persona) error {
	if p == nil || strings.TrimSpace(p.ID) == "" {
		return fmt.Errorf("persona id is required")
	}
	metaPath := filepath.Join(r.PersonaDir(p.ID), personaMetaFileName)
	return writeJSONAtomic(metaPath, p, 0644)
}

func (r *FilesystemRepository) DeletePersonaMirror(personaID string) error {
	return os.RemoveAll(r.PersonaDir(personaID))
}

// --- Local-only binding & platform roots (personas_local.json) ---

func (r *FilesystemRepository) LoadLocalState() (*domain.LocalState, error) {
	defaults := adapters.DefaultPlatformRoots()
	state := &domain.LocalState{
		PlatformRoots: defaults,
		Bindings:      map[string]domain.LocalBinding{},
	}
	p := filepath.Join(r.syncRoot, localStateFileName)
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return state, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, state); err != nil {
		return nil, fmt.Errorf("parse %s: %w", localStateFileName, err)
	}
	if state.Bindings == nil {
		state.Bindings = map[string]domain.LocalBinding{}
	}
	if strings.TrimSpace(state.PlatformRoots.Orca) == "" {
		state.PlatformRoots.Orca = defaults.Orca
	}
	if strings.TrimSpace(state.PlatformRoots.OpenClaw) == "" {
		state.PlatformRoots.OpenClaw = defaults.OpenClaw
	}
	if strings.TrimSpace(state.PlatformRoots.Hermes) == "" {
		state.PlatformRoots.Hermes = defaults.Hermes
	}
	return state, nil
}

func (r *FilesystemRepository) SaveLocalState(state *domain.LocalState) error {
	if state == nil {
		return nil
	}
	if state.Bindings == nil {
		state.Bindings = map[string]domain.LocalBinding{}
	}
	p := filepath.Join(r.syncRoot, localStateFileName)
	return writeJSONAtomic(p, state, 0600)
}

// --- Local-only per-persona sync base state (sync_state_local.json) ---

func (r *FilesystemRepository) LoadSyncBase(personaID string) (*domain.SyncBaseState, error) {
	base := &domain.SyncBaseState{
		Files:     map[string]domain.FileBaseRecord{},
		Conflicts: map[string]domain.ConflictRecord{},
	}
	p := filepath.Join(r.PersonaDir(personaID), syncStateFileName)
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return base, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, base); err != nil {
		return nil, fmt.Errorf("parse sync state %s: %w", personaID, err)
	}
	if base.Files == nil {
		base.Files = map[string]domain.FileBaseRecord{}
	}
	if base.Conflicts == nil {
		base.Conflicts = map[string]domain.ConflictRecord{}
	}
	return base, nil
}

func (r *FilesystemRepository) SaveSyncBase(personaID string, base *domain.SyncBaseState) error {
	if base == nil {
		return nil
	}
	if base.Files == nil {
		base.Files = map[string]domain.FileBaseRecord{}
	}
	p := filepath.Join(r.PersonaDir(personaID), syncStateFileName)
	return writeJSONAtomic(p, base, 0600)
}

func (r *FilesystemRepository) DeleteSyncBase(personaID string) error {
	p := filepath.Join(r.PersonaDir(personaID), syncStateFileName)
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// --- Mirror file tree enumeration ---

type MirrorFileRef struct {
	RelPath   string
	FullPath  string
	Encrypted bool
	Size      int64
}

func (r *FilesystemRepository) ListMirrorFiles(personaID string) (map[string]MirrorFileRef, error) {
	filesRoot := r.MirrorFilesDir(personaID)
	out := map[string]MirrorFileRef{}
	if _, err := os.Stat(filesRoot); os.IsNotExist(err) {
		return out, nil
	}
	err := filepath.WalkDir(filesRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || p == filesRoot {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(filesRoot, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		encrypted := false
		if strings.HasSuffix(relSlash, vault.EncryptedFileSuffix) {
			encrypted = true
			relSlash = strings.TrimSuffix(relSlash, vault.EncryptedFileSuffix)
		}
		cleaned, err := domain.CleanRelPath(relSlash)
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		out[cleaned] = MirrorFileRef{
			RelPath:   cleaned,
			FullPath:  p,
			Encrypted: encrypted,
			Size:      info.Size(),
		}
		return nil
	})
	return out, err
}

func (r *FilesystemRepository) WriteMirrorFile(personaID, relPath string, data []byte, encrypted bool) error {
	dst := r.MirrorFilePath(personaID, relPath, encrypted)
	if err := writeBytesAtomic(dst, data, 0644); err != nil {
		return err
	}
	// If encryption state flipped, remove the opposite variant so mirror stays clean.
	alt := r.MirrorFilePath(personaID, relPath, !encrypted)
	if alt != dst {
		_ = os.Remove(alt)
	}
	return nil
}

func (r *FilesystemRepository) RemoveMirrorFile(personaID, relPath string) error {
	_ = os.Remove(r.MirrorFilePath(personaID, relPath, false))
	_ = os.Remove(r.MirrorFilePath(personaID, relPath, true))
	pruneEmptyParents(filepath.Dir(r.MirrorFilePath(personaID, relPath, false)), r.MirrorFilesDir(personaID))
	return nil
}

// BackupLocalFile saves a safety copy of a local file before Mirror -> Local overwrites it.
func (r *FilesystemRepository) BackupLocalFile(personaID, relPath string, content []byte) {
	if strings.TrimSpace(r.backupDir) == "" || len(content) == 0 {
		return
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	dst := filepath.Join(r.backupDir, personaID, stamp, filepath.FromSlash(relPath))
	_ = writeBytesAtomic(dst, content, 0600)
	r.pruneOldBackups(personaID)
}

func (r *FilesystemRepository) pruneOldBackups(personaID string) {
	dir := filepath.Join(r.backupDir, personaID)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= maxBackupSnapshots {
		return
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > maxBackupSnapshots {
		_ = os.RemoveAll(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}

func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	return writeBytesAtomic(path, data, perm)
}

func PruneEmptyParents(dir, stopAt string) {
	pruneEmptyParents(dir, stopAt)
}

func writeJSONAtomic(path string, v any, perm os.FileMode) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeBytesAtomic(path, data, perm)
}

func writeBytesAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func pruneEmptyParents(dir, stopAt string) {
	stopClean := filepath.Clean(stopAt)
	cur := filepath.Clean(dir)
	for cur != stopClean && strings.HasPrefix(cur, stopClean+string(os.PathSeparator)) {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(cur); err != nil {
			return
		}
		cur = filepath.Dir(cur)
	}
}
