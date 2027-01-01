package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shinerio/skillflow/core/hookcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/hookcatalog/app/port/repository"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
)

const (
	maxDryRunOutputBytes = 256 * 1024 // 256 KiB cap per stdout/stderr stream
	maxConcurrentDryRuns = 4
)

type AgentTarget struct {
	Name            string `json:"name"`
	HooksConfigPath string `json:"hooksConfigPath"`
	Enabled         bool   `json:"enabled"`
	Custom          bool   `json:"custom"`
}

type HookSummary struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	Description      string                 `json:"description,omitempty"`
	Category         string                 `json:"category"`
	Enabled          bool                   `json:"enabled"`
	Event            domain.HookEvent       `json:"event"`
	HandlerType      domain.HookHandlerType `json:"handlerType"`
	Capabilities     []string               `json:"capabilities,omitempty"`
	Pattern          string                 `json:"pattern,omitempty"`
	HasSecrets       bool                   `json:"hasSecrets"`
	SecretEnvKeys    []string               `json:"secretEnvKeys,omitempty"`
	SecretHeaderKeys []string               `json:"secretHeaderKeys,omitempty"`
	ScriptCount      int                    `json:"scriptCount"`
	LogicalKey       string                 `json:"logicalKey,omitempty"`
	SourceRepoURL    string                 `json:"sourceRepoUrl,omitempty"`
	Tags             []string               `json:"tags,omitempty"`
	SelectedAgents   []string               `json:"selectedAgents,omitempty"`
	PushedAgents     []string               `json:"pushedAgents,omitempty"`
	UpdatedAt        string                 `json:"updatedAt,omitempty"`
}

type HookDetail struct {
	Hook          domain.Hook       `json:"hook"`
	Scripts       []string          `json:"scripts"`
	HookDir       string            `json:"hookDir"`
	HasSecrets    bool              `json:"hasSecrets"`
	VaultLocked   bool              `json:"vaultLocked"`
	SecretEnv     map[string]string `json:"secretEnv,omitempty"`
	SecretHeaders map[string]string `json:"secretHeaders,omitempty"`
}

type SaveHookCommand struct {
	OriginalID     string            `json:"originalId,omitempty"`
	Hook           domain.Hook       `json:"hook"`
	SecretEnv      map[string]string `json:"secretEnv,omitempty"`
	SecretHeaders  map[string]string `json:"secretHeaders,omitempty"`
	UpdateSecrets  bool              `json:"updateSecrets"`
	AllowOverwrite bool              `json:"allowOverwrite"`
}

type TargetStatusView struct {
	AgentName         string                        `json:"agentName"`
	DisplayName       string                        `json:"displayName"`
	AgentKind         string                        `json:"agentKind"`
	HostID            string                        `json:"hostId,omitempty"`
	HostName          string                        `json:"hostName,omitempty"`
	IsLocal           bool                          `json:"isLocal"`
	HostState         string                        `json:"hostState,omitempty"`
	HooksConfigPath   string                        `json:"hooksConfigPath"`
	Custom            bool                          `json:"custom"`
	Maturity          domain.AdapterMaturity        `json:"maturity"`
	SupportsHooks     bool                          `json:"supportsHooks"`
	BlockingSemantics string                        `json:"blockingSemantics"`
	AutoPush          bool                          `json:"autoPush"`
	AllowSecretPush   bool                          `json:"allowSecretPush"`
	SelectedHookIDs   []string                      `json:"selectedHookIds"`
	PushedHookIDs     []string                      `json:"pushedHookIds"`
	Status            string                        `json:"status"`
	ManagedCount      int                           `json:"managedCount"`
	LastPushedAt      string                        `json:"lastPushedAt,omitempty"`
	LastError         string                        `json:"lastError,omitempty"`
	Warnings          []domain.CompatibilityWarning `json:"warnings,omitempty"`
}

type PushTargetResult struct {
	AgentName    string                        `json:"agentName"`
	Success      bool                          `json:"success"`
	Error        string                        `json:"error,omitempty"`
	Conflicts    []domain.DriftConflict        `json:"conflicts,omitempty"`
	Warnings     []domain.CompatibilityWarning `json:"warnings,omitempty"`
	ManagedCount int                           `json:"managedCount"`
}

type AgentHooksPreview struct {
	AgentName       string                      `json:"agentName"`
	HooksConfigPath string                      `json:"hooksConfigPath"`
	FileExists      bool                        `json:"fileExists"`
	SupportsHooks   bool                        `json:"supportsHooks"`
	Maturity        domain.AdapterMaturity      `json:"maturity"`
	ParseError      string                      `json:"parseError,omitempty"`
	Hooks           []domain.ObservedNativeHook `json:"hooks"`
}

type AdoptHookItem struct {
	AgentName string `json:"agentName"`
	Signature string `json:"signature"`
	Name      string `json:"name,omitempty"`
	Category  string `json:"category,omitempty"`
}

type AdoptResult struct {
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	HookIDs  []string `json:"hookIds,omitempty"`
	Errors   []string `json:"errors,omitempty"`
}

type Service struct {
	repo              repository.HookRepository
	registry          gateway.AdapterRegistry
	backupDir         string
	dryRunMu          sync.Mutex
	lastDryRunAt      time.Time
	minDryRunInterval time.Duration
	dryRunSem         chan struct{}
}

func NewService(repo repository.HookRepository, registry gateway.AdapterRegistry, backupDir string) *Service {
	return &Service{
		repo:              repo,
		registry:          registry,
		backupDir:         backupDir,
		minDryRunInterval: 500 * time.Millisecond,
		dryRunSem:         make(chan struct{}, maxConcurrentDryRuns),
	}
}

func (s *Service) WithMinDryRunInterval(d time.Duration) *Service {
	s.minDryRunInterval = d
	return s
}

func (s *Service) WithDryRunSemaphore(sem chan struct{}) *Service {
	if sem != nil {
		s.dryRunSem = sem
	}
	return s
}

func (s *Service) AdapterFor(agentKind string, custom bool) gateway.AgentHookAdapter {
	return s.registry.ForAgent(agentKind, custom)
}

func (s *Service) ListCapabilities() []domain.AgentCapability {
	return s.registry.ListCapabilities()
}

func (s *Service) ListPresets() []domain.HookPreset {
	return domain.BuiltinPresets()
}

func (s *Service) ListHooks(targets []AgentTarget) ([]*HookSummary, error) {
	hooks, err := s.repo.ListHooks()
	if err != nil {
		return nil, err
	}
	localState, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}

	selectedByHook := map[string][]string{}
	pushedByHook := map[string][]string{}
	enabledTargets := map[string]bool{}
	for _, t := range targets {
		if t.Enabled {
			enabledTargets[t.Name] = true
		}
	}
	for agName, st := range localState.Targets {
		if len(enabledTargets) > 0 && !enabledTargets[agName] {
			continue
		}
		for _, hid := range st.SelectedHookIDs {
			selectedByHook[hid] = appendUnique(selectedByHook[hid], agName)
		}
		for _, sig := range st.ManagedSignatures {
			if sig.HookID != "" {
				pushedByHook[sig.HookID] = appendUnique(pushedByHook[sig.HookID], agName)
			}
		}
	}

	out := make([]*HookSummary, 0, len(hooks))
	for _, h := range hooks {
		scripts, _ := s.repo.ListScripts(h.ID)
		sel := selectedByHook[h.ID]
		sort.Strings(sel)
		pushed := pushedByHook[h.ID]
		sort.Strings(pushed)
		updatedAt := ""
		if !h.UpdatedAt.IsZero() {
			updatedAt = h.UpdatedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, &HookSummary{
			ID:               h.ID,
			Name:             h.Name,
			Description:      h.Description,
			Category:         h.Category,
			Enabled:          h.Enabled,
			Event:            h.Event,
			HandlerType:      h.Handler.Type,
			Capabilities:     append([]string(nil), h.Matcher.Capabilities...),
			Pattern:          h.Matcher.Pattern,
			HasSecrets:       h.HasSecrets() || s.repo.HasSecrets(h.ID),
			SecretEnvKeys:    append([]string(nil), h.SecretEnvKeys...),
			SecretHeaderKeys: append([]string(nil), h.SecretHeaderKeys...),
			ScriptCount:      len(scripts),
			LogicalKey:       h.LogicalKey,
			SourceRepoURL:    h.SourceRepoURL,
			Tags:             append([]string(nil), h.Tags...),
			SelectedAgents:   sel,
			PushedAgents:     pushed,
			UpdatedAt:        updatedAt,
		})
	}
	return out, nil
}

