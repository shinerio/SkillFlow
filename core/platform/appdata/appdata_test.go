package appdata_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/shinerio/skillflow/core/platform/appdata"
	"github.com/stretchr/testify/assert"
)

func TestDirUsesExpectedPlatformSuffix(t *testing.T) {
	dir := filepath.Clean(appdata.Dir())

	switch runtime.GOOS {
	case "windows":
		assert.Equal(t, ".skillflow", filepath.Base(dir))
	case "darwin":
		expectedSuffix := filepath.Join("Library", "Application Support", "SkillFlow")
		assert.True(t, strings.HasSuffix(dir, expectedSuffix), "dir=%s", dir)
	default:
		assert.Equal(t, ".skillflow", filepath.Base(dir))
	}
}

func TestDirHonorsDataDirOverride(t *testing.T) {
	t.Setenv(appdata.EnvDataDir, "")
	defaultDir := appdata.Dir()

	override := filepath.Join(t.TempDir(), "skillflow-override")
	t.Setenv(appdata.EnvDataDir, "  "+override+"  ")
	assert.Equal(t, filepath.Clean(override), appdata.Dir())

	t.Setenv(appdata.EnvDataDir, "   ")
	assert.Equal(t, defaultDir, appdata.Dir())
}

func TestSkillsDirJoinsUnderDataDir(t *testing.T) {
	root := filepath.Join("tmp", "skillflow-data")
	assert.Equal(t, filepath.Join(root, "skills"), appdata.SkillsDir(root))
}

func TestRepoCacheDirJoinsUnderDataDir(t *testing.T) {
	root := filepath.Join("tmp", "skillflow-data")
	assert.Equal(t, filepath.Join(root, "cache", "repos"), appdata.RepoCacheDir(root))
}
