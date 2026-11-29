package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/shinerio/skillflow/core/platform/eventbus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func startOptionsService(t *testing.T, opts ServiceOptions) *Service {
	t.Helper()
	if opts.Listener == nil {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		opts.Listener = listener
	}
	if opts.Token == "" {
		opts.Token = "options-token"
	}
	svc, err := StartServiceWithOptions(opts, map[string]ServiceHandler{
		"echo": func(ctx context.Context, params json.RawMessage) (any, error) {
			return map[string]bool{"ok": true}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = svc.Close()
	})
	return svc
}

func postInvoke(t *testing.T, base, token, body string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, base+"/invoke", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-SkillFlow-Token", token)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, string(data)
}

func TestStartServiceWithOptionsUsesProvidedTokenAndSkipsEndpointFile(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "nested", "daemon-service.json")

	svc := startOptionsService(t, ServiceOptions{StatePath: statePath, Token: "fixed-token"})
	assert.Equal(t, "fixed-token", svc.Token())
	require.NotEmpty(t, svc.Addr())
	_, err := os.Stat(statePath)
	assert.True(t, os.IsNotExist(err), "endpoint file should not be written when WriteEndpoint is false")

	resp, body := postInvoke(t, "http://"+svc.Addr(), "fixed-token", `{"method":"echo"}`)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `"ok":true`)

	resp, body = postInvoke(t, "http://"+svc.Addr(), "wrong", `{"method":"echo"}`)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Contains(t, body, "unauthorized")
}

func TestStartServiceLegacyStillWritesEndpointFile(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "daemon-service.json")

	svc, err := StartService(statePath, map[string]ServiceHandler{})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = svc.Close()
	})

	_, err = os.Stat(statePath)
	require.NoError(t, err)
	assert.Contains(t, svc.Addr(), "127.0.0.1")
}

func TestStartServiceWithOptionsServesStaticWithSPAFallbackAndHealthz(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":    {Data: []byte("<html>app</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	svc := startOptionsService(t, ServiceOptions{
		StaticFS: fsys,
		Healthz:  func() map[string]any { return map[string]any{"version": "1.2.3"} },
	})
	base := "http://" + svc.Addr()

	assertGet(t, base+"/", http.StatusOK, "<html>app</html>")
	assertGet(t, base+"/assets/app.js", http.StatusOK, "console.log(1)")
	assertGet(t, base+"/settings/agents", http.StatusOK, "<html>app</html>")
	assertGet(t, base+"/healthz", http.StatusOK, `"version":"1.2.3"`)
	assertGet(t, base+"/healthz", http.StatusOK, `"ok":true`)

	req, err := http.NewRequest(http.MethodPost, base+"/", nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
}

func TestStartServiceWithOptionsCORSOriginPolicy(t *testing.T) {
	legacy := startOptionsService(t, ServiceOptions{Token: "legacy"})
	legacyResp, _ := postInvoke(t, "http://"+legacy.Addr(), "legacy", `{"method":"echo"}`)
	assert.Equal(t, "*", legacyResp.Header.Get("Access-Control-Allow-Origin"))

	sameOrigin := startOptionsService(t, ServiceOptions{Token: "same", AllowedOrigins: []string{}})
	sameResp, _ := postInvoke(t, "http://"+sameOrigin.Addr(), "same", `{"method":"echo"}`)
	assert.Empty(t, sameResp.Header.Get("Access-Control-Allow-Origin"))

	limited := startOptionsService(t, ServiceOptions{Token: "limited", AllowedOrigins: []string{"https://admin.example.com"}})
	limitedResp, _ := postInvokeWithOrigin(t, "http://"+limited.Addr(), "limited", "https://admin.example.com")
	assert.Equal(t, "https://admin.example.com", limitedResp.Header.Get("Access-Control-Allow-Origin"))
	otherResp, _ := postInvokeWithOrigin(t, "http://"+limited.Addr(), "limited", "https://evil.example.com")
	assert.Empty(t, otherResp.Header.Get("Access-Control-Allow-Origin"))
}

func TestStartServiceWithOptionsRejectsOversizedInvokeBody(t *testing.T) {
	svc := startOptionsService(t, ServiceOptions{Token: "small", BodyLimit: 16})
	resp, body := postInvoke(t, "http://"+svc.Addr(), "small", `{"method":"echo","padding":"`+strings.Repeat("x", 64)+`"}`)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Contains(t, body, "request body too large")
}

func TestStartServiceShutdownStopsEventStreams(t *testing.T) {
	svc := startOptionsService(t, ServiceOptions{Token: "stream"})
	hub := eventbus.NewHub()
	svc.SetEventHub(hub)

	// Response headers arrive once the stream is subscribed, so the stream is
	// established before Shutdown is called.
	resp := openEventStream(t, "http://"+svc.Addr(), "stream")
	streamDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		streamDone <- err
	}()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer shutdownCancel()
	require.NoError(t, svc.Shutdown(shutdownCtx))

	select {
	case err := <-streamDone:
		// The server ends the stream cleanly from the client's point of view.
		assert.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("event stream was not terminated by Shutdown")
	}
	// A second Shutdown is a no-op and must not block or panic.
	assert.NoError(t, svc.Shutdown(context.Background()))
}

func openEventStream(t *testing.T, base, token string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, base+"/events", nil)
	require.NoError(t, err)
	req.Header.Set("X-SkillFlow-Token", token)
	resp, err := (&http.Client{}).Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return resp
}

func postInvokeWithOrigin(t *testing.T, base, token, origin string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, base+"/invoke", strings.NewReader(`{"method":"echo"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-SkillFlow-Token", token)
	req.Header.Set("Origin", origin)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, string(data)
}

func assertGet(t *testing.T, url string, wantStatus int, wantBody string) {
	t.Helper()
	resp, err := http.DefaultClient.Get(url)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, wantStatus, resp.StatusCode, "url=%s body=%s", url, string(data))
	assert.Contains(t, string(data), wantBody)
}
