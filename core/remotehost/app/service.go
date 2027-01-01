package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shinerio/skillflow/core/platform/eventbus"
	"github.com/shinerio/skillflow/core/platform/hostfs"
	"github.com/shinerio/skillflow/core/platform/sshclient"
	"github.com/shinerio/skillflow/core/platform/vault"
	"github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/remotehost/infra/probe"
	"github.com/shinerio/skillflow/core/remotehost/infra/remotestate"
	"github.com/shinerio/skillflow/core/remotehost/infra/repository"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

type hostRuntimeStatus struct {
	State              domain.ConnectionState
	LatencyMs          int64
	LastError          string
	PendingFingerprint string
	UpdatedAt          time.Time
}

type HostPersonaBinding struct {
	HostID   string
	HostName string
	HostOS   string
	Binding  domain.RemotePersonaBinding
}

type Service struct {
	store             *repository.Store
	vault             *vault.Manager
	pool              *sshclient.Pool
	hub               *eventbus.Hub
	knownHostsPath    string // optional override for tests
	skillHashProvider func() map[string]string

	statusMu sync.RWMutex
	statuses map[string]hostRuntimeStatus

	hostLockMu sync.Mutex
	hostLocks  map[string]*sync.Mutex
}

func NewService(store *repository.Store, vaultMgr *vault.Manager, pool *sshclient.Pool, hub *eventbus.Hub) *Service {
	if pool == nil {
		pool = sshclient.NewPool(sshclient.DefaultIdleTTL)
	}
	return &Service{
		store:     store,
		vault:     vaultMgr,
		pool:      pool,
		hub:       hub,
		statuses:  map[string]hostRuntimeStatus{},
		hostLocks: map[string]*sync.Mutex{},
	}
}

func (s *Service) SetKnownHostsPath(p string) {
	s.knownHostsPath = p
}

func (s *Service) SetSkillHashProvider(fn func() map[string]string) {
	s.skillHashProvider = fn
}

func (s *Service) Close() {
	if s.pool != nil {
		s.pool.CloseAll()
	}
}

func (s *Service) lockHost(hostID string) func() {
	s.hostLockMu.Lock()
	mu, ok := s.hostLocks[hostID]
	if !ok {
		mu = &sync.Mutex{}
		s.hostLocks[hostID] = mu
	}
	s.hostLockMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// ListHosts returns summaries for all configured remote hosts without blocking
// on network I/O.
func (s *Service) ListHosts(_ context.Context) ([]domain.RemoteHostSummary, error) {
	hosts, err := s.store.ListHosts()
	if err != nil {
		return nil, err
	}
	overrides, _ := s.store.LoadLocalOverrides()
	skillHashes := s.currentSkillHashes()

	out := make([]domain.RemoteHostSummary, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, s.buildSummary(h, overrides.Hosts[h.ID], skillHashes))
	}
	return out, nil
}

func (s *Service) ListRawHosts() ([]domain.RemoteHost, error) {
	return s.store.ListHosts()
}

// ListVisibleRawHosts returns configured hosts that are not hidden locally on this device.
func (s *Service) ListVisibleRawHosts() ([]domain.RemoteHost, error) {
	hosts, err := s.store.ListHosts()
	if err != nil {
		return nil, err
	}
	overrides, err := s.store.LoadLocalOverrides()
	if err != nil {
		return hosts, nil
	}
	out := make([]domain.RemoteHost, 0, len(hosts))
	for _, h := range hosts {
		if overrides.Hosts[h.ID].Hidden {
			continue
		}
		out = append(out, h)
	}
	return out, nil
}

// SetHostHidden updates the device-local hidden flag for hostID in hosts_local.json.
func (s *Service) SetHostHidden(_ context.Context, hostID string, hidden bool) (*domain.RemoteHostSummary, error) {
	host, err := s.store.GetHost(hostID)
	if err != nil {
		return nil, err
	}
	if err := s.store.UpdateLocalOverride(hostID, func(o *domain.LocalHostOverride) {
		o.Hidden = hidden
	}); err != nil {
		return nil, err
	}
	overrides, _ := s.store.LoadLocalOverrides()
	summary := s.buildSummary(*host, overrides.Hosts[hostID], s.currentSkillHashes())
	return &summary, nil
}

func (s *Service) GetHost(hostID string) (*domain.RemoteHost, error) {
	return s.store.GetHost(hostID)
}