func (s *Service) GetHookDetail(id string) (*HookDetail, error) {
	h, err := s.repo.GetHook(id)
	if err != nil {
		return nil, err
	}
	scripts, _ := s.repo.ListScripts(h.ID)
	hasSecrets := h.HasSecrets() || s.repo.HasSecrets(h.ID)
	detail := &HookDetail{
		Hook:       *h,
		Scripts:    scripts,
		HookDir:    s.repo.HookDir(h.ID),
		HasSecrets: hasSecrets,
	}
	if hasSecrets {
		sec, secErr := s.repo.ReadSecrets(h.ID)
		if secErr != nil {
			if errors.Is(secErr, domain.ErrVaultLocked) || errors.Is(secErr, domain.ErrVaultNotInitialized) {
				detail.VaultLocked = true
			} else {
				return nil, secErr
			}
		} else if sec != nil {
			detail.SecretEnv = sec.Env
			detail.SecretHeaders = sec.Headers
		}
	}
	return detail, nil
}

func (s *Service) SaveHook(cmd SaveHookCommand) (*HookSummary, error) {
	h := cmd.Hook
	origID := domain.SanitizeHookID(cmd.OriginalID)

	// Normalize secret keys before validation so Env/Header overlap is stripped cleanly.
	var prev *domain.Hook
	if origID != "" {
		if existing, err := s.repo.GetHook(origID); err == nil {
			prev = existing
			h.CreatedAt = existing.CreatedAt
		}
	}
	if cmd.UpdateSecrets {
		h.SecretEnvKeys = mapKeysSorted(cmd.SecretEnv)
		if h.Handler.Type == domain.HandlerHTTP {
			h.SecretHeaderKeys = mapKeysSorted(cmd.SecretHeaders)
		} else {
			h.SecretHeaderKeys = nil
		}
	} else if prev != nil {
		// Preserve existing secret key metadata when caller didn't touch secrets.
		h.SecretEnvKeys = append([]string(nil), prev.SecretEnvKeys...)
		if h.Handler.Type == domain.HandlerHTTP {
			h.SecretHeaderKeys = append([]string(nil), prev.SecretHeaderKeys...)
		} else {
			h.SecretHeaderKeys = nil
		}
	}

	domain.NormalizeHook(&h)
	if err := h.Validate(); err != nil {
		return nil, err
	}

	isRename := origID != "" && origID != h.ID
	if (origID == "" || isRename) && !cmd.AllowOverwrite {
		if _, err := s.repo.GetHook(h.ID); err == nil {
			return nil, fmt.Errorf("%w: %s", domain.ErrHookExists, h.ID)
		}
	}

	// Pre-flight Vault check BEFORE mutating disk on rename so a locked vault never
	// causes deletion of origID/secrets.sfenc!
	var carrySecrets *domain.HookSecretPayload
	if isRename && !cmd.UpdateSecrets && s.repo.HasSecrets(origID) {
		sec, secErr := s.repo.ReadSecrets(origID)
		if secErr != nil {
			return nil, secErr
		}
		carrySecrets = sec
	}

	// When UpdateSecrets is true, build the clean payload and validate keys before writing hook.json.
	var nextSecrets *domain.HookSecretPayload
	if cmd.UpdateSecrets {
		secEnv := cleanStringMap(cmd.SecretEnv)
		var secHdrs map[string]string
		if h.Handler.Type == domain.HandlerHTTP {
			secHdrs = cleanStringMap(cmd.SecretHeaders)
		}
		for k := range secEnv {
			if !domain.IsValidEnvKey(k) {
				return nil, fmt.Errorf("%w: invalid secret env key %q", domain.ErrInvalidHook, k)
			}
		}
		nextSecrets = &domain.HookSecretPayload{
			Version: 1,
			Env:     secEnv,
			Headers: secHdrs,
		}
	}

	now := time.Now().UTC()
	if h.CreatedAt.IsZero() {
		h.CreatedAt = now
	}
	h.UpdatedAt = now

	// Serialize save/delete per hook ID so secrets + hook.json cannot interleave with DeleteHook.
	var summary *HookSummary
	saveErr := configfile.WithPathLock("hook-bundle:"+h.ID, func() error {
		// Write secrets first if updating/carrying non-empty secrets so a locked vault
		// fails cleanly before hook.json is written or origID is deleted.
		if cmd.UpdateSecrets && nextSecrets != nil && (len(nextSecrets.Env) > 0 || len(nextSecrets.Headers) > 0) {
			if err := s.repo.WriteSecrets(h.ID, nextSecrets); err != nil {
				return err
			}
		} else if carrySecrets != nil && (len(carrySecrets.Env) > 0 || len(carrySecrets.Headers) > 0) {
			if err := s.repo.WriteSecrets(h.ID, carrySecrets); err != nil {
				return err
			}
		}

		if err := s.repo.SaveHook(&h); err != nil {
			return err
		}

		if cmd.UpdateSecrets && (nextSecrets == nil || (len(nextSecrets.Env) == 0 && len(nextSecrets.Headers) == 0)) {
			if err := s.repo.DeleteSecrets(h.ID); err != nil {
				return err
			}
		}

		if isRename {
			scripts, listErr := s.repo.ListScripts(origID)
			if listErr != nil {
				return fmt.Errorf("list scripts of %s during rename: %w", origID, listErr)
			}
			for _, name := range scripts {
				content, rErr := s.repo.ReadScript(origID, name)
				if rErr != nil {
					return fmt.Errorf("read script %s/%s during rename: %w", origID, name, rErr)
				}
				if wErr := s.repo.WriteScript(h.ID, name, content); wErr != nil {
					return fmt.Errorf("copy script %s->%s/%s during rename: %w", origID, h.ID, name, wErr)
				}
			}
			if err := s.repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
				for agName, ts := range st.Targets {
					for i, sel := range ts.SelectedHookIDs {
						if sel == origID {
							ts.SelectedHookIDs[i] = h.ID
						}
					}
					ts.SelectedHookIDs = uniqueSorted(ts.SelectedHookIDs)
					for i, sig := range ts.ManagedSignatures {
						if sig.HookID == origID {
							ts.ManagedSignatures[i].HookID = h.ID
						}
					}
					st.Targets[agName] = ts
				}
				return nil
			}); err != nil {
				return err
			}
			if err := s.repo.DeleteHook(origID); err != nil {
				return err
			}
		}

		scripts, _ := s.repo.ListScripts(h.ID)
		summary = &HookSummary{
			ID:               h.ID,
			Name:             h.Name,
			Description:      h.Description,
			Category:         h.Category,
			Enabled:          h.Enabled,
			Event:            h.Event,
			HandlerType:      h.Handler.Type,
			Capabilities:     append([]string(nil), h.Matcher.Capabilities...),
			Pattern:          h.Matcher.Pattern,
			HasSecrets:       h.HasSecrets() || s.repo.HasSecrets(h.ID),
			SecretEnvKeys:    append([]string(nil), h.SecretEnvKeys...),
			SecretHeaderKeys: append([]string(nil), h.SecretHeaderKeys...),
			ScriptCount:      len(scripts),
			LogicalKey:       h.LogicalKey,
			SourceRepoURL:    h.SourceRepoURL,
			Tags:             append([]string(nil), h.Tags...),
			UpdatedAt:        h.UpdatedAt.UTC().Format(time.RFC3339),
		}
		return nil
	})
	return summary, saveErr
}

func (s *Service) DeleteHook(id string, removeFromAgents bool, targets []AgentTarget) error {
	cleanID := domain.SanitizeHookID(id)
	if cleanID == "" {
		return domain.ErrHookNotFound
	}
	var affectedTargets []string
	err := configfile.WithPathLock("hook-bundle:"+cleanID, func() error {
		hasScripts := false
		if scripts, lErr := s.repo.ListScripts(cleanID); lErr == nil && len(scripts) > 0 {
			hasScripts = true
		}

		hadAnyPushed := false
		if err := s.repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
			for agName, ts := range st.Targets {
				nextSel := make([]string, 0, len(ts.SelectedHookIDs))
				changed := false
				for _, sel := range ts.SelectedHookIDs {
					if sel == cleanID {
						changed = true
						continue
					}
					nextSel = append(nextSel, sel)
				}
				hasSig := false
				nextSigs := make([]domain.ManagedSignature, 0, len(ts.ManagedSignatures))
				for _, sig := range ts.ManagedSignatures {
					if sig.HookID == cleanID {
						hasSig = true
						hadAnyPushed = true
						changed = true
						// When removeFromAgents is false, detach the signature from management
						// so subsequent AutoPush reconciliations leave the retained native entry intact.
						if !removeFromAgents {
							continue
						}
					}
					nextSigs = append(nextSigs, sig)
				}
				if changed {
					ts.SelectedHookIDs = nextSel
					if !removeFromAgents {
						ts.ManagedSignatures = nextSigs
					}
					st.Targets[agName] = ts
					if hasSig || removeFromAgents {
						affectedTargets = append(affectedTargets, agName)
					}
				}
			}
			return nil
		}); err != nil {
			return err
		}

		if !removeFromAgents && hasScripts && hadAnyPushed {
			// Retain scripts/ on disk so detached native hooks referencing ${HOOK_DIR}/scripts/* keep working.
			return s.repo.DeleteHookKeepScripts(cleanID)
		}
		return s.repo.DeleteHook(cleanID)
	})
	if err != nil {
		return err
	}
	if removeFromAgents && len(affectedTargets) > 0 {
		for _, agName := range affectedTargets {
			_, _ = s.PushTarget(agName, false, targets)
		}
	}
	return nil
}

