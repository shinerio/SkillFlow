package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillInstallModeDefaultsToSymlink(t *testing.T) {
	service := NewService(t.TempDir())
	cfg, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SkillInstallMode != "symlink" {
		t.Fatalf("default install mode = %q, want symlink", cfg.SkillInstallMode)
	}
}

func TestSkillInstallModeRoundTripAndNormalization(t *testing.T) {
	dir := t.TempDir()
	service := NewService(dir)
	cfg, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.SkillInstallMode = "copy"
	if err := service.Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SkillInstallMode != "copy" {
		t.Fatalf("round trip = %q, want copy", loaded.SkillInstallMode)
	}

	// The mode is a shared preference: it must live in config.json, not local.
	sharedData, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sharedData), `"skillInstallMode": "copy"`) {
		t.Fatal("skillInstallMode must persist in shared config.json")
	}

	cfg.SkillInstallMode = "bogus"
	if err := service.Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err = service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SkillInstallMode != "symlink" {
		t.Fatalf("invalid mode must normalize to symlink, got %q", loaded.SkillInstallMode)
	}
}