func (s *Service) GetHostDetail(_ context.Context, hostID string) (*domain.RemoteHostDetail, error) {
	host, err := s.store.GetHost(hostID)
	if err != nil {
		return nil, err
	}
	overrides, _ := s.store.LoadLocalOverrides()
	ov := overrides.Hosts[host.ID]
	summary := s.buildSummary(*host, ov, s.currentSkillHashes())

	hasSecret := false
	if s.vault != nil && s.vault.Status().Unlocked {
		if sec, ok, secErr := s.store.LoadSecret(host.ID); secErr == nil && ok {
			hasSecret = sec.Password != "" || sec.PrivateKeyPEM != "" || sec.Passphrase != ""
		}
	} else if host.SSH.AuthMethod == domain.AuthVaultKey || host.SSH.AuthMethod == domain.AuthVaultPassword {
		hasSecret = s.store.HasSecretsFile()
	}

	agents := host.Agents
	if agents == nil {
		agents = []domain.RemoteAgentProfile{}
	}
	bindings := host.PersonaBindings
	if bindings == nil {
		bindings = []domain.RemotePersonaBinding{}
	}

	return &domain.RemoteHostDetail{
		RemoteHostSummary: summary,
		SSH:               host.SSH,
		LocalKeyPath:      ov.LocalKeyPath,
		HasVaultSecret:    hasSecret,
		Agents:            agents,
		PersonaRoots:      host.PersonaRoots,
		PersonaBindings:   bindings,
	}, nil
}

func (s *Service) SaveHost(ctx context.Context, cmd domain.SaveRemoteHostCommand) (*domain.RemoteHostSummary, error) {
	name := strings.TrimSpace(cmd.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: host name is required", domain.ErrInvalidHostConfig)
	}
	sshCfg := normalizeSSHConfig(cmd.SSH)
	if sshCfg.Host == "" && sshCfg.SSHConfigAlias == "" {
		return nil, fmt.Errorf("%w: ssh host or alias is required", domain.ErrInvalidHostConfig)
	}

	now := time.Now().UTC()
	var host domain.RemoteHost
	isUpdate := strings.TrimSpace(cmd.ID) != ""
	if isUpdate {
		existing, err := s.store.GetHost(strings.TrimSpace(cmd.ID))
		if err != nil {
			return nil, err
		}
		host = *existing
	} else {
		host = domain.RemoteHost{
			ID:        generateHostID(),
			RemoteOS:  "unknown",
			CreatedAt: now,
		}
	}

	host.Name = name
	host.Tags = normalizeTags(cmd.Tags)
	host.Enabled = cmd.Enabled
	host.AutoSyncOnline = cmd.AutoSyncOnline
	host.SSH = sshCfg
	host.UpdatedAt = now

	if cmd.Agents != nil {
		host.Agents = normalizeRemoteAgents(cmd.Agents)
	}
	if cmd.PersonaRoots != nil {
		host.PersonaRoots = *cmd.PersonaRoots
	}

	// Save encrypted secrets into Vault if requested.
	if cmd.SecretUpdate != nil {
		if err := s.applySecretUpdate(host.ID, *cmd.SecretUpdate); err != nil {
			return nil, err
		}
	}

	if err := s.store.SaveHost(host); err != nil {
		return nil, err
	}

	if err := s.store.UpdateLocalOverride(host.ID, func(o *domain.LocalHostOverride) {
		if cmd.LocalKeyPath != "" || sshCfg.AuthMethod == domain.AuthLocalKeyFile {
			o.LocalKeyPath = strings.TrimSpace(cmd.LocalKeyPath)
		}
		if strings.TrimSpace(cmd.TrustedFingerprint) != "" {
			o.HostKeyFingerprint = strings.TrimSpace(cmd.TrustedFingerprint)
		}
	}); err != nil {
		return nil, err
	}

	// Drop stale connection when connection parameters change.
	if isUpdate {
		s.pool.Disconnect(host.ID)
		s.setRuntimeStatus(host.ID, domain.StateDisconnected, 0, "", "")
	}

	overrides, _ := s.store.LoadLocalOverrides()
	summary := s.buildSummary(host, overrides.Hosts[host.ID], s.currentSkillHashes())
	return &summary, nil
}

func (s *Service) DeleteHost(ctx context.Context, hostID string, cleanupRemoteState bool) error {
	hostID = strings.TrimSpace(hostID)
	if hostID == "" {
		return domain.ErrHostNotFound
	}
	if cleanupRemoteState {
		if rfs, _, err := s.OpenHostFS(ctx, hostID); err == nil {
			_ = remotestate.Remove(ctx, rfs)
		}
	}
	s.pool.Disconnect(hostID)
	_ = s.store.DeleteSecretIfUnlocked(hostID)
	if err := s.store.DeleteHost(hostID); err != nil {
		return err
	}
	s.statusMu.Lock()
	delete(s.statuses, hostID)
	s.statusMu.Unlock()
	return nil
}

