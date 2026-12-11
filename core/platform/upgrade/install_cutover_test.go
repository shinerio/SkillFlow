package upgrade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
)

func setupCutoverFixture(t *testing.T) (dataDir, pushDir string) {
	t.Helper()
	dataDir = t.TempDir()
	pushDir = filepath.Join(dataDir, "agent-skills")

	// Library skill + meta without ContentHash (pre-104 format).
	skillDir := filepath.Join(dataDir, "skills", "Default", "demo")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	metaDir := filepath.Join(dataDir, "meta")
	if err := os.MkdirAll(metaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := map[string]any{
		"ID": "sk1", "Name": "demo", "Category": "Default",
		"Path": "skills/Default/demo", "Source": "github",
	}
	writeJSON(t, filepath.Join(metaDir, "sk1.json"), meta)

	// Existing pushed copy in the agent push dir.
	writeSkill(t, filepath.Join(pushDir, "demo"), "old-pushed-copy")

	// config_local with the agent push dir.
	writeJSON(t, filepath.Join(dataDir, "config_local.json"), map[string]any{
		"agents": []map[string]any{{"name": "claude-code", "pushDir": pushDir}},
	})
	return dataDir, pushDir
}

func writeJSON(t *testing.T, path string, payload any) {
	t.Helper()
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSkill(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func loadRegistry(t *testing.T, dataDir string) agentdomain.InstallRegistry {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dataDir, "agent_installs_local.json"))
	if err != nil {
		t.Fatal(err)
	}
	var registry agentdomain.InstallRegistry
	if err := json.Unmarshal(data, &registry); err != nil {
		t.Fatal(err)
	}
	return registry
}

func TestCutoverAdoptsLegacyCopiesAndBackfillsHash(t *testing.T) {
	dataDir, pushDir := setupCutoverFixture(t)
	if err := Run(dataDir); err != nil {
		t.Fatal(err)
	}
	registry := loadRegistry(t, dataDir)
	if !registry.CutoverDone {
		t.Fatal("cutover marker must be set")
	}
	rec := registry.Installs["sk1"]["claude-code"]
	if rec.Mode != agentdomain.InstallModeCopy {
		t.Fatalf("legacy copy must be adopted as copy install, got %q", rec.Mode)
	}
	if _, err := os.Stat(filepath.Join(pushDir, "demo", "SKILL.md")); err != nil {
		t.Fatal("adoption must not modify the pushed copy")
	}

	data, err := os.ReadFile(filepath.Join(dataDir, "meta", "sk1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	if hash, _ := meta["ContentHash"].(string); hash == "" {
		t.Fatal("ContentHash must be backfilled")
	}
}

func TestCutoverIsOneShotAndNeverReadopts(t *testing.T) {
	dataDir, pushDir := setupCutoverFixture(t)
	if err := Run(dataDir); err != nil {
		t.Fatal(err)
	}

	// Simulate uninstall (record removed) followed by the user manually
	// placing same-name content back into the push dir.
	registry := loadRegistry(t, dataDir)
	delete(registry.Installs, "sk1")
	writeJSON(t, filepath.Join(dataDir, "agent_installs_local.json"), registry)
	writeSkill(t, filepath.Join(pushDir, "demo"), "user-manual-content")

	if err := Run(dataDir); err != nil {
		t.Fatal(err)
	}
	registry = loadRegistry(t, dataDir)
	if _, ok := registry.Installs["sk1"]; ok {
		t.Fatal("cutover must never re-adopt directories after the one-shot run")
	}
}

func TestCutoverSkipsLinksAndMissingDirs(t *testing.T) {
	dataDir, pushDir := setupCutoverFixture(t)
	// Replace the real copy with a symlink: runtime reconciliation adopts
	// owned links, the cutover must not record it as a copy.
	if err := os.RemoveAll(filepath.Join(pushDir, "demo")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dataDir, "skills", "Default", "demo"), filepath.Join(pushDir, "demo")); err != nil {
		t.Fatal(err)
	}
	if err := Run(dataDir); err != nil {
		t.Fatal(err)
	}
	registry := loadRegistry(t, dataDir)
	if _, ok := registry.Installs["sk1"]["claude-code"]; ok {
		t.Fatal("symlinked target must not be adopted as a copy install")
	}
}

func TestCutoverToleratesCorruptMetaFiles(t *testing.T) {
	dataDir, _ := setupCutoverFixture(t)
	// A zero-byte meta file must not abort startup: skillcatalog ListAll
	// skips corrupt meta, and the cutover runs before logger init, so a
	// fatal error here would silently kill the app.
	if err := os.WriteFile(filepath.Join(dataDir, "meta", "corrupt.json"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(dataDir); err != nil {
		t.Fatalf("cutover must tolerate corrupt meta files: %v", err)
	}
	registry := loadRegistry(t, dataDir)
	if !registry.CutoverDone {
		t.Fatal("cutover must complete despite corrupt meta")
	}
	if _, ok := registry.Installs["sk1"]["claude-code"]; !ok {
		t.Fatal("healthy skills must still be adopted")
	}
	data, err := os.ReadFile(filepath.Join(dataDir, "meta", "corrupt.json"))
	if err != nil || len(data) != 0 {
		t.Fatal("corrupt meta file must be left untouched")
	}
}

func TestCutoverOnFreshDataDirCreatesMarkerOnly(t *testing.T) {
	dataDir := t.TempDir()
	if err := Run(dataDir); err != nil {
		t.Fatal(err)
	}
	registry := loadRegistry(t, dataDir)
	if !registry.CutoverDone || len(registry.Installs) != 0 {
		t.Fatalf("fresh registry: %+v", registry)
	}
}