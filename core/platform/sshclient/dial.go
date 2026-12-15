package sshclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const (
	DefaultSSHPort    = 22
	DefaultTimeoutSec = 10
)

type DialConfig struct {
	Host               string
	Port               int
	User               string
	AuthMethod         string // ssh_agent | ssh_config | local_key_file | vault_key | vault_password
	SSHConfigAlias     string
	ProxyJump          string
	ConnectTimeoutSec  int
	LocalKeyPath       string
	ExtraKeyPaths      []string
	PrivateKeyPEM      string
	Passphrase         string
	Password           string
	TrustedFingerprint string
	KnownHostsPath     string
}

type Conn struct {
	HostID      string
	Client      *ssh.Client
	SFTP        *sftp.Client
	JumpClients []*ssh.Client
	Closers     []func() error
	Fingerprint string
	KeyType     string
	RemoteOS         string
	HomeDir          string
	SFTPLeadingSlash bool // true when remote Windows SFTP Getwd() returned "/C:/..."
	LatencyMs        int64

	mu       sync.Mutex
	closed   bool
	lastUsed time.Time
}

func (c *Conn) Touch() {
	c.mu.Lock()
	c.lastUsed = time.Now()
	c.mu.Unlock()
}

func (c *Conn) LastUsed() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastUsed
}

func (c *Conn) Alive() bool {
	c.mu.Lock()
	if c.closed || c.Client == nil || c.SFTP == nil {
		c.mu.Unlock()
		return false
	}
	client := c.Client
	lastUsed := c.lastUsed
	c.mu.Unlock()

	// Recently active connections do not need a blocking keepalive round-trip.
	if !lastUsed.IsZero() && time.Since(lastUsed) < 15*time.Second {
		return true
	}

	done := make(chan error, 1)
	go func() {
		_, _, err := client.SendRequest("keepalive@skillflow", true, nil)
		done <- err
	}()
	select {
	case err := <-done:
		return err == nil
	case <-time.After(3 * time.Second):
		return false
	}
}

// Closed reports whether Close has been called on this connection.
func (c *Conn) Closed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed || c.Client == nil || c.SFTP == nil
}

func (c *Conn) RunCommand(ctx context.Context, cmd string) (string, error) {
	c.mu.Lock()
	if c.closed || c.Client == nil {
		c.mu.Unlock()
		return "", errors.New("ssh connection closed")
	}
	client := c.Client
	c.lastUsed = time.Now()
	c.mu.Unlock()

	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()

	var stdout bytes.Buffer
	sess.Stdout = &stdout

	done := make(chan error, 1)
	go func() {
		done <- sess.Run(cmd)
	}()

	select {
	case <-ctx.Done():
		_ = sess.Close()
		return "", ctx.Err()
	case err := <-done:
		return strings.TrimSpace(stdout.String()), err
	}
}

