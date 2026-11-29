package appdata

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// EnvDataDir overrides the platform default data directory for every build
// form (desktop, daemon, and headless server). It is read on every call so
// tests and embedders can change it without restart.
const EnvDataDir = "SKILLFLOW_DATA_DIR"

func Dir() string {
	if override := strings.TrimSpace(os.Getenv(EnvDataDir)); override != "" {
		return filepath.Clean(override)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(home, ".skillflow")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "SkillFlow")
	default: // linux and other headless unix systems
		return filepath.Join(home, ".skillflow")
	}
}

func SkillsDir(dataDir string) string {
	return filepath.Join(dataDir, "skills")
}

func RepoCacheDir(dataDir string) string {
	return filepath.Join(dataDir, "cache", "repos")
}

func MemoryDir(dataDir string) string {
	return filepath.Join(dataDir, "memory")
}
