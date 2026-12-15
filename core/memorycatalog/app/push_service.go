package app

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
	"time"

	gatewayport "github.com/shinerio/skillflow/core/memorycatalog/app/port/gateway"
	repoport "github.com/shinerio/skillflow/core/memorycatalog/app/port/repository"
	"github.com/shinerio/skillflow/core/memorycatalog/domain"
)

// PusherResolver returns the AgentMemoryPusher for a given agentType.
type PusherResolver func(agentType string) (gatewayport.AgentMemoryPusher, bool)

// PushResult holds the outcome of a push attempt for a single agent.
type PushResult struct {
	AgentType string
	Success   bool
	Error     error
}

// PushService handles push execution to agent memory files.
type PushService struct {
	storage       repoport.MemoryStorage
	agentConfig   gatewayport.AgentConfigGateway
	resolvePusher PusherResolver
}

func NewPushService(
	storage repoport.MemoryStorage,
	agentConfig gatewayport.AgentConfigGateway,
	resolvePusher PusherResolver,
) *PushService {
	return &PushService{
		storage:       storage,
		agentConfig:   agentConfig,
		resolvePusher: resolvePusher,
	}
}

// PushToAgent pushes memory content to a single agent.
func (s *PushService) PushToAgent(agentType string) error {
	pushCfg, err := s.storage.GetPushConfig(agentType)
	if err != nil {
		return fmt.Errorf("get push config for %q: %w", agentType, err)
	}
	// Apply defaults when no config is stored.
	if pushCfg.AgentType == "" {
		pushCfg = domain.MemoryPushConfig{
			AgentType: agentType,
			Mode:      domain.PushModeMerge,
			AutoPush:  false,
		}
	}
	return s.pushModulesToAgent(agentType, nil, pushCfg.Mode)
}

// PushSelectionToAgent pushes main memory plus only the selected modules to a single agent.
func (s *PushService) PushSelectionToAgent(agentType string, moduleNames []string, mode domain.PushMode) error {
	if len(moduleNames) == 0 {
		return fmt.Errorf("no module memories selected for agent %q", agentType)
	}
	return s.pushModulesToAgent(agentType, moduleNames, mode)
}

func (s *PushService) pushModulesToAgent(agentType string, moduleNames []string, mode domain.PushMode) error {
	agentCfg, ok, err := s.agentConfig.GetAgent(agentType)
	if err != nil {
		return fmt.Errorf("get agent config for %q: %w", agentType, err)
	}
	if !ok {
		return fmt.Errorf("agent %q not found or not enabled", agentType)
	}

	mainMemory, err := s.storage.GetMainMemory()
	if err != nil {
		return fmt.Errorf("get main memory: %w", err)
	}

	selectedModules, err := s.modulesForPush(moduleNames)
	if err != nil {
		return err
	}

	pusher, ok := s.resolvePusher(agentType)
	if !ok {
		return fmt.Errorf("no pusher registered for agent type %q", agentType)
	}

	if mode == domain.PushModeMerge {
		if err := pusher.RepairManagedBlock(agentCfg.MemoryPath); err != nil {
			return fmt.Errorf("repair managed block for %q: %w", agentType, err)
		}
	}

	var rulesIndex gatewayport.RulesIndex
	if strings.TrimSpace(agentCfg.RulesDir) != "" {
		managedNames, err := pusher.ListManagedModuleNames(agentCfg.RulesDir)
		if err != nil {
			return fmt.Errorf("list managed modules for %q: %w", agentType, err)
		}
		removedNames := findRemovedManagedModules(managedNames, selectedModules)

		for _, m := range selectedModules {
			if err := pusher.PushModuleMemory(m, agentCfg.RulesDir); err != nil {
				return fmt.Errorf("push module %q to agent %q: %w", m.Name, agentType, err)
			}
		}

		for _, name := range removedNames {
			if err := pusher.RemoveModuleMemory(name, agentCfg.RulesDir); err != nil {
				return fmt.Errorf("remove module %q from agent %q: %w", name, agentType, err)
			}
		}

		rulesIndex = pusher.BuildRulesIndex(selectedModules, agentCfg.RulesDir)
	}
	composedContent := composeManagedMemory(mainMemory.Content, rulesIndex)

	if err := pusher.PushMainMemory(composedContent, mode, agentCfg.MemoryPath); err != nil {
		return fmt.Errorf("push main memory to agent %q: %w", agentType, err)
	}

	if err := pusher.SyncConfig(selectedModules, agentCfg.RulesDir); err != nil {
		return fmt.Errorf("sync config for agent %q: %w", agentType, err)
	}

	hash, err := computeMemoryHash(mainMemory.Content, selectedModules)
	if err != nil {
		return fmt.Errorf("compute pushed hash for agent %q: %w", agentType, err)
	}
	state := domain.MemoryPushState{
		LastPushedAt:   time.Now(),
		LastPushedHash: hash,
	}
	if err := s.storage.SavePushState(agentType, state); err != nil {
		return fmt.Errorf("save push state for agent %q: %w", agentType, err)
	}

	return nil
}

