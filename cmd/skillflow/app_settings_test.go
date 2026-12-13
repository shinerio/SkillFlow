package main

import (
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/config"
	platformgit "github.com/shinerio/skillflow/core/platform/git"
	"github.com/shinerio/skillflow/core/platform/vault"
	sourcedomain "github.com/shinerio/skillflow/core/skillsource/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetConfigUsesDaemonServiceForUIProcessRole(t *testing.T) {
	prevActiveProcessRole := activeProcessRole
	prevDaemonInvokeServiceFn := daemonInvokeServiceFn
	t.Cleanup(func() {
		activeProcessRole = prevActiveProcessRole
		daemonInvokeServiceFn = prevDaemonInvokeServiceFn
	})

	activeProcessRole = processRoleUI

	expected := config.DefaultConfig(t.TempDir())
	expected.DefaultCategory = ""
	expected.LogLevel = "DEBUG"
	expected.RepoScanMaxDepth = 0

	daemonInvokeServiceFn = func(method string, params any, result any) error {
		assert.Equal(t, "GetConfig", method)
		assert.Nil(t, params)
		target, ok := result.(*config.AppConfig)
		require.True(t, ok)
		*target = expected
		return nil
	}

	app := NewApp()
	cfg, err := app.GetConfig()
	require.NoError(t, err)
	assert.Equal(t, defaultCategoryName, cfg.DefaultCategory)
	assert.Equal(t, config.NormalizeLogLevel(expected.LogLevel), cfg.LogLevel)
	assert.Equal(t, config.NormalizeRepoScanMaxDepth(expected.RepoScanMaxDepth), cfg.RepoScanMaxDepth)
}

func TestSaveConfigRebuildsRepoCacheConsumers(t *testing.T) {
	dataDir := t.TempDir()
	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.cacheDir = filepath.Join(dataDir, "cache")
	app.rebuildPathBoundServices(cfg.RepoCacheDir)

	repoURL := "https://github.com/octo/demo.git"
	oldLocalDir, err := platformgit.CacheDir(cfg.RepoCacheDir, repoURL)
	require.NoError(t, err)
	require.NoError(t, app.starStorage.Save([]sourcedomain.StarRepo{{
		URL:      repoURL,
		Name:     "octo/demo",
		Source:   "github.com/octo/demo",
		LocalDir: oldLocalDir,
	}}))

	nextCfg := cfg
	nextCfg.RepoCacheDir = filepath.Join(dataDir, "external-cache", "repos")
	require.NoError(t, app.SaveConfig(nextCfg))

	repos, err := app.starStorage.Load()
	require.NoError(t, err)
	require.Len(t, repos, 1)

	expectedLocalDir, err := platformgit.CacheDir(nextCfg.RepoCacheDir, repoURL)
	require.NoError(t, err)
	assert.Equal(t, expectedLocalDir, repos[0].LocalDir)
}

func TestSaveConfigBlocksEnablingCloudSyncWithoutMasterPassword(t *testing.T) {
	dataDir := t.TempDir()
	svc := config.NewService(dataDir)
	cfg := config.DefaultConfig(dataDir)
	cfg.Cloud.Enabled = false
	require.NoError(t, svc.Save(cfg))

	app := NewApp()
	app.config = svc
	app.cacheDir = filepath.Join(dataDir, "cache")
	app.rebuildPathBoundServices(cfg.RepoCacheDir)

	nextCfg := cfg
	nextCfg.Cloud.Enabled = true
	err := app.SaveConfig(nextCfg)
	require.Error(t, err)
	assert.ErrorIs(t, err, vault.ErrVaultNotInitialized)

	_, err = app.InitializeVault("master-pass-123")
	require.NoError(t, err)
	require.NoError(t, app.SaveConfig(nextCfg))
}