func (s *Service) TestConnection(ctx context.Context, cmd domain.TestHostConnectionCommand) domain.HostConnectionTestResult {
	sshCfg := normalizeSSHConfig(cmd.SSH)
	dialCfg, err := s.buildDialConfigForTest(cmd, sshCfg)
	if err != nil {
		res := domain.HostConnectionTestResult{OK: false, Error: err.Error()}
		if errors.Is(err, vault.ErrVaultLocked) || errors.Is(err, vault.ErrVaultNotInitialized) {
			res.VaultLocked = true
		}
		return res
	}

	conn, err := sshclient.Dial(ctx, strings.TrimSpace(cmd.HostID), dialCfg)
	if err != nil {
		return mapDialErrorToTestResult(err)
	}
	defer conn.Close()

	return domain.HostConnectionTestResult{
		OK:          true,
		Fingerprint: conn.Fingerprint,
		KeyType:     conn.KeyType,
		RemoteOS:    conn.RemoteOS,
		RemoteHome:  conn.HomeDir,
		LatencyMs:   conn.LatencyMs,
	}
}

func (s *Service) TrustHostKey(hostID, fingerprint string) error {
	hostID = strings.TrimSpace(hostID)
	fingerprint = strings.TrimSpace(fingerprint)
	if hostID == "" || fingerprint == "" {
		return fmt.Errorf("%w: hostId and fingerprint are required", domain.ErrInvalidHostConfig)
	}
	if _, err := s.store.GetHost(hostID); err != nil {
		return err
	}
	if err := s.store.UpdateLocalOverride(hostID, func(o *domain.LocalHostOverride) {
		o.HostKeyFingerprint = fingerprint
	}); err != nil {
		return err
	}
	s.setRuntimeStatus(hostID, domain.StateDisconnected, 0, "", "")
	return nil
}

func (s *Service) Connect(ctx context.Context, hostID string) (*domain.RemoteHostSummary, error) {
	rfs, host, err := s.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	// Load remote managed_state.json and refresh local cache.
	if st, stErr := remotestate.Load(ctx, rfs); stErr == nil {
		_ = s.store.SaveCache(host.ID, st)
	}
	overrides, _ := s.store.LoadLocalOverrides()
	summary := s.buildSummary(*host, overrides.Hosts[host.ID], s.currentSkillHashes())
	return &summary, nil
}

func (s *Service) Disconnect(hostID string) error {
	s.pool.Disconnect(hostID)
	s.setRuntimeStatus(hostID, domain.StateDisconnected, 0, "", "")
	return nil
}

func (s *Service) RefreshHostState(ctx context.Context, hostID string) (*domain.RemoteHostSummary, error) {
	rfs, host, err := s.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	st, err := remotestate.Load(ctx, rfs)
	if err != nil {
		return nil, err
	}
	_ = s.store.SaveCache(host.ID, st)
	overrides, _ := s.store.LoadLocalOverrides()
	summary := s.buildSummary(*host, overrides.Hosts[host.ID], s.currentSkillHashes())
	return &summary, nil
}

func (s *Service) ProbeAgents(ctx context.Context, hostID string) ([]domain.DiscoveredRemoteAgent, error) {
	rfs, host, err := s.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	return probe.ProbeAgents(ctx, rfs, host.Agents), nil
}

func (s *Service) SaveHostAgents(_ context.Context, hostID string, agents []domain.RemoteAgentProfile) (*domain.RemoteHostSummary, error) {
	host, err := s.store.GetHost(hostID)
	if err != nil {
		return nil, err
	}
	host.Agents = normalizeRemoteAgents(agents)
	host.UpdatedAt = time.Now().UTC()
	if err := s.store.SaveHost(*host); err != nil {
		return nil, err
	}
	overrides, _ := s.store.LoadLocalOverrides()
	summary := s.buildSummary(*host, overrides.Hosts[host.ID], s.currentSkillHashes())
	return &summary, nil
}

func (s *Service) GetPersonaRoots(hostID string) (domain.PersonaPlatformRoots, error) {
	host, err := s.store.GetHost(hostID)
	if err != nil {
		return domain.PersonaPlatformRoots{}, err
	}
	roots := host.PersonaRoots
	defaults := domain.DefaultRemotePersonaRoots(host.RemoteOS, host.RemoteHome)
	if strings.TrimSpace(roots.Orca) == "" {
		roots.Orca = defaults.Orca
	}
	if strings.TrimSpace(roots.OpenClaw) == "" {
		roots.OpenClaw = defaults.OpenClaw
	}
	if strings.TrimSpace(roots.Hermes) == "" {
		roots.Hermes = defaults.Hermes
	}
	return roots, nil
}