func (s *Service) SetHookEnabled(id string, enabled bool) (*HookSummary, error) {
	h, err := s.repo.GetHook(id)
	if err != nil {
		return nil, err
	}
	h.Enabled = enabled
	h.UpdatedAt = time.Now().UTC()
	if err := s.repo.SaveHook(h); err != nil {
		return nil, err
	}
	scripts, _ := s.repo.ListScripts(h.ID)
	return &HookSummary{
		ID:               h.ID,
		Name:             h.Name,
		Description:      h.Description,
		Category:         h.Category,
		Enabled:          h.Enabled,
		Event:            h.Event,
		HandlerType:      h.Handler.Type,
		Capabilities:     append([]string(nil), h.Matcher.Capabilities...),
		Pattern:          h.Matcher.Pattern,
		HasSecrets:       h.HasSecrets() || s.repo.HasSecrets(h.ID),
		SecretEnvKeys:    append([]string(nil), h.SecretEnvKeys...),
		SecretHeaderKeys: append([]string(nil), h.SecretHeaderKeys...),
		ScriptCount:      len(scripts),
		LogicalKey:       h.LogicalKey,
		SourceRepoURL:    h.SourceRepoURL,
		Tags:             append([]string(nil), h.Tags...),
		UpdatedAt:        h.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) ImportPreset(presetID string, overwrite bool) (*HookSummary, error) {
	preset, ok := domain.FindPreset(presetID)
	if !ok {
		return nil, fmt.Errorf("unknown hook preset %q", presetID)
	}
	return s.ImportHookBundle(preset.Hook, preset.Scripts, overwrite)
}

func (s *Service) ImportHookBundle(hook domain.Hook, scripts map[string]string, overwrite bool) (*HookSummary, error) {
	domain.NormalizeHook(&hook)
	if err := hook.Validate(); err != nil {
		return nil, err
	}
	if existing, err := s.repo.GetHook(hook.ID); err == nil {
		// Same logical hook (or no distinct logical key): honor overwrite flag.
		if existing.LogicalKey == hook.LogicalKey || hook.LogicalKey == "" || existing.LogicalKey == "" {
			if !overwrite {
				return nil, fmt.Errorf("%w: %s", domain.ErrHookExists, hook.ID)
			}
		} else {
			// Distinct repo bundle derived the same Hook.ID slug: allocate a collision-free ID
			// instead of overwriting or falsely skipping an unrelated hook.
			sum := sha256.Sum256([]byte(hook.LogicalKey))
			hook.ID = s.allocateUniqueHookID(hook.ID, hex.EncodeToString(sum[:3]))
		}
	}
	now := time.Now().UTC()
	hook.CreatedAt = now
	hook.UpdatedAt = now
	if err := s.repo.SaveHook(&hook); err != nil {
		return nil, err
	}
	for name, content := range scripts {
		if err := s.repo.WriteScript(hook.ID, name, content); err != nil {
			return nil, err
		}
	}
	scriptList, _ := s.repo.ListScripts(hook.ID)
	return &HookSummary{
		ID:               hook.ID,
		Name:             hook.Name,
		Description:      hook.Description,
		Category:         hook.Category,
		Enabled:          hook.Enabled,
		Event:            hook.Event,
		HandlerType:      hook.Handler.Type,
		Capabilities:     append([]string(nil), hook.Matcher.Capabilities...),
		Pattern:          hook.Matcher.Pattern,
		HasSecrets:       hook.HasSecrets(),
		ScriptCount:      len(scriptList),
		LogicalKey:       hook.LogicalKey,
		SourceRepoURL:    hook.SourceRepoURL,
		Tags:             append([]string(nil), hook.Tags...),
		UpdatedAt:        hook.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) ListScripts(hookID string) ([]string, error) {
	if _, err := s.repo.GetHook(hookID); err != nil {
		return nil, err
	}
	return s.repo.ListScripts(hookID)
}

func (s *Service) ReadScript(hookID, scriptName string) (string, error) {
	return s.repo.ReadScript(hookID, scriptName)
}

func (s *Service) SaveScript(hookID, scriptName, content string) error {
	h, err := s.repo.GetHook(hookID)
	if err != nil {
		return err
	}
	if err := s.repo.WriteScript(h.ID, scriptName, content); err != nil {
		return err
	}
	h.UpdatedAt = time.Now().UTC()
	return s.repo.SaveHook(h)
}

func (s *Service) DeleteScript(hookID, scriptName string) error {
	h, err := s.repo.GetHook(hookID)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteScript(h.ID, scriptName); err != nil {
		return err
	}
	h.UpdatedAt = time.Now().UTC()
	return s.repo.SaveHook(h)
}

func (s *Service) GetHookDir(hookID string) (string, error) {
	h, err := s.repo.GetHook(hookID)
	if err != nil {
		return "", err
	}
	return s.repo.HookDir(h.ID), nil
}

func (s *Service) ListTargetStatuses(targets []AgentTarget) ([]*TargetStatusView, error) {
	localState, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	out := make([]*TargetStatusView, 0, len(targets))
	for _, t := range targets {
		if !t.Enabled {
			continue
		}
		adapter := s.registry.ForAgent(t.Name, t.Custom)
		capInfo := adapter.Capability()
		st := localState.Targets[t.Name]
		status := s.EvaluateTargetStatus(capInfo.SupportsHooks, t.HooksConfigPath, st.SelectedHookIDs, st.LastPushedAt, st.LastPushedHash, st.LastError, st.SecretPushAllowed())
		lastPushed := ""
		if !st.LastPushedAt.IsZero() {
			lastPushed = st.LastPushedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, &TargetStatusView{
			AgentName:         t.Name,
			DisplayName:       t.Name,
			AgentKind:         capInfo.AgentKind,
			IsLocal:           true,
			HooksConfigPath:   strings.TrimSpace(t.HooksConfigPath),
			Custom:            t.Custom,
			Maturity:          capInfo.Maturity,
			SupportsHooks:     capInfo.SupportsHooks,
			BlockingSemantics: capInfo.BlockingSemantics,
			AutoPush:          st.AutoPush,
			AllowSecretPush:   st.SecretPushAllowed(),
			SelectedHookIDs:   append([]string(nil), st.SelectedHookIDs...),
			PushedHookIDs:     managedHookIDs(st.ManagedSignatures),
			Status:            status,
			ManagedCount:      len(st.ManagedSignatures),
			LastPushedAt:      lastPushed,
			LastError:         st.LastError,
			Warnings:          append([]domain.CompatibilityWarning(nil), st.Warnings...),
		})
	}
	return out, nil
}

func (s *Service) EvaluateTargetStatus(
	supportsHooks bool,
	configPath string,
	selectedHookIDs []string,
	lastPushedAt time.Time,
	lastPushedHash string,
	lastError string,
	allowSecretPush bool,
) string {
	if !supportsHooks || strings.TrimSpace(configPath) == "" {
		return domain.PushStatusUnsupported
	}
	if strings.TrimSpace(lastError) != "" {
		return domain.PushStatusError
	}
	if lastPushedAt.IsZero() {
		return domain.PushStatusNeverPushed
	}
	curHash, err := s.ComputeDesiredHash(selectedHookIDs, allowSecretPush)
	if err != nil {
		return domain.PushStatusPendingPush
	}
	if curHash != lastPushedHash {
		return domain.PushStatusPendingPush
	}
	return domain.PushStatusSynced
}

func (s *Service) SaveTargetConfig(agentName string, autoPush, allowSecretPush bool, selectedHookIDs []string, targets []AgentTarget) error {
	target, ok := findTarget(targets, agentName)
	if !ok {
		return fmt.Errorf("agent %q not found", agentName)
	}
	if err := s.repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
		cur := st.Targets[target.Name]
		cur.AutoPush = autoPush
		allow := allowSecretPush
		cur.AllowSecretPush = &allow
		if selectedHookIDs != nil {
			cur.SelectedHookIDs = uniqueSorted(selectedHookIDs)
		}
		st.Targets[target.Name] = cur
		return nil
	}); err != nil {
		return err
	}
	if autoPush {
		_, _ = s.PushTarget(target.Name, false, targets)
	}
	return nil
}

