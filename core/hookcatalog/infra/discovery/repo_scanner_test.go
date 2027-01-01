package discovery_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shinerio/skillflow/core/hookcatalog/infra/discovery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepoScannerHandlesCollectionAttributesPathsAndSkipRules(t *testing.T) {
	repoDir := t.TempDir()

	// Valid .claude/settings.json with HTTP hook + timeout + headers
	require.NoError(t, os.MkdirAll(filepath.Join(repoDir, ".claude"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repoDir, ".claude", "settings.json"), []byte(`{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          {
            "type": "http",
            "url": "https://hooks.example.com/check",
            "headers": { "X-Team": "sec" },
            "timeout": 12
          }
        ]
      }
    ]
  }
}`), 0o644))

	// False suffix dir "foo.claude/settings.json" must NOT be scanned.
	require.NoError(t, os.MkdirAll(filepath.Join(repoDir, "foo.claude"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repoDir, "foo.claude", "settings.json"), []byte(`{
  "hooks": { "Stop": [{ "hooks": [{ "type": "command", "command": "echo nope" }] }] }
}`), 0o644))

	// node_modules should be skipped.
	require.NoError(t, os.MkdirAll(filepath.Join(repoDir, "node_modules", "pkg"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repoDir, "node_modules", "pkg", "hooks.json"), []byte(`{
  "hooks": { "Stop": [{ "hooks": [{ "type": "command", "command": "echo ignored" }] }] }
}`), 0o644))

	scanner := discovery.NewRepoScanner()
	found, err := scanner.ScanRepo(repoDir, "github.com/acme/hooks", "https://github.com/acme/hooks.git", 5)
	require.NoError(t, err)
	require.Len(t, found, 1)

	item := found[0]
	assert.Equal(t, "https://hooks.example.com/check", item.Hook.Handler.URL)
	assert.Equal(t, 12, item.Hook.Handler.TimeoutSec)
	assert.Equal(t, "sec", item.Hook.Handler.Headers["X-Team"])
	// Must have only one '#' separator in LogicalKey.
	assert.Equal(t, 1, strings.Count(item.LogicalKey, "#"))
}

func TestRepoScannerRejectsEscapingScriptSymlinkAndDistinguishesHeaders(t *testing.T) {
	repoDir := t.TempDir()
	outsideFile := filepath.Join(t.TempDir(), "outside-secret.txt")
	require.NoError(t, os.WriteFile(outsideFile, []byte("TOP-SECRET-OUTSIDE"), 0o600))

	bundleDir := filepath.Join(repoDir, "bundle")
	scriptsDir := filepath.Join(bundleDir, "scripts")
	require.NoError(t, os.MkdirAll(scriptsDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "hook.json"), []byte(`{
  "name": "Safe Bundle",
  "event": "stop",
  "handler": { "type": "command", "command": "sh \"${HOOK_DIR}/scripts/ok.sh\"" }
}`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(scriptsDir, "ok.sh"), []byte("#!/bin/sh\necho ok\n"), 0o755))
	_ = os.Symlink(outsideFile, filepath.Join(scriptsDir, "leak.sh"))

	// Two HTTP hooks with identical URL/event/matcher but distinct headers must both be discovered.
	require.NoError(t, os.WriteFile(filepath.Join(repoDir, "hooks.json"), []byte(`{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          { "type": "http", "url": "https://example.com/hook", "headers": { "X-Team": "alpha" } },
          { "type": "http", "url": "https://example.com/hook", "headers": { "X-Team": "beta" } }
        ]
      }
    ]
  }
}`), 0o644))

	scanner := discovery.NewRepoScanner()
	found, err := scanner.ScanRepo(repoDir, "github.com/acme/sec", "https://github.com/acme/sec.git", 5)
	require.NoError(t, err)
	require.Len(t, found, 3, "bundle + 2 distinct-header HTTP hooks must all be discovered")

	for _, c := range found {
		if c.Hook.Name == "Safe Bundle" {
			assert.Contains(t, c.Scripts, "ok.sh")
			assert.NotContains(t, c.Scripts, "leak.sh", "escaping symlink script must be rejected")
		}
	}
}