func (s *Service) SavePersonaRoots(hostID string, roots domain.PersonaPlatformRoots) (domain.PersonaPlatformRoots, error) {
	host, err := s.store.GetHost(hostID)
	if err != nil {
		return domain.PersonaPlatformRoots{}, err
	}
	defaults := domain.DefaultRemotePersonaRoots(host.RemoteOS, host.RemoteHome)
	host.PersonaRoots = domain.PersonaPlatformRoots{
		Orca:     nonEmptyOr(strings.TrimSpace(roots.Orca), defaults.Orca),
		OpenClaw: nonEmptyOr(strings.TrimSpace(roots.OpenClaw), defaults.OpenClaw),
		Hermes:   nonEmptyOr(strings.TrimSpace(roots.Hermes), defaults.Hermes),
	}
	host.UpdatedAt = time.Now().UTC()
	if err := s.store.SaveHost(*host); err != nil {
		return domain.PersonaPlatformRoots{}, err
	}
	return host.PersonaRoots, nil
}

func (s *Service) UpsertPersonaBinding(hostID string, binding domain.RemotePersonaBinding) error {
	host, err := s.store.GetHost(hostID)
	if err != nil {
		return err
	}
	binding.PersonaID = strings.TrimSpace(binding.PersonaID)
	binding.RemotePath = strings.TrimSpace(binding.RemotePath)
	if binding.PersonaID == "" || binding.RemotePath == "" {
		return fmt.Errorf("%w: personaId and remotePath are required", domain.ErrInvalidHostConfig)
	}
	replaced := false
	for i := range host.PersonaBindings {
		if host.PersonaBindings[i].PersonaID == binding.PersonaID {
			host.PersonaBindings[i] = binding
			replaced = true
			break
		}
	}
	if !replaced {
		host.PersonaBindings = append(host.PersonaBindings, binding)
	}
	host.UpdatedAt = time.Now().UTC()
	return s.store.SaveHost(*host)
}

func (s *Service) RemovePersonaBinding(hostID, personaID string) error {
	host, err := s.store.GetHost(hostID)
	if err != nil {
		return err
	}
	next := make([]domain.RemotePersonaBinding, 0, len(host.PersonaBindings))
	for _, b := range host.PersonaBindings {
		if b.PersonaID == personaID {
			continue
		}
		next = append(next, b)
	}
	host.PersonaBindings = next
	host.UpdatedAt = time.Now().UTC()
	return s.store.SaveHost(*host)
}

func (s *Service) ListAllPersonaBindings() (map[string][]HostPersonaBinding, error) {
	hosts, err := s.store.ListHosts()
	if err != nil {
		return nil, err
	}
	out := map[string][]HostPersonaBinding{}
	for _, h := range hosts {
		for _, b := range h.PersonaBindings {
			out[b.PersonaID] = append(out[b.PersonaID], HostPersonaBinding{
				HostID:   h.ID,
				HostName: h.Name,
				HostOS:   h.RemoteOS,
				Binding:  b,
			})
		}
	}
	return out, nil
}

// OpenHostFS returns a connected hostfs.FS for hostID, dialing on demand if needed.
func (s *Service) OpenHostFS(ctx context.Context, hostID string) (hostfs.FS, *domain.RemoteHost, error) {
	host, err := s.store.GetHost(hostID)
	if err != nil {
		return nil, nil, err
	}
	if conn := s.pool.Get(host.ID); conn != nil {
		s.setRuntimeStatus(host.ID, domain.StateConnected, conn.LatencyMs, "", "")
		return sshclient.NewSSHFS(conn), host, nil
	}

	s.setRuntimeStatus(host.ID, domain.StateConnecting, 0, "", "")
	dialCfg, err := s.buildDialConfigForHost(*host)
	if err != nil {
		state := domain.StateAuthFailed
		if errors.Is(err, vault.ErrVaultLocked) || errors.Is(err, vault.ErrVaultNotInitialized) {
			state = domain.StateVaultLocked
		}
		s.setRuntimeStatus(host.ID, state, 0, err.Error(), "")
		return nil, nil, err
	}

	conn, err := s.pool.Connect(ctx, host.ID, dialCfg)
	if err != nil {
		state, fp := classifyDialError(err)
		s.setRuntimeStatus(host.ID, state, 0, err.Error(), fp)
		return nil, nil, err
	}

	// Persist discovered remote OS / HomeDir / PersonaRoots defaults when newly detected.
	changed := false
	if conn.RemoteOS != "" && host.RemoteOS != conn.RemoteOS {
		host.RemoteOS = conn.RemoteOS
		changed = true
	}
	if conn.HomeDir != "" && host.RemoteHome != conn.HomeDir {
		host.RemoteHome = conn.HomeDir
		changed = true
	}
	if host.PersonaRoots.Orca == "" && host.PersonaRoots.OpenClaw == "" && host.PersonaRoots.Hermes == "" && host.RemoteHome != "" {
		host.PersonaRoots = domain.DefaultRemotePersonaRoots(host.RemoteOS, host.RemoteHome)
		changed = true
	}
	if changed {
		host.UpdatedAt = time.Now().UTC()
		_ = s.store.SaveHost(*host)
	}

	_ = s.store.UpdateLocalOverride(host.ID, func(o *domain.LocalHostOverride) {
		o.LastConnectedAt = time.Now().UTC()
		o.LastLatencyMs = conn.LatencyMs
		if o.HostKeyFingerprint == "" && conn.Fingerprint != "" {
			o.HostKeyFingerprint = conn.Fingerprint
		}
	})

	s.setRuntimeStatus(host.ID, domain.StateConnected, conn.LatencyMs, "", "")
	rfs := sshclient.NewSSHFS(conn)
	// Refresh local read-through cache from remote managed_state.json on fresh connect.
	if st, stErr := remotestate.Load(ctx, rfs); stErr == nil {
		_ = s.store.SaveCache(host.ID, st)
	}
	return rfs, host, nil
}