func (c *Conn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	sftpCli := c.SFTP
	sshCli := c.Client
	jumps := c.JumpClients
	closers := c.Closers
	c.SFTP = nil
	c.Client = nil
	c.JumpClients = nil
	c.Closers = nil
	c.mu.Unlock()

	var firstErr error
	if sftpCli != nil {
		if err := sftpCli.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if sshCli != nil {
		if err := sshCli.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	for i := len(jumps) - 1; i >= 0; i-- {
		if jumps[i] != nil {
			_ = jumps[i].Close()
		}
	}
	for _, fn := range closers {
		if fn != nil {
			_ = fn()
		}
	}
	return firstErr
}

// ResolveEffectiveConfig merges ~/.ssh/config settings when applicable.
func ResolveEffectiveConfig(cfg DialConfig) DialConfig {
	out := cfg
	alias := strings.TrimSpace(out.SSHConfigAlias)
	if alias == "" && out.AuthMethod == "ssh_config" {
		alias = strings.TrimSpace(out.Host)
	}
	if alias != "" {
		entry := LookupSSHConfig(alias)
		if entry.HostName != "" {
			out.Host = entry.HostName
		} else if out.Host == "" {
			out.Host = alias
		}
		if out.User == "" && entry.User != "" {
			out.User = entry.User
		}
		if out.Port <= 0 && entry.Port > 0 {
			out.Port = entry.Port
		}
		if out.LocalKeyPath == "" && entry.IdentityFile != "" {
			out.LocalKeyPath = entry.IdentityFile
		}
		if len(entry.IdentityFiles) > 0 {
			out.ExtraKeyPaths = append(out.ExtraKeyPaths, entry.IdentityFiles...)
		}
		if out.ProxyJump == "" && entry.ProxyJump != "" {
			out.ProxyJump = entry.ProxyJump
		}
	}
	if out.Port <= 0 {
		out.Port = DefaultSSHPort
	}
	if out.ConnectTimeoutSec <= 0 {
		out.ConnectTimeoutSec = DefaultTimeoutSec
	}
	if out.User == "" {
		out.User = currentOSUser()
	}
	return out
}

func Dial(ctx context.Context, hostID string, rawCfg DialConfig) (*Conn, error) {
	cfg := ResolveEffectiveConfig(rawCfg)
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, errors.New("ssh host is required")
	}
	if strings.TrimSpace(cfg.User) == "" {
		return nil, errors.New("ssh user is required")
	}

	authMethods, closers, err := buildAuthMethods(cfg)
	if err != nil {
		closeAll(closers)
		return nil, err
	}

	var observedFP, observedKT string
	hkCallback := buildHostKeyCallback(cfg.TrustedFingerprint, cfg.KnownHostsPath, func(fp, kt string) {
		observedFP = fp
		observedKT = kt
	})

	timeout := time.Duration(cfg.ConnectTimeoutSec) * time.Second
	sshCfg := &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            authMethods,
		HostKeyCallback: hkCallback,
		Timeout:         timeout,
	}

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	start := time.Now()

	var (
		client      *ssh.Client
		jumpClients []*ssh.Client
	)

	if strings.TrimSpace(cfg.ProxyJump) != "" {
		client, jumpClients, err = dialViaProxyJump(ctx, cfg.ProxyJump, addr, sshCfg, authMethods, cfg.KnownHostsPath, timeout)
	} else {
		client, err = dialDirect(ctx, addr, sshCfg, timeout)
	}
	if err != nil {
		closeAll(closers)
		for i := len(jumpClients) - 1; i >= 0; i-- {
			_ = jumpClients[i].Close()
		}
		return nil, err
	}

	sftpCli, err := sftp.NewClient(client)
	if err != nil {
		_ = client.Close()
		closeAll(closers)
		for i := len(jumpClients) - 1; i >= 0; i-- {
			_ = jumpClients[i].Close()
		}
		return nil, fmt.Errorf("open sftp subsystem: %w", err)
	}

	latency := time.Since(start).Milliseconds()
	conn := &Conn{
		HostID:      hostID,
		Client:      client,
		SFTP:        sftpCli,
		JumpClients: jumpClients,
		Closers:     closers,
		Fingerprint: observedFP,
		KeyType:     observedKT,
		LatencyMs:   latency,
		lastUsed:    time.Now(),
	}

	conn.probeEnvironment(ctx)
	return conn, nil
}

