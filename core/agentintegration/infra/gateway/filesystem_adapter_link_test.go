package gateway

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestPullWithMaxDepthFindsSymlinkedSkillDirs guards the issue-104 scan fix:
// DirEntry.IsDir() is false for linked directories, so linked installs must be
// traversed explicitly or they vanish from presence/scan results.
func TestPullWithMaxDepthFindsSymlinkedSkillDirs(t *testing.T) {
	base := t.TempDir()
	pushDir := filepath.Join(base, "push")
	if err := os.MkdirAll(pushDir, 0o755); err != nil {
		t.Fatal(err)
	}
	realSkill := filepath.Join(base, "library", "demo")
	if err := os.MkdirAll(realSkill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realSkill, "SKILL.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realSkill, filepath.Join(pushDir, "demo")); err != nil {
		t.Fatal(err)
	}
	// A nested linked dir must also be found.
	nestedParent := filepath.Join(pushDir, "group")
	if err := os.MkdirAll(nestedParent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realSkill, filepath.Join(nestedParent, "nested")); err != nil {
		t.Fatal(err)
	}

	adapter := NewFilesystemAdapter("claude-code", pushDir)
	skills, err := adapter.PullWithMaxDepth(context.Background(), pushDir, 5)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, skill := range skills {
		found[skill.Name] = true
	}
	if !found["demo"] || !found["nested"] {
		t.Fatalf("linked skill dirs must be discovered, got %v", found)
	}
}