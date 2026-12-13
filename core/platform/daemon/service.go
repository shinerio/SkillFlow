package daemon

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shinerio/skillflow/core/platform/eventbus"
	daemonipc "github.com/shinerio/skillflow/core/platform/ipc"
)

type ServiceHandler func(ctx context.Context, params json.RawMessage) (any, error)

// ServiceOptions configures StartServiceWithOptions.
//
// The zero value reproduces the loopback behaviour of StartService: a random
// loopback listener, a random token, wildcard CORS, and no endpoint state
// file unless WriteEndpoint is set.
type ServiceOptions struct {
	// StatePath is the daemonipc endpoint file. It is pruned and rewritten
	// only when WriteEndpoint is true.
	StatePath string
	// Listener is an already bound listener. When nil, ListenAddress is
	// used, and when that is empty the service binds 127.0.0.1:0.
	Listener net.Listener
	// ListenAddress is used only when Listener is nil.
	ListenAddress string
	// Token is the shared secret checked against X-SkillFlow-Token.
	// When empty a random token is generated.
	Token string
	// WriteEndpoint writes the endpoint state file so another process can
	// discover the address and token.
	WriteEndpoint bool
	// StaticFS, when non-nil, is served on every path not owned by the
	// service API, with unknown paths falling back to index.html so a
	// single-page application can handle routing.
	StaticFS fs.FS
	// AllowedOrigins controls CORS. A nil slice keeps the legacy wildcard
	// policy. A non-nil slice only echoes origins listed in it; an empty
	// slice therefore means same-origin only.
	AllowedOrigins []string
	// Healthz, when non-nil, registers GET /healthz and returns the payload
	// as a JSON object. The endpoint is unauthenticated and must never carry
	// sensitive data.
	Healthz func() map[string]any
	// BodyLimit caps the /invoke request body in bytes. Zero means no limit.
	BodyLimit int64
	// ReadHeaderTimeout is applied to the http.Server. Zero keeps the Go default.
	ReadHeaderTimeout time.Duration
	// WebAuth enables cookie sessions and /api/session for the headless
	// server. Nil keeps the desktop helper's token-only behaviour.
	WebAuth *WebAuth
	// SecurityHeaders adds browser hardening headers to every response.
	SecurityHeaders bool
	// UploadDir enables /api/upload and stores uploads below this directory.
	UploadDir string
	// UploadLimit caps /api/upload request bodies. Zero means no explicit cap.
	UploadLimit int64
}

// WebAuth describes the headless server's browser authentication policy.
type WebAuth struct {
	Sessions         *SessionStore
	Limiter          *LoginLimiter
	VerifyToken      func(string) bool
	Source           string // none | master | environment | file | stored
	SourceFunc       func() string
	LoopbackOnly     bool
	TLS              bool
	// AuthDisabled allows loopback access without a password/token when no
	// master password or token has been configured yet.
	AuthDisabled     bool
	AuthDisabledFunc func() bool
}

func (a *WebAuth) effectiveSource() string {
	if a == nil {
		return ""
	}
	if a.SourceFunc != nil {
		return a.SourceFunc()
	}
	return a.Source
}

func (a *WebAuth) effectiveAuthDisabled() bool {
	if a == nil {
		return false
	}
	if a.AuthDisabledFunc != nil {
		return a.AuthDisabledFunc()
	}
	return a.AuthDisabled
}

type Service struct {
	statePath       string
	token           string
	listener        net.Listener
	server          *http.Server
	connCtx         context.Context
	connCancel      context.CancelFunc
	closeOnce       sync.Once
	done            chan struct{}
	eventHub        atomic.Pointer[eventbus.Hub]
	writeEndpoint   bool
	allowedOrigins  []string
	bodyLimit       int64
	webAuth         *WebAuth
	securityHeaders bool
	uploadDir       string
	uploadLimit     int64
}

type ServiceRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type ServiceResponse struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// StartService starts the legacy loopback daemon service and writes the
// endpoint state file that the UI process reads.
func StartService(statePath string, handlers map[string]ServiceHandler) (*Service, error) {
	return StartServiceWithOptions(ServiceOptions{
		StatePath:     statePath,
		WriteEndpoint: true,
	}, handlers)
}