func (s *Service) SetHookTargets(hookID string, selectedLocalAgents []string, targets []AgentTarget) error {
	if _, err := s.repo.GetHook(hookID); err != nil {
		return err
	}
	wantSet := make(map[string]bool, len(selectedLocalAgents))
	for _, a := range selectedLocalAgents {
		wantSet[strings.TrimSpace(a)] = true
	}
	var autoPushTargets []string
	if err := s.repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
		for _, t := range targets {
			if !t.Enabled {
				continue
			}
			cur := st.Targets[t.Name]
			hasNow := containsString(cur.SelectedHookIDs, hookID)
			want := wantSet[t.Name]
			if hasNow == want {
				continue
			}
			if want {
				cur.SelectedHookIDs = uniqueSorted(append(cur.SelectedHookIDs, hookID))
			} else {
				cur.SelectedHookIDs = removeString(cur.SelectedHookIDs, hookID)
			}
			st.Targets[t.Name] = cur
			if cur.AutoPush {
				autoPushTargets = append(autoPushTargets, t.Name)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, ag := range autoPushTargets {
		_, _ = s.PushTarget(ag, false, targets)
	}
	return nil
}

func (s *Service) PreviewPushTarget(agentName string, targets []AgentTarget) (*PushTargetResult, error) {
	return s.applyTarget(agentName, false, true, targets)
}

func (s *Service) PushTarget(agentName string, forceOverwrite bool, targets []AgentTarget) (*PushTargetResult, error) {
	return s.applyTarget(agentName, forceOverwrite, false, targets)
}

// PushHookToTarget assigns hookID to agentName (if not already assigned) and
// immediately reconciles that agent's native hooks config.
func (s *Service) PushHookToTarget(hookID, agentName string, forceOverwrite bool, targets []AgentTarget) (*PushTargetResult, error) {
	cleanID := strings.TrimSpace(hookID)
	if cleanID == "" {
		return nil, fmt.Errorf("hook id is required")
	}
	h, err := s.repo.GetHook(cleanID)
	if err != nil {
		return nil, err
	}
	if !h.Enabled {
		return nil, fmt.Errorf("hook %q is disabled; enable it before pushing", h.ID)
	}
	target, ok := findTarget(targets, agentName)
	if !ok {
		return nil, fmt.Errorf("agent %q not found", agentName)
	}
	adapter := s.registry.ForAgent(target.Name, target.Custom)
	if !adapter.Capability().SupportsHooks {
		return &PushTargetResult{
			AgentName: target.Name,
			Success:   false,
			Error:     domain.ErrUnsupportedAgent.Error(),
		}, domain.ErrUnsupportedAgent
	}
	if strings.TrimSpace(target.HooksConfigPath) == "" {
		err := fmt.Errorf("agent %s has no hooksConfigPath configured", target.Name)
		return &PushTargetResult{AgentName: target.Name, Success: false, Error: err.Error()}, err
	}

	added := false
	if err := s.repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
		cur := st.Targets[target.Name]
		if !containsString(cur.SelectedHookIDs, h.ID) {
			cur.SelectedHookIDs = uniqueSorted(append(cur.SelectedHookIDs, h.ID))
			st.Targets[target.Name] = cur
			added = true
		}
		return nil
	}); err != nil {
		return nil, err
	}

	res, err := s.PushTarget(target.Name, forceOverwrite, targets)
	if err != nil && added {
		_ = s.repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
			cur := st.Targets[target.Name]
			cur.SelectedHookIDs = removeString(cur.SelectedHookIDs, h.ID)
			st.Targets[target.Name] = cur
			return nil
		})
	}
	return res, err
}

// RemoveHookFromTarget unassigns hookID from agentName and reconciles that
// agent's native hooks config so the hook's managed entries are removed.
func (s *Service) RemoveHookFromTarget(hookID, agentName string, forceOverwrite bool, targets []AgentTarget) (*PushTargetResult, error) {
	cleanID := strings.TrimSpace(hookID)
	if cleanID == "" {
		return nil, fmt.Errorf("hook id is required")
	}
	target, ok := findTarget(targets, agentName)
	if !ok {
		return nil, fmt.Errorf("agent %q not found", agentName)
	}
	adapter := s.registry.ForAgent(target.Name, target.Custom)
	if !adapter.Capability().SupportsHooks {
		return &PushTargetResult{
			AgentName: target.Name,
			Success:   false,
			Error:     domain.ErrUnsupportedAgent.Error(),
		}, domain.ErrUnsupportedAgent
	}
	if strings.TrimSpace(target.HooksConfigPath) == "" {
		err := fmt.Errorf("agent %s has no hooksConfigPath configured", target.Name)
		return &PushTargetResult{AgentName: target.Name, Success: false, Error: err.Error()}, err
	}

	wasSelected := false
	if err := s.repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
		cur := st.Targets[target.Name]
		if containsString(cur.SelectedHookIDs, cleanID) {
			cur.SelectedHookIDs = removeString(cur.SelectedHookIDs, cleanID)
			st.Targets[target.Name] = cur
			wasSelected = true
		}
		return nil
	}); err != nil {
		return nil, err
	}

	res, err := s.PushTarget(target.Name, forceOverwrite, targets)
	if err != nil && wasSelected {
		_ = s.repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
			cur := st.Targets[target.Name]
			cur.SelectedHookIDs = uniqueSorted(append(cur.SelectedHookIDs, cleanID))
			st.Targets[target.Name] = cur
			return nil
		})
	}
	return res, err
}

func managedHookIDs(sigs []domain.ManagedSignature) []string {
	if len(sigs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(sigs))
	for _, sig := range sigs {
		if id := strings.TrimSpace(sig.HookID); id != "" {
			ids = append(ids, id)
		}
	}
	return uniqueSorted(ids)
}

func (s *Service) SyncAutoPushTargets(targets []AgentTarget) ([]*PushTargetResult, error) {
	st, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	var results []*PushTargetResult
	for _, t := range targets {
		if !t.Enabled || strings.TrimSpace(t.HooksConfigPath) == "" {
			continue
		}
		ts, ok := st.Targets[t.Name]
		if !ok || !ts.AutoPush {
			continue
		}
		res, _ := s.PushTarget(t.Name, false, targets)
		if res != nil {
			results = append(results, res)
		}
	}
	return results, nil
}

