//go:build server

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The gateway exposes an explicit allowlist so desktop-only UI methods never
// become callable over HTTP. These two methods are the server builds' bridge
// for the prompt import/export flows: the browser cannot open a native file
// picker on the server host, so the web shell collects a server-side path and
// delegates to the same catalog service used by the desktop methods.
func init() {
	daemonAppMethodAllowlist["PrepareImportPromptsFromPath"] = struct{}{}
	daemonAppMethodAllowlist["ExportPromptsToPath"] = struct{}{}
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
