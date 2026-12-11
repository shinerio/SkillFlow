package gateway

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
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

// TestPushCopiesFromSymlinkedSourceRoot guards the copy fix: filepath.Walk
// does not follow the root symlink, so the source root must be resolved first.
func TestPushCopiesFromSymlinkedSourceRoot(t *testing.T) {
	base := t.TempDir()
	realSkill := filepath.Join(base, "real")
	if err := os.MkdirAll(realSkill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realSkill, "SKILL.md"), []byte("linked-source"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(base, "link")
	if err := os.Symlink(realSkill, linkPath); err != nil {
		t.Fatal(err)
	}
	targetDir := filepath.Join(base, "push")
	adapter := NewFilesystemAdapter("claude-code", targetDir)
	skill := &skilldomain.InstalledSkill{Name: "demo", Path: linkPath}
	if err := adapter.Push(context.Background(), []*skilldomain.InstalledSkill{skill}, targetDir); err != nil {
		t.Fatalf("push from symlinked source failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(targetDir, "demo", "SKILL.md"))
	if err != nil || string(data) != "linked-source" {
		t.Fatalf("content = %q, %v", data, err)
	}
}