func (s *Service) applyTarget(agentName string, forceOverwrite, dryRun bool, targets []AgentTarget) (*PushTargetResult, error) {
	target, ok := findTarget(targets, agentName)
	if !ok {
		return nil, fmt.Errorf("agent %q not found", agentName)
	}
	adapter := s.registry.ForAgent(target.Name, target.Custom)
	capInfo := adapter.Capability()
	if !capInfo.SupportsHooks {
		return &PushTargetResult{
			AgentName: target.Name,
			Success:   false,
			Error:     domain.ErrUnsupportedAgent.Error(),
		}, domain.ErrUnsupportedAgent
	}
	if strings.TrimSpace(target.HooksConfigPath) == "" {
		err := fmt.Errorf("agent %s has no hooksConfigPath configured", target.Name)
		return &PushTargetResult{AgentName: target.Name, Success: false, Error: err.Error()}, err
	}

	st, err := s.repo.LoadLocalState()
	if err != nil {
		return nil, err
	}
	ts := st.Targets[target.Name]

	allowSecretPush := ts.SecretPushAllowed()
	resolved, vaultLockedIDs, vaultWarnings, appliedHash, err := s.ResolveHooksForPushWithPolicy(ts.SelectedHookIDs, allowSecretPush, func(id string) string {
		return s.repo.HookDir(id)
	})
	if err != nil {
		return nil, err
	}

	applyRes, applyErr := adapter.ApplyHooks(gateway.ApplyRequest{
		ConfigPath:      target.HooksConfigPath,
		BackupDir:       s.backupDir,
		AgentName:       target.Name,
		TargetOS:        runtime.GOOS,
		Desired:         resolved,
		PrevManaged:     ts.ManagedSignatures,
		PreserveHookIDs: vaultLockedIDs,
		ForceOverwrite:  forceOverwrite,
		DryRun:          dryRun,
		AllowSecretPush: allowSecretPush,
	})
	if applyErr != nil {
		if !dryRun {
			_ = s.repo.UpdateLocalState(func(cur *domain.LocalHooksState) error {
				tstate := cur.Targets[target.Name]
				tstate.LastError = applyErr.Error()
				cur.Targets[target.Name] = tstate
				return nil
			})
		}
		return &PushTargetResult{
			AgentName: target.Name,
			Success:   false,
			Error:     applyErr.Error(),
			Warnings:  vaultWarnings,
		}, applyErr
	}

	allWarnings := append(vaultWarnings, applyRes.Warnings...)
	if !dryRun {
		// Record the hash of the exact snapshot that was resolved and applied above.
		// Only mark LastPushedHash == appliedHash when reconciliation completed cleanly
		// with no unresolved drift conflicts and no hooks skipped due to locked vault.
		pushedHash := appliedHash
		if len(applyRes.Conflicts) > 0 || len(vaultLockedIDs) > 0 {
			pushedHash = "incomplete:" + appliedHash
		}
		if err := s.repo.UpdateLocalState(func(cur *domain.LocalHooksState) error {
			tstate := cur.Targets[target.Name]
			tstate.ManagedSignatures = applyRes.ManagedSignatures
			tstate.Warnings = allWarnings
			tstate.LastError = ""
			tstate.LastPushedAt = time.Now().UTC()
			tstate.LastPushedHash = pushedHash
			cur.Targets[target.Name] = tstate
			return nil
		}); err != nil {
			return nil, err
		}
	}

	return &PushTargetResult{
		AgentName:    target.Name,
		Success:      len(applyRes.Conflicts) == 0,
		Conflicts:    applyRes.Conflicts,
		Warnings:     allWarnings,
		ManagedCount: len(applyRes.ManagedSignatures),
	}, nil
}

// ResolveHooksForPush expands selected enabled hooks assuming secret push is allowed.
func (s *Service) ResolveHooksForPush(selectedHookIDs []string, hookDirFn func(hookID string) string) ([]domain.ResolvedHook, []string, []domain.CompatibilityWarning, error) {
	resolved, locked, warnings, _, err := s.ResolveHooksForPushWithPolicy(selectedHookIDs, true, hookDirFn)
	return resolved, locked, warnings, err
}

// ResolveHooksForPushWithPolicy expands selected enabled hooks, applying allowSecretPush
// policy BEFORE checking vault-locked preservation so disabling Allow Secrets removes
// previously installed secret hooks even when the Master Password Vault is locked.
// It also returns the deterministic snapshot hash matching ComputeDesiredHash.
func (s *Service) ResolveHooksForPushWithPolicy(selectedHookIDs []string, allowSecretPush bool, hookDirFn func(hookID string) string) ([]domain.ResolvedHook, []string, []domain.CompatibilityWarning, string, error) {
	hasher := sha256.New()
	_, _ = hasher.Write([]byte(fmt.Sprintf("allowSecret=%t\n", allowSecretPush)))
	if len(selectedHookIDs) == 0 {
		return nil, nil, nil, hex.EncodeToString(hasher.Sum(nil))[:24], nil
	}
	var resolved []domain.ResolvedHook
	var vaultLockedIDs []string
	var warnings []domain.CompatibilityWarning

	for _, id := range uniqueSorted(selectedHookIDs) {
		h, err := s.repo.GetHook(id)
		if err != nil {
			continue
		}
		if !h.Enabled {
			continue
		}
		raw, _ := json.Marshal(h)
		_, _ = hasher.Write(raw)
		_, _ = hasher.Write([]byte{'\n'})
		if allowSecretPush {
			if fp := s.repo.SecretsFingerprint(h.ID); fp != "" {
				_, _ = hasher.Write([]byte("secrets:" + fp + "\n"))
			}
		}
		scripts, _ := s.repo.ListScripts(h.ID)
		for _, sc := range scripts {
			content, _ := s.repo.ReadScript(h.ID, sc)
			_, _ = hasher.Write([]byte(sc + ":" + content + "\n"))
		}

		rh := domain.ResolvedHook{
			Hook:    *h,
			HookDir: hookDirFn(h.ID),
			Scripts: scripts,
		}
		hasSec := h.HasSecrets() || s.repo.HasSecrets(h.ID)
		if hasSec {
			if !allowSecretPush {
				// Enforce secret opt-out before vault-lock preservation so disabled targets
				// cleanly remove secret hooks even while the Vault is locked.
				warnings = append(warnings, domain.CompatibilityWarning{
					HookID:   h.ID,
					HookName: h.Name,
					Code:     "secret_push_blocked",
					Message:  fmt.Sprintf("hook %q contains secrets and secret push is disabled for this target", h.Name),
				})
				continue
			}
			sec, secErr := s.repo.ReadSecrets(h.ID)
			if secErr != nil {
				if errors.Is(secErr, domain.ErrVaultLocked) || errors.Is(secErr, domain.ErrVaultNotInitialized) {
					vaultLockedIDs = append(vaultLockedIDs, h.ID)
					warnings = append(warnings, domain.CompatibilityWarning{
						HookID:   h.ID,
						HookName: h.Name,
						Code:     "vault_locked",
						Message:  fmt.Sprintf("hook %q skipped because Master Password Vault is locked (existing entry preserved)", h.Name),
					})
					continue
				}
				return nil, vaultLockedIDs, warnings, "", secErr
			}
			if sec != nil {
				rh.SecretEnv = sec.Env
				rh.SecretHeaders = sec.Headers
			}
		}
		resolved = append(resolved, rh)
	}
	return resolved, vaultLockedIDs, warnings, hex.EncodeToString(hasher.Sum(nil))[:24], nil
}

func (s *Service) ComputeDesiredHash(selectedHookIDs []string, allowSecretPush bool) (string, error) {
	hasher := sha256.New()
	_, _ = hasher.Write([]byte(fmt.Sprintf("allowSecret=%t\n", allowSecretPush)))
	for _, id := range uniqueSorted(selectedHookIDs) {
		h, err := s.repo.GetHook(id)
		if err != nil || !h.Enabled {
			continue
		}
		raw, _ := json.Marshal(h)
		_, _ = hasher.Write(raw)
		_, _ = hasher.Write([]byte{'\n'})
		if allowSecretPush {
			if fp := s.repo.SecretsFingerprint(h.ID); fp != "" {
				_, _ = hasher.Write([]byte("secrets:" + fp + "\n"))
			}
		}
		scripts, _ := s.repo.ListScripts(h.ID)
		for _, sc := range scripts {
			content, _ := s.repo.ReadScript(h.ID, sc)
			_, _ = hasher.Write([]byte(sc + ":" + content + "\n"))
		}
	}
	return hex.EncodeToString(hasher.Sum(nil))[:24], nil
}

func (s *Service) GetAgentPreview(target AgentTarget) (*AgentHooksPreview, error) {
	adapter := s.registry.ForAgent(target.Name, target.Custom)
	capInfo := adapter.Capability()
	if !capInfo.SupportsHooks || strings.TrimSpace(target.HooksConfigPath) == "" {
		return &AgentHooksPreview{
			AgentName:       target.Name,
			HooksConfigPath: strings.TrimSpace(target.HooksConfigPath),
			FileExists:      false,
			SupportsHooks:   capInfo.SupportsHooks,
			Maturity:        capInfo.Maturity,
			Hooks:           []domain.ObservedNativeHook{},
		}, nil
	}
	_, statErr := os.Stat(target.HooksConfigPath)
	fileExists := statErr == nil
	observed, readErr := adapter.ReadHooks(target.HooksConfigPath)
	parseErr := ""
	if readErr != nil {
		parseErr = readErr.Error()
	}
	st, _ := s.repo.LoadLocalState()
	managedMap := map[string]string{}
	if st != nil {
		for _, sig := range st.Targets[target.Name].ManagedSignatures {
			managedMap[sig.Signature] = sig.HookID
		}
	}
	return s.BuildAgentPreviewFromObserved(target.Name, target.HooksConfigPath, fileExists, capInfo, observed, managedMap, parseErr), nil
}

