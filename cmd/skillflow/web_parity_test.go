//go:build server

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Methods intentionally unavailable over HTTP. Shell-only methods are
// implemented by lib/shell.ts in the browser; dialog-coupled import methods
// have content-based web counterparts.
var webMethodDenylist = map[string]string{
	"ApplyAppUpdate":         "desktop-only binary replacement",
	"DaemonTestEcho":         "test-only helper",
	"DaemonTestJoin":         "test-only helper",
	"DownloadAppUpdate":      "desktop-only binary download",
	"ExportPromptsByNames":   "dialog-coupled; use ExportPromptsToBytes",
	"GetBackendClientConfig": "desktop helper discovery only",
	"Greet":                  "test template leftover",
	"ImportPrompts":          "dialog-coupled; use PrepareImportPromptsFromUpload",
	"OpenAppDataDir":         "shell method implemented in the browser",
	"OpenFolderDialog":       "shell method implemented in the browser",
	"OpenGitBackupDir":       "shell method implemented in the browser",
	"OpenLogDir":             "shell method implemented in the browser",
	"OpenMemoryInEditor":     "shell method implemented in the browser",
	"OpenPath":               "shell method implemented in the browser",
	"OpenURL":                "shell method implemented in the browser",
	"PrepareImportPrompts":   "dialog-coupled; use PrepareImportPromptsFromUpload",
}

func TestEveryAppMethodIsClassifiedForWeb(t *testing.T) {
	appType := reflect.TypeOf(&App{})
	for i := 0; i < appType.NumMethod(); i++ {
		name := appType.Method(i).Name
		_, allowed := daemonAppMethodAllowlist[name]
		_, denied := webMethodDenylist[name]
		assert.True(t, allowed || denied, "App method %s is neither exposed nor explicitly denied", name)
		assert.False(t, allowed && denied, "App method %s is both exposed and denied", name)
	}
	for name := range daemonAppMethodAllowlist {
		_, ok := appType.MethodByName(name)
		assert.True(t, ok, "gateway exposes unknown App method %s", name)
	}
}

var wailsImportPattern = regexp.MustCompile(`(?s)import\s*(?:\*\s*as\s*\w+\s*)?\{?[^;]*?\}?\s*from\s*['"][^'"]*wailsjs/(?:go/main/App|runtime/runtime)['"]`)

func TestFrontendWailsImportsAreCentralized(t *testing.T) {
	root := filepath.Join("frontend", "src")
	allowedFiles := map[string]bool{
		"lib/shell.ts":     true,
		"lib/clipboard.ts": true,
	}
	err := filepath.WalkDir(root, func(name string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".ts") && !strings.HasSuffix(name, ".tsx") {
			return nil
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if !wailsImportPattern.Match(data) {
			return nil
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		assert.True(t, allowedFiles[filepath.ToSlash(rel)], "direct Wails import outside shell boundary: %s", rel)
		return nil
	})
	require.NoError(t, err)
}