// PushToStagedFiles runs the exact memory formatting, merge/takeover, and rules
// generation logic against a local staging memory file and rules directory (used
// for remote SSH targets before uploading back atomically). Returns the computed
// memory hash for RemoteManagedState tracking.
func (s *PushService) PushToStagedFiles(agentKind, stagedMemoryPath, stagedRulesDir string, moduleNames []string, mode domain.PushMode) (string, error) {
	mainMemory, err := s.storage.GetMainMemory()
	if err != nil {
		return "", fmt.Errorf("get main memory: %w", err)
	}
	selectedModules, err := s.modulesForPush(moduleNames)
	if err != nil {
		return "", err
	}
	pusher, ok := s.resolvePusher(agentKind)
	if !ok {
		return "", fmt.Errorf("no pusher registered for agent kind %q", agentKind)
	}

	if mode == domain.PushModeMerge {
		if err := pusher.RepairManagedBlock(stagedMemoryPath); err != nil {
			return "", fmt.Errorf("repair managed block for %q: %w", agentKind, err)
		}
	}

	var rulesIndex gatewayport.RulesIndex
	if strings.TrimSpace(stagedRulesDir) != "" {
		managedNames, err := pusher.ListManagedModuleNames(stagedRulesDir)
		if err != nil {
			return "", fmt.Errorf("list managed modules for %q: %w", agentKind, err)
		}
		removedNames := findRemovedManagedModules(managedNames, selectedModules)
		for _, m := range selectedModules {
			if err := pusher.PushModuleMemory(m, stagedRulesDir); err != nil {
				return "", fmt.Errorf("push module %q for %q: %w", m.Name, agentKind, err)
			}
		}
		for _, name := range removedNames {
			if err := pusher.RemoveModuleMemory(name, stagedRulesDir); err != nil {
				return "", fmt.Errorf("remove module %q for %q: %w", name, agentKind, err)
			}
		}
		rulesIndex = pusher.BuildRulesIndex(selectedModules, stagedRulesDir)
	}
	composedContent := composeManagedMemory(mainMemory.Content, rulesIndex)
	if err := pusher.PushMainMemory(composedContent, mode, stagedMemoryPath); err != nil {
		return "", fmt.Errorf("push main memory for %q: %w", agentKind, err)
	}
	return computeMemoryHash(mainMemory.Content, selectedModules)
}

func (s *PushService) modulesForPush(selectedNames []string) ([]*domain.ModuleMemory, error) {
	allModules, err := s.storage.ListModules()
	if err != nil {
		return nil, fmt.Errorf("list modules: %w", err)
	}
	enabledMap, err := s.storage.GetAllModuleEnabled()
	if err != nil {
		return nil, fmt.Errorf("get module enabled states: %w", err)
	}
	for _, module := range allModules {
		enabled, ok := enabledMap[module.Name]
		if !ok {
			enabled = true
		}
		module.Enabled = enabled
	}
	if len(selectedNames) == 0 {
		return filterEnabledModules(allModules), nil
	}
	return selectModulesForPush(allModules, selectedNames)
}

func filterEnabledModules(modules []*domain.ModuleMemory) []*domain.ModuleMemory {
	filtered := make([]*domain.ModuleMemory, 0, len(modules))
	for _, module := range modules {
		if !module.Enabled {
			continue
		}
		filtered = append(filtered, module)
	}
	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].Name < filtered[j].Name
	})
	return filtered
}

func composeManagedMemory(mainContent string, rulesIndex gatewayport.RulesIndex) string {
	var sb strings.Builder
	sb.WriteString("<skillflow-managed>\n")
	sb.WriteString(mainContent)
	sb.WriteString("\n</skillflow-managed>")

	if len(rulesIndex.Entries) == 0 {
		return sb.String()
	}

	sb.WriteString("\n\n<skillflow-module>\n")
	sb.WriteString("Please be sure to load all module memories below.\n")
	for i, entry := range rulesIndex.Entries {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(entry)
	}
	sb.WriteString("\n</skillflow-module>")
	return sb.String()
}

