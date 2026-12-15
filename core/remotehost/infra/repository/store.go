package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shinerio/skillflow/core/platform/vault"
	"github.com/shinerio/skillflow/core/remotehost/domain"
)

const (
	hostsDirName     = "hosts"
	hostsFileName    = "hosts.json"
	secretsFileName  = "hosts_secrets.sfenc"
	localFileName    = "hosts_local.json"
	secretsVaultAAD  = "hosts/hosts_secrets.sfenc"
	cacheRelDir      = "remote_hosts"
	secretsFormatVer = 1
)

type hostsFilePayload struct {
	Version int                 `json:"version"`
	Hosts   []domain.RemoteHost `json:"hosts"`
}

// Store manages persisted remote host topology, Vault-encrypted secrets,
// controller-local overrides, and local read-through cache snapshots.
type Store struct {
	syncRoot  string // synced root (AppDataDir / backup root)
	localRoot string // controller-local AppDataDir (for cache and hosts_local.json)
	vault     *vault.Manager
	mu        sync.RWMutex
}

func NewStore(syncRoot, localRoot string, vaultMgr *vault.Manager) *Store {
	if strings.TrimSpace(localRoot) == "" {
		localRoot = syncRoot
	}
	return &Store{
		syncRoot:  filepath.Clean(strings.TrimSpace(syncRoot)),
		localRoot: filepath.Clean(strings.TrimSpace(localRoot)),
		vault:     vaultMgr,
	}
}

func (s *Store) hostsPath() string   { return filepath.Join(s.syncRoot, hostsDirName, hostsFileName) }
func (s *Store) secretsPath() string { return filepath.Join(s.syncRoot, hostsDirName, secretsFileName) }
func (s *Store) localPath() string   { return filepath.Join(s.localRoot, hostsDirName, localFileName) }
func (s *Store) cachePath(hostID string) string {
	return filepath.Join(s.localRoot, "cache", cacheRelDir, sanitizeFilename(hostID)+".json")
}

func (s *Store) ListHosts() ([]domain.RemoteHost, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadHostsLocked()
}

func (s *Store) GetHost(hostID string) (*domain.RemoteHost, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	hosts, err := s.loadHostsLocked()
	if err != nil {
		return nil, err
	}
	for i := range hosts {
		if hosts[i].ID == hostID {
			cp := hosts[i]
			return &cp, nil
		}
	}
	return nil, domain.ErrHostNotFound
}

func (s *Store) SaveHost(host domain.RemoteHost) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	hosts, err := s.loadHostsLocked()
	if err != nil {
		return err
	}
	replaced := false
	for i := range hosts {
		if hosts[i].ID == host.ID {
			hosts[i] = host
			replaced = true
			break
		}
	}
	if !replaced {
		hosts = append(hosts, host)
	}
	sort.Slice(hosts, func(i, j int) bool {
		if strings.EqualFold(hosts[i].Name, hosts[j].Name) {
			return hosts[i].ID < hosts[j].ID
		}
		return strings.ToLower(hosts[i].Name) < strings.ToLower(hosts[j].Name)
	})
	return s.saveHostsLocked(hosts)
}

func (s *Store) DeleteHost(hostID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	hosts, err := s.loadHostsLocked()
	if err != nil {
		return err
	}
	next := make([]domain.RemoteHost, 0, len(hosts))
	found := false
	for _, h := range hosts {
		if h.ID == hostID {
			found = true
			continue
		}
		next = append(next, h)
	}
	if !found {
		return domain.ErrHostNotFound
	}
	if err := s.saveHostsLocked(next); err != nil {
		return err
	}
	// Best-effort remove local override and cache.
	local, _ := s.loadLocalLocked()
	if local.Hosts != nil {
		delete(local.Hosts, hostID)
		_ = s.saveLocalLocked(local)
	}
	_ = os.Remove(s.cachePath(hostID))
	return nil
}

func (s *Store) LoadLocalOverrides() (domain.LocalHostOverrides, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadLocalLocked()
}

func (s *Store) UpdateLocalOverride(hostID string, mutate func(o *domain.LocalHostOverride)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	local, err := s.loadLocalLocked()
	if err != nil {
		return err
	}
	if local.Hosts == nil {
		local.Hosts = map[string]domain.LocalHostOverride{}
	}
	entry := local.Hosts[hostID]
	mutate(&entry)
	local.Hosts[hostID] = entry
	return s.saveLocalLocked(local)
}

func (s *Store) HasSecretsFile() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, err := os.Stat(s.secretsPath())
	return err == nil
}

func (s *Store) LoadSecret(hostID string) (domain.HostSecret, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	bundle, err := s.loadSecretBundleLocked()
	if err != nil {
		return domain.HostSecret{}, false, err
	}
	sec, ok := bundle.Hosts[hostID]
	return sec, ok, nil
}