// StartServiceWithOptions starts the daemon service with explicit options.
func StartServiceWithOptions(opts ServiceOptions, handlers map[string]ServiceHandler) (*Service, error) {
	if opts.WriteEndpoint {
		if strings.TrimSpace(opts.StatePath) == "" {
			return nil, errors.New("daemon service state path is empty")
		}
		if err := os.MkdirAll(filepath.Dir(opts.StatePath), 0o755); err != nil {
			return nil, err
		}
		if err := daemonipc.PruneStaleState(opts.StatePath); err != nil {
			return nil, err
		}
	}

	listener := opts.Listener
	if listener == nil {
		address := strings.TrimSpace(opts.ListenAddress)
		if address == "" {
			address = "127.0.0.1:0"
		}
		bound, err := net.Listen("tcp", address)
		if err != nil {
			return nil, err
		}
		listener = bound
	}

	token := strings.TrimSpace(opts.Token)
	if token == "" && opts.WebAuth == nil {
		generated, err := randomServiceToken()
		if err != nil {
			_ = listener.Close()
			return nil, err
		}
		token = generated
	}

	connCtx, connCancel := context.WithCancel(context.Background())
	svc := &Service{
		statePath:       opts.StatePath,
		token:           token,
		listener:        listener,
		done:            make(chan struct{}),
		connCtx:         connCtx,
		connCancel:      connCancel,
		writeEndpoint:   opts.WriteEndpoint,
		allowedOrigins:  opts.AllowedOrigins,
		bodyLimit:       opts.BodyLimit,
		webAuth:         opts.WebAuth,
		securityHeaders: opts.SecurityHeaders,
		uploadDir:       opts.UploadDir,
		uploadLimit:     opts.UploadLimit,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/invoke", svc.handleInvoke(handlers))
	mux.HandleFunc("/events", svc.handleEvents())
	if opts.WebAuth != nil {
		mux.HandleFunc("/api/session", svc.handleSession())
	}
	if opts.UploadDir != "" {
		mux.HandleFunc("/api/upload", svc.handleUpload())
	}
	if opts.Healthz != nil {
		mux.HandleFunc("/healthz", svc.handleHealthz(opts.Healthz))
	}
	if opts.StaticFS != nil {
		mux.HandleFunc("/", svc.handleStatic(opts.StaticFS))
	}
	var root http.Handler = mux
	if opts.SecurityHeaders {
		root = withSecurityHeaders(root)
	}
	svc.server = &http.Server{
		Handler:           root,
		BaseContext:       func(net.Listener) context.Context { return svc.connCtx },
		ReadHeaderTimeout: opts.ReadHeaderTimeout,
	}

	if opts.WriteEndpoint {
		if err := daemonipc.WriteEndpoint(opts.StatePath, daemonipc.Endpoint{
			Address: listener.Addr().String(),
			Token:   token,
			PID:     os.Getpid(),
		}); err != nil {
			_ = listener.Close()
			connCancel()
			return nil, err
		}
	}

	go func() {
		defer close(svc.done)
		_ = svc.server.Serve(listener)
	}()
	return svc, nil
}

// Addr returns the bound listener address in host:port form.
func (s *Service) Addr() string {
	if s == nil || s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

// Token returns the shared secret accepted in X-SkillFlow-Token. Callers must
// never log it.
func (s *Service) Token() string {
	if s == nil {
		return ""
	}
	return s.token
}

func (s *Service) SetEventHub(hub *eventbus.Hub) {
	s.eventHub.Store(hub)
}

func (s *Service) Close() error {
	var err error
	s.closeOnce.Do(func() {
		err = s.server.Close()
		if s.writeEndpoint {
			_ = os.Remove(s.statePath)
		}
		<-s.done
	})
	return err
}

// Shutdown gracefully stops the service, cancelling long-lived event streams
// and waiting for in-flight requests until ctx is done. It is safe to call
// multiple times; only the first call takes effect.
func (s *Service) Shutdown(ctx context.Context) error {
	var err error
	s.closeOnce.Do(func() {
		s.connCancel()
		err = s.server.Shutdown(ctx)
		if s.writeEndpoint {
			_ = os.Remove(s.statePath)
		}
		<-s.done
	})
	return err
}

func (s *Service) handleInvoke(handlers map[string]ServiceHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.writeCORSHeaders(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if !s.authorize(r) {
			s.writeResponse(w, r, http.StatusUnauthorized, ServiceResponse{OK: false, Error: "unauthorized"})
			return
		}

		body := r.Body
		if s.bodyLimit > 0 {
			body = http.MaxBytesReader(w, r.Body, s.bodyLimit)
		}
		var req ServiceRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			s.writeResponse(w, r, http.StatusBadRequest, ServiceResponse{OK: false, Error: err.Error()})
			return
		}
		handler, ok := handlers[strings.TrimSpace(req.Method)]
		if !ok {
			s.writeResponse(w, r, http.StatusNotFound, ServiceResponse{OK: false, Error: "method not found"})
			return
		}

		result, err := handler(r.Context(), req.Params)
		if err != nil {
			s.writeResponse(w, r, http.StatusOK, ServiceResponse{OK: false, Error: err.Error()})
			return
		}
		// A password or token change invalidates other browser sessions while
		// keeping the operator's current one alive.
		methodName := strings.TrimSpace(req.Method)
		if (methodName == "SetWebAccessToken" || methodName == "ChangeVaultPassword") && s.webAuth != nil {
			if cookie, cookieErr := r.Cookie(SessionCookieName); cookieErr == nil {
				s.webAuth.Sessions.InvalidateAllExcept(cookie.Value)
			}
		}

		var payload json.RawMessage
		if result != nil {
			data, marshalErr := json.Marshal(result)
			if marshalErr != nil {
				s.writeResponse(w, r, http.StatusInternalServerError, ServiceResponse{OK: false, Error: marshalErr.Error()})
				return
			}
			payload = data
		}
		s.writeResponse(w, r, http.StatusOK, ServiceResponse{OK: true, Result: payload})
	}
}

func (s *Service) handleEvents() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.writeCORSHeaders(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		if !s.authorize(r) {
			s.writeResponse(w, r, http.StatusUnauthorized, ServiceResponse{OK: false, Error: "unauthorized"})
			return
		}

		hub := s.eventHub.Load()
		if hub == nil {
			s.writeResponse(w, r, http.StatusServiceUnavailable, ServiceResponse{OK: false, Error: "event stream unavailable"})
			return
		}

		flusher, ok := w.(http.Flusher)
		if !ok {
			s.writeResponse(w, r, http.StatusInternalServerError, ServiceResponse{OK: false, Error: "streaming unsupported"})
			return
		}

		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		// Reverse proxies such as nginx buffer responses by default; opt out
		// so streamed events reach the browser immediately.
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		flusher.Flush()

		ch := hub.Subscribe()
		defer hub.Unsubscribe(ch)

		encoder := json.NewEncoder(w)
		for {
			select {
			case evt, ok := <-ch:
				if !ok {
					return
				}
				if err := encoder.Encode(evt); err != nil {
					return
				}
				flusher.Flush()
			case <-r.Context().Done():
				return
			}
		}
	}
}

