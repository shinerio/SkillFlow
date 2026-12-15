package app

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/shinerio/skillflow/core/mcpcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/mcpcatalog/app/port/repository"
	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
)

type AgentTarget struct {
	Name          string `json:"name"`
	MCPConfigPath string `json:"mcpConfigPath"`
	Enabled       bool   `json:"enabled"`
	Custom        bool   `json:"custom"`
}

type KeyValueEntry struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
}

type KeyMetaSummary struct {
	Key          string `json:"key"`
	Secret       bool   `json:"secret"`
	Configured   bool   `json:"configured"`
	ValuePreview string `json:"valuePreview,omitempty"`
}

type ServerSummary struct {
	Name              string                     `json:"name"`
	Description       string                     `json:"description,omitempty"`
	Enabled           bool                       `json:"enabled"`
	Transport         string                     `json:"transport"`
	Command           string                     `json:"command,omitempty"`
	Args              []string                   `json:"args,omitempty"`
	EnvKeys           []KeyMetaSummary           `json:"envKeys,omitempty"`
	URL               string                     `json:"url,omitempty"`
	HeaderKeys        []KeyMetaSummary           `json:"headerKeys,omitempty"`
	ReadyToPush       bool                       `json:"readyToPush"`
	MissingSecrets    []domain.MissingSecretItem `json:"missingSecrets,omitempty"`
	PushedAgents      []string                   `json:"pushedAgents,omitempty"`
	ManagedAgents     []string                   `json:"managedAgents,omitempty"`
	CreatedAt         string                     `json:"createdAt"`
	UpdatedAt         string                     `json:"updatedAt"`
}

type ServerDetail struct {
	OriginalName  string          `json:"originalName"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Enabled       bool            `json:"enabled"`
	Transport     string          `json:"transport"`
	Command       string          `json:"command"`
	Args          []string        `json:"args"`
	EnvEntries    []KeyValueEntry `json:"envEntries"`
	URL           string          `json:"url"`
	HeaderEntries []KeyValueEntry `json:"headerEntries"`
}

type SaveServerCommand struct {
	OriginalName   string          `json:"originalName"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	Enabled        bool            `json:"enabled"`
	Transport      string          `json:"transport"`
	Command        string          `json:"command"`
	Args           []string        `json:"args"`
	EnvEntries     []KeyValueEntry `json:"envEntries"`
	URL            string          `json:"url"`
	HeaderEntries  []KeyValueEntry `json:"headerEntries"`
	AllowOverwrite bool            `json:"allowOverwrite"`
}

type ParsedSnippetCandidate struct {
	Detail            ServerDetail `json:"detail"`
	ExistingInLibrary bool         `json:"existingInLibrary"`
}

type TargetStatusView struct {
	AgentName     string `json:"agentName"`
	DisplayName   string `json:"displayName,omitempty"`
	AgentKind     string `json:"agentKind,omitempty"`
	HostID        string `json:"hostId,omitempty"`
	HostName      string `json:"hostName,omitempty"`
	IsLocal       bool   `json:"isLocal"`
	HostState     string `json:"hostState,omitempty"`
	MCPConfigPath string `json:"mcpConfigPath"`
	Custom        bool   `json:"custom"`
	Mode          string `json:"mode"`
	AutoPush      bool   `json:"autoPush"`
	Status        string `json:"status"`
	ManagedCount  int    `json:"managedCount"`
	LastPushedAt  string `json:"lastPushedAt,omitempty"`
}

type PushCommand struct {
	ServerNames    []string            `json:"serverNames"`
	AgentNames     []string            `json:"agentNames"`
	Mode           string              `json:"mode"`
	ForceConflicts map[string][]string `json:"forceConflicts,omitempty"` // agentName -> serverNames approved to overwrite
	ForceAll       bool                `json:"forceAll,omitempty"`
}

type PushPreview struct {
	Conflicts []domain.PushConflict `json:"conflicts,omitempty"`
	Warnings  []string              `json:"warnings,omitempty"`
}