// OpenHostFSIfConnected returns the cached hostfs.FS only if already connected
// (non-blocking; never dials or probes dead sockets).
func (s *Service) OpenHostFSIfConnected(hostID string) (hostfs.FS, *domain.RemoteHost, bool) {
	conn := s.pool.Peek(hostID)
	if conn == nil {
		return nil, nil, false
	}
	host, err := s.store.GetHost(hostID)
	if err != nil {
		return nil, nil, false
	}
	return sshclient.NewSSHFS(conn), host, true
}

func (s *Service) RuntimeState(hostID string) domain.ConnectionState {
	if s.pool.Peek(hostID) != nil {
		return domain.StateConnected
	}
	s.statusMu.RLock()
	st, ok := s.statuses[hostID]
	s.statusMu.RUnlock()
	if ok && st.State != domain.StateConnected {
		return st.State
	}
	return domain.StateDisconnected
}

func (s *Service) ResolveTarget(rawKey string) (*domain.RemoteHost, *domain.RemoteAgentProfile, error) {
	ref := targetkey.Parse(rawKey)
	if ref.IsLocal() {
		return nil, nil, fmt.Errorf("%w: target %q is local", domain.ErrHostNotFound, rawKey)
	}
	host, err := s.store.GetHost(ref.HostID)
	if err != nil {
		return nil, nil, err
	}
	for i := range host.Agents {
		if strings.EqualFold(host.Agents[i].Name, ref.AgentName) {
			cp := host.Agents[i]
			return host, &cp, nil
		}
	}
	return host, nil, fmt.Errorf("%w: %s on %s", domain.ErrAgentNotFoundOnHost, ref.AgentName, host.Name)
}

func (s *Service) LoadManagedState(ctx context.Context, hostID string) (*domain.RemoteManagedState, error) {
	rfs, _, err := s.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	st, err := remotestate.Load(ctx, rfs)
	if err != nil {
		return nil, err
	}
	_ = s.store.SaveCache(hostID, st)
	return st, nil
}

func (s *Service) UpdateManagedState(ctx context.Context, hostID string, mutate func(st *domain.RemoteManagedState) error) (*domain.RemoteManagedState, error) {
	unlock := s.lockHost(hostID)
	defer unlock()

	rfs, _, err := s.OpenHostFS(ctx, hostID)
	if err != nil {
		return nil, err
	}
	saved, err := remotestate.Update(ctx, rfs, mutate)
	if err != nil {
		return nil, err
	}
	_ = s.store.SaveCache(hostID, saved)
	return saved, nil
}

func (s *Service) CachedManagedState(hostID string) (*domain.RemoteManagedState, time.Time) {
	snap, err := s.store.LoadCache(hostID)
	if err != nil || snap == nil || snap.State == nil {
		return domain.NewEmptyManagedState(), time.Time{}
	}
	return snap.State, snap.CachedAt
}

func (s *Service) EmitOpProgress(payload eventbus.RemoteOpProgressPayload) {
	if s.hub != nil {
		s.hub.Publish(eventbus.Event{
			Type:    eventbus.EventRemoteOpProgress,
			Payload: payload,
		})
	}
}