func (s *Service) BuildAgentPreviewFromObserved(
	agentName, configPath string,
	fileExists bool,
	capInfo domain.AgentCapability,
	observed []domain.ObservedNativeHook,
	managedBySig map[string]string,
	parseErr string,
) *AgentHooksPreview {
	out := make([]domain.ObservedNativeHook, 0, len(observed))
	for _, obs := range observed {
		obs.AgentName = agentName
		// Mask inline env secrets in preview output so plaintext secrets aren't leaked to UI.
		if strings.HasPrefix(strings.TrimSpace(obs.Command), "env ") {
			if idx := strings.Index(obs.Command, " sh -c "); idx > 0 {
				obs.Command = "env [REDACTED]" + obs.Command[idx:]
			}
		}
		if hid, ok := managedBySig[obs.Signature]; ok {
			obs.IsManaged = true
			obs.ManagedHookID = hid
		}
		out = append(out, obs)
	}
	return &AgentHooksPreview{
		AgentName:       agentName,
		HooksConfigPath: configPath,
		FileExists:      fileExists,
		SupportsHooks:   capInfo.SupportsHooks,
		Maturity:        capInfo.Maturity,
		ParseError:      parseErr,
		Hooks:           out,
	}
}

func (s *Service) ScanAllAgents(targets []AgentTarget) ([]domain.ObservedNativeHook, error) {
	var out []domain.ObservedNativeHook
	for _, t := range targets {
		if !t.Enabled || strings.TrimSpace(t.HooksConfigPath) == "" {
			continue
		}
		prev, err := s.GetAgentPreview(t)
		if err != nil || prev == nil {
			continue
		}
		for _, obs := range prev.Hooks {
			if !obs.IsManaged {
				out = append(out, obs)
			}
		}
	}
	return out, nil
}

// AdoptAgentHooks imports unmanaged native hooks from local agents into hookcatalog
// and atomically records each imported hook's original ManagedSignature + selects it
// on that target so the next reconcile replaces the native entry in place with zero duplication.
func (s *Service) AdoptAgentHooks(items []AdoptHookItem, targets []AgentTarget) (*AdoptResult, error) {
	if len(items) == 0 {
		return &AdoptResult{}, nil
	}
	previewCache := map[string]map[string]domain.ObservedNativeHook{}
	res := &AdoptResult{}

	for _, item := range items {
		target, ok := findTarget(targets, item.AgentName)
		if !ok {
			res.Skipped++
			continue
		}
		obsBySig, cached := previewCache[target.Name]
		if !cached {
			// Read raw observed hooks directly from adapter so we preserve full commands/headers/env.
			adapter := s.registry.ForAgent(target.Name, target.Custom)
			rawHooks, rErr := adapter.ReadHooks(target.HooksConfigPath)
			if rErr != nil {
				res.Skipped++
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", target.Name, rErr))
				continue
			}
			st, _ := s.repo.LoadLocalState()
			managedBySig := map[string]string{}
			if st != nil {
				for _, sig := range st.Targets[target.Name].ManagedSignatures {
					managedBySig[sig.Signature] = sig.HookID
				}
			}
			obsBySig = make(map[string]domain.ObservedNativeHook, len(rawHooks))
			for _, o := range rawHooks {
				o.AgentName = target.Name
				if hid, isM := managedBySig[o.Signature]; isM {
					o.IsManaged = true
					o.ManagedHookID = hid
				}
				obsBySig[o.Signature] = o
			}
			previewCache[target.Name] = obsBySig
		}
		obs, exists := obsBySig[item.Signature]
		if !exists || obs.IsManaged {
			res.Skipped++
			continue
		}
		if obs.CanonicalEvent == "" {
			res.Skipped++
			res.Errors = append(res.Errors, fmt.Sprintf("%s (%s): native event has no canonical HookEvent mapping; skipped", target.Name, obs.NativeEvent))
			continue
		}

		sigPrefix := obs.Signature
		if len(sigPrefix) > 6 {
			sigPrefix = sigPrefix[:6]
		}
		if sigPrefix == "" {
			sigPrefix = "native"
		}

		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = fmt.Sprintf("%s-%s-%s", target.Name, obs.NativeEvent, sigPrefix)
		}
		cat := strings.TrimSpace(item.Category)
		if cat == "" {
			cat = "Adopted"
		}

		cmdToSave := obs.Command
		bundledScripts := map[string]string{}
		if obs.HandlerType == domain.HandlerCommand && domain.ContainsMachineHomePath(cmdToSave) {
			rewritten, scripts := bundleHomeScriptsInCommand(cmdToSave)
			cmdToSave = rewritten
			bundledScripts = scripts
		}

		// Classify sensitive headers/env so credentials are encrypted in Vault rather than
		// persisted in plaintext synced hook.json. Refuse adoption when credentials exist
		// and cannot be protected (locked/uninitialized vault or credential-bearing command text).
		plainHeaders, secretHeaders := splitSensitiveMap(obs.Headers)
		plainEnv, secretEnv := splitSensitiveMap(obs.Env)
		if obs.HandlerType == domain.HandlerCommand && commandLooksCredentialBearing(cmdToSave) {
			res.Skipped++
			res.Errors = append(res.Errors, fmt.Sprintf("%s (%s): command appears to contain inline credentials/secrets; move secrets to SecretEnv after creating manually", target.Name, obs.NativeEvent))
			continue
		}

		id := domain.SanitizeHookID(name)
		if id == "" {
			id = "adopted-" + sigPrefix
		}
		id = s.allocateUniqueHookID(id, sigPrefix)

		h := domain.Hook{
			ID:          id,
			Name:        name,
			Description: fmt.Sprintf("Adopted from %s (%s)", target.Name, obs.NativeEvent),
			Category:    cat,
			Enabled:     true,
			Event:       obs.CanonicalEvent,
			Matcher:     domain.HookMatcher{Pattern: obs.Matcher},
			Handler: domain.HookHandler{
				Type:       obs.HandlerType,
				Command:    cmdToSave,
				URL:        obs.URL,
				Headers:    plainHeaders,
				Prompt:     obs.Prompt,
				TimeoutSec: obs.TimeoutSec,
				FailClosed: obs.FailClosed,
			},
			Env:              plainEnv,
			SecretEnvKeys:    mapKeysSorted(secretEnv),
			SecretHeaderKeys: mapKeysSorted(secretHeaders),
			LogicalKey:       "local:" + id,
		}
		domain.NormalizeHook(&h)
		if err := h.Validate(); err != nil {
			res.Skipped++
			res.Errors = append(res.Errors, fmt.Sprintf("%s (%s): %v", target.Name, obs.NativeEvent, err))
			continue
		}

		if len(secretEnv) > 0 || len(secretHeaders) > 0 {
			if secErr := s.repo.WriteSecrets(h.ID, &domain.HookSecretPayload{
				Version: 1,
				Env:     secretEnv,
				Headers: secretHeaders,
			}); secErr != nil {
				res.Skipped++
				res.Errors = append(res.Errors, fmt.Sprintf("%s (%s): cannot protect sensitive headers/env (%v); unlock Vault and retry", target.Name, obs.NativeEvent, secErr))
				continue
			}
		}

		now := time.Now().UTC()
		h.CreatedAt = now
		h.UpdatedAt = now
		if err := s.repo.SaveHook(&h); err != nil {
			if len(secretEnv) > 0 || len(secretHeaders) > 0 {
				_ = s.repo.DeleteSecrets(h.ID)
			}
			res.Skipped++
			res.Errors = append(res.Errors, fmt.Sprintf("%s (%s): %v", target.Name, obs.NativeEvent, err))
			continue
		}
		for scName, scBody := range bundledScripts {
			_ = s.repo.WriteScript(h.ID, scName, scBody)
		}

		// Persist local managed signature immediately per imported hook so partial batch failures
		// never break the closed-loop guarantee.
		safeTarget := cmdToSave
		if obs.HandlerType == domain.HandlerHTTP {
			safeTarget = obs.URL
		} else if obs.HandlerType == domain.HandlerPrompt {
			safeTarget = obs.Prompt
		}
		if err := s.repo.UpdateLocalState(func(st *domain.LocalHooksState) error {
			ts := st.Targets[target.Name]
			ts.SelectedHookIDs = uniqueSorted(append(ts.SelectedHookIDs, h.ID))
			ts.ManagedSignatures = append(ts.ManagedSignatures, domain.ManagedSignature{
				HookID:      h.ID,
				NativeEvent: obs.NativeEvent,
				Matcher:     obs.Matcher,
				HandlerType: string(obs.HandlerType),
				Target:      safeTarget,
				Signature:   obs.Signature,
			})
			st.Targets[target.Name] = ts
			return nil
		}); err != nil {
			return res, err
		}

		res.Imported++
		res.HookIDs = append(res.HookIDs, h.ID)
	}

	return res, nil
}

