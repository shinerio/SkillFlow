package main

import (
	"os"
	"path/filepath"
	"testing"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/shinerio/skillflow/core/config"
	memorycatalogapp "github.com/shinerio/skillflow/core/memorycatalog/app"
	memorypushgw "github.com/shinerio/skillflow/core/memorycatalog/app/port/gateway"
	memorydomain "github.com/shinerio/skillflow/core/memorycatalog/domain"
	memoryadapters "github.com/shinerio/skillflow/core/memorycatalog/infra/adapters"
	memorygw "github.com/shinerio/skillflow/core/memorycatalog/infra/gateway"
	memoryrepo "github.com/shinerio/skillflow/core/memorycatalog/infra/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSyncMemoryToAutoPushAgentsPushesAllModulesToEnabledAgents(t *testing.T) {
	dataDir := t.TempDir()
	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{
		{
			Name:       "codex",
			MemoryPath: filepath.Join(dataDir, "codex", "AGENTS.md"),
			RulesDir:   filepath.Join(dataDir, "codex", "rules"),
			Enabled:    true,
		},
	}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.memoryService, app.memoryPushService = newTestMemoryServices(app)

	_, err := app.memoryService.SaveMainMemory("Main memory")
	require.NoError(t, err)
	_, err = app.memoryService.CreateModule("style", "Style rules")
	require.NoError(t, err)
	_, err = app.memoryService.CreateModule("testing", "Always test")
	require.NoError(t, err)
	require.NoError(t, app.memoryService.SavePushConfig(memorydomain.MemoryPushConfig{
		AgentType: "codex",
		Mode:      memorydomain.PushModeMerge,
		AutoPush:  true,
	}))

	require.NoError(t, app.syncMemoryToAutoPushAgents())

	assert.FileExists(t, filepath.Join(dataDir, "codex", "AGENTS.md"))
	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-style.md"))
	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-testing.md"))
}

func TestSaveMemoryPushConfigAutoPushesExistingMemoryImmediately(t *testing.T) {
	dataDir := t.TempDir()
	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{
		{
			Name:       "codex",
			MemoryPath: filepath.Join(dataDir, "codex", "AGENTS.md"),
			RulesDir:   filepath.Join(dataDir, "codex", "rules"),
			Enabled:    true,
		},
	}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.memoryService, app.memoryPushService = newTestMemoryServices(app)

	_, err := app.memoryService.SaveMainMemory("Main memory")
	require.NoError(t, err)
	_, err = app.memoryService.CreateModule("style", "Style rules")
	require.NoError(t, err)

	require.NoError(t, app.SaveMemoryPushConfig("codex", string(memorydomain.PushModeMerge), true))

	assert.FileExists(t, filepath.Join(dataDir, "codex", "AGENTS.md"))
	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-style.md"))
}

func TestSaveMemoryPushConfigReturnsErrorWhenImmediatePushFails(t *testing.T) {
	dataDir := t.TempDir()
	blockingFile := filepath.Join(dataDir, "not-a-dir")
	require.NoError(t, os.WriteFile(blockingFile, []byte("x"), 0o644))

	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{
		{
			Name:       "codex",
			MemoryPath: filepath.Join(blockingFile, "AGENTS.md"),
			RulesDir:   filepath.Join(dataDir, "codex", "rules"),
			Enabled:    true,
		},
	}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.memoryService, app.memoryPushService = newTestMemoryServices(app)

	_, err := app.memoryService.SaveMainMemory("Main memory")
	require.NoError(t, err)

	err = app.SaveMemoryPushConfig("codex", string(memorydomain.PushModeTakeover), true)
	require.Error(t, err)

	status, statusErr := app.memoryPushService.GetPushStatus("codex")
	require.NoError(t, statusErr)
	assert.Equal(t, "neverPushed", status)
}

func TestSetModuleMemoryEnabledFalseRemovesModuleFromAutoPushAgents(t *testing.T) {
	dataDir := t.TempDir()
	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{
		{
			Name:       "codex",
			MemoryPath: filepath.Join(dataDir, "codex", "AGENTS.md"),
			RulesDir:   filepath.Join(dataDir, "codex", "rules"),
			Enabled:    true,
		},
	}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.memoryService, app.memoryPushService = newTestMemoryServices(app)

	_, err := app.memoryService.SaveMainMemory("Main memory")
	require.NoError(t, err)
	_, err = app.memoryService.CreateModule("style", "Style rules")
	require.NoError(t, err)
	_, err = app.memoryService.CreateModule("testing", "Always test")
	require.NoError(t, err)
	require.NoError(t, app.memoryService.SavePushConfig(memorydomain.MemoryPushConfig{
		AgentType: "codex",
		Mode:      memorydomain.PushModeMerge,
		AutoPush:  true,
	}))

	require.NoError(t, app.syncMemoryToAutoPushAgents())
	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-style.md"))
	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-testing.md"))

	_, err = app.SetModuleMemoryEnabled("testing", false)
	require.NoError(t, err)

	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-style.md"))
	assert.NoFileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-testing.md"))
}

