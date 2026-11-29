package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/subagentcatalog/domain"
	"github.com/shinerio/skillflow/core/subagentcatalog/infra/discovery"
	"github.com/shinerio/skillflow/core/subagentcatalog/infra/repository"
)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	service := NewService(repository.NewFilesystemStorage(root), discovery.NewDirScanner())
	return service, root
}

func TestImportFromDirSkipsDuplicates(t *testing.T) {
	service, _ := newTestService(t)
	source := t.TempDir()
	writeTestAgentFile(t, filepath.Join(source, "engineering", "backend-architect.md"))

	imported, err := service.ImportFromDir(source, "agency-agents", "https://example.com", DefaultImportScanDepth)
	if err != nil {
		t.Fatal(err)
	}
	if imported != 1 {
		t.Fatalf("expected 1 import, got %d", imported)
	}

	imported, err = service.ImportFromDir(source, "agency-agents", "https://example.com", DefaultImportScanDepth)
	if err != nil {
		t.Fatal(err)
	}
	if imported != 0 {
		t.Fatalf("expected duplicate to be skipped, got %d", imported)
	}

	items, err := service.ListSubagents()
	if err != nil || len(items) != 1 {
		t.Fatalf("expected 1 subagent, got %d, err=%v", len(items), err)
	}
	if items[0].Category != "engineering" {
		t.Fatalf("unexpected category: %q", items[0].Category)
	}
}

func TestInstallAndUninstallRoundTrip(t *testing.T) {
	service, _ := newTestService(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	source := t.TempDir()
	writeTestAgentFile(t, filepath.Join(source, "engineering", "backend-architect.md"))
	if _, err := service.ImportFromDir(source, "", "", DefaultImportScanDepth); err != nil {
		t.Fatal(err)
	}

	// codex is not a default markdown install target, so FindInstallTargets
	// drops it and only claude-code remains.
	targets := domain.FindInstallTargets([]string{"claude-code", "codex"})
	if _, err := service.InstallSubagents([]string{"backend-architect"}, targets); err != nil {
		t.Fatal(err)
	}
	claudeFile := filepath.Join(home, ".claude", "agents", "backend-architect.md")
	if _, err := os.Stat(claudeFile); err != nil {
		t.Fatalf("expected claude-code install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".codex", "agents", "backend-architect.md")); err == nil {
		t.Fatal("codex should not be installed")
	}

	status, err := service.InstallStatus(domain.DefaultInstallTargets())
	if err != nil {
		t.Fatal(err)
	}
	if agents, ok := status["backend-architect"]; !ok || len(agents) != 1 || agents[0] != "claude-code" {
		t.Fatalf("unexpected install status: %+v", status)
	}

	if err := service.UninstallSubagents([]string{"backend-architect"}, domain.FindInstallTargets([]string{"claude-code"})); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(claudeFile); !os.IsNotExist(err) {
		t.Fatal("expected claude-code file to be removed")
	}

	// Uninstall is idempotent for missing files.
	if err := service.UninstallSubagents([]string{"backend-architect"}, domain.FindInstallTargets([]string{"claude-code"})); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRejectsMissingSelection(t *testing.T) {
	service, _ := newTestService(t)
	source := t.TempDir()
	writeTestAgentFile(t, filepath.Join(source, "engineering", "backend-architect.md"))
	if _, err := service.ImportFromDir(source, "", "", DefaultImportScanDepth); err != nil {
		t.Fatal(err)
	}
	if _, err := service.InstallSubagents(nil, domain.FindInstallTargets([]string{"claude-code"})); err == nil {
		t.Fatal("expected error for empty names")
	}
	// codex is not a default target, so FindInstallTargets returns empty.
	if _, err := service.InstallSubagents([]string{"backend-architect"}, domain.FindInstallTargets([]string{"codex"})); err == nil {
		t.Fatal("expected error for unsupported target")
	}
}

func TestDeleteSubagent(t *testing.T) {
	service, _ := newTestService(t)
	source := t.TempDir()
	writeTestAgentFile(t, filepath.Join(source, "engineering", "backend-architect.md"))
	if _, err := service.ImportFromDir(source, "", "", DefaultImportScanDepth); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteSubagent("backend-architect"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.GetSubagent("backend-architect"); err != domain.ErrSubagentNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
}

func writeTestAgentFile(t *testing.T, path string) {
	t.Helper()
	content := "---\nname: Backend Architect\ndescription: Scalable system design specialist\n---\n\n# Backend Architect\n"
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