func (s *Service) allocateUniqueHookID(baseID, suffix string) string {
	if _, err := s.repo.GetHook(baseID); err != nil {
		return baseID
	}
	prefix := baseID
	if len(prefix) > 55 {
		prefix = strings.TrimRight(prefix[:55], "-_")
	}
	cand := domain.SanitizeHookID(prefix + "-" + suffix)
	if _, err := s.repo.GetHook(cand); err != nil {
		return cand
	}
	for i := 2; i < 100; i++ {
		next := domain.SanitizeHookID(fmt.Sprintf("%s-%s-%d", prefix, suffix, i))
		if _, err := s.repo.GetHook(next); err != nil {
			return next
		}
	}
	return domain.SanitizeHookID(fmt.Sprintf("%s-%d", prefix, time.Now().Unix()%100000))
}

// bundleHomeScriptsInCommand looks for readable script file paths under a home directory
// in a native hook command, copies them into the bundle scripts map, and rewrites the
// path to ${HOOK_DIR}/scripts/<basename> so adopted hooks obey the Path Persistence Rule.
func bundleHomeScriptsInCommand(cmd string) (string, map[string]string) {
	scripts := map[string]string{}
	rewritten := cmd
	for _, token := range strings.Fields(cmd) {
		clean := strings.Trim(token, `"'`)
		if !domain.ContainsMachineHomePath(clean) {
			continue
		}
		info, err := os.Stat(clean)
		if err != nil || info.IsDir() || info.Size() > repository.MaxScriptSizeBytes {
			continue
		}
		data, err := os.ReadFile(clean)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		base := filepath.Base(clean)
		if domain.ValidateScriptName(base) != nil {
			continue
		}
		scripts[base] = string(data)
		rewritten = strings.ReplaceAll(rewritten, clean, "${HOOK_DIR}/scripts/"+base)
	}
	return rewritten, scripts
}

// DryRunHook runs a hook in a temporary sandbox directory with isolated minimal env,
// hard timeout cap (min(timeout, 30s)), bounded output buffers, process group cleanup,
// concurrency & rate limiting, and single-pass secret output masking.
func (s *Service) DryRunHook(ctx context.Context, req domain.DryRunRequest) (*domain.DryRunResult, error) {
	// Validate HookID BEFORE consuming rate-limit quota.
	h, err := s.repo.GetHook(req.HookID)
	if err != nil {
		return nil, err
	}

	if s.minDryRunInterval > 0 {
		s.dryRunMu.Lock()
		if !s.lastDryRunAt.IsZero() && time.Since(s.lastDryRunAt) < s.minDryRunInterval {
			s.dryRunMu.Unlock()
			return nil, domain.ErrRateLimited
		}
		s.lastDryRunAt = time.Now()
		s.dryRunMu.Unlock()
	}

	// Enforce bounded concurrency for dry-run executions.
	select {
	case s.dryRunSem <- struct{}{}:
		defer func() { <-s.dryRunSem }()
	default:
		return nil, domain.ErrRateLimited
	}

	var secretEnv, secretHeaders map[string]string
	var secretsToMask []string
	if h.HasSecrets() || s.repo.HasSecrets(h.ID) {
		sec, secErr := s.repo.ReadSecrets(h.ID)
		if secErr != nil {
			return nil, secErr
		}
		if sec != nil {
			secretEnv = sec.Env
			secretHeaders = sec.Headers
			for _, v := range sec.Env {
				if v != "" {
					secretsToMask = append(secretsToMask, v)
				}
			}
			for _, v := range sec.Headers {
				if v != "" {
					secretsToMask = append(secretsToMask, v)
				}
			}
		}
	}

	stdinPayload := strings.TrimSpace(req.StdinJSON)
	if stdinPayload == "" {
		stdinPayload = DefaultDryRunStdin(h.Event)
	}

	timeoutSec := req.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = h.Handler.TimeoutSec
	}
	if timeoutSec <= 0 {
		timeoutSec = 10
	}
	if timeoutSec > 30 {
		timeoutSec = 30
	}

	start := time.Now()
	switch h.Handler.Type {
	case domain.HandlerPrompt:
		rendered := fmt.Sprintf("Event: %s\nPrompt:\n%s\n\nStdin Context:\n%s", h.Event, h.Handler.Prompt, stdinPayload)
		maskedOut, count := maskSecrets(rendered, secretsToMask)
		return &domain.DryRunResult{
			ExitCode:           0,
			Stdout:             maskedOut,
			DurationMs:         time.Since(start).Milliseconds(),
			Simulated:          true,
			MaskedSecretsCount: count,
			Notes:              "Prompt hooks are statically validated and previewed locally (SkillFlow has no built-in LLM runtime).",
		}, nil

	case domain.HandlerHTTP:
		headers := mergeStringMaps(h.Handler.Headers, secretHeaders)
		if !req.ExecuteHTTP {
			preview := fmt.Sprintf("DRY-RUN VALIDATION ONLY (executeHttp=false)\nPOST %s\nHeaders: %d configured\nBody:\n%s", h.Handler.URL, len(headers), stdinPayload)
			maskedOut, count := maskSecrets(preview, secretsToMask)
			return &domain.DryRunResult{
				ExitCode:           0,
				Stdout:             maskedOut,
				DurationMs:         time.Since(start).Milliseconds(),
				Simulated:          true,
				MaskedSecretsCount: count,
				Notes:              "HTTP webhook validated without sending a network request. Enable 'Send real HTTP request' to test live delivery.",
			}, nil
		}
		reqCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
		defer cancel()
		httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, h.Handler.URL, strings.NewReader(stdinPayload))
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			httpReq.Header.Set(k, v)
		}
		// Never follow cross-origin redirects that could leak custom SecretHeaders (e.g. X-API-Key).
		client := &http.Client{
			Timeout: time.Duration(timeoutSec) * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		resp, err := client.Do(httpReq)
		if err != nil {
			maskedErr, count := maskSecrets(err.Error(), secretsToMask)
			return &domain.DryRunResult{
				ExitCode:           1,
				Stderr:             maskedErr,
				DurationMs:         time.Since(start).Milliseconds(),
				MaskedSecretsCount: count,
			}, nil
		}
		defer resp.Body.Close()
		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		if readErr != nil {
			maskedErr, count := maskSecrets(fmt.Sprintf("read HTTP response body failed: %v", readErr), secretsToMask)
			return &domain.DryRunResult{
				ExitCode:           1,
				Stderr:             maskedErr,
				DurationMs:         time.Since(start).Milliseconds(),
				HTTPStatus:         resp.StatusCode,
				MaskedSecretsCount: count,
			}, nil
		}
		maskedBody, count := maskSecrets(string(bodyBytes), secretsToMask)
		blocked := resp.StatusCode == http.StatusForbidden || strings.Contains(maskedBody, `"permissionDecision":"deny"`) || strings.Contains(maskedBody, `"permissionDecision": "deny"`)
		exitCode := 0
		if blocked {
			exitCode = 2
		} else if resp.StatusCode >= 400 {
			exitCode = 1
		}
		return &domain.DryRunResult{
			ExitCode:           exitCode,
			Stdout:             maskedBody,
			DurationMs:         time.Since(start).Milliseconds(),
			HTTPStatus:         resp.StatusCode,
			MaskedSecretsCount: count,
			Blocked:            blocked,
		}, nil

	default: // HandlerCommand
		tmpDir, err := os.MkdirTemp("", "sf-hook-test-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmpDir)

		hookDir := s.repo.HookDir(h.ID)
		scripts, _ := s.repo.ListScripts(h.ID)
		cmdTemplate := adaptDryRunCommandForLocalOS(h.Handler.Command, scripts)
		expandedCmd := domain.ExpandHookDir(cmdTemplate, hookDir)

		runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
		defer cancel()

		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(runCtx, "cmd", "/C", expandedCmd)
		} else {
			cmd = exec.CommandContext(runCtx, "sh", "-c", expandedCmd)
		}
		cmd.Dir = tmpDir
		cmd.Stdin = strings.NewReader(stdinPayload)
		cmd.Env = buildIsolatedEnv(hookDir, h.Env, secretEnv)

		stdoutBuf := newLimitedBuffer(maxDryRunOutputBytes)
		stderrBuf := newLimitedBuffer(maxDryRunOutputBytes)
		cmd.Stdout = stdoutBuf
		cmd.Stderr = stderrBuf

		runErr := runDryRunCmd(runCtx, cmd)
		exitCode := 0
		if runErr != nil {
			if runCtx.Err() == context.DeadlineExceeded {
				exitCode = 124
				_, _ = stderrBuf.Write([]byte(fmt.Sprintf("\nhook dry-run timed out after %ds", timeoutSec)))
			} else if exitErr, ok := runErr.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = 1
				_, _ = stderrBuf.Write([]byte(runErr.Error()))
			}
		}

		maskedOut, c1 := maskSecrets(stdoutBuf.String(), secretsToMask)
		maskedErr, c2 := maskSecrets(stderrBuf.String(), secretsToMask)
		blocked := exitCode == 2 || strings.Contains(maskedOut, `"permissionDecision":"deny"`) || strings.Contains(maskedOut, `"permissionDecision": "deny"`)

		return &domain.DryRunResult{
			ExitCode:           exitCode,
			Stdout:             maskedOut,
			Stderr:             maskedErr,
			DurationMs:         time.Since(start).Milliseconds(),
			MaskedSecretsCount: c1 + c2,
			Blocked:            blocked,
			Notes:              "Executed trusted hook command on the SkillFlow host in a temporary working directory (not a security sandbox).",
		}, nil
	}
}