func (s *Store) SaveSecret(hostID string, sec domain.HostSecret, clear bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vault == nil {
		return vault.ErrVaultNotInitialized
	}
	bundle, err := s.loadSecretBundleLocked()
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		bundle = domain.HostSecretBundle{Version: secretsFormatVer, Hosts: map[string]domain.HostSecret{}}
	}
	if bundle.Hosts == nil {
		bundle.Hosts = map[string]domain.HostSecret{}
	}
	if clear || (sec.Password == "" && sec.PrivateKeyPEM == "" && sec.Passphrase == "") {
		delete(bundle.Hosts, hostID)
	} else {
		bundle.Hosts[hostID] = sec
	}
	return s.saveSecretBundleLocked(bundle)
}

func (s *Store) DeleteSecretIfUnlocked(hostID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vault == nil || !s.vault.Status().Unlocked {
		return nil
	}
	bundle, err := s.loadSecretBundleLocked()
	if err != nil {
		return nil
	}
	if _, ok := bundle.Hosts[hostID]; !ok {
		return nil
	}
	delete(bundle.Hosts, hostID)
	return s.saveSecretBundleLocked(bundle)
}

func (s *Store) LoadCache(hostID string) (*domain.RemoteHostCacheSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := os.ReadFile(s.cachePath(hostID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var snap domain.RemoteHostCacheSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, nil
	}
	if snap.State != nil {
		snap.State.EnsureMaps()
	}
	return &snap, nil
}

func (s *Store) SaveCache(hostID string, state *domain.RemoteManagedState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := domain.RemoteHostCacheSnapshot{
		HostID:   hostID,
		CachedAt: time.Now().UTC(),
		State:    state,
	}
	return writeJSONAtomic(s.cachePath(hostID), snap, 0644)
}

func (s *Store) loadHostsLocked() ([]domain.RemoteHost, error) {
	data, err := os.ReadFile(s.hostsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var payload hostsFilePayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse hosts.json: %w", err)
	}
	return payload.Hosts, nil
}

func (s *Store) saveHostsLocked(hosts []domain.RemoteHost) error {
	payload := hostsFilePayload{
		Version: 1,
		Hosts:   hosts,
	}
	if payload.Hosts == nil {
		payload.Hosts = []domain.RemoteHost{}
	}
	return writeJSONAtomic(s.hostsPath(), payload, 0644)
}

func (s *Store) loadLocalLocked() (domain.LocalHostOverrides, error) {
	data, err := os.ReadFile(s.localPath())
	if err != nil {
		if os.IsNotExist(err) {
			return domain.LocalHostOverrides{Hosts: map[string]domain.LocalHostOverride{}}, nil
		}
		return domain.LocalHostOverrides{}, err
	}
	var out domain.LocalHostOverrides
	if err := json.Unmarshal(data, &out); err != nil {
		return domain.LocalHostOverrides{Hosts: map[string]domain.LocalHostOverride{}}, nil
	}
	if out.Hosts == nil {
		out.Hosts = map[string]domain.LocalHostOverride{}
	}
	return out, nil
}

func (s *Store) saveLocalLocked(local domain.LocalHostOverrides) error {
	if local.Hosts == nil {
		local.Hosts = map[string]domain.LocalHostOverride{}
	}
	return writeJSONAtomic(s.localPath(), local, 0600)
}

func (s *Store) loadSecretBundleLocked() (domain.HostSecretBundle, error) {
	blob, err := os.ReadFile(s.secretsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return domain.HostSecretBundle{Version: secretsFormatVer, Hosts: map[string]domain.HostSecret{}}, nil
		}
		return domain.HostSecretBundle{}, err
	}
	if s.vault == nil {
		return domain.HostSecretBundle{}, vault.ErrVaultNotInitialized
	}
	plain, err := s.vault.Decrypt(blob, secretsVaultAAD)
	if err != nil {
		return domain.HostSecretBundle{}, err
	}
	var bundle domain.HostSecretBundle
	if err := json.Unmarshal(plain, &bundle); err != nil {
		return domain.HostSecretBundle{}, fmt.Errorf("parse hosts secrets bundle: %w", err)
	}
	if bundle.Hosts == nil {
		bundle.Hosts = map[string]domain.HostSecret{}
	}
	return bundle, nil
}

func (s *Store) saveSecretBundleLocked(bundle domain.HostSecretBundle) error {
	if s.vault == nil {
		return vault.ErrVaultNotInitialized
	}
	bundle.Version = secretsFormatVer
	plain, err := json.Marshal(bundle)
	if err != nil {
		return err
	}
	encrypted, err := s.vault.Encrypt(plain, secretsVaultAAD)
	if err != nil {
		return err
	}
	p := s.secretsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, encrypted, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func writeJSONAtomic(p string, v any, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func sanitizeFilename(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}
