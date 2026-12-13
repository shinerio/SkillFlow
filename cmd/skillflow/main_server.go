//go:build server

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/shinerio/skillflow/core/config"
	"github.com/shinerio/skillflow/core/platform/appdata"
	daemonruntime "github.com/shinerio/skillflow/core/platform/daemon"
	"github.com/shinerio/skillflow/core/platform/logging"
	"github.com/shinerio/skillflow/core/platform/vault"
	"github.com/shinerio/skillflow/core/platform/websettings"
)

// The server build (-tags server) replaces the Wails shell with a plain HTTP
// entrypoint so SkillFlow can run on headless Linux hosts. It reuses the same
// App transport adapters, daemon runtime, /invoke protocol, and embedded
// frontend as the desktop build; nothing in this file is compiled into the
// desktop binaries.

const (
	defaultServerListenAddress = "127.0.0.1:7390"

	envServerListen   = "SKILLFLOW_WEB_LISTEN"
	envServerToken    = "SKILLFLOW_WEB_TOKEN"
	envMasterPassword = "SKILLFLOW_MASTER_PASSWORD"
	envServerTLS      = "SKILLFLOW_WEB_TLS"

	serverInvokeBodyLimit   = 8 << 20
	serverReadHeaderTimeout = 10 * time.Second
	serverShutdownGrace     = 5 * time.Second

	serverFrontendFSRoot   = "frontend/dist"
	serverRuntimeDirName   = "runtime"
	serverServiceStateName = "daemon-service.json"
	serverUploadDirName    = "uploads"
	serverUploadLimit      = 256 << 20
)

const (
	tokenSourceNone   = ""
	tokenSourceMaster = "master"
	tokenSourceEnv    = "environment"
	tokenSourceFile   = "file"
	tokenSourceStored = "stored"
)

var (
	errServerHelpRequested = errors.New("help requested")
	// errServerTokenRequired is returned when the listen address accepts
	// remote connections but no access token was configured.
	errServerTokenRequired = errors.New("server token required")

	serverFrontendFS = func() (fs.FS, error) {
		return fs.Sub(assets, serverFrontendFSRoot)
	}
)

func runEntry(args []string) int {
	program := "skillflow-server"
	if len(args) > 0 && args[0] != "" {
		program = filepath.Base(args[0])
	}
	var cliArgs []string
	if len(args) > 1 {
		cliArgs = args[1:]
	}
	if err := runServerProcess(cliArgs); err != nil {
		if errors.Is(err, errServerHelpRequested) {
			printServerUsage(program)
			return 0
		}
		println("Error:", err.Error())
		return 1
	}
	return 0
}

type serverConfig struct {
	listen         string
	token          string
	tokenSource    string
	masterPassword string
	// dataDir is the --data-dir value. Empty means the platform default.
	dataDir string
}

// parseServerArgs resolves the server configuration from environment
// variables first and command-line flags second. Flags therefore win over
// the environment, except that a token from the environment wins over
// --token-file so operators can override a deployment file without editing it.
//
// The function has no side effects; applyServerConfig applies dataDir.
func parseServerArgs(args []string, getenv func(string) string) (serverConfig, error) {
	cfg := serverConfig{
		listen:      strings.TrimSpace(getenv(envServerListen)),
		tokenSource: tokenSourceNone,
	}
	if cfg.listen == "" {
		cfg.listen = defaultServerListenAddress
	}
	if token := strings.TrimSpace(getenv(envServerToken)); token != "" {
		cfg.token = token
		cfg.tokenSource = tokenSourceEnv
	}
	if master := strings.TrimSpace(getenv(envMasterPassword)); master != "" {
		cfg.masterPassword = master
	}

	tokenFile := ""
	for i := 0; i < len(args); i++ {
		name, inline, hasInline := strings.Cut(args[i], "=")
		next := func() (string, error) {
			if hasInline {
				return inline, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", name)
			}
			i++
			return args[i], nil
		}
		switch name {
		case "-h", "--help":
			return cfg, errServerHelpRequested
		case "--listen":
			value, err := next()
			if err != nil {
				return cfg, err
			}
			value = strings.TrimSpace(value)
			if value == "" {
				return cfg, errors.New("--listen requires a value")
			}
			cfg.listen = value
		case "--data-dir":
			value, err := next()
			if err != nil {
				return cfg, err
			}
			value = strings.TrimSpace(value)
			if value == "" {
				return cfg, errors.New("--data-dir requires a value")
			}
			cfg.dataDir = value
		case "--token-file":
			value, err := next()
			if err != nil {
				return cfg, err
			}
			tokenFile = value
		default:
			if strings.HasPrefix(args[i], "-") {
				return cfg, fmt.Errorf("unknown flag: %s", args[i])
			}
		}
	}

	if tokenFile != "" {
		token, err := readTokenFile(tokenFile)
		if err != nil {
			return cfg, err
		}
		if cfg.tokenSource != tokenSourceEnv {
			cfg.token = token
			cfg.tokenSource = tokenSourceFile
		}
	}
	return cfg, nil
}

