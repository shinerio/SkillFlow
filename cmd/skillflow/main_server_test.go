//go:build server

package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/shinerio/skillflow/core/config"
	"github.com/shinerio/skillflow/core/platform/appdata"
	daemonruntime "github.com/shinerio/skillflow/core/platform/daemon"
	"github.com/shinerio/skillflow/core/platform/eventbus"
	daemonipc "github.com/shinerio/skillflow/core/platform/ipc"
	"github.com/shinerio/skillflow/core/platform/vault"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func noEnv(string) string { return "" }

func envMap(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestParseServerArgsDefaults(t *testing.T) {
	cfg, err := parseServerArgs(nil, noEnv)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:7390", cfg.listen)
	assert.Empty(t, cfg.token)
	assert.Empty(t, cfg.tokenSource)
	assert.Empty(t, cfg.dataDir)
}

func TestParseServerArgsEnvironment(t *testing.T) {
	cfg, err := parseServerArgs(nil, envMap(map[string]string{
		envServerListen: " 0.0.0.0:7400 ",
		envServerToken:  " env-token ",
	}))
	require.NoError(t, err)
	assert.Equal(t, "0.0.0.0:7400", cfg.listen)
	assert.Equal(t, "env-token", cfg.token)
	assert.Equal(t, tokenSourceEnv, cfg.tokenSource)
}

func TestParseServerArgsFlagsOverrideEnvironment(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte(" file-token\n"), 0o600))

	cfg, err := parseServerArgs(
		[]string{"--listen", "127.0.0.1:0", "--data-dir=/srv/skillflow", "--token-file", tokenFile},
		envMap(map[string]string{envServerListen: "0.0.0.0:7400"}),
	)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:0", cfg.listen)
	assert.Equal(t, "/srv/skillflow", cfg.dataDir)
	assert.Equal(t, "file-token", cfg.token)
	assert.Equal(t, tokenSourceFile, cfg.tokenSource)
}

func TestParseServerArgsEnvironmentTokenWinsOverTokenFile(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte("file-token"), 0o600))

	cfg, err := parseServerArgs([]string{"--token-file", tokenFile}, envMap(map[string]string{envServerToken: "env-token"}))
	require.NoError(t, err)
	assert.Equal(t, "env-token", cfg.token)
	assert.Equal(t, tokenSourceEnv, cfg.tokenSource)
}

func TestParseServerArgsRejectsInvalidInput(t *testing.T) {
	_, err := parseServerArgs([]string{"--listen"}, noEnv)
	require.Error(t, err)

	_, err = parseServerArgs([]string{"--listen", "  "}, noEnv)
	require.Error(t, err)

	_, err = parseServerArgs([]string{"--data-dir"}, noEnv)
	require.Error(t, err)

	_, err = parseServerArgs([]string{"--unknown"}, noEnv)
	require.Error(t, err)

	_, err = parseServerArgs([]string{"--token-file", filepath.Join(t.TempDir(), "missing")}, noEnv)
	require.Error(t, err)

	empty := filepath.Join(t.TempDir(), "empty")
	require.NoError(t, os.WriteFile(empty, []byte("  \n"), 0o600))
	_, err = parseServerArgs([]string{"--token-file", empty}, noEnv)
	require.Error(t, err)

	_, err = parseServerArgs([]string{"-h"}, noEnv)
	assert.True(t, errors.Is(err, errServerHelpRequested), "err=%v", err)
}

func TestParseServerArgsHasNoSideEffects(t *testing.T) {
	t.Setenv(appdata.EnvDataDir, "")
	_, err := parseServerArgs([]string{"--data-dir", "/srv/skillflow"}, noEnv)
	require.NoError(t, err)
	assert.Empty(t, os.Getenv(appdata.EnvDataDir), "parsing must not mutate the environment")
}

