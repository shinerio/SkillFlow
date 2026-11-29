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
	source        string
	loopbackOnly  bool
	tls           bool
}

var currentWebAccess webAccessState

func configureWebAccess(service *config.Service, sessions *daemonruntime.SessionStore, verify func(string) bool, source string, loopbackOnly, tls bool) {
	currentWebAccess = webAccessState{
		configService: service, sessions: sessions, verifyCurrent: verify,
		source: source, loopbackOnly: loopbackOnly, tls: tls,
	}
}

// WebAccessSettings is the non-sensitive view of the server auth policy.
type WebAccessSettings struct {
	Source       string `json:"source"`
	Configured   bool   `json:"configured"`
	LoopbackOnly bool   `json:"loopbackOnly"`
	TLS          bool   `json:"tls"`
}

func (a *App) GetWebAccessSettings() (*WebAccessSettings, error) {
	return &WebAccessSettings{
		Source:       currentWebAccess.source,
		Configured:   currentWebAccess.source != tokenSourceNone,
		LoopbackOnly: currentWebAccess.loopbackOnly,
		TLS:          currentWebAccess.tls,
	}, nil
}

// SetWebAccessToken changes the in-page managed access token. Environment and
// file sources take precedence and cannot be changed from the browser.
func (a *App) SetWebAccessToken(currentToken, newToken string) error {
	switch currentWebAccess.source {
	case tokenSourceEnv:
		return errors.New("access token is managed by the environment variable; editing it here has no effect")
	case tokenSourceFile:
		return errors.New("access token is managed by --token-file; editing it here has no effect")
	}
	if currentWebAccess.configService == nil {
		return errors.New("web access settings unavailable")
	}
	// With no token configured (loopback only) there is nothing to re-enter.
	if currentWebAccess.source != tokenSourceNone &&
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
	currentWebAccess.source = tokenSourceStored
	a.logInfof("web access token change completed")
	return nil
}

// The gateway exposes an explicit allowlist so desktop-only UI methods never
// become callable over HTTP. These two methods are the server builds' bridge
// for the prompt import/export flows: the browser cannot open a native file
// picker on the server host, so the web shell collects a server-side path and
// delegates to the same catalog service used by the desktop methods.
func init() {
	daemonAppMethodAllowlist["PrepareImportPromptsFromPath"] = struct{}{}
	daemonAppMethodAllowlist["ExportPromptsToPath"] = struct{}{}
	daemonAppMethodAllowlist["GetWebAccessSettings"] = struct{}{}
	daemonAppMethodAllowlist["SetWebAccessToken"] = struct{}{}
	daemonAppMethodAllowlist["ListServerDirectory"] = struct{}{}
	daemonAppMethodAllowlist["PrepareImportPromptsFromUpload"] = struct{}{}
	daemonAppMethodAllowlist["ExportPromptsToBytes"] = struct{}{}
	daemonAppMethodAllowlist["CleanupUploadDir"] = struct{}{}
	// UI-local business methods that the web client may call directly. They
	// use injected runtime dependencies and do not require a Wails context.
	for _, name := range []string{
		"AddCustomAgent", "RemoveCustomAgent", "CheckAppUpdate", "ExportPrompts",
		"GetAllModulePushTargets", "GetMemoryPushConfig", "GetMemoryPushStatus",
		"GetModuleMemory", "GetModulePushTargets", "GetSkippedUpdateVersion",
		"ListCloudFiles", "PromptRootDir", "PushAllMemory", "PushMemoryToAgent",
		"SaveModulePushTargets", "GetAppVersion", "GetAppDataDir", "GetLogDir",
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
	sessionID := a.promptImports.CreateFromContent([]byte(content), preview)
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

// PrepareImportPromptsFromPath is the web counterpart of
// PrepareImportPrompts. It shares the desktop validation and session store;
// only the file-picker step is replaced by an explicit server-side path.
func (a *App) PrepareImportPromptsFromPath(filePath string) (*PromptImportPrepareResult, error) {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return &PromptImportPrepareResult{}, nil
	}

	service, root, err := a.promptService()
	if err != nil {
		a.logErrorf("web prompt import prepare failed: load storage failed: %v", err)
		return nil, err
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		a.logErrorf("web prompt import prepare failed: file=%s err=%v", filePath, err)
		return nil, fmt.Errorf("read prompt file: %w", err)
	}
	preview, err := service.PreviewPromptImport(data)
	if err != nil {
		a.logErrorf("web prompt import prepare failed: file=%s err=%v", filePath, err)
		return nil, err
	}
	sessionID := a.promptImports.Create(filePath, preview)
	a.logInfof("web prompt import prepare completed: file=%s root=%s session=%s creates=%d conflicts=%d",
		filePath, root, sessionID, len(preview.Creates), len(preview.Conflicts))
	return &PromptImportPrepareResult{
		SessionID: sessionID,
		Creates:   preview.Creates,
		Conflicts: preview.Conflicts,
	}, nil
}

// ExportPromptsToPath is the web counterpart of ExportPromptsByNames. It uses
// the same bundle serializer and writes to a server-side path supplied by the
// authenticated browser user.
func (a *App) ExportPromptsToPath(names []string, filePath string) (string, error) {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return "", nil
	}

	service, root, err := a.promptService()
	if err != nil {
		a.logErrorf("web prompt export failed: load storage failed: %v", err)
		return "", err
	}
	data, err := service.ExportPromptBundle(names)
	if err != nil {
		a.logErrorf("web prompt export failed: root=%s err=%v", root, err)
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		a.logErrorf("web prompt export failed: mkdir dir=%s err=%v", filepath.Dir(filePath), err)
		return "", err
	}
	if err := os.WriteFile(filePath, data, 0o644); err != nil {
		a.logErrorf("web prompt export failed: file=%s err=%v", filePath, err)
		return "", fmt.Errorf("write prompt file: %w", err)
	}
	a.logInfof("web prompt export completed: file=%s root=%s promptCount=%d", filePath, root, len(names))
	return filePath, nil
}
