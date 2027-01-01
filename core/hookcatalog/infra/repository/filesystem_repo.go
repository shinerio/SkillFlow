package repository

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	repoPort "github.com/shinerio/skillflow/core/hookcatalog/app/port/repository"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
	"github.com/shinerio/skillflow/core/platform/vault"
)

const (
	hooksDirName       = "hooks"
	indexFileName      = "index.json"
	hookDefFileName    = "hook.json"
	secretsFileName    = "secrets.sfenc"
	scriptsDirName     = "scripts"
	localStateFileName = "hooks_local.json"
)

type FilesystemRepository struct {
	rootDir string
	vault   *vault.Manager
}

func NewFilesystemRepository(rootDir string, vaultMgr *vault.Manager) *FilesystemRepository {
	return &FilesystemRepository{
		rootDir: filepath.Clean(strings.TrimSpace(rootDir)),
		vault:   vaultMgr,
	}
}

func (r *FilesystemRepository) hooksRoot() string {
	return filepath.Join(r.rootDir, hooksDirName)
}

func (r *FilesystemRepository) HookDir(id string) string {
	return filepath.Join(r.hooksRoot(), strings.TrimSpace(id))
}

func (r *FilesystemRepository) hookDefPath(id string) string {
	return filepath.Join(r.HookDir(id), hookDefFileName)
}

func (r *FilesystemRepository) secretsPath(id string) string {
	return filepath.Join(r.HookDir(id), secretsFileName)
}

// secretsAAD always uses a forward-slash relative path inside AppDataDir
// so encrypted bundles decrypt seamlessly after cross-host Git/cloud restore.
func (r *FilesystemRepository) secretsAAD(id string) string {
	return hooksDirName + "/" + strings.TrimSpace(id) + "/" + secretsFileName
}

func (r *FilesystemRepository) scriptsDir(id string) string {
	return filepath.Join(r.HookDir(id), scriptsDirName)
}

func (r *FilesystemRepository) indexPath() string {
	return filepath.Join(r.hooksRoot(), indexFileName)
}

func (r *FilesystemRepository) localStatePath() string {
	return filepath.Join(r.rootDir, localStateFileName)
}

func (r *FilesystemRepository) ListHooks() ([]*domain.Hook, error) {
	var hooks []*domain.Hook
	err := configfile.WithPathLock(r.indexPath(), func() error {
		list, listErr := r.listHooksUnlocked()
		if listErr != nil {
			return listErr
		}
		hooks = list
		return nil
	})
	return hooks, err
}

func (r *FilesystemRepository) listHooksUnlocked() ([]*domain.Hook, error) {
	entries, err := os.ReadDir(r.hooksRoot())
	if os.IsNotExist(err) {
		return []*domain.Hook{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read hooks dir: %w", err)
	}
	hooks := make([]*domain.Hook, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		h, getErr := r.getHookUnlocked(entry.Name())
		if getErr != nil {
			continue
		}
		hooks = append(hooks, h)
	}
	sort.Slice(hooks, func(i, j int) bool {
		if strings.ToLower(hooks[i].Category) != strings.ToLower(hooks[j].Category) {
			return strings.ToLower(hooks[i].Category) < strings.ToLower(hooks[j].Category)
		}
		return strings.ToLower(hooks[i].Name) < strings.ToLower(hooks[j].Name)
	})
	return hooks, nil
}

func (r *FilesystemRepository) GetHook(id string) (*domain.Hook, error) {
	cleanID := domain.SanitizeHookID(id)
	if cleanID == "" {
		return nil, domain.ErrHookNotFound
	}
	var out *domain.Hook
	err := configfile.WithPathLock(r.indexPath(), func() error {
		h, getErr := r.getHookUnlocked(cleanID)
		if getErr != nil {
			return getErr
		}
		out = h
		return nil
	})
	return out, err
}

func (r *FilesystemRepository) getHookUnlocked(id string) (*domain.Hook, error) {
	cleanID := domain.SanitizeHookID(id)
	if cleanID == "" {
		return nil, domain.ErrHookNotFound
	}
	data, err := os.ReadFile(r.hookDefPath(cleanID))
	if os.IsNotExist(err) {
		return nil, domain.ErrHookNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read hook %s: %w", cleanID, err)
	}
	var h domain.Hook
	if err := json.Unmarshal(data, &h); err != nil {
		return nil, fmt.Errorf("parse hook %s: %w", cleanID, err)
	}
	if h.ID == "" {
		h.ID = cleanID
	}
	domain.NormalizeHook(&h)
	return &h, nil
}

func (r *FilesystemRepository) SaveHook(hook *domain.Hook) error {
	if hook == nil {
		return domain.ErrInvalidHook
	}
	domain.NormalizeHook(hook)
	if err := hook.Validate(); err != nil {
		return err
	}
	return configfile.WithPathLock(r.indexPath(), func() error {
		dir := r.HookDir(hook.ID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create hook dir: %w", err)
		}
		data, err := json.MarshalIndent(hook, "", "  ")
		if err != nil {
			return err
		}
		if err := writeFileAtomic(r.hookDefPath(hook.ID), append(data, '\n'), 0o644); err != nil {
			return err
		}
		return r.rebuildIndexUnlocked()
	})
}

func (r *FilesystemRepository) DeleteHook(id string) error {
	cleanID := domain.SanitizeHookID(id)
	if cleanID == "" {
		return domain.ErrHookNotFound
	}
	return configfile.WithPathLock(r.indexPath(), func() error {
		dir := r.HookDir(cleanID)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			return domain.ErrHookNotFound
		}
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("remove hook dir %s: %w", cleanID, err)
		}
		return r.rebuildIndexUnlocked()
	})
}