func TestApplyServerConfigSetsDataDirOverride(t *testing.T) {
	t.Setenv(appdata.EnvDataDir, "")

	require.NoError(t, applyServerConfig(serverConfig{}))
	assert.Empty(t, os.Getenv(appdata.EnvDataDir))

	require.NoError(t, applyServerConfig(serverConfig{dataDir: "/srv/skillflow"}))
	assert.Equal(t, filepath.Clean("/srv/skillflow"), appdata.Dir())
}

func TestIsLoopbackListener(t *testing.T) {
	loopback, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer loopback.Close()
	assert.True(t, isLoopbackListener(loopback))

	remote, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Skipf("cannot bind a non-loopback address in this environment: %v", err)
	}
	defer remote.Close()
	assert.False(t, isLoopbackListener(remote))
}

// stubDaemonHostRoutes replaces the real runtime construction so the server
// start-up path can be exercised without touching a user data directory or
// starting background network activity.
func stubDaemonHostRoutes(t *testing.T) (*daemonruntime.Runtime, *App) {
	t.Helper()
	prevNewDaemonRuntimeFn := newDaemonRuntimeFn
	prevNewDaemonAppFn := newDaemonAppFn
	prevAutoSync := startAppAutoSyncTimerFn
	prevBackground := startAppBackgroundTasksFn
	prevFrontend := serverFrontendFS
	t.Cleanup(func() {
		newDaemonRuntimeFn = prevNewDaemonRuntimeFn
		newDaemonAppFn = prevNewDaemonAppFn
		startAppAutoSyncTimerFn = prevAutoSync
		startAppBackgroundTasksFn = prevBackground
		serverFrontendFS = prevFrontend
	})

	dataDir := t.TempDir()
	t.Setenv(appdata.EnvDataDir, dataDir)
	rt := &daemonruntime.Runtime{
		DataDir:        dataDir,
		ConfigService:  config.NewService(dataDir),
		ConfigSnapshot: config.AppConfig{Cloud: config.CloudConfig{SyncIntervalMinutes: 9}},
		Hub:            eventbus.NewHub(),
	}
	var seenDeps daemonruntime.Dependencies
	newDaemonRuntimeFn = func(gotDataDir string, deps daemonruntime.Dependencies) (*daemonruntime.Runtime, error) {
		seenDeps = deps
		return rt, nil
	}
	app := NewApp()
	newDaemonAppFn = func() *App { return app }
	startAppAutoSyncTimerFn = func(*App, int) {}
	startAppBackgroundTasksFn = func(*App) {}
	serverFrontendFS = func() (fs.FS, error) {
		return fstest.MapFS{"index.html": {Data: []byte("<html><head></head><body>server</body></html>")}}, nil
	}
	t.Cleanup(func() {
		assert.NotNil(t, seenDeps.RegisterAdapters, "server host must receive adapter registration")
		assert.NotNil(t, seenDeps.RegisterProviders, "server host must receive provider registration")
		assert.Nil(t, seenDeps.SyncLaunchAtLogin, "headless server host must not reconcile desktop launch-at-login")
	})
	return rt, app
}

func TestStartServerLoopbackWithoutMasterPasswordDoesNotGenerateRandomToken(t *testing.T) {
	stubDaemonHostRoutes(t)

	instance, err := startServer(serverConfig{listen: "127.0.0.1:0"})
	require.NoError(t, err)
	t.Cleanup(func() { instance.shutdown(context.Background()) })

	assert.True(t, instance.loopback)
	assert.Empty(t, instance.host.service.Token(), "headless server must not generate a random token")
	_, err = os.Stat(instance.statePath)
	assert.True(t, os.IsNotExist(err), "headless server must not write daemon-service.json")

	base := "http://" + instance.addr
	assertGetBody(t, base+"/healthz", http.StatusOK, `"ok":true`)
	assertGetBody(t, base+"/healthz", http.StatusOK, `"version":"`+Version+`"`)
	assertGetBody(t, base+"/", http.StatusOK, "<body>server</body>")

	// Loopback without a configured master password/token is allowed to work
	// without login so the operator can set the master password locally.
	status, _ := postServerInvoke(base, "", "GetConfig")
	assert.Equal(t, http.StatusOK, status)
	status, _ = postServerInvoke(base, "", "NoSuchMethod")
	assert.Equal(t, http.StatusNotFound, status)
}

