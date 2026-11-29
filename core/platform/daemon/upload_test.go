package daemon

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUploadRequiresAuthorizationAndWritesFiles(t *testing.T) {
	uploadDir := t.TempDir()
	sessions := NewSessionStore()
	service, err := StartServiceWithOptions(ServiceOptions{
		Token:       "test-token",
		UploadDir:   uploadDir,
		UploadLimit: 1 << 20,
		WebAuth: &WebAuth{
			Sessions: sessions, Limiter: NewLoginLimiter(), Source: "file",
		},
	}, map[string]ServiceHandler{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = service.Close() })

	build := func() *http.Request {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		require.NoError(t, writer.WriteField("kind", "directory"))
		part, err := writer.CreateFormFile("skills/demo/SKILL.md", "SKILL.md")
		require.NoError(t, err)
		_, err = part.Write([]byte("# demo skill"))
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		req := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		return req
	}

	unauthorized := build()
	recorder := httptest.NewRecorder()
	service.server.Handler.ServeHTTP(recorder, unauthorized)
	assert.Equal(t, http.StatusUnauthorized, recorder.Code)

	authorized := build()
	authorized.Header.Set("X-SkillFlow-Token", "test-token")
	recorder = httptest.NewRecorder()
	service.server.Handler.ServeHTTP(recorder, authorized)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var response ServiceResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.OK, response.Error)
	var result map[string]string
	require.NoError(t, json.Unmarshal(response.Result, &result))
	assert.NotEmpty(t, result["uploadID"])
	data, err := os.ReadFile(filepath.Join(result["dir"], "skills", "demo", "SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, "# demo skill", string(data))
}