func (s *Service) EmitOpCompleted(payload eventbus.RemoteOpCompletedPayload) {
	if s.hub != nil {
		s.hub.Publish(eventbus.Event{
			Type:    eventbus.EventRemoteOpCompleted,
			Payload: payload,
		})
	}
}

// --- Internal Helpers ---

func (s *Service) applySecretUpdate(hostID string, upd domain.SecretUpdate) error {
	if upd.Clear {
		return s.store.SaveSecret(hostID, domain.HostSecret{}, true)
	}
	if upd.Password == "" && upd.PrivateKeyPEM == "" && upd.Passphrase == "" {
		return nil
	}
	existing, _, err := s.store.LoadSecret(hostID)
	if err != nil && !errors.Is(err, vault.ErrVaultNotInitialized) {
		return err
	}
	if upd.Password != "" {
		existing.Password = upd.Password
	}
	if upd.PrivateKeyPEM != "" {
		existing.PrivateKeyPEM = upd.PrivateKeyPEM
	}
	if upd.Passphrase != "" {
		existing.Passphrase = upd.Passphrase
	}
	return s.store.SaveSecret(hostID, existing, false)
}

func (s *Service) buildDialConfigForHost(host domain.RemoteHost) (sshclient.DialConfig, error) {
	overrides, _ := s.store.LoadLocalOverrides()
	ov := overrides.Hosts[host.ID]

	cfg := sshclient.DialConfig{
		Host:               host.SSH.Host,
		Port:               host.SSH.Port,
		User:               host.SSH.User,
		AuthMethod:         string(host.SSH.AuthMethod),
		SSHConfigAlias:     host.SSH.SSHConfigAlias,
		ProxyJump:          host.SSH.ProxyJump,
		ConnectTimeoutSec:  host.SSH.ConnectTimeoutSec,
		LocalKeyPath:       ov.LocalKeyPath,
		TrustedFingerprint: ov.HostKeyFingerprint,
		KnownHostsPath:     s.knownHostsPath,
	}

	if host.SSH.AuthMethod == domain.AuthVaultKey || host.SSH.AuthMethod == domain.AuthVaultPassword ||
		(host.SSH.AuthMethod == domain.AuthLocalKeyFile && s.vault != nil && s.vault.Status().Unlocked) {
		sec, _, err := s.store.LoadSecret(host.ID)
		if err != nil {
			if host.SSH.AuthMethod == domain.AuthVaultKey || host.SSH.AuthMethod == domain.AuthVaultPassword {
				return sshclient.DialConfig{}, err
			}
		} else {
			cfg.Password = sec.Password
			cfg.PrivateKeyPEM = sec.PrivateKeyPEM
			cfg.Passphrase = sec.Passphrase
		}
	}
	return cfg, nil
}

func (s *Service) buildDialConfigForTest(cmd domain.TestHostConnectionCommand, sshCfg domain.SSHConfig) (sshclient.DialConfig, error) {
	cfg := sshclient.DialConfig{
		Host:               sshCfg.Host,
		Port:               sshCfg.Port,
		User:               sshCfg.User,
		AuthMethod:         string(sshCfg.AuthMethod),
		SSHConfigAlias:     sshCfg.SSHConfigAlias,
		ProxyJump:          sshCfg.ProxyJump,
		ConnectTimeoutSec:  sshCfg.ConnectTimeoutSec,
		LocalKeyPath:       strings.TrimSpace(cmd.LocalKeyPath),
		TrustedFingerprint: strings.TrimSpace(cmd.TrustedFingerprint),
		KnownHostsPath:     s.knownHostsPath,
	}

	hostID := strings.TrimSpace(cmd.HostID)
	if hostID != "" {
		overrides, _ := s.store.LoadLocalOverrides()
		ov := overrides.Hosts[hostID]
		if cfg.LocalKeyPath == "" {
			cfg.LocalKeyPath = ov.LocalKeyPath
		}
		if cfg.TrustedFingerprint == "" {
			cfg.TrustedFingerprint = ov.HostKeyFingerprint
		}
		if sshCfg.AuthMethod == domain.AuthVaultKey || sshCfg.AuthMethod == domain.AuthVaultPassword {
			if cmd.SecretUpdate == nil || (cmd.SecretUpdate.Password == "" && cmd.SecretUpdate.PrivateKeyPEM == "") {
				sec, _, err := s.store.LoadSecret(hostID)
				if err != nil {
					return sshclient.DialConfig{}, err
				}
				cfg.Password = sec.Password
				cfg.PrivateKeyPEM = sec.PrivateKeyPEM
				cfg.Passphrase = sec.Passphrase
			}
		}
	}
	if cmd.SecretUpdate != nil {
		if cmd.SecretUpdate.Password != "" {
			cfg.Password = cmd.SecretUpdate.Password
		}
		if cmd.SecretUpdate.PrivateKeyPEM != "" {
			cfg.PrivateKeyPEM = cmd.SecretUpdate.PrivateKeyPEM
		}
		if cmd.SecretUpdate.Passphrase != "" {
			cfg.Passphrase = cmd.SecretUpdate.Passphrase
		}
	}
	return cfg, nil
}