// applyServerConfig points the data-directory resolver at --data-dir.
// appdata.Dir() is the single resolver shared by every component, so the
// override is applied through its environment variable rather than being
// passed to only some of them.
func applyServerConfig(cfg serverConfig) error {
	if cfg.dataDir == "" {
		return nil
	}
	if err := os.Setenv(appdata.EnvDataDir, cfg.dataDir); err != nil {
		return fmt.Errorf("apply --data-dir failed: %w", err)
	}
	return nil
}

// readTokenFile reads the first non-empty line of a token file. Docker secrets
// and systemd credentials commonly contain a trailing newline.
func readTokenFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read token file failed: %w", err)
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", fmt.Errorf("token file %s is empty", path)
	}
	return token, nil
}

// isLoopbackListener reports whether the listener only accepts connections
// from the local machine.
func isLoopbackListener(listener net.Listener) bool {
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return false
	}
	return addr.IP.IsLoopback()
}

// serverInstance is a started headless server.
type serverInstance struct {
	host      *daemonHost
	cfg       serverConfig
	dataDir   string
	addr      string
	loopback  bool
	statePath string
}

// startServer binds the listener, enforces the remote-access guard, builds the
// backend runtime, and starts the gateway.
func startServer(cfg serverConfig) (*serverInstance, error) {
	if err := applyServerConfig(cfg); err != nil {
		return nil, err
	}
	dataDir := appdata.Dir()
	configService := config.NewService(dataDir)
	vaultMgr := vault.NewManager(dataDir)

	// Allow headless first-boot initialization of vault.json via env without
	// ever persisting the master password itself on disk.
	if cfg.masterPassword != "" && !vaultMgr.Status().Initialized {
		if err := vaultMgr.Initialize(cfg.masterPassword); err != nil {
			return nil, fmt.Errorf("initialize master password vault failed: %w", err)
		}
		vaultMgr.Lock()
	}

	resolveAuthSource := func() string {
		if cfg.token != "" {
			return cfg.tokenSource
		}
		if vaultMgr.Status().Initialized {
			return tokenSourceMaster
		}
		if configService.WebAccessTokenHash() != "" {
			return tokenSourceStored
		}
		return tokenSourceNone
	}
	initialSource := resolveAuthSource()
	cfg.tokenSource = initialSource

	listener, err := net.Listen("tcp", cfg.listen)
	if err != nil {
		return nil, fmt.Errorf("listen %s failed: %w", cfg.listen, err)
	}
	loopback := isLoopbackListener(listener)
	if !loopback && initialSource == tokenSourceNone {
		_ = listener.Close()
		return nil, fmt.Errorf("refusing to start: --listen %s is reachable from other hosts and no master password is configured; initialize vault.json (set %s on first boot or restore synced data), or set %s / --token-file: %w", cfg.listen, envMasterPassword, envServerToken, errServerTokenRequired)
	}

	staticFS, err := serverFrontendFS()
	if err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("embedded frontend unavailable: %w", err)
	}
	statePath := filepath.Join(dataDir, serverRuntimeDirName, serverServiceStateName)
	uploadDir := filepath.Join(dataDir, serverRuntimeDirName, serverUploadDirName)
	// Best-effort cleanup; the directory is created on the first upload.
	_ = daemonruntime.CleanStaleUploads(uploadDir)

	sessions := daemonruntime.NewSessionStore()
	tlsEnabled := strings.EqualFold(strings.TrimSpace(os.Getenv(envServerTLS)), "1")
	verifySecret := func(secret string) bool {
		if secret == "" {
			return false
		}
		if cfg.token != "" && secret == cfg.token {
			return true
		}
		if vaultMgr.Status().Initialized && vaultMgr.Unlock(secret) == nil {
			return true
		}
		return websettings.VerifyToken(configService.WebAccessTokenHash(), secret)
	}
	webAuth := &daemonruntime.WebAuth{
		Sessions:         sessions,
		Limiter:          daemonruntime.NewLoginLimiter(),
		VerifyToken:      verifySecret,
		Source:           initialSource,
		SourceFunc:       resolveAuthSource,
		LoopbackOnly:     loopback,
		TLS:              tlsEnabled,
		AuthDisabled:     loopback && initialSource == tokenSourceNone,
		AuthDisabledFunc: func() bool { return loopback && resolveAuthSource() == tokenSourceNone },
	}
	configureWebAccess(configService, sessions, verifySecret, resolveAuthSource, loopback, tlsEnabled)

	host, err := startDaemonHostWithVault(dataDir, statePath, &daemonruntime.ServiceOptions{
		Listener: listener,
		Token:    cfg.token,
		// Headless server authenticates via Master Password (or explicit env/file
		// token) and never generates a random token or writes daemon-service.json.
		StatePath:     statePath,
		WriteEndpoint: false,
		// Non-nil and empty: same-origin only, replacing the loopback
		// gateway's wildcard CORS policy.
		AllowedOrigins:    []string{},
		StaticFS:          staticFS,
		BodyLimit:         serverInvokeBodyLimit,
		ReadHeaderTimeout: serverReadHeaderTimeout,
		WebAuth:           webAuth,
		SecurityHeaders:   true,
		UploadDir:         uploadDir,
		UploadLimit:       serverUploadLimit,
		Healthz: func() map[string]any {
			return map[string]any{"version": Version}
		},
	}, vaultMgr)
	if err != nil {
		_ = listener.Close()
		return nil, err
	}

	return &serverInstance{
		host:      host,
		cfg:       cfg,
		dataDir:   dataDir,
		addr:      listener.Addr().String(),
		loopback:  loopback,
		statePath: statePath,
	}, nil
}

