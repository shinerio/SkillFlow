package adapters

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultPlatformRootsCrossOS(t *testing.T) {
	macRoots := DefaultPlatformRootsFor("darwin", "/Users/alice", func(string) string { return "" })
	assert.Equal(t, filepath.Clean("/Users/alice/.orca/bots"), macRoots.Orca)
	assert.Equal(t, filepath.Clean("/Users/alice/.openclaw/workspace"), macRoots.OpenClaw)
	assert.Equal(t, filepath.Clean("/Users/alice/.hermes"), macRoots.Hermes)

	linuxRoots := DefaultPlatformRootsFor("linux", "/home/alice", func(string) string { return "" })
	assert.Equal(t, filepath.Clean("/home/alice/.orca/bots"), linuxRoots.Orca)
	assert.Equal(t, filepath.Clean("/home/alice/.openclaw/workspace"), linuxRoots.OpenClaw)
	assert.Equal(t, filepath.Clean("/home/alice/.hermes"), linuxRoots.Hermes)

	winEnv := map[string]string{
		"LOCALAPPDATA": "/Users/alice/AppData/Local",
	}
	winRoots := DefaultPlatformRootsFor("windows", "/Users/alice", func(k string) string { return winEnv[k] })
	assert.Equal(t, filepath.Clean("/Users/alice/.orca/bots"), winRoots.Orca)
	assert.Equal(t, filepath.Clean("/Users/alice/.openclaw/workspace"), winRoots.OpenClaw)
	assert.Equal(t, filepath.Clean("/Users/alice/AppData/Local/hermes"), winRoots.Hermes)

	// Environment variable overrides take precedence on all OSes.
	overrideEnv := map[string]string{
		"HERMES_HOME":            "/custom/hermes-home",
		"OPENCLAW_WORKSPACE_DIR": "/custom/openclaw-ws",
	}
	overrideRoots := DefaultPlatformRootsFor("linux", "/home/alice", func(k string) string { return overrideEnv[k] })
	assert.Equal(t, filepath.Clean("/custom/openclaw-ws"), overrideRoots.OpenClaw)
	assert.Equal(t, filepath.Clean("/custom/hermes-home"), overrideRoots.Hermes)
}

func TestHermesReadMetadataNormalizesWindowsAndUnixDefaultRoot(t *testing.T) {
	a := HermesAdapter{}

	name, slug, _, _ := a.ReadMetadata("/Users/alice/.hermes")
	assert.Equal(t, "Hermes Default", name)
	assert.Equal(t, "hermes-default", slug)

	name, slug, _, _ = a.ReadMetadata("/Users/alice/AppData/Local/hermes")
	assert.Equal(t, "Hermes Default", name)
	assert.Equal(t, "hermes-default", slug)

	// A profile named "hermes" inside profiles/ keeps its profile slug.
	name, slug, _, _ = a.ReadMetadata("/Users/alice/.hermes/profiles/researcher")
	assert.Equal(t, "researcher", name)
	assert.Equal(t, "researcher", slug)
}

func TestExpandPathSupportsTildeAndEnvVars(t *testing.T) {
	t.Setenv("SF_TEST_ROOT", "/tmp/sf-cross-os")
	assert.Equal(t, filepath.Clean("/tmp/sf-cross-os/bots"), ExpandPath("%SF_TEST_ROOT%/bots"))
	assert.Equal(t, filepath.Clean("/tmp/sf-cross-os/bots"), ExpandPath("$SF_TEST_ROOT/bots"))
}