func (s *Service) setRuntimeStatus(hostID string, state domain.ConnectionState, latencyMs int64, errMsg, pendingFP string) {
	now := time.Now().UTC()
	s.statusMu.Lock()
	s.statuses[hostID] = hostRuntimeStatus{
		State:              state,
		LatencyMs:          latencyMs,
		LastError:          errMsg,
		PendingFingerprint: pendingFP,
		UpdatedAt:          now,
	}
	s.statusMu.Unlock()

	if s.hub != nil {
		s.hub.Publish(eventbus.Event{
			Type: eventbus.EventRemoteHostStatusChanged,
			Payload: eventbus.RemoteHostStatusChangedPayload{
				HostID:      hostID,
				State:       string(state),
				LatencyMs:   latencyMs,
				Error:       errMsg,
				Fingerprint: pendingFP,
				UpdatedAt:   now.Format(time.RFC3339),
			},
		})
	}
}

func (s *Service) buildSummary(h domain.RemoteHost, ov domain.LocalHostOverride, skillHashes map[string]string) domain.RemoteHostSummary {
	state := domain.StateDisconnected
	var latency int64 = ov.LastLatencyMs
	var lastErr, pendingFP string

	if conn := s.pool.Peek(h.ID); conn != nil {
		state = domain.StateConnected
		latency = conn.LatencyMs
	} else {
		s.statusMu.RLock()
		if st, ok := s.statuses[h.ID]; ok {
			if st.State != domain.StateConnected {
				state = st.State
			}
			if st.LatencyMs > 0 {
				latency = st.LatencyMs
			}
			lastErr = st.LastError
			pendingFP = st.PendingFingerprint
		}
		s.statusMu.RUnlock()
	}

	if state == domain.StateDisconnected && (h.SSH.AuthMethod == domain.AuthVaultKey || h.SSH.AuthMethod == domain.AuthVaultPassword) {
		if s.vault != nil && !s.vault.Status().Unlocked {
			state = domain.StateVaultLocked
		}
	}

	enabledAgents := 0
	for _, a := range h.Agents {
		if a.Enabled {
			enabledAgents++
		}
	}

	cachedState, cachedAt := s.CachedManagedState(h.ID)
	outdated := countOutdatedSkills(cachedState, skillHashes)

	tags := h.Tags
	if tags == nil {
		tags = []string{}
	}

	summary := domain.RemoteHostSummary{
		ID:                  h.ID,
		Name:                h.Name,
		Tags:                tags,
		Enabled:             h.Enabled,
		Hidden:              ov.Hidden,
		EndpointLabel:       formatEndpointLabel(h.SSH),
		AuthMethod:          h.SSH.AuthMethod,
		RemoteOS:            nonEmptyOr(h.RemoteOS, "unknown"),
		RemoteHome:          h.RemoteHome,
		AutoSyncOnline:      h.AutoSyncOnline,
		State:               state,
		LatencyMs:           latency,
		LastError:           lastErr,
		PendingFingerprint:  pendingFP,
		HostKeyFingerprint:  ov.HostKeyFingerprint,
		AgentCount:          len(h.Agents),
		EnabledAgentCount:   enabledAgents,
		PersonaBindingCount: len(h.PersonaBindings),
		OutdatedSkillCount:  outdated,
	}
	if !ov.LastConnectedAt.IsZero() {
		summary.LastConnectedAt = ov.LastConnectedAt.Format(time.RFC3339)
	}
	if !cachedAt.IsZero() {
		summary.LastSyncedStateAt = cachedAt.Format(time.RFC3339)
	}
	return summary
}

func (s *Service) currentSkillHashes() map[string]string {
	if s.skillHashProvider == nil {
		return nil
	}
	return s.skillHashProvider()
}

func countOutdatedSkills(st *domain.RemoteManagedState, skillHashes map[string]string) int {
	if st == nil || len(skillHashes) == 0 {
		return 0
	}
	outdated := 0
	for skillID, byAgent := range st.SkillInstalls {
		currentHash, ok := skillHashes[skillID]
		if !ok || currentHash == "" {
			continue
		}
		for _, rec := range byAgent {
			if rec.ContentHash != "" && rec.ContentHash != currentHash {
				outdated++
				break
			}
		}
	}
	return outdated
}