// shutdown gracefully stops the gateway and the runtime timers.
func (in *serverInstance) shutdown(ctx context.Context) {
	in.host.shutdown(ctx)
}

// reportStartup prints the operator-facing startup banner. It must never
// print the access token itself.
func (in *serverInstance) reportStartup() {
	access := "none"
	switch {
	case in.cfg.tokenSource == tokenSourceMaster:
		access = "master password (vault.json)"
	case in.cfg.tokenSource == tokenSourceEnv:
		access = "token from environment"
	case in.cfg.tokenSource == tokenSourceFile:
		access = "token from file"
	case in.cfg.tokenSource == tokenSourceStored:
		access = "token from config_local.json"
	case in.loopback:
		access = "none (loopback only; set a master password in Settings -> Cloud Storage to enable remote access)"
	}
	in.host.logf(logging.LevelInfo, "server started: version=%s addr=%s dataDir=%s access=%s", Version, in.addr, in.dataDir, access)

	fmt.Printf("SkillFlow server %s\n", Version)
	fmt.Printf("  listen:   http://%s\n", in.addr)
	fmt.Printf("  data dir: %s\n", in.dataDir)
	fmt.Printf("  access:   %s\n", access)
	if in.loopback && in.cfg.tokenSource == tokenSourceNone {
		fmt.Println("  note:     listening on loopback only; remote access requires a master password (or SKILLFLOW_WEB_TOKEN)")
	}
	if !in.loopback {
		fmt.Println("  note:     reachable from other hosts; terminate TLS with a reverse proxy before exposing to the internet")
	}
}

func runServerProcess(args []string) error {
	cfg, err := parseServerArgs(args, os.Getenv)
	if err != nil {
		return err
	}
	instance, err := startServer(cfg)
	if err != nil {
		return err
	}
	instance.reportStartup()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	instance.host.logf(logging.LevelInfo, "server shutdown started: addr=%s", instance.addr)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), serverShutdownGrace)
	defer cancel()
	instance.shutdown(shutdownCtx)
	instance.host.logf(logging.LevelInfo, "server shutdown completed")
	fmt.Println("SkillFlow server stopped")
	return nil
}

func printServerUsage(program string) {
	fmt.Printf("Usage: %s [--listen HOST:PORT] [--data-dir PATH] [--token-file PATH]\n\n", program)
	fmt.Println("Options:")
	fmt.Printf("  --listen HOST:PORT   listen address (default %s, env %s)\n", defaultServerListenAddress, envServerListen)
	fmt.Printf("  --data-dir PATH      data directory (env %s)\n", appdata.EnvDataDir)
	fmt.Println("  --token-file PATH    read the access token from this file")
	fmt.Println("  -h, --help           show this help")
	fmt.Printf("\nEnvironment:\n  %s  initialize vault.json on first boot for master-password login\n  %s        optional access token override (overrides --token-file)\n", envMasterPassword, envServerToken)
}
