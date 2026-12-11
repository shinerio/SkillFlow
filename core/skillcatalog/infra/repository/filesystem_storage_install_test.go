package repository

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportRecordsContentHash(t *testing.T) {
	root := t.TempDir()
	storage := NewFilesystemStorage(filepath.Join(root, "skills"))
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	skill, err := storage.Import(src, "Default", "manual", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if skill.ContentHash == "" {
		t.Fatal("import must record a content fingerprint")
	}
	loaded, err := storage.Get(skill.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ContentHash != skill.ContentHash {
		t.Fatal("content hash must persist in meta")
	}
}

func TestOverwriteFromDirIsAtomicAndRefreshesHash(t *testing.T) {
	root := t.TempDir()
	storage := NewFilesystemStorage(filepath.Join(root, "skills"))
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	skill, err := storage.Import(src, "Default", "github", "https://github.com/a/b", "demo")
	if err != nil {
		t.Fatal(err)
	}

	// A symlinked observer (agent install) must keep resolving across the swap.
	observer := filepath.Join(root, "observer")
	if err := os.Symlink(skill.Path, observer); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := storage.OverwriteFromDir(skill.ID, src); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(observer, "SKILL.md"))
	if err != nil || string(data) != "v2" {
		t.Fatalf("observer must see new content through the link: %q, %v", data, err)
	}
	loaded, err := storage.Get(skill.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ContentHash == skill.ContentHash {
		t.Fatal("content hash must refresh after overwrite")
	}

	// No staging leftovers next to the library dir.
	entries, err := os.ReadDir(filepath.Dir(skill.Path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".update-") || strings.Contains(entry.Name(), ".old-") {
			t.Fatalf("staging leftover: %s", entry.Name())
		}
	}
}

func TestOverwriteFromDirResolvesSymlinkedSource(t *testing.T) {
	root := t.TempDir()
	storage := NewFilesystemStorage(filepath.Join(root, "skills"))
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	skill, err := storage.Import(src, "Default", "manual", "", "")
	if err != nil {
		t.Fatal(err)
	}
	linkSrc := filepath.Join(root, "link-src")
	if err := os.Symlink(src, linkSrc); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := storage.OverwriteFromDir(skill.ID, linkSrc); err != nil {
		t.Fatalf("overwrite from symlinked source failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(skill.Path, "SKILL.md"))
	if err != nil || string(data) != "v2" {
		t.Fatalf("content = %q, %v", data, err)
	}
}