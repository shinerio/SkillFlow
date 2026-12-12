package discovery

import (
	"os"
	"path/filepath"
	"testing"
)

func writeAgentFile(t *testing.T, path, name, description string) {
	t.Helper()
	content := "---\nname: " + name + "\ndescription: " + description + "\n---\n\n# " + name + "\n"
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestScanAgentFilesDerivesCategoriesAndValidatesFrontmatter(t *testing.T) {
	root := t.TempDir()
	writeAgentFile(t, filepath.Join(root, "engineering", "backend-architect.md"), "Backend Architect", "Scalable system design.")
	writeAgentFile(t, filepath.Join(root, "marketing", "seo.md"), "SEO", "Growth.")
	writeAgentFile(t, filepath.Join(root, "game-development", "unity", "unity-dev.md"), "Unity Dev", "Unity games.")

	// Invalid: no frontmatter, missing description, non-markdown, SKILL.md.
	if err := os.WriteFile(filepath.Join(root, "engineering", "README.md"), []byte("# Engineering"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "engineering", "no-desc.md"), []byte("---\nname: NoDesc\n---\nbody"), 0644); err != nil {
		t.Fatal(err)
	}
	writeAgentFile(t, filepath.Join(root, "skills", "demo", "SKILL.md"), "Demo Skill", "Should not be treated as a subagent.")
	if err := os.WriteFile(filepath.Join(root, "engineering", "script.sh"), []byte("#!/bin/sh"), 0644); err != nil {
		t.Fatal(err)
	}
	// Hidden directories are skipped.
	writeAgentFile(t, filepath.Join(root, ".git", "hook", "hook-agent.md"), "Hook", "Should be skipped.")

	candidates, err := NewDirScanner().ScanAgentFiles(root, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 3 {
		t.Fatalf("expected 3 candidates, got %d: %+v", len(candidates), candidates)
	}
	byName := map[string]string{}
	for _, candidate := range candidates {
		byName[candidate.Name] = candidate.Category
		if candidate.Content == "" {
			t.Fatalf("candidate %s has no content", candidate.Name)
		}
	}
	if byName["backend-architect"] != "engineering" {
		t.Fatalf("unexpected category for backend-architect: %q", byName["backend-architect"])
	}
	if byName["unity-dev"] != "game-development" {
		t.Fatalf("nested category should use the top segment, got %q", byName["unity-dev"])
	}
	if byName["seo"] != "marketing" {
		t.Fatalf("unexpected category for seo: %q", byName["seo"])
	}
}

func TestScanAgentFilesRootFilesFallbackToDefaultCategory(t *testing.T) {
	root := t.TempDir()
	writeAgentFile(t, filepath.Join(root, "loose-agent.md"), "Loose Agent", "Directly at root.")
	candidates, err := NewDirScanner().ScanAgentFiles(root, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].Category != "Default" {
		t.Fatalf("unexpected candidates: %+v", candidates)
	}
}

func TestScanAgentFilesMissingDir(t *testing.T) {
	candidates, err := NewDirScanner().ScanAgentFiles(filepath.Join(t.TempDir(), "missing"), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 0 {
		t.Fatalf("expected no candidates, got %+v", candidates)
	}
}