func TestSetModuleMemoryEnabledTrueRestoresModuleToAutoPushAgents(t *testing.T) {
	dataDir := t.TempDir()
	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{
		{
			Name:       "codex",
			MemoryPath: filepath.Join(dataDir, "codex", "AGENTS.md"),
			RulesDir:   filepath.Join(dataDir, "codex", "rules"),
			Enabled:    true,
		},
	}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.memoryService, app.memoryPushService = newTestMemoryServices(app)

	_, err := app.memoryService.SaveMainMemory("Main memory")
	require.NoError(t, err)
	_, err = app.memoryService.CreateModule("style", "Style rules")
	require.NoError(t, err)
	_, err = app.memoryService.CreateModule("testing", "Always test")
	require.NoError(t, err)
	require.NoError(t, app.memoryService.SavePushConfig(memorydomain.MemoryPushConfig{
		AgentType: "codex",
		Mode:      memorydomain.PushModeMerge,
		AutoPush:  true,
	}))

	require.NoError(t, app.syncMemoryToAutoPushAgents())
	_, err = app.SetModuleMemoryEnabled("testing", false)
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-testing.md"))

	_, err = app.SetModuleMemoryEnabled("testing", true)
	require.NoError(t, err)

	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-testing.md"))
	content, err := os.ReadFile(filepath.Join(dataDir, "codex", "AGENTS.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "sf-testing.md")
}

func TestDeleteModuleMemoryRemovesModuleFromAutoPushAgents(t *testing.T) {
	dataDir := t.TempDir()
	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Agents = []config.AgentConfig{
		{
			Name:       "codex",
			MemoryPath: filepath.Join(dataDir, "codex", "AGENTS.md"),
			RulesDir:   filepath.Join(dataDir, "codex", "rules"),
			Enabled:    true,
		},
	}
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.memoryService, app.memoryPushService = newTestMemoryServices(app)

	_, err := app.memoryService.SaveMainMemory("Main memory")
	require.NoError(t, err)
	_, err = app.memoryService.CreateModule("style", "Style rules")
	require.NoError(t, err)
	_, err = app.memoryService.CreateModule("testing", "Always test")
	require.NoError(t, err)
	require.NoError(t, app.memoryService.SavePushConfig(memorydomain.MemoryPushConfig{
		AgentType: "codex",
		Mode:      memorydomain.PushModeMerge,
		AutoPush:  true,
	}))

	require.NoError(t, app.syncMemoryToAutoPushAgents())
	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-style.md"))
	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-testing.md"))

	require.NoError(t, app.DeleteModuleMemory("testing"))

	assert.FileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-style.md"))
	assert.NoFileExists(t, filepath.Join(dataDir, "codex", "rules", "sf-testing.md"))
}

func newTestMemoryServices(a *App) (*memorycatalogapp.MemoryService, *memorycatalogapp.PushService) {
	storage := memoryrepo.NewFsStorage(a.dataDir())

	profilesProvider := func() []agentdomain.AgentProfile {
		cfg, _ := a.config.Load()
		return cfg.Agents
	}
	agentGw := memorygw.NewAgentConfigGateway(profilesProvider)

	pusherResolver := func(agentType string) (memorypushgw.AgentMemoryPusher, bool) {
		switch agentType {
		case "claude-code":
			return memoryadapters.NewClaudeCodeAdapter(), true
		case "codex":
			return memoryadapters.NewCodexAdapter(), true
		case "antigravity":
			return memoryadapters.NewAntigravityAdapter(), true
		case "opencode":
			return memoryadapters.NewOpenCodeAdapter(), true
		case "openclaw":
			return memoryadapters.NewOpenClawAdapter(), true
		default:
			return memoryadapters.NewCustomAdapter(), true
		}
	}

	svc := memorycatalogapp.NewMemoryService(storage)
	pushSvc := memorycatalogapp.NewPushService(storage, agentGw, pusherResolver)
	return svc, pushSvc
}
