package fscopy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirCopiesRegularTree(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("root"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "a.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "out")
	if err := Dir(src, dst); err != nil {
		t.Fatal(err)
	}
	assertContent(t, filepath.Join(dst, "SKILL.md"), "root")
	assertContent(t, filepath.Join(dst, "sub", "a.txt"), "nested")
}

func TestDirResolvesSymlinkedSourceRoot(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "SKILL.md"), []byte("linked"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(base, "link")
	if err := os.Symlink(real, linkPath); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(base, "out")
	if err := Dir(linkPath, dst); err != nil {
		t.Fatalf("copy from symlinked root failed: %v", err)
	}
	assertContent(t, filepath.Join(dst, "SKILL.md"), "linked")
}

func assertContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(data) != want {
		t.Fatalf("%s = %q, want %q", path, data, want)
	}
}