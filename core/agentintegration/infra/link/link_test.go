package link

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateResolveAndRemoveSymlink(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "library-skill")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(base, "installed")
	if err := Create(target, linkPath); err != nil {
		t.Fatal(err)
	}
	if !IsLink(linkPath) {
		t.Fatal("expected link to be detected")
	}
	if !PointsTo(linkPath, target) {
		t.Fatal("expected link to point at target")
	}
	resolved, err := Resolve(linkPath)
	if err != nil || !SamePath(resolved, target) {
		t.Fatalf("resolve = %q, %v; want %q", resolved, err, target)
	}
	if err := Remove(linkPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(linkPath); !os.IsNotExist(err) {
		t.Fatal("link should be gone")
	}
	if _, err := os.Stat(filepath.Join(target, "SKILL.md")); err != nil {
		t.Fatal("library content must survive link removal")
	}
}

func TestEntryIsDirLikeFollowsLinkedDirectories(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, filepath.Join(base, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, entry := range entries {
		got[entry.Name()] = EntryIsDirLike(base, entry)
	}
	if !got["real"] || !got["linked"] {
		t.Fatalf("real and linked dirs must be dir-like: %v", got)
	}
	if got["file.txt"] {
		t.Fatal("regular file must not be dir-like")
	}
}

func TestPointsToFalseForForeignTarget(t *testing.T) {
	base := t.TempDir()
	a := filepath.Join(base, "a")
	b := filepath.Join(base, "b")
	for _, dir := range []string{a, b} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linkPath := filepath.Join(base, "link")
	if err := os.Symlink(a, linkPath); err != nil {
		t.Fatal(err)
	}
	if PointsTo(linkPath, b) {
		t.Fatal("link to a must not point at b")
	}
	if !PointsTo(linkPath, a) {
		t.Fatal("link to a must point at a")
	}
}