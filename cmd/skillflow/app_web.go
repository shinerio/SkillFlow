//go:build server

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/shinerio/skillflow/core/config"
	daemonruntime "github.com/shinerio/skillflow/core/platform/daemon"
	"github.com/shinerio/skillflow/core/platform/websettings"
)

// webAccess holds server-only authentication state. The server process is a
// singleton, so package-level state is sufficient and keeps the App struct
// unchanged for desktop builds.
type webAccessState struct {
	configService *config.Service
	sessions      *daemonruntime.SessionStore
	verifyCurrent func(string) bool
	sourceFunc    func() string
	loopbackOnly  bool
	tls           bool
}

var currentWebAccess webAccessState

func configureWebAccess(service *config.Service, sessions *daemonruntime.SessionStore, verify func(string) bool, sourceFunc func() string, loopbackOnly, tls bool) {
	currentWebAccess = webAccessState{
		configService: service, sessions: sessions, verifyCurrent: verify,
		sourceFunc: sourceFunc, loopbackOnly: loopbackOnly, tls: tls,
	}
}

func (s webAccessState) effectiveSource() string {
	if s.sourceFunc != nil {
		return s.sourceFunc()
	}
	return tokenSourceNone
}

// WebAccessSettings is the non-sensitive view of the server auth policy.
type WebAccessSettings struct {
	Source       string `json:"source"`
	Configured   bool   `json:"configured"`
	LoopbackOnly bool   `json:"loopbackOnly"`
	TLS          bool   `json:"tls"`
}

func (a *App) GetWebAccessSettings() (*WebAccessSettings, error) {
	src := currentWebAccess.effectiveSource()
	return &WebAccessSettings{
		Source:       src,
		Configured:   src != tokenSourceNone,
		LoopbackOnly: currentWebAccess.loopbackOnly,
		TLS:          currentWebAccess.tls,
	}, nil
}

// SetWebAccessToken changes the in-page managed access token. When master
// password, environment, or file auth is active, editing here is disabled.
func (a *App) SetWebAccessToken(currentToken, newToken string) error {
	src := currentWebAccess.effectiveSource()
	switch src {
	case tokenSourceMaster:
		return errors.New("web access is authenticated by the master password; change it in Settings -> Cloud Storage")
	case tokenSourceEnv:
		return errors.New("access token is managed by the environment variable; editing it here has no effect")
	case tokenSourceFile:
		return errors.New("access token is managed by --token-file; editing it here has no effect")
	}
	if currentWebAccess.configService == nil {
		return errors.New("web access settings unavailable")
	}
	// With no token configured (loopback only) there is nothing to re-enter.
	if src != tokenSourceNone &&
		(currentWebAccess.verifyCurrent == nil || !currentWebAccess.verifyCurrent(strings.TrimSpace(currentToken))) {
		return errors.New("current access token is incorrect")
	}
	if err := websettings.ValidateToken(strings.TrimSpace(newToken)); err != nil {
		return err
	}
	hash, err := websettings.HashToken(strings.TrimSpace(newToken))
	if err != nil {
		return err
	}
	if err := currentWebAccess.configService.SetWebAccessTokenHash(hash); err != nil {
		return fmt.Errorf("save access token failed: %w", err)
	}
	a.logInfof("web access token change completed")
	return nil
}

// The gateway exposes an explicit allowlist so desktop-only UI methods never
// become callable over HTTP. These two methods are the server builds' bridge
// for the prompt import/export flows: the browser cannot open a native file
// picker on the server host, so the web shell collects a server-side path and
// delegates to the same catalog service used by the desktop methods.
func init() {
	daemonAppMethodAllowlist["GetWebAccessSettings"] = struct{}{}
	daemonAppMethodAllowlist["SetWebAccessToken"] = struct{}{}
	daemonAppMethodAllowlist["ListServerDirectory"] = struct{}{}
	daemonAppMethodAllowlist["PrepareImportPromptsFromUpload"] = struct{}{}
	daemonAppMethodAllowlist["ExportPromptsToBytes"] = struct{}{}
	daemonAppMethodAllowlist["CleanupUploadDir"] = struct{}{}
	// UI-local business methods that the web client may call directly. They
	// use injected runtime dependencies and do not require a Wails context.
	for _, name := range []string{
		"GetAppVersion", "GetAppDataDir", "GetLogDir",
	} {
		daemonAppMethodAllowlist[name] = struct{}{}
	}
}

// ServerDirectoryEntry is one child of a server-side directory listing.
type ServerDirectoryEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
}

// ListServerDirectory powers the web directory picker. A missing path returns
// an empty list so the input can be used while the operator is still typing.
func (a *App) ListServerDirectory(dirPath string) ([]ServerDirectoryEntry, error) {
	dirPath = strings.TrimSpace(dirPath)
	if dirPath == "" {
		return []ServerDirectoryEntry{}, nil
	}
	entries, err := os.ReadDir(dirPath)
	if os.IsNotExist(err) {
		return []ServerDirectoryEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	result := make([]ServerDirectoryEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		result = append(result, ServerDirectoryEntry{
			Name:  name,
			Path:  filepath.Join(dirPath, name),
			IsDir: entry.IsDir(),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].IsDir != result[j].IsDir {
			return result[i].IsDir
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result, nil
}

// PrepareImportPromptsFromUpload previews a prompt bundle uploaded by the
// browser. The file never has to be written to a server path first.
func (a *App) PrepareImportPromptsFromUpload(content string) (*PromptImportPrepareResult, error) {
	if strings.TrimSpace(content) == "" {
		return &PromptImportPrepareResult{}, nil
	}
	service, root, err := a.promptService()
	if err != nil {
		a.logErrorf("web prompt upload prepare failed: load storage failed: %v", err)
		return nil, err
	}
	preview, err := service.PreviewPromptImport([]byte(content))
	if err != nil {
		a.logErrorf("web prompt upload prepare failed: root=%s err=%v", root, err)
		return nil, err
	}
	sessionID := a.promptImports.Create("", preview)
	a.logInfof("web prompt upload prepare completed: root=%s session=%s creates=%d conflicts=%d", root, sessionID, len(preview.Creates), len(preview.Conflicts))
	return &PromptImportPrepareResult{
		SessionID: sessionID,
		Creates:   preview.Creates,
		Conflicts: preview.Conflicts,
	}, nil
}

// ExportPromptsToBytes returns the same bundle a desktop export writes to a
// file, so the browser can download it as a Blob.
func (a *App) ExportPromptsToBytes(names []string) (string, error) {
	data, err := a.exportPromptsJSON(names)
	if err != nil {
		a.logErrorf("web prompt export to bytes failed: %v", err)
		return "", err
	}
	return string(data), nil
}

// CleanupUploadDir removes a temporary upload after import. The ID is
// generated by the gateway and validated here to avoid path traversal.
func (a *App) CleanupUploadDir(uploadID string) error {
	uploadID = strings.TrimSpace(uploadID)
	if uploadID == "" {
		return nil
	}
	if len(uploadID) != 32 {
		return fmt.Errorf("invalid upload id")
	}
	for _, r := range uploadID {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return fmt.Errorf("invalid upload id")
		}
	}
	target := filepath.Join(a.dataDir(), serverRuntimeDirName, "uploads", uploadID)
	return os.RemoveAll(target)
}