func classifyDialError(err error) (domain.ConnectionState, string) {
	if err == nil {
		return domain.StateConnected, ""
	}
	var untrusted *sshclient.HostKeyUntrustedError
	if errors.As(err, &untrusted) {
		return domain.StateHostKeyCheck, untrusted.Fingerprint
	}
	var mismatch *sshclient.HostKeyMismatchError
	if errors.As(err, &mismatch) {
		return domain.StateHostKeyCheck, mismatch.Actual
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "unable to authenticate") || strings.Contains(lower, "permission denied") || strings.Contains(lower, "passphrase") {
		return domain.StateAuthFailed, ""
	}
	return domain.StateUnreachable, ""
}

func mapDialErrorToTestResult(err error) domain.HostConnectionTestResult {
	var untrusted *sshclient.HostKeyUntrustedError
	if errors.As(err, &untrusted) {
		return domain.HostConnectionTestResult{
			OK:                false,
			NeedsHostKeyTrust: true,
			Fingerprint:       untrusted.Fingerprint,
			KeyType:           untrusted.KeyType,
			Error:             untrusted.Error(),
		}
	}
	var mismatch *sshclient.HostKeyMismatchError
	if errors.As(err, &mismatch) {
		return domain.HostConnectionTestResult{
			OK:                  false,
			HostKeyMismatch:     true,
			Fingerprint:         mismatch.Actual,
			ExpectedFingerprint: mismatch.Expected,
			KeyType:             mismatch.KeyType,
			Error:               mismatch.Error(),
		}
	}
	return domain.HostConnectionTestResult{
		OK:    false,
		Error: err.Error(),
	}
}

func normalizeSSHConfig(in domain.SSHConfig) domain.SSHConfig {
	out := domain.SSHConfig{
		Host:              strings.TrimSpace(in.Host),
		Port:              in.Port,
		User:              strings.TrimSpace(in.User),
		AuthMethod:        domain.NormalizeAuthMethod(string(in.AuthMethod)),
		SSHConfigAlias:    strings.TrimSpace(in.SSHConfigAlias),
		ProxyJump:         strings.TrimSpace(in.ProxyJump),
		ConnectTimeoutSec: in.ConnectTimeoutSec,
	}
	if out.Port <= 0 {
		out.Port = sshclient.DefaultSSHPort
	}
	if out.ConnectTimeoutSec <= 0 {
		out.ConnectTimeoutSec = sshclient.DefaultTimeoutSec
	}
	return out
}

func normalizeTags(tags []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	return out
}

func normalizeRemoteAgents(agents []domain.RemoteAgentProfile) []domain.RemoteAgentProfile {
	seen := map[string]struct{}{}
	out := make([]domain.RemoteAgentProfile, 0, len(agents))
	for _, a := range agents {
		name := strings.TrimSpace(a.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		kind := strings.TrimSpace(a.Kind)
		if kind == "" {
			if a.Custom {
				kind = "custom"
			} else {
				kind = name
			}
		}
		var scanDirs []string
		for _, d := range a.ScanDirs {
			if d = strings.TrimSpace(d); d != "" {
				scanDirs = append(scanDirs, d)
			}
		}
		pushDir := strings.TrimSpace(a.PushDir)
		if len(scanDirs) == 0 && pushDir != "" {
			scanDirs = []string{pushDir}
		}
		out = append(out, domain.RemoteAgentProfile{
			Name:          name,
			Kind:          kind,
			ScanDirs:      scanDirs,
			PushDir:       pushDir,
			MemoryPath:    strings.TrimSpace(a.MemoryPath),
			RulesDir:      strings.TrimSpace(a.RulesDir),
			AgentsDir:       strings.TrimSpace(a.AgentsDir),
			MCPConfigPath:   strings.TrimSpace(a.MCPConfigPath),
			HooksConfigPath: strings.TrimSpace(a.HooksConfigPath),
			Enabled:         a.Enabled,
			Custom:        a.Custom,
		})
	}
	return out
}

func formatEndpointLabel(cfg domain.SSHConfig) string {
	if cfg.AuthMethod == domain.AuthSSHConfig && cfg.SSHConfigAlias != "" {
		return "ssh://" + cfg.SSHConfigAlias
	}
	hostPort := cfg.Host
	if cfg.Port > 0 && cfg.Port != 22 {
		hostPort = net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	}
	if cfg.User != "" {
		return cfg.User + "@" + hostPort
	}
	return hostPort
}

func generateHostID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "h_" + hex.EncodeToString(b)
}

func nonEmptyOr(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}