func adaptDryRunCommandForLocalOS(cmd string, scripts []string) string {
	if runtime.GOOS != "windows" {
		return cmd
	}
	trimmed := strings.TrimSpace(cmd)
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "sh ") && !strings.HasPrefix(lower, "bash ") {
		return cmd
	}
	for _, sc := range scripts {
		if !strings.HasSuffix(strings.ToLower(sc), ".sh") {
			continue
		}
		ps1 := strings.TrimSuffix(sc, path.Ext(sc)) + ".ps1"
		for _, cand := range scripts {
			if !strings.EqualFold(cand, ps1) {
				continue
			}
			for _, sep := range []string{"scripts/" + sc, `scripts\` + sc} {
				idx := strings.Index(trimmed, sep)
				if idx < 0 {
					continue
				}
				after := trimmed[idx+len(sep):]
				if strings.HasPrefix(after, `"`) || strings.HasPrefix(after, `'`) {
					after = after[1:]
				}
				after = strings.TrimSpace(after)
				base := fmt.Sprintf(`powershell -NoProfile -ExecutionPolicy Bypass -File "${HOOK_DIR}\scripts\%s"`, cand)
				if after != "" {
					return base + " " + after
				}
				return base
			}
		}
	}
	return cmd
}

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func newLimitedBuffer(limit int) *limitedBuffer {
	return &limitedBuffer{limit: limit}
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	total := len(p)
	if b.buf.Len() < b.limit {
		remaining := b.limit - b.buf.Len()
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
			b.truncated = true
		} else {
			_, _ = b.buf.Write(p)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return total, nil
}

func (b *limitedBuffer) String() string {
	if b.truncated {
		return b.buf.String() + "\n...[output truncated]"
	}
	return b.buf.String()
}

func DefaultDryRunStdin(ev domain.HookEvent) string {
	switch ev {
	case domain.EventPreToolUse:
		return `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"echo hello","file_path":"example.go","content":"package main"}}`
	case domain.EventPostToolUse:
		return `{"hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"example.go","content":"package main"}}`
	case domain.EventUserPromptSubmit:
		return `{"hook_event_name":"UserPromptSubmit","prompt":"Help me refactor this function"}`
	case domain.EventPermissionRequest:
		return `{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"git status"}}`
	case domain.EventSessionStart:
		return `{"hook_event_name":"SessionStart","session_id":"dry-run-session"}`
	case domain.EventSessionEnd:
		return `{"hook_event_name":"SessionEnd","session_id":"dry-run-session"}`
	case domain.EventStop:
		return `{"hook_event_name":"Stop","session_id":"dry-run-session","reason":"completed"}`
	case domain.EventError:
		return `{"hook_event_name":"PostToolUseFailure","tool_name":"Bash","error":"exit status 1"}`
	default:
		return `{"hook_event_name":"test","session_id":"dry-run-session"}`
	}
}

func buildIsolatedEnv(hookDir string, hookEnv, secretEnv map[string]string) []string {
	var keepKeys []string
	if runtime.GOOS == "windows" {
		keepKeys = []string{"PATH", "SYSTEMROOT", "COMSPEC", "PATHEXT", "TEMP", "TMP", "WINDIR"}
	} else {
		keepKeys = []string{"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL"}
	}
	envMap := map[string]string{}
	for _, k := range keepKeys {
		if v, ok := os.LookupEnv(k); ok {
			envMap[k] = v
		}
	}
	envMap["HOOK_DIR"] = hookDir
	for k, v := range hookEnv {
		envMap[k] = domain.ExpandHookDir(v, hookDir)
	}
	for k, v := range secretEnv {
		envMap[k] = v
	}
	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+envMap[k])
	}
	return out
}

// maskSecrets performs single-pass longest-first redaction so short secrets that
// happen to be substrings of "[REDACTED]" never corrupt already-redacted output.
func maskSecrets(text string, secrets []string) (string, int) {
	if text == "" || len(secrets) == 0 {
		return text, 0
	}
	seen := map[string]bool{}
	uniq := make([]string, 0, len(secrets))
	for _, s := range secrets {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		uniq = append(uniq, s)
	}
	if len(uniq) == 0 {
		return text, 0
	}
	sort.Slice(uniq, func(i, j int) bool { return len(uniq[i]) > len(uniq[j]) })

	pairs := make([]string, 0, len(uniq)*2)
	for _, s := range uniq {
		pairs = append(pairs, s, "[REDACTED]")
	}
	replacer := strings.NewReplacer(pairs...)
	out := replacer.Replace(text)
	// Count net redactions introduced.
	before := strings.Count(text, "[REDACTED]")
	after := strings.Count(out, "[REDACTED]")
	count := after - before
	if count < 0 {
		count = 0
	}
	return out, count
}

func findTarget(targets []AgentTarget, name string) (AgentTarget, bool) {
	trimmed := strings.TrimSpace(name)
	for _, t := range targets {
		if strings.EqualFold(t.Name, trimmed) {
			return t, true
		}
	}
	return AgentTarget{}, false
}

func appendUnique(items []string, item string) []string {
	for _, s := range items {
		if s == item {
			return items
		}
	}
	return append(items, item)
}

func uniqueSorted(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(items))
	for _, s := range items {
		v := strings.TrimSpace(s)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func containsString(items []string, target string) bool {
	for _, s := range items {
		if s == target {
			return true
		}
	}
	return false
}

func removeString(items []string, target string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if s != target {
			out = append(out, s)
		}
	}
	return out
}

func mapKeysSorted(m map[string]string) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k, v := range m {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(k))
		}
	}
	sort.Strings(out)
	return out
}

var (
	sensitiveKeyRe = regexp.MustCompile(`(?i)(auth|token|secret|key|pass|cookie|cred|bearer|private|session|jwt|sig)`)
	sensitiveValRe = regexp.MustCompile(`(?i)(^bearer\s+|^basic\s+|AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9]{20,}|-----BEGIN\s+[A-Z ]*PRIVATE KEY-----)`)
	cmdSecretRe    = regexp.MustCompile(`(?i)(AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9]{20,}|-----BEGIN\s+[A-Z ]*PRIVATE KEY-----|Authorization:\s*[^\s"']+|Bearer\s+[A-Za-z0-9._\-]{8,}|\b[A-Za-z0-9_]*(TOKEN|SECRET|PASSWORD|API_KEY|AUTH_KEY)[A-Za-z0-9_]*=[^\s&;]+)`)
)

func splitSensitiveMap(in map[string]string) (map[string]string, map[string]string) {
	if len(in) == 0 {
		return nil, nil
	}
	plain := map[string]string{}
	secret := map[string]string{}
	for k, v := range in {
		if sensitiveKeyRe.MatchString(k) || sensitiveValRe.MatchString(strings.TrimSpace(v)) {
			secret[k] = v
		} else {
			plain[k] = v
		}
	}
	if len(plain) == 0 {
		plain = nil
	}
	if len(secret) == 0 {
		secret = nil
	}
	return plain, secret
}

func commandLooksCredentialBearing(cmd string) bool {
	return cmdSecretRe.MatchString(cmd)
}

func cleanStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		kk := strings.TrimSpace(k)
		if kk != "" && strings.TrimSpace(v) != "" {
			out[kk] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func mergeStringMaps(base, extra map[string]string) map[string]string {
	if len(base) == 0 && len(extra) == 0 {
		return nil
	}
	out := make(map[string]string, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func (s *Service) Repo() repository.HookRepository {
	return s.repo
}

func (s *Service) ScriptDir(hookID string) string {
	return filepath.Join(s.repo.HookDir(hookID), "scripts")
}