// handleSession implements the browser login endpoint. The desktop daemon
// never registers this route.
func (s *Service) handleSession() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.writeCORSHeaders(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		auth := s.webAuth
		fail := func(status int, message string) {
			s.writeResponse(w, r, status, ServiceResponse{OK: false, Error: message})
		}
		switch r.Method {
		case http.MethodPost:
			if auth.effectiveAuthDisabled() {
				s.writeResponse(w, r, http.StatusOK, ServiceResponse{OK: true})
				return
			}
			if !auth.Limiter.Allow(clientIP(r)) {
				fail(http.StatusTooManyRequests, "too many login attempts")
				return
			}
			var req struct {
				Token string `json:"token"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
				fail(http.StatusBadRequest, err.Error())
				return
			}
			token := strings.TrimSpace(req.Token)
			valid := token != "" && ((auth.VerifyToken != nil && auth.VerifyToken(token)) || (s.token != "" && token == s.token))
			if !valid {
				fail(http.StatusUnauthorized, "invalid access token")
				return
			}
			auth.Limiter.Reset(clientIP(r))
			sessionID, err := auth.Sessions.Create()
			if err != nil {
				fail(http.StatusInternalServerError, "session creation failed")
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:     SessionCookieName,
				Value:    sessionID,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				Secure:   auth.TLS || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https"),
				MaxAge:   int(sessionTTL.Seconds()),
			})
			s.writeResponse(w, r, http.StatusOK, ServiceResponse{OK: true})
		case http.MethodGet:
			authenticated := auth.effectiveAuthDisabled()
			if cookie, err := r.Cookie(SessionCookieName); err == nil {
				authenticated = authenticated || auth.Sessions.Valid(cookie.Value)
			}
			result, _ := json.Marshal(map[string]any{
				"authenticated": authenticated, "source": auth.effectiveSource(),
				"loopbackOnly": auth.LoopbackOnly, "tls": auth.TLS,
			})
			s.writeResponse(w, r, http.StatusOK, ServiceResponse{OK: true, Result: result})
		case http.MethodDelete:
			if cookie, err := r.Cookie(SessionCookieName); err == nil {
				auth.Sessions.Delete(cookie.Value)
			}
			http.SetCookie(w, &http.Cookie{Name: SessionCookieName, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
			s.writeResponse(w, r, http.StatusOK, ServiceResponse{OK: true})
		default:
			w.Header().Set("Allow", "GET, POST, DELETE, OPTIONS")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; object-src 'none'; base-uri 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Service) handleHealthz(payload func() map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		body := map[string]any{"ok": true}
		if payload != nil {
			for key, value := range payload() {
				body[key] = value
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(body)
	}
}

// handleStatic serves a single-page application. Paths that do not resolve to
// a file fall back to index.html so client-side routes keep working.
func (s *Service) handleStatic(fsys fs.FS) http.HandlerFunc {
	fileServer := http.FileServerFS(fsys)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		if _, err := fs.Stat(fsys, name); err != nil {
			http.ServeFileFS(w, r, fsys, "index.html")
			return
		}
		fileServer.ServeHTTP(w, r)
	}
}

// authorize accepts either a browser session cookie, the shared token header
// used by the desktop helper, or a token/master-password accepted by WebAuth.
func (s *Service) authorize(r *http.Request) bool {
	if s.webAuth != nil {
		if s.webAuth.effectiveAuthDisabled() {
			return true
		}
		if cookie, err := r.Cookie(SessionCookieName); err == nil && s.webAuth.Sessions.Valid(cookie.Value) {
			return true
		}
		token := strings.TrimSpace(r.Header.Get("X-SkillFlow-Token"))
		if token != "" && s.webAuth.VerifyToken != nil && s.webAuth.VerifyToken(token) {
			return true
		}
	}
	expected := strings.TrimSpace(s.token)
	return expected != "" && strings.TrimSpace(r.Header.Get("X-SkillFlow-Token")) == expected
}

func (s *Service) writeCORSHeaders(w http.ResponseWriter, r *http.Request) {
	if s.allowedOrigins == nil {
		writeServiceCORSHeaders(w)
		return
	}
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-SkillFlow-Token")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return
	}
	for _, allowed := range s.allowedOrigins {
		if allowed == "*" || strings.EqualFold(strings.TrimSpace(allowed), origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			return
		}
	}
}

func InvokeService(statePath, method string, params any, result any) error {
	endpoint, err := daemonipc.ReadEndpoint(statePath)
	if err != nil {
		return err
	}

	reqBody := ServiceRequest{Method: method}
	if params != nil {
		data, err := json.Marshal(params)
		if err != nil {
			return err
		}
		reqBody.Params = data
	}
	data, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://"+endpoint.Address+"/invoke", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-SkillFlow-Token", endpoint.Token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var serviceResp ServiceResponse
	if err := json.NewDecoder(resp.Body).Decode(&serviceResp); err != nil {
		return err
	}
	if !serviceResp.OK {
		if strings.TrimSpace(serviceResp.Error) == "" {
			return fmt.Errorf("service call failed")
		}
		return errors.New(serviceResp.Error)
	}
	if result != nil && len(serviceResp.Result) > 0 {
		if err := json.Unmarshal(serviceResp.Result, result); err != nil {
			return err
		}
	}
	return nil
}

func StreamEvents(statePath string, ctx context.Context, handle func(eventbus.Event)) error {
	endpoint, err := daemonipc.ReadEndpoint(statePath)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+endpoint.Address+"/events", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-SkillFlow-Token", endpoint.Token)

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var serviceResp ServiceResponse
		if err := json.NewDecoder(resp.Body).Decode(&serviceResp); err == nil && strings.TrimSpace(serviceResp.Error) != "" {
			return errors.New(serviceResp.Error)
		}
		return fmt.Errorf("event stream status %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		var evt eventbus.Event
		if err := json.Unmarshal(scanner.Bytes(), &evt); err != nil {
			return err
		}
		handle(evt)
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return ctx.Err()
}

func (s *Service) writeResponse(w http.ResponseWriter, r *http.Request, statusCode int, resp ServiceResponse) {
	s.writeCORSHeaders(w, r)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(resp)
}

func writeServiceCORSHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-SkillFlow-Token")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
}

func randomServiceToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
