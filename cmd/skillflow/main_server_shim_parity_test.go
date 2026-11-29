//go:build server

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var shellImportPattern = regexp.MustCompile(`(?s)import\s*\{([^}]+)\}\s*from\s*['"]([^'"]+)['"]`)

// frontendShellMethods reads the real frontend sources instead of a hardcoded
// list, so adding a new Wails shell call without implementing its web shim
// counterpart fails the server test suite.
func frontendShellMethods(t *testing.T) (appMethods, runtimeMethods []string) {
	t.Helper()
	root := filepath.Join("frontend", "src")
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
		for _, match := range shellImportPattern.FindAllStringSubmatch(string(data), -1) {
			spec := match[2]
			var target *[]string
			switch {
			case strings.HasSuffix(spec, "/wailsjs/go/main/App"):
				target = &appMethods
			case strings.HasSuffix(spec, "/wailsjs/runtime/runtime"):
				target = &runtimeMethods
			default:
				continue
			}
			for _, symbol := range strings.Split(match[1], ",") {
				method := strings.TrimSpace(strings.Split(symbol, " as ")[0])
				if method != "" && !containsString(*target, method) {
					*target = append(*target, method)
				}
			}
		}
		return nil
	})
	require.NoError(t, err)
	return appMethods, runtimeMethods
}

func containsString(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func TestDevShimCoversEveryFrontendShellMethod(t *testing.T) {
	appMethods, runtimeMethods := frontendShellMethods(t)
	require.NotEmpty(t, appMethods, "frontend source tree not found or no shell calls detected")
	require.NotEmpty(t, runtimeMethods)

	script := string(devShimScriptFor(t.TempDir()))
	for _, method := range append(appMethods, runtimeMethods...) {
		assert.Contains(t, script, method+":", "web shim is missing shell method %s", method)
	}
}

func TestDevShimScriptIsValidJavaScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available for a JavaScript syntax check")
	}
	scriptPath := filepath.Join(t.TempDir(), "shim.js")
	require.NoError(t, os.WriteFile(scriptPath, devShimScriptFor(`/srv/skillflow`), 0o600))

	output, err := exec.Command(node, "--check", scriptPath).CombinedOutput()
	require.NoError(t, err, "shim script must parse: %s", string(output))
}

func TestServerBridgeMethodsAreExposedThroughGateway(t *testing.T) {
	for _, method := range []string{"PrepareImportPromptsFromPath", "ExportPromptsToPath"} {
		_, ok := daemonAppMethodAllowlist[method]
		assert.True(t, ok, "gateway must expose %s", method)
		assert.Contains(t, string(devShimScript), method)
	}

	app := NewApp()
	result, err := app.PrepareImportPromptsFromPath("  ")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Empty(t, result.SessionID)

	path, err := app.ExportPromptsToPath(nil, "  ")
	require.NoError(t, err)
	assert.Empty(t, path)
}
