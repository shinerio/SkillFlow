//go:build windows

package link

import (
	"os"
	"path/filepath"
	"testing"
)

// TestJunctionCreateDetectResolveRemove verifies the Windows default install
// form: a directory junction created without privileges must be detected as a
// link (Go reports junctions as ModeIrregular), resolve to its target, and be
// removable without touching library content.
func TestJunctionCreateDetectResolveRemove(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "library-skill")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(base, "installed")
	if err := createJunction(target, linkPath); err != nil {
		t.Fatalf("create junction: %v", err)
	}
	if !IsLink(linkPath) {
		t.Fatal("junction must be detected as link (ModeIrregular)")
	}
	if !PointsTo(linkPath, target) {
		resolved, err := Resolve(linkPath)
		t.Fatalf("junction must resolve to target; got %q, %v", resolved, err)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range entries {
		if entry.Name() == "installed" {
			found = true
			if !EntryIsDirLike(base, entry) {
				t.Fatal("junction entry must be dir-like for scanning")
			}
		}
	}
	if !found {
		t.Fatal("junction entry missing")
	}
	if _, err := os.Stat(filepath.Join(linkPath, "SKILL.md")); err != nil {
		t.Fatal("reading through junction must work")
	}
	if err := Remove(linkPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "SKILL.md")); err != nil {
		t.Fatal("library content must survive junction removal")
	}
}