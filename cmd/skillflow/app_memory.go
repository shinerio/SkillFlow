package main

import (
	"fmt"
	"path/filepath"
	"time"

	memorydomain "github.com/shinerio/skillflow/core/memorycatalog/domain"
	memoryeditor "github.com/shinerio/skillflow/core/memorycatalog/infra/editor"
	"github.com/shinerio/skillflow/core/orchestration"
	"github.com/shinerio/skillflow/core/platform/eventbus"
	"github.com/shinerio/skillflow/core/shared/targetkey"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ── DTOs ────────────────────────────────────────────────────────────────────

// MainMemoryDTO is returned to the frontend for main memory.
type MainMemoryDTO struct {
	Content   string `json:"content"`
	UpdatedAt string `json:"updatedAt"` // RFC3339
}

// ModuleMemoryDTO is returned to the frontend for a module memory.
type ModuleMemoryDTO struct {
	Name      string `json:"name"`
	Content   string `json:"content"`
	Enabled   bool   `json:"enabled"`
	UpdatedAt string `json:"updatedAt"` // RFC3339
}

// MemoryPushConfigDTO is returned to the frontend for per-agent push config.
type MemoryPushConfigDTO struct {
	AgentType string `json:"agentType"`
	Mode      string `json:"mode"` // "merge" or "takeover"
	AutoPush  bool   `json:"autoPush"`
}

// PushStatusDTO is returned to the frontend for per-agent push status.
type PushStatusDTO struct {
	AgentType string `json:"agentType"`
	Status    string `json:"status"` // "synced" | "pendingPush" | "neverPushed"
}

// PushResultDTO is returned to the frontend for a single push result.
type PushResultDTO struct {
	AgentType string `json:"agentType"`
	Success   bool   `json:"success"`
	Error     string `json:"error,omitempty"`
}

// ── Main memory ──────────────────────────────────────────────────────────────

// GetMainMemory returns the current main memory content.
func (a *App) GetMainMemory() (*MainMemoryDTO, error) {
	m, err := a.memoryService.GetMainMemory()
	if err != nil {
		return nil, err
	}
	return &MainMemoryDTO{
		Content:   m.Content,
		UpdatedAt: m.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

// SaveMainMemory saves main memory content and returns the updated entity.
func (a *App) SaveMainMemory(content string) (*MainMemoryDTO, error) {
	m, err := a.memoryService.SaveMainMemory(content)
	if err != nil {
		return nil, err
	}
	a.emitMemoryEvent(EventMemoryContentChanged, map[string]interface{}{
		"type": "main",
	})
	if err := a.syncMemoryToAutoPushAgents(); err != nil {
		a.logErrorf("memory auto sync failed after save main memory: %v", err)
	}
	return &MainMemoryDTO{
		Content:   m.Content,
		UpdatedAt: m.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

// ── Module memories ──────────────────────────────────────────────────────────

// ListModuleMemories returns all module memories sorted by name.
func (a *App) ListModuleMemories() ([]*ModuleMemoryDTO, error) {
	modules, err := a.memoryService.ListModules()
	if err != nil {
		return nil, err
	}
	dtos := make([]*ModuleMemoryDTO, 0, len(modules))
	for _, m := range modules {
		dtos = append(dtos, &ModuleMemoryDTO{
			Name:      m.Name,
			Content:   m.Content,
			Enabled:   m.Enabled,
			UpdatedAt: m.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return dtos, nil
}

// CreateModuleMemory creates a new module memory.
func (a *App) CreateModuleMemory(name, content string) (*ModuleMemoryDTO, error) {
	m, err := a.memoryService.CreateModule(name, content)
	if err != nil {
		return nil, err
	}
	a.emitMemoryEvent(EventMemoryContentChanged, map[string]interface{}{
		"type": "module",
		"name": name,
	})
	if err := a.syncMemoryToAutoPushAgents(); err != nil {
		a.logErrorf("memory auto sync failed after create module: module=%s err=%v", name, err)
	}
	return &ModuleMemoryDTO{
		Name:      m.Name,
		Content:   m.Content,
		Enabled:   m.Enabled,
		UpdatedAt: m.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

// SaveModuleMemory saves module content.
func (a *App) SaveModuleMemory(name, content string) (*ModuleMemoryDTO, error) {
	m, err := a.memoryService.SaveModule(name, content)
	if err != nil {
		return nil, err
	}
	a.emitMemoryEvent(EventMemoryContentChanged, map[string]interface{}{
		"type": "module",
		"name": name,
	})
	if err := a.syncMemoryToAutoPushAgents(); err != nil {
		a.logErrorf("memory auto sync failed after save module: module=%s err=%v", name, err)
	}
	return &ModuleMemoryDTO{
		Name:      m.Name,
		Content:   m.Content,
		Enabled:   m.Enabled,
		UpdatedAt: m.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

// DeleteModuleMemory deletes a module memory and auto-syncs enabled agents.
func (a *App) DeleteModuleMemory(name string) error {
	if err := a.memoryService.DeleteModule(name); err != nil {
		return err
	}
	a.emitMemoryEvent(EventMemoryContentChanged, map[string]interface{}{
		"type": "module",
		"name": name,
	})
	if err := a.syncMemoryToAutoPushAgents(); err != nil {
		a.logErrorf("memory auto sync failed after delete module: module=%s err=%v", name, err)
	}
	return nil
}

// SetModuleMemoryEnabled updates a module's global enabled state and auto-syncs enabled agents.
func (a *App) SetModuleMemoryEnabled(name string, enabled bool) (*ModuleMemoryDTO, error) {
	m, err := a.memoryService.SetModuleEnabled(name, enabled)
	if err != nil {
		return nil, err
	}
	a.emitMemoryEvent(EventMemoryContentChanged, map[string]interface{}{
		"type": "module",
		"name": name,
	})
	if err := a.syncMemoryToAutoPushAgents(); err != nil {
		a.logErrorf("memory auto sync failed after set module enabled: module=%s enabled=%t err=%v", name, enabled, err)
		return nil, fmt.Errorf("module enabled state saved locally but memory auto sync failed: %w", err)
	}
	return &ModuleMemoryDTO{
		Name:      m.Name,
		Content:   m.Content,
		Enabled:   m.Enabled,
		UpdatedAt: m.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

// ── Push configuration ────────────────────────────────────────────────────────

// SaveMemoryPushConfig saves push configuration for an agent (local or remote).
func (a *App) SaveMemoryPushConfig(agentType, mode string, autoPush bool) error {
	if ref := targetkey.Parse(agentType); !ref.IsLocal() {
		ctx, cancel := a.remoteOpContext(30 * time.Second)
		defer cancel()
		return orchestration.NewRemoteMemoryOps(a.ensureRemoteHosts()).SavePushConfig(ctx, a.memoryPushService, ref.Key(), mode, autoPush)
	}
	cfg := memorydomain.MemoryPushConfig{
		AgentType: agentType,
		Mode:      memorydomain.PushMode(mode),
		AutoPush:  autoPush,
	}
	if err := a.memoryService.SavePushConfig(cfg); err != nil {
		return err
	}
	if !autoPush {
		return nil
	}
	if err := a.memoryPushService.PushToAgent(agentType); err != nil {
		return err
	}
	return nil
}

// GetAllMemoryPushConfigs returns push configurations for all local and remote agents.
func (a *App) GetAllMemoryPushConfigs() ([]*MemoryPushConfigDTO, error) {
	cfgs, err := a.memoryService.GetAllPushConfigs()
	if err != nil {
		return nil, err
	}
	dtos := make([]*MemoryPushConfigDTO, 0, len(cfgs))
	for _, c := range cfgs {
		dtos = append(dtos, &MemoryPushConfigDTO{
			AgentType: c.AgentType,
			Mode:      string(c.Mode),
			AutoPush:  c.AutoPush,
		})
	}
	for _, rc := range orchestration.NewRemoteMemoryOps(a.ensureRemoteHosts()).GetAllPushConfigs() {
		dtos = append(dtos, &MemoryPushConfigDTO{
			AgentType: rc.AgentType,
			Mode:      string(rc.Mode),
			AutoPush:  rc.AutoPush,
		})
	}
	return dtos, nil
}

// ── Push operations ───────────────────────────────────────────────────────────

// PushSelectedMemory pushes main memory plus the selected modules to local and/or remote agents.
func (a *App) PushSelectedMemory(agentTypes []string, moduleNames []string, mode string) ([]*PushResultDTO, error) {
	localKeys, remoteKeys := splitTargetKeys(agentTypes)
	dtos := make([]*PushResultDTO, 0, len(agentTypes))

	if len(localKeys) > 0 {
		results, err := a.memoryPushService.PushSelection(localKeys, moduleNames, memorydomain.PushMode(mode))
		if err != nil {
			return nil, err
		}
		for _, r := range results {
			errStr := ""
			if r.Error != nil {
				errStr = r.Error.Error()
			}
			dtos = append(dtos, &PushResultDTO{
				AgentType: r.AgentType,
				Success:   r.Success,
				Error:     errStr,
			})
		}
	}

	if len(remoteKeys) > 0 {
		remoteOps := orchestration.NewRemoteMemoryOps(a.ensureRemoteHosts())
		ctx, cancel := a.remoteOpContext(60 * time.Second)
		defer cancel()
		for _, rk := range remoteKeys {
			pErr := remoteOps.PushToTarget(ctx, a.memoryPushService, rk, moduleNames, memorydomain.PushMode(mode))
			errStr := ""
			if pErr != nil {
				errStr = pErr.Error()
			}
			dtos = append(dtos, &PushResultDTO{
				AgentType: rk,
				Success:   pErr == nil,
				Error:     errStr,
			})
		}
	}
	return dtos, nil
}

// ── Push status ───────────────────────────────────────────────────────────────

// GetAllMemoryPushStatuses returns push status for all enabled local and remote agents.
func (a *App) GetAllMemoryPushStatuses() ([]*PushStatusDTO, error) {
	statuses, err := a.memoryPushService.GetAllPushStatuses()
	if err != nil {
		return nil, err
	}
	dtos := make([]*PushStatusDTO, 0, len(statuses))
	for agentType, status := range statuses {
		dtos = append(dtos, &PushStatusDTO{
			AgentType: agentType,
			Status:    status,
		})
	}
	curHash, _ := a.memoryPushService.ComputeContentHash()
	for agentType, status := range orchestration.NewRemoteMemoryOps(a.ensureRemoteHosts()).GetAllPushStatuses(curHash) {
		dtos = append(dtos, &PushStatusDTO{
			AgentType: agentType,
			Status:    status,
		})
	}
	return dtos, nil
}

// ── Editor ────────────────────────────────────────────────────────────────────

// OpenMemoryInEditor opens a memory file in the system default editor.
// memoryType = "main" opens main.md; memoryType = "module" opens rules/<moduleName>.md.
func (a *App) OpenMemoryInEditor(memoryType string, moduleName string) error {
	var path string
	switch memoryType {
	case "main":
		path = filepath.Join(a.dataDir(), "memory", "main.md")
	case "module":
		if moduleName == "" {
			return fmt.Errorf("moduleName is required for memoryType %q", memoryType)
		}
		path = filepath.Join(a.dataDir(), "memory", "rules", moduleName+".md")
	default:
		return fmt.Errorf("unknown memoryType %q", memoryType)
	}
	if err := memoryeditor.OpenFile(path); err != nil {
		return err
	}
	a.watchExternalMemoryChanges(memoryType, moduleName, path)
	return nil
}

func (a *App) syncMemoryToAutoPushAgents() error {
	agents, err := a.GetEnabledAgents()
	if err != nil {
		return err
	}

	autoPushAgents := make([]string, 0, len(agents))
	for _, agent := range agents {
		cfg, cfgErr := a.memoryService.GetPushConfig(agent.Name)
		if cfgErr != nil {
			return cfgErr
		}
		if cfg.AutoPush {
			autoPushAgents = append(autoPushAgents, agent.Name)
		}
	}
	var firstErr error
	if len(autoPushAgents) > 0 {
		a.logInfof("memory auto sync started: agentCount=%d", len(autoPushAgents))
		for _, agentType := range autoPushAgents {
			pushErr := a.memoryPushService.PushToAgent(agentType)
			if pushErr != nil {
				a.logErrorf("memory auto sync failed: agent=%s err=%v", agentType, pushErr)
				if firstErr == nil {
					firstErr = pushErr
				}
			}
		}
		if firstErr == nil {
			a.logInfof("memory auto sync completed: agentCount=%d", len(autoPushAgents))
		}
	}
	// Always sync connected remote hosts with autoPush enabled (never blocks offline hosts),
	// even when no local agent has autoPush enabled.
	ctx, cancel := a.remoteOpContext(30 * time.Second)
	defer cancel()
	if rErr := orchestration.NewRemoteMemoryOps(a.ensureRemoteHosts()).SyncConnectedAutoPushTargets(ctx, a.memoryPushService); rErr != nil {
		a.logErrorf("remote memory auto sync failed: %v", rErr)
	}
	return firstErr
}

func (a *App) emitMemoryEvent(eventName string, payload map[string]interface{}) {
	if a == nil {
		return
	}
	if a.hub != nil {
		a.hub.Publish(eventbus.Event{
			Type:    eventbus.EventType(eventName),
			Payload: payload,
		})
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, eventName, payload)
	}
}