type PushAgentResult struct {
	AgentName string   `json:"agentName"`
	Success   bool     `json:"success"`
	Conflicts []string `json:"conflicts,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	Error     string   `json:"error,omitempty"`
}

type ObservedKeyInfo struct {
	Key          string `json:"key"`
	LikelySecret bool   `json:"likelySecret"`
	HasValue     bool   `json:"hasValue"`
}

type AgentMCPServerView struct {
	Name       string            `json:"name"`
	Transport  string            `json:"transport"`
	Command    string            `json:"command,omitempty"`
	Args       []string          `json:"args,omitempty"`
	URL        string            `json:"url,omitempty"`
	Enabled    bool              `json:"enabled"`
	EnvKeys    []ObservedKeyInfo `json:"envKeys,omitempty"`
	HeaderKeys []ObservedKeyInfo `json:"headerKeys,omitempty"`
	Managed    bool              `json:"managed"`
	InLibrary  bool              `json:"inLibrary"`
}

type AgentMCPPreview struct {
	AgentName     string                `json:"agentName"`
	MCPConfigPath string                `json:"mcpConfigPath"`
	FileExists    bool                  `json:"fileExists"`
	Servers       []*AgentMCPServerView `json:"servers"`
	ParseError    string                `json:"parseError,omitempty"`
}

type ScannedAgentServer struct {
	AgentName         string            `json:"agentName"`
	Name              string            `json:"name"`
	Transport         string            `json:"transport"`
	Command           string            `json:"command,omitempty"`
	Args              []string          `json:"args,omitempty"`
	URL               string            `json:"url,omitempty"`
	EnvKeys           []ObservedKeyInfo `json:"envKeys,omitempty"`
	HeaderKeys        []ObservedKeyInfo `json:"headerKeys,omitempty"`
	Managed           bool              `json:"managed"`
	ExistingInLibrary bool              `json:"existingInLibrary"`
}

type ImportFromAgentItem struct {
	AgentName        string   `json:"agentName"`
	ServerName       string   `json:"serverName"`
	TargetName       string   `json:"targetName,omitempty"`
	SecretEnvKeys    []string `json:"secretEnvKeys,omitempty"`
	SecretHeaderKeys []string `json:"secretHeaderKeys,omitempty"`
	AdoptAsManaged   bool     `json:"adoptAsManaged"`
}

type ImportFromAgentCommand struct {
	Items     []ImportFromAgentItem `json:"items"`
	Overwrite bool                  `json:"overwrite"`
}

type ImportResult struct {
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	Names    []string `json:"names,omitempty"`
}

type Service struct {
	repo      repository.ServerRepository
	adapters  gateway.AdapterRegistry
	backupDir string
	nowFn     func() time.Time
}

func NewService(repo repository.ServerRepository, adapters gateway.AdapterRegistry, backupDir string) *Service {
	return &Service{
		repo:      repo,
		adapters:  adapters,
		backupDir: backupDir,
		nowFn:     func() time.Time { return time.Now().UTC() },
	}
}

func FilterValidTargets(targets []AgentTarget) []AgentTarget {
	out := make([]AgentTarget, 0, len(targets))
	for _, t := range targets {
		if !t.Enabled || strings.TrimSpace(t.MCPConfigPath) == "" {
			continue
		}
		t.Name = strings.TrimSpace(t.Name)
		t.MCPConfigPath = strings.TrimSpace(t.MCPConfigPath)
		out = append(out, t)
	}
	return out
}

func (s *Service) ListServers(targets []AgentTarget) ([]*ServerSummary, error) {
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}

	validTargets := FilterValidTargets(targets)
	diskPresence := make(map[string][]string)
	managedPresence := make(map[string][]string)

	for _, target := range validTargets {
		adapter := s.adapters.ForAgent(target.Name, target.Custom)
		if obs, readErr := adapter.ReadServers(target.MCPConfigPath); readErr == nil {
			for _, item := range obs {
				diskPresence[item.Name] = append(diskPresence[item.Name], target.Name)
			}
		}
		if st, ok := local.PushState[target.Name]; ok {
			for _, mName := range st.ManagedServers {
				managedPresence[mName] = append(managedPresence[mName], target.Name)
			}
		}
	}

	summaries := make([]*ServerSummary, 0, len(servers))
	for _, srv := range servers {
		sec := local.Secrets[srv.Name]
		summaries = append(summaries, buildServerSummary(srv, sec, diskPresence[srv.Name], managedPresence[srv.Name]))
	}
	return summaries, nil
}

func (s *Service) GetServerDetail(name string) (*ServerDetail, error) {
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(name)
	for _, srv := range servers {
		if srv.Name == trimmed {
			detail := buildServerDetail(srv, local.Secrets[srv.Name])
			return &detail, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", domain.ErrServerNotFound, trimmed)
}

func (s *Service) SaveServer(cmd SaveServerCommand) (*ServerSummary, error) {
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}

	srv, sec, err := buildServerAndSecretsFromCommand(cmd)
	if err != nil {
		return nil, err
	}

	origName := strings.TrimSpace(cmd.OriginalName)
	now := s.nowFn()

	byName := make(map[string]int, len(servers))
	for idx, existing := range servers {
		byName[existing.Name] = idx
	}

	if origName == "" {
		// Create new (or overwrite when explicitly allowed, e.g. batch JSON import)
		if existingIdx, exists := byName[srv.Name]; exists {
			if !cmd.AllowOverwrite {
				return nil, fmt.Errorf("%w: %s", domain.ErrServerAlreadyExists, srv.Name)
			}
			srv.CreatedAt = servers[existingIdx].CreatedAt
			srv.UpdatedAt = now
			servers[existingIdx] = srv
		} else {
			srv.CreatedAt = now
			srv.UpdatedAt = now
			servers = append(servers, srv)
		}
	} else {
		origIdx, origExists := byName[origName]
		if !origExists {
			return nil, fmt.Errorf("%w: %s", domain.ErrServerNotFound, origName)
		}
		if srv.Name != origName {
			if _, conflict := byName[srv.Name]; conflict && !cmd.AllowOverwrite {
				return nil, fmt.Errorf("%w: %s", domain.ErrServerAlreadyExists, srv.Name)
			}
			delete(local.Secrets, origName)
			if conflictIdx, conflict := byName[srv.Name]; conflict && cmd.AllowOverwrite {
				srv.CreatedAt = servers[origIdx].CreatedAt
				srv.UpdatedAt = now
				servers[conflictIdx] = srv
				servers = append(servers[:origIdx], servers[origIdx+1:]...)
			} else {
				srv.CreatedAt = servers[origIdx].CreatedAt
				srv.UpdatedAt = now
				servers[origIdx] = srv
			}
		} else {
			srv.CreatedAt = servers[origIdx].CreatedAt
			srv.UpdatedAt = now
			servers[origIdx] = srv
		}
	}

	if sec.IsEmpty() {
		delete(local.Secrets, srv.Name)
	} else {
		local.Secrets[srv.Name] = sec
	}

	if err := s.repo.SaveServers(servers); err != nil {
		return nil, err
	}
	if err := s.repo.SaveLocalData(local); err != nil {
		return nil, err
	}
	return buildServerSummary(srv, sec, nil, nil), nil
}

func (s *Service) DeleteServer(name string, removeFromAgents bool, targets []AgentTarget) error {
	trimmed := strings.TrimSpace(name)
	servers, err := s.repo.ListServers()
	if err != nil {
		return err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return err
	}

	found := false
	nextServers := make([]*domain.MCPServer, 0, len(servers))
	for _, srv := range servers {
		if srv.Name == trimmed {
			found = true
			continue
		}
		nextServers = append(nextServers, srv)
	}
	if !found {
		return fmt.Errorf("%w: %s", domain.ErrServerNotFound, trimmed)
	}

	delete(local.Secrets, trimmed)

	if removeFromAgents {
		for _, target := range FilterValidTargets(targets) {
			st := local.PushState[target.Name]
			adapter := s.adapters.ForAgent(target.Name, target.Custom)
			_, _ = adapter.RemoveServer(target.MCPConfigPath, s.backupDir, target.Name, trimmed)
			if containsStr(st.ManagedServers, trimmed) {
				st.ManagedServers = removeStr(st.ManagedServers, trimmed)
				local.PushState[target.Name] = st
			}
		}
	}

	if err := s.repo.SaveServers(nextServers); err != nil {
		return err
	}
	return s.repo.SaveLocalData(local)
}

func (s *Service) SetServerEnabled(name string, enabled bool) (*ServerSummary, error) {
	trimmed := strings.TrimSpace(name)
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}
	var updated *domain.MCPServer
	for _, srv := range servers {
		if srv.Name == trimmed {
			srv.Enabled = enabled
			srv.UpdatedAt = s.nowFn()
			updated = srv
			break
		}
	}
	if updated == nil {
		return nil, fmt.Errorf("%w: %s", domain.ErrServerNotFound, trimmed)
	}
	if err := s.repo.SaveServers(servers); err != nil {
		return nil, err
	}
	return buildServerSummary(updated, local.Secrets[updated.Name], nil, nil), nil
}

// ImportParsedCandidates saves parsed MCP server candidates into the library
// only (never pushing to any agent). When overwrite is false, existing servers
// with the same name are skipped.
func (s *Service) ImportParsedCandidates(candidates []domain.ParsedCandidate, overwrite bool) (*ImportResult, error) {
	res := &ImportResult{}
	for _, item := range candidates {
		srv := item.Server
		detail := buildServerDetail(&srv, item.Secrets)
		cmd := SaveServerCommand{
			Name:           detail.Name,
			Description:    detail.Description,
			Enabled:        true,
			Transport:      detail.Transport,
			Command:        detail.Command,
			Args:           detail.Args,
			EnvEntries:     detail.EnvEntries,
			URL:            detail.URL,
			HeaderEntries:  detail.HeaderEntries,
			AllowOverwrite: overwrite,
		}
		saved, err := s.SaveServer(cmd)
		if err != nil {
			if errors.Is(err, domain.ErrServerAlreadyExists) && !overwrite {
				res.Skipped++
				continue
			}
			return res, err
		}
		res.Imported++
		res.Names = append(res.Names, saved.Name)
	}
	return res, nil
}

func (s *Service) ParseSnippet(rawJSON string) ([]*ParsedSnippetCandidate, error) {
	parsed, err := domain.ParseJSONSnippet(rawJSON)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	existingSet := make(map[string]bool, len(existing))
	for _, srv := range existing {
		existingSet[srv.Name] = true
	}

	out := make([]*ParsedSnippetCandidate, 0, len(parsed))
	for _, item := range parsed {
		srv := item.Server
		out = append(out, &ParsedSnippetCandidate{
			Detail:            buildServerDetail(&srv, item.Secrets),
			ExistingInLibrary: existingSet[srv.Name],
		})
	}
	return out, nil
}

func (s *Service) ListTargetStatuses(targets []AgentTarget) ([]*TargetStatusView, error) {
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}

	byName := make(map[string]*domain.MCPServer, len(servers))
	var readyBaseline []domain.ResolvedMCPServer
	hasEnabledMissingSecrets := false
	for _, srv := range servers {
		byName[srv.Name] = srv
		if !srv.Enabled {
			continue
		}
		resolved, resErr := srv.Resolve(local.Secrets[srv.Name])
		if resErr != nil {
			hasEnabledMissingSecrets = true
			continue
		}
		readyBaseline = append(readyBaseline, resolved)
	}
	baselineHash := domain.ComputeResolvedSnapshotHash(readyBaseline)

	validTargets := FilterValidTargets(targets)
	views := make([]*TargetStatusView, 0, len(validTargets))
	for _, target := range validTargets {
		cfg := local.PushConfigs[target.Name]
		mode := domain.NormalizePushMode(string(cfg.Mode))
		st := local.PushState[target.Name]

		var status domain.SyncStatus
		if cfg.AutoPush {
			switch {
			case hasEnabledMissingSecrets:
				status = domain.SyncStatusPendingSecrets
			case len(readyBaseline) == 0 && len(st.ManagedServers) == 0:
				status = domain.SyncStatusIdle
			case st.LastPushedHash == baselineHash:
				status = domain.SyncStatusSynced
			default:
				status = domain.SyncStatusPendingPush
			}
		} else {
			status = evaluateManualTargetStatus(byName, local, st)
		}

		lastPushed := ""
		if !st.LastPushedAt.IsZero() {
			lastPushed = st.LastPushedAt.UTC().Format(time.RFC3339)
		}
		views = append(views, &TargetStatusView{
			AgentName:     target.Name,
			DisplayName:   target.Name,
			AgentKind:     target.Name,
			HostID:        "local",
			IsLocal:       true,
			HostState:     "connected",
			MCPConfigPath: target.MCPConfigPath,
			Custom:        target.Custom,
			Mode:          string(mode),
			AutoPush:      cfg.AutoPush,
			Status:        string(status),
			ManagedCount:  len(st.ManagedServers),
			LastPushedAt:  lastPushed,
		})
	}
	return views, nil
}

func (s *Service) SavePushConfig(agentName string, mode string, autoPush bool, targets []AgentTarget) error {
	trimmedAgent := strings.TrimSpace(agentName)
	if trimmedAgent == "" {
		return fmt.Errorf("agent name is empty")
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return err
	}
	local.PushConfigs[trimmedAgent] = domain.AgentPushConfig{
		Mode:     domain.NormalizePushMode(mode),
		AutoPush: autoPush,
	}
	if err := s.repo.SaveLocalData(local); err != nil {
		return err
	}
	if autoPush {
		_, err := s.SyncAutoPushAgents(targets)
		return err
	}
	return nil
}

// PreviewPush checks the local secret readiness gate first, then runs a dry-run on target configs to surface unmanaged conflicts.
func (s *Service) PreviewPush(cmd PushCommand, targets []AgentTarget) (*PushPreview, error) {
	resolved, err := s.resolveRequestedServersForPush(cmd.ServerNames)
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}
	selectedTargets, err := selectTargets(targets, cmd.AgentNames)
	if err != nil {
		return nil, err
	}
	mode := domain.NormalizePushMode(cmd.Mode)
	op := gateway.ApplyOperationUpsert
	if mode == domain.PushModeTakeover {
		op = gateway.ApplyOperationTakeover
	}

	preview := &PushPreview{}
	for _, target := range selectedTargets {
		adapter := s.adapters.ForAgent(target.Name, target.Custom)
		st := local.PushState[target.Name]
		res, applyErr := adapter.ApplyServers(gateway.ApplyRequest{
			ConfigPath:     target.MCPConfigPath,
			BackupDir:      s.backupDir,
			AgentName:      target.Name,
			Operation:      op,
			Desired:        resolved,
			PrevManaged:    st.ManagedServers,
			ForceOverwrite: cmd.ForceConflicts[target.Name],
			ForceAll:       cmd.ForceAll,
			DryRun:         true,
		})
		if applyErr != nil {
			return nil, fmt.Errorf("%s: %w", target.Name, applyErr)
		}
		for _, cName := range res.Conflicts {
			preview.Conflicts = append(preview.Conflicts, domain.PushConflict{
				AgentName:  target.Name,
				ServerName: cName,
			})
		}
		for _, w := range res.Warnings {
			preview.Warnings = append(preview.Warnings, fmt.Sprintf("[%s] %s", target.Name, w))
		}
	}
	return preview, nil
}

// PushServers enforces the secret readiness gate and distributes the selected servers to the selected target agents.
func (s *Service) PushServers(cmd PushCommand, targets []AgentTarget) ([]*PushAgentResult, error) {
	resolved, err := s.resolveRequestedServersForPush(cmd.ServerNames)
	if err != nil {
		return nil, err
	}
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}
	selectedTargets, err := selectTargets(targets, cmd.AgentNames)
	if err != nil {
		return nil, err
	}

	mode := domain.NormalizePushMode(cmd.Mode)
	op := gateway.ApplyOperationUpsert
	if mode == domain.PushModeTakeover {
		op = gateway.ApplyOperationTakeover
	}

	now := s.nowFn()
	results := make([]*PushAgentResult, 0, len(selectedTargets))
	localChanged := false

	for _, target := range selectedTargets {
		adapter := s.adapters.ForAgent(target.Name, target.Custom)
		st := local.PushState[target.Name]
		res, applyErr := adapter.ApplyServers(gateway.ApplyRequest{
			ConfigPath:     target.MCPConfigPath,
			BackupDir:      s.backupDir,
			AgentName:      target.Name,
			Operation:      op,
			Desired:        resolved,
			PrevManaged:    st.ManagedServers,
			ForceOverwrite: cmd.ForceConflicts[target.Name],
			ForceAll:       cmd.ForceAll,
		})
		if applyErr != nil {
			results = append(results, &PushAgentResult{
				AgentName: target.Name,
				Success:   false,
				Error:     applyErr.Error(),
			})
			continue
		}
		st.ManagedServers = res.ManagedServers
		st.LastPushedAt = now
		st.LastPushedHash = s.computeManagedSnapshotHash(servers, local, st.ManagedServers)
		local.PushState[target.Name] = st
		localChanged = true

		results = append(results, &PushAgentResult{
			AgentName: target.Name,
			Success:   true,
			Conflicts: res.Conflicts,
			Warnings:  res.Warnings,
		})
	}

	if localChanged {
		if err := s.repo.SaveLocalData(local); err != nil {
			return results, err
		}
	}
	return results, nil
}

// UpdateServerAgents handles single-card distribution: checked agents receive the server, unchecked agents have it removed.
func (s *Service) UpdateServerAgents(serverName string, desiredAgentNames []string, forceOverwrite bool, allTargets []AgentTarget) ([]*PushAgentResult, []domain.PushConflict, error) {
	trimmedServer := strings.TrimSpace(serverName)
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, nil, err
	}

	var targetSrv *domain.MCPServer
	for _, srv := range servers {
		if srv.Name == trimmedServer {
			targetSrv = srv
			break
		}
	}
	if targetSrv == nil {
		return nil, nil, fmt.Errorf("%w: %s", domain.ErrServerNotFound, trimmedServer)
	}

	wantSet := make(map[string]bool, len(desiredAgentNames))
	for _, name := range desiredAgentNames {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			wantSet[trimmed] = true
		}
	}

	validTargets := FilterValidTargets(allTargets)

	// Gate: if installing/updating onto at least one agent, secrets MUST be configured!
	var resolved domain.ResolvedMCPServer
	if len(wantSet) > 0 {
		resolved, err = targetSrv.Resolve(local.Secrets[targetSrv.Name])
		if err != nil {
			return nil, nil, err
		}
	}

	// Pre-flight conflict check across newly targeted agents when !forceOverwrite
	if !forceOverwrite && len(wantSet) > 0 {
		var conflicts []domain.PushConflict
		for _, target := range validTargets {
			if !wantSet[target.Name] {
				continue
			}
			adapter := s.adapters.ForAgent(target.Name, target.Custom)
			st := local.PushState[target.Name]
			dryRes, dryErr := adapter.ApplyServers(gateway.ApplyRequest{
				ConfigPath:  target.MCPConfigPath,
				BackupDir:   s.backupDir,
				AgentName:   target.Name,
				Operation:   gateway.ApplyOperationUpsert,
				Desired:     []domain.ResolvedMCPServer{resolved},
				PrevManaged: st.ManagedServers,
				DryRun:      true,
			})
			if dryErr != nil {
				return nil, nil, fmt.Errorf("%s: %w", target.Name, dryErr)
			}
			for _, c := range dryRes.Conflicts {
				conflicts = append(conflicts, domain.PushConflict{
					AgentName:  target.Name,
					ServerName: c,
				})
			}
		}
		if len(conflicts) > 0 {
			return nil, conflicts, nil
		}
	}

	now := s.nowFn()
	var results []*PushAgentResult
	localChanged := false

	for _, target := range validTargets {
		adapter := s.adapters.ForAgent(target.Name, target.Custom)
		st := local.PushState[target.Name]

		if wantSet[target.Name] {
			res, applyErr := adapter.ApplyServers(gateway.ApplyRequest{
				ConfigPath:  target.MCPConfigPath,
				BackupDir:   s.backupDir,
				AgentName:   target.Name,
				Operation:   gateway.ApplyOperationUpsert,
				Desired:     []domain.ResolvedMCPServer{resolved},
				PrevManaged: st.ManagedServers,
				ForceAll:    forceOverwrite,
			})
			if applyErr != nil {
				results = append(results, &PushAgentResult{
					AgentName: target.Name,
					Success:   false,
					Error:     applyErr.Error(),
				})
				continue
			}
			st.ManagedServers = res.ManagedServers
			st.LastPushedAt = now
			st.LastPushedHash = s.computeManagedSnapshotHash(servers, local, st.ManagedServers)
			local.PushState[target.Name] = st
			localChanged = true
			results = append(results, &PushAgentResult{
				AgentName: target.Name,
				Success:   true,
				Warnings:  res.Warnings,
			})
			continue
		}

		// Unchecked agent: remove if present on disk or in ManagedServers
		removed, rmErr := adapter.RemoveServer(target.MCPConfigPath, s.backupDir, target.Name, trimmedServer)
		if rmErr != nil {
			results = append(results, &PushAgentResult{
				AgentName: target.Name,
				Success:   false,
				Error:     rmErr.Error(),
			})
			continue
		}
		if removed || containsStr(st.ManagedServers, trimmedServer) {
			st.ManagedServers = removeStr(st.ManagedServers, trimmedServer)
			st.LastPushedAt = now
			st.LastPushedHash = s.computeManagedSnapshotHash(servers, local, st.ManagedServers)
			local.PushState[target.Name] = st
			localChanged = true
			results = append(results, &PushAgentResult{
				AgentName: target.Name,
				Success:   true,
			})
		}
	}

	if localChanged {
		if err := s.repo.SaveLocalData(local); err != nil {
			return results, nil, err
		}
	}
	return results, nil, nil
}

// SyncAutoPushAgents reconciles all enabled+ready servers onto agents that have AutoPush enabled.
// Any enabled server with missing local secrets is safely skipped (and preserved if previously pushed).
func (s *Service) SyncAutoPushAgents(targets []AgentTarget) ([]*PushAgentResult, error) {
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}

	var readyServers []domain.ResolvedMCPServer
	var preserveMissing []string
	for _, srv := range servers {
		if !srv.Enabled {
			continue
		}
		resolved, resErr := srv.Resolve(local.Secrets[srv.Name])
		if resErr != nil {
			preserveMissing = append(preserveMissing, srv.Name)
			continue
		}
		readyServers = append(readyServers, resolved)
	}

	now := s.nowFn()
	var results []*PushAgentResult
	localChanged := false

	for _, target := range FilterValidTargets(targets) {
		cfg, ok := local.PushConfigs[target.Name]
		if !ok || !cfg.AutoPush {
			continue
		}
		mode := domain.NormalizePushMode(string(cfg.Mode))
		op := gateway.ApplyOperationReconcile
		if mode == domain.PushModeTakeover {
			op = gateway.ApplyOperationTakeover
		}
		st := local.PushState[target.Name]
		adapter := s.adapters.ForAgent(target.Name, target.Custom)
		res, applyErr := adapter.ApplyServers(gateway.ApplyRequest{
			ConfigPath:      target.MCPConfigPath,
			BackupDir:       s.backupDir,
			AgentName:       target.Name,
			Operation:       op,
			Desired:         readyServers,
			PrevManaged:     st.ManagedServers,
			PreserveManaged: preserveMissing,
		})
		if applyErr != nil {
			results = append(results, &PushAgentResult{
				AgentName: target.Name,
				Success:   false,
				Error:     applyErr.Error(),
			})
			continue
		}
		st.ManagedServers = res.ManagedServers
		st.LastPushedAt = now
		st.LastPushedHash = s.computeManagedSnapshotHash(servers, local, st.ManagedServers)
		local.PushState[target.Name] = st
		localChanged = true
		results = append(results, &PushAgentResult{
			AgentName: target.Name,
			Success:   true,
			Conflicts: res.Conflicts,
			Warnings:  res.Warnings,
		})
	}

	if localChanged {
		if err := s.repo.SaveLocalData(local); err != nil {
			return results, err
		}
	}
	return results, nil
}

func evaluateManualTargetStatus(byName map[string]*domain.MCPServer, local *repository.LocalData, st domain.AgentPushState) domain.SyncStatus {
	if len(st.ManagedServers) == 0 {
		return domain.SyncStatusNeverPushed
	}
	resolved := make([]domain.ResolvedMCPServer, 0, len(st.ManagedServers))
	hasMissingSecrets := false
	hasRemovedOrDisabled := false
	for _, name := range st.ManagedServers {
		srv, ok := byName[name]
		if !ok || !srv.Enabled {
			hasRemovedOrDisabled = true
			continue
		}
		r, err := srv.Resolve(local.Secrets[name])
		if err != nil {
			hasMissingSecrets = true
			continue
		}
		resolved = append(resolved, r)
	}
	if hasMissingSecrets {
		return domain.SyncStatusPendingSecrets
	}
	if hasRemovedOrDisabled {
		return domain.SyncStatusPendingPush
	}
	if st.LastPushedHash == domain.ComputeResolvedSnapshotHash(resolved) {
		return domain.SyncStatusManual
	}
	return domain.SyncStatusPendingPush
}

// ReconcileManagedAgent reconciles a single agent target against its currently enabled managed servers
// (or all enabled library servers when AutoPush is enabled).
func (s *Service) ReconcileManagedAgent(agentName string, targets []AgentTarget) (*PushAgentResult, error) {
	trimmedAgent := strings.TrimSpace(agentName)
	selected, err := selectTargets(FilterValidTargets(targets), []string{trimmedAgent})
	if err != nil {
		return nil, err
	}
	target := selected[0]

	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}

	cfg := local.PushConfigs[target.Name]
	if cfg.AutoPush {
		results, syncErr := s.SyncAutoPushAgents([]AgentTarget{target})
		if syncErr != nil {
			return nil, syncErr
		}
		if len(results) > 0 {
			return results[0], nil
		}
		return &PushAgentResult{AgentName: target.Name, Success: true}, nil
	}

	byName := make(map[string]*domain.MCPServer, len(servers))
	for _, srv := range servers {
		byName[srv.Name] = srv
	}
	st := local.PushState[target.Name]
	var desired []domain.ResolvedMCPServer
	var preserveMissing []string
	for _, name := range st.ManagedServers {
		srv, ok := byName[name]
		if !ok || !srv.Enabled {
			continue
		}
		resolved, resErr := srv.Resolve(local.Secrets[name])
		if resErr != nil {
			preserveMissing = append(preserveMissing, name)
			continue
		}
		desired = append(desired, resolved)
	}

	adapter := s.adapters.ForAgent(target.Name, target.Custom)
	res, applyErr := adapter.ApplyServers(gateway.ApplyRequest{
		ConfigPath:      target.MCPConfigPath,
		BackupDir:       s.backupDir,
		AgentName:       target.Name,
		Operation:       gateway.ApplyOperationReconcile,
		Desired:         desired,
		PrevManaged:     st.ManagedServers,
		PreserveManaged: preserveMissing,
	})
	if applyErr != nil {
		return &PushAgentResult{
			AgentName: target.Name,
			Success:   false,
			Error:     applyErr.Error(),
		}, nil
	}

	st.ManagedServers = res.ManagedServers
	st.LastPushedAt = s.nowFn()
	st.LastPushedHash = s.computeManagedSnapshotHash(servers, local, st.ManagedServers)
	local.PushState[target.Name] = st
	if err := s.repo.SaveLocalData(local); err != nil {
		return nil, err
	}

	return &PushAgentResult{
		AgentName: target.Name,
		Success:   true,
		Conflicts: res.Conflicts,
		Warnings:  res.Warnings,
	}, nil
}

// GetAgentPreview reads an agent's actual on-disk MCP configuration and correlates managed & library status.
func (s *Service) GetAgentPreview(target AgentTarget) (*AgentMCPPreview, error) {
	preview := &AgentMCPPreview{
		AgentName:     target.Name,
		MCPConfigPath: strings.TrimSpace(target.MCPConfigPath),
		Servers:       []*AgentMCPServerView{},
	}
	if preview.MCPConfigPath == "" {
		return preview, nil
	}
	if _, statErr := os.Stat(preview.MCPConfigPath); statErr == nil {
		preview.FileExists = true
	} else if !os.IsNotExist(statErr) {
		return nil, statErr
	}
	if !preview.FileExists {
		return preview, nil
	}

	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}
	inLib := make(map[string]bool, len(servers))
	for _, srv := range servers {
		inLib[srv.Name] = true
	}
	managedSet := make(map[string]bool)
	if st, ok := local.PushState[target.Name]; ok {
		for _, m := range st.ManagedServers {
			managedSet[m] = true
		}
	}

	adapter := s.adapters.ForAgent(target.Name, target.Custom)
	observed, readErr := adapter.ReadServers(preview.MCPConfigPath)
	if readErr != nil {
		preview.ParseError = readErr.Error()
		return preview, nil
	}

	for _, obs := range observed {
		preview.Servers = append(preview.Servers, &AgentMCPServerView{
			Name:       obs.Name,
			Transport:  string(obs.Transport),
			Command:    obs.Command,
			Args:       obs.Args,
			URL:        obs.URL,
			Enabled:    obs.Enabled,
			EnvKeys:    buildObservedKeyInfos(obs.Env),
			HeaderKeys: buildObservedKeyInfos(obs.Headers),
			Managed:    managedSet[obs.Name],
			InLibrary:  inLib[obs.Name],
		})
	}
	return preview, nil
}

func (s *Service) ScanAllAgents(targets []AgentTarget) ([]*ScannedAgentServer, error) {
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}
	inLib := make(map[string]bool, len(servers))
	for _, srv := range servers {
		inLib[srv.Name] = true
	}

	var out []*ScannedAgentServer
	for _, target := range FilterValidTargets(targets) {
		managedSet := make(map[string]bool)
		if st, ok := local.PushState[target.Name]; ok {
			for _, m := range st.ManagedServers {
				managedSet[m] = true
			}
		}
		adapter := s.adapters.ForAgent(target.Name, target.Custom)
		observed, readErr := adapter.ReadServers(target.MCPConfigPath)
		if readErr != nil {
			continue
		}
		for _, obs := range observed {
			out = append(out, &ScannedAgentServer{
				AgentName:         target.Name,
				Name:              obs.Name,
				Transport:         string(obs.Transport),
				Command:           obs.Command,
				Args:              obs.Args,
				URL:               obs.URL,
				EnvKeys:           buildObservedKeyInfos(obs.Env),
				HeaderKeys:        buildObservedKeyInfos(obs.Headers),
				Managed:           managedSet[obs.Name],
				ExistingInLibrary: inLib[obs.Name],
			})
		}
	}
	return out, nil
}

// ImportFromAgents imports selected servers directly from agent config files on disk,
// routing secret values straight into mcp_local.json so imported servers are ready to push immediately.
func (s *Service) ImportFromAgents(cmd ImportFromAgentCommand, targets []AgentTarget) (*ImportResult, error) {
	if len(cmd.Items) == 0 {
		return &ImportResult{}, nil
	}
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}

	targetByName := make(map[string]AgentTarget, len(targets))
	for _, t := range FilterValidTargets(targets) {
		targetByName[t.Name] = t
	}

	observedCache := make(map[string]map[string]domain.ObservedAgentServer)
	loadObserved := func(agentName string) (map[string]domain.ObservedAgentServer, error) {
		if cached, ok := observedCache[agentName]; ok {
			return cached, nil
		}
		target, ok := targetByName[agentName]
		if !ok {
			return nil, fmt.Errorf("agent %s not found or disabled", agentName)
		}
		obsList, readErr := s.adapters.ForAgent(target.Name, target.Custom).ReadServers(target.MCPConfigPath)
		if readErr != nil {
			return nil, readErr
		}
		m := make(map[string]domain.ObservedAgentServer, len(obsList))
		for _, item := range obsList {
			m[item.Name] = item
		}
		observedCache[agentName] = m
		return m, nil
	}

	byName := make(map[string]int, len(servers))
	for idx, srv := range servers {
		byName[srv.Name] = idx
	}

	now := s.nowFn()
	res := &ImportResult{}

	for _, item := range cmd.Items {
		agentObs, err := loadObserved(item.AgentName)
		if err != nil {
			return nil, err
		}
		obs, ok := agentObs[item.ServerName]
		if !ok {
			res.Skipped++
			continue
		}
		targetName := strings.TrimSpace(item.TargetName)
		if targetName == "" {
			targetName = obs.Name
		}
		if _, exists := byName[targetName]; exists && !cmd.Overwrite {
			res.Skipped++
			continue
		}

		srv, sec, err := splitObservedWithExplicitSecretKeys(targetName, obs, item.SecretEnvKeys, item.SecretHeaderKeys)
		if err != nil {
			return nil, err
		}

		if existingIdx, exists := byName[targetName]; exists {
			srv.CreatedAt = servers[existingIdx].CreatedAt
			srv.UpdatedAt = now
			servers[existingIdx] = &srv
		} else {
			srv.CreatedAt = now
			srv.UpdatedAt = now
			byName[targetName] = len(servers)
			servers = append(servers, &srv)
		}

		if sec.IsEmpty() {
			delete(local.Secrets, targetName)
		} else {
			local.Secrets[targetName] = sec
		}

		if item.AdoptAsManaged && targetName == obs.Name {
			st := local.PushState[item.AgentName]
			if !containsStr(st.ManagedServers, obs.Name) {
				st.ManagedServers = append(st.ManagedServers, obs.Name)
				sort.Strings(st.ManagedServers)
			}
			local.PushState[item.AgentName] = st
		}

		res.Imported++
		res.Names = append(res.Names, targetName)
	}

	if res.Imported > 0 {
		if err := s.repo.SaveServers(servers); err != nil {
			return nil, err
		}
		if err := s.repo.SaveLocalData(local); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (s *Service) RemoveAgentServer(target AgentTarget, serverName string) error {
	trimmed := strings.TrimSpace(serverName)
	if trimmed == "" {
		return domain.ErrInvalidServerName
	}
	adapter := s.adapters.ForAgent(target.Name, target.Custom)
	if _, err := adapter.RemoveServer(target.MCPConfigPath, s.backupDir, target.Name, trimmed); err != nil {
		return err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return err
	}
	if st, ok := local.PushState[target.Name]; ok && containsStr(st.ManagedServers, trimmed) {
		st.ManagedServers = removeStr(st.ManagedServers, trimmed)
		servers, listErr := s.repo.ListServers()
		if listErr == nil {
			st.LastPushedHash = s.computeManagedSnapshotHash(servers, local, st.ManagedServers)
		}
		local.PushState[target.Name] = st
		return s.repo.SaveLocalData(local)
	}
	return nil
}

func (s *Service) resolveRequestedServersForPush(names []string) ([]domain.ResolvedMCPServer, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("no MCP servers selected")
	}
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}
	byName := make(map[string]*domain.MCPServer, len(servers))
	for _, srv := range servers {
		byName[srv.Name] = srv
	}

	var allMissing []domain.MissingSecretItem
	resolved := make([]domain.ResolvedMCPServer, 0, len(names))
	seen := map[string]bool{}
	for _, rawName := range names {
		name := strings.TrimSpace(rawName)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		srv, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("%w: %s", domain.ErrServerNotFound, name)
		}
		res, resErr := srv.Resolve(local.Secrets[srv.Name])
		if resErr != nil {
			var missingErr *domain.MissingSecretsError
			if errors.As(resErr, &missingErr) {
				allMissing = append(allMissing, missingErr.Items...)
				continue
			}
			return nil, resErr
		}
		resolved = append(resolved, res)
	}
	if len(allMissing) > 0 {
		return nil, &domain.MissingSecretsError{Items: allMissing}
	}
	return resolved, nil
}

func (s *Service) computeManagedSnapshotHash(servers []*domain.MCPServer, local *repository.LocalData, managedNames []string) string {
	if len(managedNames) == 0 {
		return domain.ComputeResolvedSnapshotHash(nil)
	}
	byName := make(map[string]*domain.MCPServer, len(servers))
	for _, srv := range servers {
		byName[srv.Name] = srv
	}
	var resolved []domain.ResolvedMCPServer
	for _, name := range managedNames {
		srv, ok := byName[name]
		if !ok {
			continue
		}
		if r, err := srv.Resolve(local.Secrets[name]); err == nil {
			resolved = append(resolved, r)
		}
	}
	return domain.ComputeResolvedSnapshotHash(resolved)
}

func selectTargets(all []AgentTarget, names []string) ([]AgentTarget, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("no target agents selected")
	}
	valid := FilterValidTargets(all)
	byName := make(map[string]AgentTarget, len(valid))
	for _, t := range valid {
		byName[t.Name] = t
	}
	out := make([]AgentTarget, 0, len(names))
	seen := map[string]bool{}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		t, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("agent %s is not available or has no MCP config path", name)
		}
		out = append(out, t)
	}
	return out, nil
}

func buildServerAndSecretsFromCommand(cmd SaveServerCommand) (*domain.MCPServer, domain.ServerSecrets, error) {
	srv := &domain.MCPServer{
		Name:        strings.TrimSpace(cmd.Name),
		Description: strings.TrimSpace(cmd.Description),
		Enabled:     cmd.Enabled,
		Transport:   domain.TransportType(strings.TrimSpace(cmd.Transport)),
		Command:     strings.TrimSpace(cmd.Command),
		Args:        append([]string(nil), cmd.Args...),
		URL:         strings.TrimSpace(cmd.URL),
		Env:         map[string]string{},
		Headers:     map[string]string{},
	}
	sec := domain.ServerSecrets{
		Env:     map[string]string{},
		Headers: map[string]string{},
	}

	for _, entry := range cmd.EnvEntries {
		key := strings.TrimSpace(entry.Key)
		if key == "" {
			continue
		}
		if entry.Secret {
			srv.SecretEnvKeys = append(srv.SecretEnvKeys, key)
			if strings.TrimSpace(entry.Value) != "" {
				sec.Env[key] = entry.Value
			}
		} else {
			srv.Env[key] = entry.Value
		}
	}
	for _, entry := range cmd.HeaderEntries {
		key := strings.TrimSpace(entry.Key)
		if key == "" {
			continue
		}
		if entry.Secret {
			srv.SecretHeaderKeys = append(srv.SecretHeaderKeys, key)
			if strings.TrimSpace(entry.Value) != "" {
				sec.Headers[key] = entry.Value
			}
		} else {
			srv.Headers[key] = entry.Value
		}
	}

	if err := srv.NormalizeAndValidate(); err != nil {
		return nil, domain.ServerSecrets{}, err
	}
	if srv.Transport != domain.TransportStdio {
		sec.Env = nil
	} else {
		sec.Headers = nil
	}
	if len(sec.Env) == 0 {
		sec.Env = nil
	}
	if len(sec.Headers) == 0 {
		sec.Headers = nil
	}
	return srv, sec, nil
}

func splitObservedWithExplicitSecretKeys(targetName string, obs domain.ObservedAgentServer, explicitSecretEnv, explicitSecretHeaders []string) (domain.MCPServer, domain.ServerSecrets, error) {
	// When caller passes nil slices, fall back to heuristic secret detection; otherwise use explicit list.
	if explicitSecretEnv == nil && explicitSecretHeaders == nil {
		obs.Name = targetName
		return domain.SplitObservedIntoServerAndSecrets(obs, false)
	}
	envSecretSet := make(map[string]bool, len(explicitSecretEnv))
	for _, k := range explicitSecretEnv {
		envSecretSet[strings.TrimSpace(k)] = true
	}
	hdrSecretSet := make(map[string]bool, len(explicitSecretHeaders))
	for _, k := range explicitSecretHeaders {
		hdrSecretSet[strings.TrimSpace(k)] = true
	}

	srv := domain.MCPServer{
		Name:      targetName,
		Enabled:   true,
		Transport: obs.Transport,
		Command:   obs.Command,
		Args:      append([]string(nil), obs.Args...),
		URL:       obs.URL,
		Env:       map[string]string{},
		Headers:   map[string]string{},
	}
	sec := domain.ServerSecrets{
		Env:     map[string]string{},
		Headers: map[string]string{},
	}
	for k, v := range obs.Env {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		if envSecretSet[key] {
			srv.SecretEnvKeys = append(srv.SecretEnvKeys, key)
			if strings.TrimSpace(v) != "" {
				sec.Env[key] = v
			}
		} else {
			srv.Env[key] = v
		}
	}
	for k, v := range obs.Headers {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		if hdrSecretSet[key] {
			srv.SecretHeaderKeys = append(srv.SecretHeaderKeys, key)
			if strings.TrimSpace(v) != "" {
				sec.Headers[key] = v
			}
		} else {
			srv.Headers[key] = v
		}
	}
	if len(sec.Env) == 0 {
		sec.Env = nil
	}
	if len(sec.Headers) == 0 {
		sec.Headers = nil
	}
	if err := srv.NormalizeAndValidate(); err != nil {
		return domain.MCPServer{}, domain.ServerSecrets{}, err
	}
	return srv, sec, nil
}

func buildServerSummary(srv *domain.MCPServer, sec domain.ServerSecrets, pushedAgents, managedAgents []string) *ServerSummary {
	missing := srv.MissingSecrets(sec)
	sort.Strings(pushedAgents)
	sort.Strings(managedAgents)
	return &ServerSummary{
		Name:           srv.Name,
		Description:    srv.Description,
		Enabled:        srv.Enabled,
		Transport:      string(srv.Transport),
		Command:        srv.Command,
		Args:           append([]string(nil), srv.Args...),
		EnvKeys:        buildKeyMetaSummaries(srv.Env, srv.SecretEnvKeys, sec.Env),
		URL:            srv.URL,
		HeaderKeys:     buildKeyMetaSummaries(srv.Headers, srv.SecretHeaderKeys, sec.Headers),
		ReadyToPush:    len(missing) == 0,
		MissingSecrets: missing,
		PushedAgents:   dedupSorted(pushedAgents),
		ManagedAgents:  dedupSorted(managedAgents),
		CreatedAt:      formatRFC3339(srv.CreatedAt),
		UpdatedAt:      formatRFC3339(srv.UpdatedAt),
	}
}

func buildServerDetail(srv *domain.MCPServer, sec domain.ServerSecrets) ServerDetail {
	args := []string{}
	if len(srv.Args) > 0 {
		args = append(args, srv.Args...)
	}
	return ServerDetail{
		OriginalName:  srv.Name,
		Name:          srv.Name,
		Description:   srv.Description,
		Enabled:       srv.Enabled,
		Transport:     string(srv.Transport),
		Command:       srv.Command,
		Args:          args,
		EnvEntries:    buildKeyValueEntries(srv.Env, srv.SecretEnvKeys, sec.Env),
		URL:           srv.URL,
		HeaderEntries: buildKeyValueEntries(srv.Headers, srv.SecretHeaderKeys, sec.Headers),
	}
}

func buildKeyMetaSummaries(plain map[string]string, secretKeys []string, secrets map[string]string) []KeyMetaSummary {
	allKeys := map[string]KeyMetaSummary{}
	for k, v := range plain {
		allKeys[k] = KeyMetaSummary{
			Key:          k,
			Secret:       false,
			Configured:   true,
			ValuePreview: v,
		}
	}
	for _, k := range secretKeys {
		allKeys[k] = KeyMetaSummary{
			Key:        k,
			Secret:     true,
			Configured: strings.TrimSpace(secrets[k]) != "",
		}
	}
	if len(allKeys) == 0 {
		return nil
	}
	keys := make([]string, 0, len(allKeys))
	for k := range allKeys {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]KeyMetaSummary, 0, len(keys))
	for _, k := range keys {
		out = append(out, allKeys[k])
	}
	return out
}

func buildKeyValueEntries(plain map[string]string, secretKeys []string, secrets map[string]string) []KeyValueEntry {
	byKey := map[string]KeyValueEntry{}
	for k, v := range plain {
		byKey[k] = KeyValueEntry{Key: k, Value: v, Secret: false}
	}
	for _, k := range secretKeys {
		byKey[k] = KeyValueEntry{Key: k, Value: secrets[k], Secret: true}
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]KeyValueEntry, 0, len(keys))
	for _, k := range keys {
		out = append(out, byKey[k])
	}
	return out
}

func buildObservedKeyInfos(m map[string]string) []ObservedKeyInfo {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]ObservedKeyInfo, 0, len(keys))
	for _, k := range keys {
		v := m[k]
		out = append(out, ObservedKeyInfo{
			Key:          k,
			LikelySecret: domain.IsLikelySecretKey(k, v),
			HasValue:     strings.TrimSpace(v) != "",
		})
	}
	return out
}

func formatRFC3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

func removeStr(slice []string, target string) []string {
	if len(slice) == 0 {
		return nil
	}
	out := make([]string, 0, len(slice))
	for _, s := range slice {
		if s != target {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func dedupSorted(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for i, s := range in {
		if i > 0 && in[i-1] == s {
			continue
		}
		out = append(out, s)
	}
	return out
}

// --- Helpers for Remote SSH Targets ---

func (s *Service) AdapterFor(agentKind string, custom bool) gateway.AgentConfigAdapter {
	return s.adapters.ForAgent(agentKind, custom)
}

func (s *Service) ResolveServersForPush(names []string) ([]domain.ResolvedMCPServer, error) {
	return s.resolveRequestedServersForPush(names)
}

func (s *Service) ResolveAllReadyEnabledServers() ([]domain.ResolvedMCPServer, bool, error) {
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, false, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, false, err
	}
	var ready []domain.ResolvedMCPServer
	hasMissing := false
	for _, srv := range servers {
		if !srv.Enabled {
			continue
		}
		resolved, resErr := srv.Resolve(local.Secrets[srv.Name])
		if resErr != nil {
			hasMissing = true
			continue
		}
		ready = append(ready, resolved)
	}
	return ready, hasMissing, nil
}

func (s *Service) ComputeManagedHash(managedNames []string) (string, error) {
	servers, err := s.repo.ListServers()
	if err != nil {
		return "", err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return "", err
	}
	return s.computeManagedSnapshotHash(servers, local, managedNames), nil
}

func (s *Service) EvaluateRemoteTargetStatus(autoPush bool, managedServers []string, lastPushedAt time.Time, lastPushedHash string) (string, error) {
	servers, err := s.repo.ListServers()
	if err != nil {
		return "", err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return "", err
	}
	byName := make(map[string]*domain.MCPServer, len(servers))
	var readyBaseline []domain.ResolvedMCPServer
	hasMissing := false
	for _, srv := range servers {
		byName[srv.Name] = srv
		if !srv.Enabled {
			continue
		}
		resolved, resErr := srv.Resolve(local.Secrets[srv.Name])
		if resErr != nil {
			hasMissing = true
			continue
		}
		readyBaseline = append(readyBaseline, resolved)
	}
	baselineHash := domain.ComputeResolvedSnapshotHash(readyBaseline)
	st := domain.AgentPushState{
		ManagedServers: managedServers,
		LastPushedAt:   lastPushedAt,
		LastPushedHash: lastPushedHash,
	}
	if autoPush {
		switch {
		case hasMissing:
			return string(domain.SyncStatusPendingSecrets), nil
		case len(readyBaseline) == 0 && len(managedServers) == 0:
			return string(domain.SyncStatusIdle), nil
		case lastPushedHash == baselineHash:
			return string(domain.SyncStatusSynced), nil
		default:
			return string(domain.SyncStatusPendingPush), nil
		}
	}
	return string(evaluateManualTargetStatus(byName, local, st)), nil
}

func (s *Service) BuildAgentPreviewFromObserved(agentName, configPath string, fileExists bool, observed []domain.ObservedAgentServer, managedNames []string, parseErr string) (*AgentMCPPreview, error) {
	preview := &AgentMCPPreview{
		AgentName:     agentName,
		MCPConfigPath: strings.TrimSpace(configPath),
		FileExists:    fileExists,
		Servers:       []*AgentMCPServerView{},
		ParseError:    parseErr,
	}
	if !fileExists || parseErr != "" {
		return preview, nil
	}
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	inLib := make(map[string]bool, len(servers))
	for _, srv := range servers {
		inLib[srv.Name] = true
	}
	managedSet := make(map[string]bool, len(managedNames))
	for _, m := range managedNames {
		managedSet[m] = true
	}
	for _, obs := range observed {
		preview.Servers = append(preview.Servers, &AgentMCPServerView{
			Name:       obs.Name,
			Transport:  string(obs.Transport),
			Command:    obs.Command,
			Args:       obs.Args,
			URL:        obs.URL,
			Enabled:    obs.Enabled,
			EnvKeys:    buildObservedKeyInfos(obs.Env),
			HeaderKeys: buildObservedKeyInfos(obs.Headers),
			Managed:    managedSet[obs.Name],
			InLibrary:  inLib[obs.Name],
		})
	}
	return preview, nil
}

type ObservedImportEntry struct {
	Observed         domain.ObservedAgentServer
	TargetName       string
	SecretEnvKeys    []string
	SecretHeaderKeys []string
}

func (s *Service) ImportObservedServers(entries []ObservedImportEntry, overwrite bool) (*ImportResult, error) {
	if len(entries) == 0 {
		return &ImportResult{}, nil
	}
	servers, err := s.repo.ListServers()
	if err != nil {
		return nil, err
	}
	local, err := s.repo.LoadLocalData()
	if err != nil {
		return nil, err
	}
	byName := make(map[string]int, len(servers))
	for idx, srv := range servers {
		byName[srv.Name] = idx
	}
	now := s.nowFn()
	res := &ImportResult{}
	for _, entry := range entries {
		targetName := strings.TrimSpace(entry.TargetName)
		if targetName == "" {
			targetName = entry.Observed.Name
		}
		if _, exists := byName[targetName]; exists && !overwrite {
			res.Skipped++
			continue
		}
		srv, sec, err := splitObservedWithExplicitSecretKeys(targetName, entry.Observed, entry.SecretEnvKeys, entry.SecretHeaderKeys)
		if err != nil {
			return nil, err
		}
		if existingIdx, exists := byName[targetName]; exists {
			srv.CreatedAt = servers[existingIdx].CreatedAt
			srv.UpdatedAt = now
			servers[existingIdx] = &srv
		} else {
			srv.CreatedAt = now
			srv.UpdatedAt = now
			byName[targetName] = len(servers)
			servers = append(servers, &srv)
		}
		if local.Secrets == nil {
			local.Secrets = map[string]domain.ServerSecrets{}
		}
		local.Secrets[targetName] = sec
		res.Imported++
		res.Names = append(res.Names, targetName)
	}
	if res.Imported > 0 {
		if err := s.repo.SaveServers(servers); err != nil {
			return nil, err
		}
		if err := s.repo.SaveLocalData(local); err != nil {
			return nil, err
		}
	}
	return res, nil
}
