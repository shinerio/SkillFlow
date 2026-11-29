//go:build server

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServerBuildDisablesDesktopLaunchAtLogin(t *testing.T) {
	assert.False(t, launchAtLoginSupported())

	tmpHome := t.TempDir()
	startupDir := filepath.Join(tmpHome, "Microsoft", "Windows", "Start Menu", "Programs", "Startup")
	require.NoError(t, os.MkdirAll(startupDir, 0o755))
	windowsSentinel := filepath.Join(startupDir, launchAtLoginAppName+".cmd")
	const originalScript = "@echo off\r\nstart \"\" \"C:\\Program Files\\SkillFlow\\SkillFlow.exe\"\r\n"
	require.NoError(t, os.WriteFile(windowsSentinel, []byte(originalScript), 0o644))

	t.Setenv("APPDATA", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))

	controller, err := newLaunchAtLoginController("/tmp/skillflow-server")
	require.NoError(t, err)
	assert.False(t, controller.IsEnabled())
	require.NoError(t, controller.Enable())
	require.NoError(t, controller.Disable())

	app := NewApp()
	require.NoError(t, app.syncLaunchAtLogin(true))
	require.NoError(t, app.syncLaunchAtLogin(false))

	got, err := os.ReadFile(windowsSentinel)
	require.NoError(t, err)
	assert.Equal(t, originalScript, string(got), "server build must never overwrite or delete desktop startup entries")
}

func TestServerSaveConfigPreservesLocalLaunchAtLogin(t *testing.T) {
	dataDir := t.TempDir()
	svc := config.NewService(dataDir)

	initial := config.DefaultConfig(dataDir)
	initial.LaunchAtLogin = true
	initial.RepoScanMaxDepth = 5
	require.NoError(t, svc.Save(initial))

	app := NewApp()
	app.config = svc

	updated := initial
	updated.LaunchAtLogin = false
	updated.RepoScanMaxDepth = 9
	require.NoError(t, app.SaveConfig(updated))

	loaded, err := svc.Load()
	require.NoError(t, err)
	assert.Equal(t, 9, loaded.RepoScanMaxDepth)
	assert.True(t, loaded.LaunchAtLogin, "headless server SaveConfig must preserve co-located desktop launchAtLogin setting")
}
