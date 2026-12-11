package installrepo

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/shinerio/skillflow/core/agentintegration/domain"
)

func TestLoadMissingFileReturnsEmptyRegistry(t *testing.T) {
	store := NewFilesystemStore(t.TempDir())
	registry, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if registry.CutoverDone {
		t.Fatal("fresh registry must not be marked cut over")
	}
	if registry.Installs == nil {
		t.Fatal("installs map must be initialized")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewFilesystemStore(dir)
	want := domain.InstallRegistry{
		CutoverDone: true,
		Installs: map[string]map[string]domain.SkillInstall{
			"sk1": {"claude-code": {Mode: domain.InstallModeSymlink, InstalledAt: time.Now().UTC().Truncate(time.Second)}},
		},
	}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !got.CutoverDone {
		t.Fatal("cutover marker lost")
	}
	rec := got.Installs["sk1"]["claude-code"]
	if rec.Mode != domain.InstallModeSymlink {
		t.Fatalf("mode = %q", rec.Mode)
	}
	if !rec.InstalledAt.Equal(want.Installs["sk1"]["claude-code"].InstalledAt) {
		t.Fatal("installedAt lost")
	}
	if filepath.Base(store.Path()) != FileName {
		t.Fatalf("file name must keep *local.json suffix for backup exclusion: %s", store.Path())
	}
}