func (c *Conn) probeEnvironment(ctx context.Context) {
	if c.SFTP != nil {
		if wd, err := c.SFTP.Getwd(); err == nil && strings.TrimSpace(wd) != "" {
			trimmed := strings.TrimSpace(wd)
			if len(trimmed) >= 3 && trimmed[0] == '/' && trimmed[2] == ':' {
				c.SFTPLeadingSlash = true
			}
			c.HomeDir = normalizeRemoteHome(trimmed)
		}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if out, err := c.RunCommand(probeCtx, "uname -s"); err == nil && out != "" {
		lower := strings.ToLower(out)
		switch {
		case strings.Contains(lower, "darwin"):
			c.RemoteOS = "darwin"
		case strings.Contains(lower, "linux"):
			c.RemoteOS = "linux"
		case strings.Contains(lower, "mingw"), strings.Contains(lower, "msys"), strings.Contains(lower, "cygwin"), strings.Contains(lower, "windows"):
			c.RemoteOS = "windows"
		default:
			c.RemoteOS = "linux"
		}
		return
	}
	if looksLikeWindowsPath(c.HomeDir) || c.SFTPLeadingSlash {
		c.RemoteOS = "windows"
		return
	}
	if out, err := c.RunCommand(probeCtx, "cmd /c echo %OS%"); err == nil && strings.Contains(strings.ToLower(out), "windows") {
		c.RemoteOS = "windows"
		return
	}
	c.RemoteOS = "linux"
}

func normalizeRemoteHome(wd string) string {
	wd = strings.TrimSpace(wd)
	// Windows OpenSSH SFTP sometimes reports "/C:/Users/foo"
	if len(wd) >= 3 && wd[0] == '/' && wd[2] == ':' {
		wd = wd[1:]
	}
	if looksLikeWindowsPath(wd) {
		wd = strings.ReplaceAll(wd, `\`, "/")
	}
	return wd
}

func looksLikeWindowsPath(p string) bool {
	return (len(p) >= 2 && p[1] == ':') || (len(p) >= 3 && p[0] == '/' && p[2] == ':') || strings.Contains(p, `\`)
}

func dialDirect(ctx context.Context, addr string, sshCfg *ssh.ClientConfig, timeout time.Duration) (*ssh.Client, error) {
	dialer := &net.Dialer{Timeout: timeout}
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("dial ssh %s: %w", addr, err)
	}
	// Apply deadline during handshake so hung servers respect timeout/ctx.
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = rawConn.SetDeadline(deadline)

	c, chans, reqs, err := ssh.NewClientConn(rawConn, addr, sshCfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, err
	}
	_ = rawConn.SetDeadline(time.Time{})
	return ssh.NewClient(c, chans, reqs), nil
}

func dialViaProxyJump(
	ctx context.Context,
	proxyJump string,
	targetAddr string,
	targetCfg *ssh.ClientConfig,
	authMethods []ssh.AuthMethod,
	knownHostsPath string,
	timeout time.Duration,
) (*ssh.Client, []*ssh.Client, error) {
	hops := strings.Split(proxyJump, ",")
	var prevClient *ssh.Client
	var jumpClients []*ssh.Client

	for _, rawHop := range hops {
		hop := strings.TrimSpace(rawHop)
		if hop == "" {
			continue
		}
		hopUser, hopHost, hopPort, hopIdentityFiles := parseJumpSpec(hop, targetCfg.User)
		hopAddr := net.JoinHostPort(hopHost, strconv.Itoa(hopPort))
		hopAuth := make([]ssh.AuthMethod, 0, len(hopIdentityFiles)+len(authMethods))
		for _, kf := range hopIdentityFiles {
			if pemBytes, rErr := os.ReadFile(expandLocalTilde(kf)); rErr == nil {
				if signer, pErr := parsePrivateKey(pemBytes, ""); pErr == nil {
					hopAuth = append(hopAuth, ssh.PublicKeys(signer))
				}
			}
		}
		hopAuth = append(hopAuth, authMethods...)
		hopCfg := &ssh.ClientConfig{
			User:            hopUser,
			Auth:            hopAuth,
			HostKeyCallback: buildHostKeyCallback("", knownHostsPath, nil),
			Timeout:         timeout,
		}
		var (
			nextClient *ssh.Client
			err        error
		)
		if prevClient == nil {
			nextClient, err = dialDirect(ctx, hopAddr, hopCfg, timeout)
		} else {
			nextClient, err = dialOverClient(prevClient, hopAddr, hopCfg)
		}
		if err != nil {
			for i := len(jumpClients) - 1; i >= 0; i-- {
				_ = jumpClients[i].Close()
			}
			return nil, nil, fmt.Errorf("proxy jump %s: %w", hopAddr, err)
		}
		jumpClients = append(jumpClients, nextClient)
		prevClient = nextClient
	}

	if prevClient == nil {
		client, err := dialDirect(ctx, targetAddr, targetCfg, timeout)
		return client, nil, err
	}
	targetClient, err := dialOverClient(prevClient, targetAddr, targetCfg)
	if err != nil {
		return nil, jumpClients, err
	}
	return targetClient, jumpClients, nil
}

func dialOverClient(jump *ssh.Client, addr string, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	conn, err := jump.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

func parseJumpSpec(spec, defaultUser string) (user, host string, port int, identityFiles []string) {
	user = defaultUser
	port = DefaultSSHPort
	rest := strings.TrimSpace(spec)
	if at := strings.LastIndexByte(rest, '@'); at >= 0 {
		user = strings.TrimSpace(rest[:at])
		rest = strings.TrimSpace(rest[at+1:])
	}
	if h, p, err := net.SplitHostPort(rest); err == nil {
		host = h
		if pn, convErr := strconv.Atoi(p); convErr == nil && pn > 0 {
			port = pn
		}
	} else {
		host = rest
	}
	// Resolve via ~/.ssh/config if it's an alias.
	if entry := LookupSSHConfig(host); entry.HostName != "" || len(entry.IdentityFiles) > 0 || entry.User != "" || entry.Port > 0 {
		if entry.HostName != "" {
			host = entry.HostName
		}
		if user == defaultUser && entry.User != "" {
			user = entry.User
		}
		if port == DefaultSSHPort && entry.Port > 0 {
			port = entry.Port
		}
		identityFiles = entry.IdentityFiles
	}
	return user, host, port, identityFiles
}

func buildAuthMethods(cfg DialConfig) ([]ssh.AuthMethod, []func() error, error) {
	var (
		methods []ssh.AuthMethod
		closers []func() error
	)

	switch cfg.AuthMethod {
	case "vault_password":
		if cfg.Password == "" {
			return nil, nil, errors.New("ssh password is not configured")
		}
		methods = append(methods, ssh.Password(cfg.Password))
		methods = append(methods, ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for i := range questions {
				answers[i] = cfg.Password
			}
			return answers, nil
		}))

	case "vault_key":
		if strings.TrimSpace(cfg.PrivateKeyPEM) == "" {
			return nil, nil, errors.New("ssh private key is not configured in vault")
		}
		signer, err := parsePrivateKey([]byte(cfg.PrivateKeyPEM), cfg.Passphrase)
		if err != nil {
			return nil, nil, fmt.Errorf("parse vault private key: %w", err)
		}
		methods = append(methods, ssh.PublicKeys(signer))

	case "local_key_file":
		keyPath := expandLocalTilde(strings.TrimSpace(cfg.LocalKeyPath))
		if keyPath == "" {
			return nil, nil, errors.New("local ssh key file path is required")
		}
		pemBytes, err := os.ReadFile(keyPath)
		if err != nil {
			return nil, nil, fmt.Errorf("read ssh key file: %w", err)
		}
		signer, err := parsePrivateKey(pemBytes, cfg.Passphrase)
		if err != nil {
			return nil, nil, fmt.Errorf("parse ssh key file: %w", err)
		}
		methods = append(methods, ssh.PublicKeys(signer))

	case "ssh_agent":
		am, closer, err := dialSSHAgent()
		if err != nil {
			return nil, nil, err
		}
		methods = append(methods, am)
		if closer != nil {
			closers = append(closers, closer)
		}

	case "ssh_config", "":
		// Follow OpenSSH precedence: ssh-agent -> IdentityFile(s) -> default ~/.ssh/id_* keys.
		// Always append local key files even if ssh-agent is reachable (e.g. macOS launchd agent
		// with 0 loaded identities) so fallback keys are still tried during SSH auth.
		if am, closer, err := dialSSHAgent(); err == nil {
			methods = append(methods, am)
			if closer != nil {
				closers = append(closers, closer)
			}
		}
		seenKey := map[string]struct{}{}
		addKeyFile := func(raw string) {
			p := expandLocalTilde(strings.TrimSpace(raw))
			if p == "" {
				return
			}
			clean := filepath.Clean(p)
			if _, dup := seenKey[clean]; dup {
				return
			}
			seenKey[clean] = struct{}{}
			if pemBytes, err := os.ReadFile(clean); err == nil {
				if signer, parseErr := parsePrivateKey(pemBytes, cfg.Passphrase); parseErr == nil {
					methods = append(methods, ssh.PublicKeys(signer))
				}
			}
		}
		addKeyFile(cfg.LocalKeyPath)
		for _, extra := range cfg.ExtraKeyPaths {
			addKeyFile(extra)
		}
		for _, candidate := range defaultLocalKeyPaths() {
			addKeyFile(candidate)
		}
		if len(methods) == 0 {
			return nil, closers, errors.New("no usable ssh authentication method found from ssh_config/ssh-agent")
		}
	default:
		return nil, nil, fmt.Errorf("unsupported ssh auth method: %s", cfg.AuthMethod)
	}

	return methods, closers, nil
}

func parsePrivateKey(pemBytes []byte, passphrase string) (ssh.Signer, error) {
	if passphrase != "" {
		return ssh.ParsePrivateKeyWithPassphrase(pemBytes, []byte(passphrase))
	}
	return ssh.ParsePrivateKey(pemBytes)
}

func defaultLocalKeyPaths() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return []string{
		filepath.Join(home, ".ssh", "id_ed25519"),
		filepath.Join(home, ".ssh", "id_rsa"),
		filepath.Join(home, ".ssh", "id_ecdsa"),
	}
}

func currentOSUser() string {
	for _, k := range []string{"USER", "USERNAME"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return "root"
}

func closeAll(closers []func() error) {
	for _, fn := range closers {
		if fn != nil {
			_ = fn()
		}
	}
}