func (r *FilesystemRepository) DeleteHookKeepScripts(id string) error {
	cleanID := domain.SanitizeHookID(id)
	if cleanID == "" {
		return domain.ErrHookNotFound
	}
	return configfile.WithPathLock(r.indexPath(), func() error {
		defPath := r.hookDefPath(cleanID)
		if _, err := os.Stat(defPath); os.IsNotExist(err) {
			return domain.ErrHookNotFound
		}
		if err := os.Remove(defPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove hook definition %s: %w", cleanID, err)
		}
		if err := os.Remove(r.secretsPath(cleanID)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove hook secrets %s: %w", cleanID, err)
		}
		return r.rebuildIndexUnlocked()
	})
}

func (r *FilesystemRepository) rebuildIndexUnlocked() error {
	hooks, err := r.listHooksUnlocked()
	if err != nil {
		return err
	}
	idx := domain.HookIndex{
		Version: 1,
		Hooks:   make([]domain.HookIndexEntry, 0, len(hooks)),
	}
	for _, h := range hooks {
		idx.Hooks = append(idx.Hooks, domain.HookIndexEntry{
			ID:        h.ID,
			Name:      h.Name,
			Category:  h.Category,
			Enabled:   h.Enabled,
			Event:     h.Event,
			UpdatedAt: h.UpdatedAt,
		})
	}
	if err := os.MkdirAll(r.hooksRoot(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(r.indexPath(), append(data, '\n'), 0o644)
}

func (r *FilesystemRepository) ListScripts(hookID string) ([]string, error) {
	cleanID := domain.SanitizeHookID(hookID)
	if cleanID == "" {
		return nil, domain.ErrHookNotFound
	}
	entries, err := os.ReadDir(r.scriptsDir(cleanID))
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out, nil
}

func (r *FilesystemRepository) ReadScript(hookID, scriptName string) (string, error) {
	cleanID := domain.SanitizeHookID(hookID)
	if cleanID == "" {
		return "", domain.ErrHookNotFound
	}
	if err := domain.ValidateScriptName(scriptName); err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(r.scriptsDir(cleanID), strings.TrimSpace(scriptName)))
	if os.IsNotExist(err) {
		return "", domain.ErrScriptNotFound
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (r *FilesystemRepository) WriteScript(hookID, scriptName, content string) error {
	cleanID := domain.SanitizeHookID(hookID)
	if cleanID == "" {
		return domain.ErrHookNotFound
	}
	if err := domain.ValidateScriptName(scriptName); err != nil {
		return err
	}
	raw := []byte(content)
	if len(raw) > repoPort.MaxScriptSizeBytes {
		return fmt.Errorf("%w: script exceeds max size (%d bytes)", domain.ErrInvalidScriptName, repoPort.MaxScriptSizeBytes)
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return fmt.Errorf("%w: binary files are not allowed as hook scripts", domain.ErrInvalidScriptName)
	}
	return configfile.WithPathLock(r.indexPath(), func() error {
		dir := r.scriptsDir(cleanID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		return writeFileAtomic(filepath.Join(dir, strings.TrimSpace(scriptName)), raw, 0o755)
	})
}

func (r *FilesystemRepository) DeleteScript(hookID, scriptName string) error {
	cleanID := domain.SanitizeHookID(hookID)
	if cleanID == "" {
		return domain.ErrHookNotFound
	}
	if err := domain.ValidateScriptName(scriptName); err != nil {
		return err
	}
	return configfile.WithPathLock(r.indexPath(), func() error {
		err := os.Remove(filepath.Join(r.scriptsDir(cleanID), strings.TrimSpace(scriptName)))
		if os.IsNotExist(err) {
			return domain.ErrScriptNotFound
		}
		return err
	})
}

func (r *FilesystemRepository) HasSecrets(hookID string) bool {
	cleanID := domain.SanitizeHookID(hookID)
	if cleanID == "" {
		return false
	}
	_, err := os.Stat(r.secretsPath(cleanID))
	return err == nil
}

func (r *FilesystemRepository) SecretsFingerprint(hookID string) string {
	cleanID := domain.SanitizeHookID(hookID)
	if cleanID == "" {
		return ""
	}
	data, err := os.ReadFile(r.secretsPath(cleanID))
	if err != nil || len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:16]
}

func (r *FilesystemRepository) ReadSecrets(hookID string) (*domain.HookSecretPayload, error) {
	cleanID := domain.SanitizeHookID(hookID)
	if cleanID == "" {
		return nil, domain.ErrHookNotFound
	}
	var out *domain.HookSecretPayload
	err := configfile.WithPathLock(r.secretsPath(cleanID), func() error {
		blob, err := os.ReadFile(r.secretsPath(cleanID))
		if os.IsNotExist(err) {
			out = &domain.HookSecretPayload{Version: 1, Env: map[string]string{}, Headers: map[string]string{}}
			return nil
		}
		if err != nil {
			return err
		}
		if r.vault == nil {
			return domain.ErrVaultNotInitialized
		}
		plain, err := r.vault.Decrypt(blob, r.secretsAAD(cleanID))
		if err != nil {
			if errors.Is(err, vault.ErrVaultNotInitialized) {
				return domain.ErrVaultNotInitialized
			}
			if errors.Is(err, vault.ErrVaultLocked) {
				return domain.ErrVaultLocked
			}
			return err
		}
		var payload domain.HookSecretPayload
		if err := json.Unmarshal(plain, &payload); err != nil {
			return fmt.Errorf("parse decrypted hook secrets: %w", err)
		}
		if payload.Env == nil {
			payload.Env = map[string]string{}
		}
		if payload.Headers == nil {
			payload.Headers = map[string]string{}
		}
		out = &payload
		return nil
	})
	return out, err
}

func (r *FilesystemRepository) WriteSecrets(hookID string, payload *domain.HookSecretPayload) error {
	cleanID := domain.SanitizeHookID(hookID)
	if cleanID == "" {
		return domain.ErrHookNotFound
	}
	if payload == nil || (len(payload.Env) == 0 && len(payload.Headers) == 0) {
		return r.DeleteSecrets(cleanID)
	}
	for k := range payload.Env {
		if !domain.IsValidEnvKey(k) {
			return fmt.Errorf("%w: invalid secret env key %q", domain.ErrInvalidHook, k)
		}
	}
	if r.vault == nil {
		return domain.ErrVaultNotInitialized
	}
	return configfile.WithPathLock(r.secretsPath(cleanID), func() error {
		payload.Version = 1
		plain, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		blob, err := r.vault.Encrypt(plain, r.secretsAAD(cleanID))
		if err != nil {
			if errors.Is(err, vault.ErrVaultNotInitialized) {
				return domain.ErrVaultNotInitialized
			}
			if errors.Is(err, vault.ErrVaultLocked) {
				return domain.ErrVaultLocked
			}
			return err
		}
		if err := os.MkdirAll(r.HookDir(cleanID), 0o755); err != nil {
			return err
		}
		return writeFileAtomic(r.secretsPath(cleanID), blob, 0o600)
	})
}

func (r *FilesystemRepository) DeleteSecrets(hookID string) error {
	cleanID := domain.SanitizeHookID(hookID)
	if cleanID == "" {
		return nil
	}
	return configfile.WithPathLock(r.secretsPath(cleanID), func() error {
		err := os.Remove(r.secretsPath(cleanID))
		if os.IsNotExist(err) {
			return nil
		}
		return err
	})
}

func (r *FilesystemRepository) LoadLocalState() (*domain.LocalHooksState, error) {
	var out *domain.LocalHooksState
	err := configfile.WithPathLock(r.localStatePath(), func() error {
		st, loadErr := r.loadLocalStateUnlocked()
		if loadErr != nil {
			return loadErr
		}
		out = st
		return nil
	})
	return out, err
}

func (r *FilesystemRepository) SaveLocalState(state *domain.LocalHooksState) error {
	return configfile.WithPathLock(r.localStatePath(), func() error {
		return r.saveLocalStateUnlocked(state)
	})
}

func (r *FilesystemRepository) UpdateLocalState(fn func(state *domain.LocalHooksState) error) error {
	return configfile.WithPathLock(r.localStatePath(), func() error {
		st, err := r.loadLocalStateUnlocked()
		if err != nil {
			return err
		}
		if err := fn(st); err != nil {
			return err
		}
		return r.saveLocalStateUnlocked(st)
	})
}

func (r *FilesystemRepository) loadLocalStateUnlocked() (*domain.LocalHooksState, error) {
	data, err := os.ReadFile(r.localStatePath())
	if os.IsNotExist(err) {
		return domain.NewEmptyLocalHooksState(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read hooks_local.json: %w", err)
	}
	var st domain.LocalHooksState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("parse hooks_local.json: %w", err)
	}
	if st.Version == 0 {
		st.Version = 1
	}
	if st.Targets == nil {
		st.Targets = map[string]domain.LocalTargetPushState{}
	}
	return &st, nil
}

func (r *FilesystemRepository) saveLocalStateUnlocked(state *domain.LocalHooksState) error {
	if state == nil {
		state = domain.NewEmptyLocalHooksState()
	}
	if state.Version == 0 {
		state.Version = 1
	}
	if state.Targets == nil {
		state.Targets = map[string]domain.LocalTargetPushState{}
	}
	if err := os.MkdirAll(r.rootDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(r.localStatePath(), append(data, '\n'), 0o600)
}

func writeFileAtomic(path string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".sf-hook-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