func selectModulesForPush(allModules []*domain.ModuleMemory, selectedNames []string) ([]*domain.ModuleMemory, error) {
	selectedSet := make(map[string]struct{}, len(selectedNames))
	for _, name := range selectedNames {
		selectedSet[name] = struct{}{}
	}

	var selected []*domain.ModuleMemory
	for _, module := range allModules {
		if _, ok := selectedSet[module.Name]; ok {
			selected = append(selected, module)
			delete(selectedSet, module.Name)
		}
	}

	if len(selectedSet) > 0 {
		missing := make([]string, 0, len(selectedSet))
		for name := range selectedSet {
			missing = append(missing, name)
		}
		sort.Strings(missing)
		return nil, fmt.Errorf("selected module memories not found: %s", strings.Join(missing, ", "))
	}

	sort.Slice(selected, func(i, j int) bool {
		return selected[i].Name < selected[j].Name
	})
	return selected, nil
}

func findRemovedManagedModules(managedNames []string, selectedModules []*domain.ModuleMemory) []string {
	if len(managedNames) == 0 {
		return nil
	}
	selectedNames := make(map[string]struct{}, len(selectedModules))
	for _, module := range selectedModules {
		selectedNames[module.Name] = struct{}{}
	}

	removed := make([]string, 0, len(managedNames))
	for _, name := range managedNames {
		if _, ok := selectedNames[name]; ok {
			continue
		}
		removed = append(removed, name)
	}
	sort.Strings(removed)
	return removed
}

// PushSelection pushes main memory plus the selected modules to multiple agents using one mode.
func (s *PushService) PushSelection(agentTypes []string, moduleNames []string, mode domain.PushMode) ([]PushResult, error) {
	results := make([]PushResult, 0, len(agentTypes))
	for _, agentType := range agentTypes {
		pushErr := s.PushSelectionToAgent(agentType, moduleNames, mode)
		results = append(results, PushResult{
			AgentType: agentType,
			Success:   pushErr == nil,
			Error:     pushErr,
		})
	}
	return results, nil
}

// ComputeContentHash computes a SHA256 hash of the main memory content plus
// all enabled module contents, sorted by module name.
func (s *PushService) ComputeContentHash() (string, error) {
	mainMemory, err := s.storage.GetMainMemory()
	if err != nil {
		return "", fmt.Errorf("get main memory: %w", err)
	}

	modules, err := s.modulesForPush(nil)
	if err != nil {
		return "", err
	}
	return computeMemoryHash(mainMemory.Content, modules)
}

func computeMemoryHash(mainContent string, modules []*domain.ModuleMemory) (string, error) {
	sortedModules := append([]*domain.ModuleMemory(nil), modules...)
	sort.Slice(sortedModules, func(i, j int) bool {
		return sortedModules[i].Name < sortedModules[j].Name
	})

	h := sha256.New()
	if _, err := h.Write([]byte(mainContent)); err != nil {
		return "", err
	}
	for _, module := range sortedModules {
		if _, err := h.Write([]byte("\n")); err != nil {
			return "", err
		}
		if _, err := h.Write([]byte(module.Content)); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// GetPushStatus returns one of: "synced", "pendingPush", "neverPushed".
func (s *PushService) GetPushStatus(agentType string) (string, error) {
	state, err := s.storage.GetPushState(agentType)
	if err != nil {
		return "", fmt.Errorf("get push state for %q: %w", agentType, err)
	}
	if state.LastPushedAt.IsZero() {
		return "neverPushed", nil
	}
	currentHash, err := s.ComputeContentHash()
	if err != nil {
		return "", fmt.Errorf("compute hash for %q: %w", agentType, err)
	}
	if currentHash == state.LastPushedHash {
		return "synced", nil
	}
	return "pendingPush", nil
}

// GetAllPushStatuses returns push status for all enabled agents.
func (s *PushService) GetAllPushStatuses() (map[string]string, error) {
	agents, err := s.agentConfig.ListEnabledAgents()
	if err != nil {
		return nil, fmt.Errorf("list enabled agents: %w", err)
	}

	statuses := make(map[string]string, len(agents))
	for _, agent := range agents {
		status, err := s.GetPushStatus(agent.AgentType)
		if err != nil {
			return nil, err
		}
		statuses[agent.AgentType] = status
	}
	return statuses, nil
}