func TestStartServerRemoteUsesMasterPasswordAndUnlocksVault(t *testing.T) {
	rt, _ := stubDaemonHostRoutes(t)

	// Initialize vault.json (simulating a synced or previously initialized host).
	v := vault.NewManager(rt.DataDir)
	require.NoError(t, v.Initialize("my-master-secret"))
	v.Lock()

	probe, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Skipf("cannot bind a non-loopback address in this environment: %v", err)
	}
	addr := probe.Addr().String()
	require.NoError(t, probe.Close())

	instance, err := startServer(serverConfig{listen: addr})
	require.NoError(t, err)
	t.Cleanup(func() { instance.shutdown(context.Background()) })

	assert.False(t, instance.loopback)
	assert.Equal(t, tokenSourceMaster, instance.cfg.tokenSource)
	assert.Empty(t, instance.host.service.Token(), "must not generate random token when using master password")
	_, err = os.Stat(instance.statePath)
	assert.True(t, os.IsNotExist(err), "must not write daemon-service.json")
	assert.False(t, instance.host.app.GetVaultStatus().Unlocked, "vault starts locked until master password login")

	base := "http://" + instance.addr
	// Empty token header must be rejected!
	status, _ := postServerInvoke(base, "", "GetConfig")
	assert.Equal(t, http.StatusUnauthorized, status)

	// Wrong master password rejected on /api/session.
	badResp, err := http.Post(base+"/api/session", "application/json", strings.NewReader(`{"token":"wrong-password"}`))
	require.NoError(t, err)
	_ = badResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, badResp.StatusCode)
	assert.False(t, instance.host.app.GetVaultStatus().Unlocked)

	// Correct master password succeeds, issues session cookie, AND unlocks the vault.
	okResp, err := http.Post(base+"/api/session", "application/json", strings.NewReader(`{"token":"my-master-secret"}`))
	require.NoError(t, err)
	defer okResp.Body.Close()
	assert.Equal(t, http.StatusOK, okResp.StatusCode)
	require.NotEmpty(t, okResp.Cookies())
	assert.True(t, instance.host.app.GetVaultStatus().Unlocked, "logging in with master password unlocks vault")

	// Session cookie authorizes /invoke.
	req, err := http.NewRequest(http.MethodPost, base+"/invoke", strings.NewReader(`{"method":"GetVaultStatus"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range okResp.Cookies() {
		req.AddCookie(c)
	}
	invResp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer invResp.Body.Close()
	assert.Equal(t, http.StatusOK, invResp.StatusCode)
	bodyBytes, _ := io.ReadAll(invResp.Body)
	assert.Contains(t, string(bodyBytes), `"unlocked":true`)

	output := captureStdout(t, instance.reportStartup)
	assert.Contains(t, output, "master password (vault.json)")
	assert.NotContains(t, output, "my-master-secret")
}

func TestStartServerInitializesVaultFromMasterPasswordEnv(t *testing.T) {
	rt, _ := stubDaemonHostRoutes(t)

	probe, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Skipf("cannot bind a non-loopback address in this environment: %v", err)
	}
	addr := probe.Addr().String()
	require.NoError(t, probe.Close())

	instance, err := startServer(serverConfig{listen: addr, masterPassword: "boot-master-password"})
	require.NoError(t, err)
	t.Cleanup(func() { instance.shutdown(context.Background()) })

	assert.Equal(t, tokenSourceMaster, instance.cfg.tokenSource)
	assert.FileExists(t, filepath.Join(rt.DataDir, "vault.json"))
	assert.False(t, instance.host.app.GetVaultStatus().Unlocked, "vault starts locked after first-boot initialization")
}

func TestStartServerHonoursConfiguredTokenAndDataDir(t *testing.T) {
	stubDaemonHostRoutes(t)

	instance, err := startServer(serverConfig{listen: "127.0.0.1:0", token: "fixed-token", tokenSource: tokenSourceFile, dataDir: "/srv/skillflow-data"})
	require.NoError(t, err)
	t.Cleanup(func() { instance.shutdown(context.Background()) })

	assert.Equal(t, "fixed-token", instance.host.service.Token())
	assert.Equal(t, filepath.Clean("/srv/skillflow-data"), instance.dataDir)
	assert.Equal(t, filepath.Clean("/srv/skillflow-data"), appdata.Dir())
	_, err = os.Stat(instance.statePath)
	assert.True(t, os.IsNotExist(err), "a configured token must not be written to the state file")
}

func TestStartServerRefusesRemoteListenerWithoutToken(t *testing.T) {
	stubDaemonHostRoutes(t)

	// Reserve a port that is guaranteed to accept remote connections.
	probe, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Skipf("cannot bind a non-loopback address in this environment: %v", err)
	}
	addr := probe.Addr().String()
	require.NoError(t, probe.Close())

	instance, err := startServer(serverConfig{listen: addr})
	require.Error(t, err)
	assert.Nil(t, instance)
	assert.True(t, errors.Is(err, errServerTokenRequired), "err=%v", err)
	assert.Contains(t, err.Error(), envServerToken)

	// The port must have been released so the operator can restart immediately.
	released, err := net.Listen("tcp", addr)
	require.NoError(t, err)
	require.NoError(t, released.Close())

	// The same address starts once a token is configured.
	withToken, err := startServer(serverConfig{listen: addr, token: "fixed-token", tokenSource: tokenSourceEnv})
	require.NoError(t, err)
	t.Cleanup(func() { withToken.shutdown(context.Background()) })
	assert.False(t, withToken.loopback)
}

func TestServerInstanceShutdownStopsServiceAndTimers(t *testing.T) {
	rt, _ := stubDaemonHostRoutes(t)
	rt.StartAutoSyncTimer(60, func() {})

	instance, err := startServer(serverConfig{listen: "127.0.0.1:0"})
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	instance.shutdown(ctx)
	instance.shutdown(ctx) // idempotent
	assert.Less(t, time.Since(start), 2*time.Second)

	assert.Nil(t, instance.host.service)
	_, err = daemonipc.ReadEndpoint(instance.statePath)
	assert.Error(t, err, "shutdown removes the endpoint state file")
}

func TestServerInstanceReportStartupNeverPrintsToken(t *testing.T) {
	_, _ = stubDaemonHostRoutes(t)
	instance, err := startServer(serverConfig{listen: "127.0.0.1:0", token: "secret-token-value", tokenSource: tokenSourceFile})
	require.NoError(t, err)
	t.Cleanup(func() { instance.shutdown(context.Background()) })

	output := captureStdout(t, instance.reportStartup)
	assert.Contains(t, output, "token from file")
	assert.NotContains(t, output, "secret-token-value")
}

func postServerInvoke(base, token, method string) (int, string) {
	req, err := http.NewRequest(http.MethodPost, base+"/invoke", strings.NewReader(`{"method":"`+method+`"}`))
	if err != nil {
		return 0, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-SkillFlow-Token", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func assertGetBody(t *testing.T, url string, wantStatus int, wantBody string) {
	t.Helper()
	resp, err := http.DefaultClient.Get(url)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, wantStatus, resp.StatusCode, "url=%s body=%s", url, string(data))
	assert.Contains(t, string(data), wantBody)
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	read, write, err := os.Pipe()
	require.NoError(t, err)
	saved := os.Stdout
	os.Stdout = write
	defer func() { os.Stdout = saved }()
	done := make(chan string, 1)
	go func() {
		data, _ := io.ReadAll(read)
		done <- string(data)
	}()
	fn()
	require.NoError(t, write.Close())
	os.Stdout = saved
	return <-done
}
