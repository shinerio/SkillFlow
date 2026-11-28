package repository

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/subagentcatalog/domain"
)

const sampleAgent = "---\nname: Backend Architect\ndescription: Scalable system design specialist\ncolor: blue\nemoji: 🏗️\nvibe: Systems thinker.\n---\n\n# Backend Architect Agent Personality\n"

func TestCreateListsGetsAndDeletes(t *testing.T) {
	root := t.TempDir()
	storage := NewFilesystemStorage(root)

	created, err := storage.Create("backend-architect", "engineering", sampleAgent, "agency-agents", "https://github.com/msitarzewski/agency-agents")
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "backend-architect" {
		t.Fatalf("unexpected name: %q", created.Name)
	}
	if created.DisplayName != "Backend Architect" {
		t.Fatalf("unexpected display name: %q", created.DisplayName)
	}
	if created.Category != "engineering" {
		t.Fatalf("unexpected category: %q", created.Category)
	}
	if created.Source != "agency-agents" {
		t.Fatalf("unexpected source: %q", created.Source)
	}
	if _, err := os.Stat(filepath.Join(root, "engineering", "backend-architect", domain.FileName)); err != nil {
		t.Fatalf("agent file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "engineering", "backend-architect", domain.MetaFileName)); err != nil {
		t.Fatalf("meta file missing: %v", err)
	}

	items, err := storage.ListAll()
	if err != nil || len(items) != 1 {
		t.Fatalf("expected 1 subagent, got %d, err=%v", len(items), err)
	}

	fetched, err := storage.Get("backend-architect")
	if err != nil {
		t.Fatal(err)
	}
	if fetched.Name != "backend-architect" {
		t.Fatalf("unexpected fetched name: %q", fetched.Name)
	}

	if _, err := storage.Create("backend-architect", "marketing", sampleAgent, "", ""); !errors.Is(err, domain.ErrSubagentExists) {
		t.Fatalf("expected exists error, got %v", err)
	}

	categories, err := storage.ListCategories()
	if err != nil || len(categories) != 1 || categories[0] != "engineering" {
		t.Fatalf("unexpected categories: %v, err=%v", categories, err)
	}

	if err := storage.Delete("backend-architect"); err != nil {
		t.Fatal(err)
	}
	items, err = storage.ListAll()
	if err != nil || len(items) != 0 {
		t.Fatalf("expected empty list after delete, got %d, err=%v", len(items), err)
	}
	if _, err := storage.Get("backend-architect"); !errors.Is(err, domain.ErrSubagentNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestCreateRejectsInvalidContent(t *testing.T) {
	storage := NewFilesystemStorage(t.TempDir())
	if _, err := storage.Create("bad", "Default", "", "", ""); !errors.Is(err, domain.ErrEmptyContent) {
		t.Fatalf("expected empty content error, got %v", err)
	}
	if _, err := storage.Create("bad", "Default", "# No frontmatter", "", ""); !errors.Is(err, domain.ErrMissingFrontmatter) {
		t.Fatalf("expected frontmatter error, got %v", err)
	}
	if _, err := storage.Create("bad/name", "Default", sampleAgent, "", ""); !errors.Is(err, domain.ErrInvalidName) {
		t.Fatalf("expected invalid name error, got %v", err)
	}
}

func TestReadSubagentDirRebuildsMissingMeta(t *testing.T) {
	root := t.TempDir()
	storage := NewFilesystemStorage(root)
	if _, err := storage.Create("seo", "marketing", sampleAgent, "", ""); err != nil {
		t.Fatal(err)
	}
	metaPath := filepath.Join(root, "marketing", "seo", domain.MetaFileName)
	if err := os.Remove(metaPath); err != nil {
		t.Fatal(err)
	}
	fetched, err := storage.Get("seo")
	if err != nil {
		t.Fatal(err)
	}
	if fetched.DisplayName != "Backend Architect" {
		t.Fatalf("expected rebuilt display name from frontmatter, got %q", fetched.DisplayName)
	}
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("expected meta file to be rewritten: %v", err)
	}
}
