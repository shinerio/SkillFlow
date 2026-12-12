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

	// codex is not a default markdown install target, so ResolveInstallTargets
	// drops it when no AgentsDir is configured and only claude-code remains.
	targets := domain.ResolveInstallTargets([]domain.InstallTargetConfig{
		{AgentName: "claude-code", Enabled: true},
		{AgentName: "codex", Enabled: true},
	}, []string{"claude-code", "codex"})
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

	claudeTarget := domain.ResolveInstallTargets([]domain.InstallTargetConfig{{AgentName: "claude-code", Enabled: true}}, []string{"claude-code"})
	if err := service.UninstallSubagents([]string{"backend-architect"}, claudeTarget); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(claudeFile); !os.IsNotExist(err) {
		t.Fatal("expected claude-code file to be removed")
	}

	// Uninstall is idempotent for missing files.
	if err := service.UninstallSubagents([]string{"backend-architect"}, claudeTarget); err != nil {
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
	claudeTarget := domain.ResolveInstallTargets([]domain.InstallTargetConfig{{AgentName: "claude-code", Enabled: true}}, []string{"claude-code"})
	if _, err := service.InstallSubagents(nil, claudeTarget); err == nil {
		t.Fatal("expected error for empty names")
	}
	// codex is not a default target, so ResolveInstallTargets returns empty.
	codexTarget := domain.ResolveInstallTargets([]domain.InstallTargetConfig{{AgentName: "codex", Enabled: true}}, []string{"codex"})
	if _, err := service.InstallSubagents([]string{"backend-architect"}, codexTarget); err == nil {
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

func TestImportFromFilesPreservesCategoryAndRespectsOverwrite(t *testing.T) {
	service, _ := newTestService(t)
	repoDir := t.TempDir()
	agentFile := filepath.Join(repoDir, "engineering", "backend-architect.md")
	writeTestAgentFile(t, agentFile)

	// 1. First import preserves repo-detected category ("engineering")
	res, err := service.ImportFromFiles([]string{agentFile}, repoDir, "", "github.com/octo/agents", "https://github.com/octo/agents", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 1 || res.Updated != 0 || res.Skipped != 0 {
		t.Fatalf("unexpected import result: %+v", res)
	}
	item, err := service.GetSubagent("backend-architect")
	if err != nil {
		t.Fatal(err)
	}
	if item.Category != "engineering" || item.Source != "github.com/octo/agents" {
		t.Fatalf("unexpected subagent: %+v", item)
	}

	// 2. Duplicate without overwrite is skipped
	res, err = service.ImportFromFiles([]string{agentFile}, repoDir, "Custom", "github.com/octo/agents", "https://github.com/octo/agents", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 0 || res.Updated != 0 || res.Skipped != 1 {
		t.Fatalf("expected skip on duplicate, got %+v", res)
	}

	// 3. Duplicate with overwrite updates category
	res, err = service.ImportFromFiles([]string{agentFile}, repoDir, "Custom", "github.com/octo/agents", "https://github.com/octo/agents", true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || res.Skipped != 0 {
		t.Fatalf("expected overwrite update, got %+v", res)
	}
	item, err = service.GetSubagent("backend-architect")
	if err != nil {
		t.Fatal(err)
	}
	if item.Category != "Custom" {
		t.Fatalf("expected category Custom after overwrite, got %q", item.Category)
	}

	// 4. Rejects paths outside repoDir
	outside := filepath.Join(t.TempDir(), "evil.md")
	writeTestAgentFile(t, outside)
	if _, err := service.ImportFromFiles([]string{outside}, repoDir, "", "", "", false); err == nil {
		t.Fatal("expected error for file path outside repoDir")
	}
}

func TestGetAgentPreviewImportAndRemove(t *testing.T) {
	service, _ := newTestService(t)
	agentsDir := t.TempDir()

	// Empty agentsDir returns not-configured preview.
	emptyPreview, err := service.GetAgentPreview("codex", "")
	if err != nil {
		t.Fatal(err)
	}
	if emptyPreview.DirExists || len(emptyPreview.Subagents) != 0 {
		t.Fatalf("unexpected empty preview: %+v", emptyPreview)
	}

	// Missing directory returns DirExists=false.
	missingPreview, err := service.GetAgentPreview("claude-code", filepath.Join(agentsDir, "missing"))
	if err != nil {
		t.Fatal(err)
	}
	if missingPreview.DirExists || len(missingPreview.Subagents) != 0 {
		t.Fatalf("unexpected missing preview: %+v", missingPreview)
	}

	// Valid subagent file + plain markdown note without frontmatter.
	validPath := filepath.Join(agentsDir, "backend-architect.md")
	writeTestAgentFile(t, validPath)
	plainPath := filepath.Join(agentsDir, "scratch.md")
	if err := os.WriteFile(plainPath, []byte("# Scratch notes\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// skill.md and hidden files should be ignored.
	if err := os.WriteFile(filepath.Join(agentsDir, "SKILL.md"), []byte("# skill\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentsDir, ".hidden.md"), []byte("# hidden\n"), 0644); err != nil {
		t.Fatal(err)
	}

	preview, err := service.GetAgentPreview("claude-code", agentsDir)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.DirExists || len(preview.Subagents) != 2 {
		t.Fatalf("expected 2 subagents, got %+v", preview)
	}
	if preview.Subagents[0].Name != "backend-architect" || !preview.Subagents[0].Importable || preview.Subagents[0].InLibrary {
		t.Fatalf("unexpected first entry: %+v", preview.Subagents[0])
	}
	if preview.Subagents[1].Name != "scratch" || preview.Subagents[1].Importable || preview.Subagents[1].InLibrary {
		t.Fatalf("unexpected second entry: %+v", preview.Subagents[1])
	}

	// Import into library marks InLibrary=true on next preview.
	importedName, err := service.ImportAgentSubagent(agentsDir, validPath, "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	if importedName != "backend-architect" {
		t.Fatalf("expected backend-architect, got %q", importedName)
	}
	previewAfterImport, err := service.GetAgentPreview("claude-code", agentsDir)
	if err != nil {
		t.Fatal(err)
	}
	if !previewAfterImport.Subagents[0].InLibrary {
		t.Fatalf("expected imported subagent to have InLibrary=true: %+v", previewAfterImport.Subagents[0])
	}

	// Remove rejects paths outside agentsDir.
	outside := filepath.Join(t.TempDir(), "evil.md")
	writeTestAgentFile(t, outside)
	if err := service.RemoveAgentSubagent(agentsDir, outside); err == nil {
		t.Fatal("expected error removing file outside agentsDir")
	}

	// Remove deletes from agentsDir without deleting from library.
	if err := service.RemoveAgentSubagent(agentsDir, validPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(validPath); !os.IsNotExist(err) {
		t.Fatal("expected agent file to be removed")
	}
	if _, err := service.GetSubagent("backend-architect"); err != nil {
		t.Fatalf("expected library subagent to remain intact: %v", err)
	}
}
