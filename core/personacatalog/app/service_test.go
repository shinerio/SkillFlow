package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shinerio/skillflow/core/agentintegration/infra/link"
	personaapp "github.com/shinerio/skillflow/core/personacatalog/app"
	"github.com/shinerio/skillflow/core/personacatalog/domain"
	"github.com/shinerio/skillflow/core/personacatalog/infra/repository"
	"github.com/shinerio/skillflow/core/platform/vault"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSkillSources struct {
	dirs map[string]struct{ name, dir string }
}

func (f fakeSkillSources) ResolveSkillDir(id string) (string, string, error) {
	item, ok := f.dirs[id]
	if !ok {
		return "", "", os.ErrNotExist
	}
	return item.name, item.dir, nil
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}

func TestOrcaAdoptEncryptedSyncCrossDeviceRestoreAndSymlinks(t *testing.T) {
	dataDirA := t.TempDir()
	orcaRootA := filepath.Join(t.TempDir(), "orca-bots-a")
	botDirA := filepath.Join(orcaRootA, "bug-investigation")

	writeTestFile(t, filepath.Join(botDirA, "bot.json"), `{"id":"1","name":"Bug 调查","agent":"antigravity","avatar":"mascot:H1"}`)
	writeTestFile(t, filepath.Join(botDirA, "AGENTS.md"), "# AGENTS\nAlways verify.")
	writeTestFile(t, filepath.Join(botDirA, "CLAUDE.md"), "@AGENTS.md")
	writeTestFile(t, filepath.Join(botDirA, "SOUL.md"), "# SOUL\nCalm investigator.")
	writeTestFile(t, filepath.Join(botDirA, "MEMORY.md"), "# Memory\nInitial note.")
	writeTestFile(t, filepath.Join(botDirA, "memory", "2026-12-13.md"), "Checked crash logs.")
	writeTestFile(t, filepath.Join(botDirA, "skills", "bug-reproduction", "SKILL.md"), "---\nname: bug-reproduction\ndescription: Reproduce bugs cleanly\n---\nSteps...")
	writeTestFile(t, filepath.Join(botDirA, ".orca", "bot-tools.json"), `{"servers":[{"name":"obsidian","command":"npx","args":["--header","Authorization: Bearer top-secret-token"]}]}`)
	// Noise that must be excluded:
	writeTestFile(t, filepath.Join(botDirA, ".DS_Store"), "junk")
	writeTestFile(t, filepath.Join(botDirA, ".env"), "SECRET=123")

	vaultA := vault.NewManager(dataDirA)
	repoA := repository.NewFilesystemRepository(dataDirA, filepath.Join(dataDirA, "runtime", "persona-backups"))
	svcA := personaapp.NewService(repoA, vaultA, nil)

	_, err := svcA.SavePlatformRoots(domain.PlatformRoots{Orca: orcaRootA})
	require.NoError(t, err)

	discovered, err := svcA.DiscoverPersonas()
	require.NoError(t, err)
	require.Len(t, discovered, 1)
	assert.Equal(t, "Bug 调查", discovered[0].Name)
	assert.Equal(t, 1, discovered[0].SkillCount)
	assert.True(t, discovered[0].HasSecrets)
	assert.False(t, discovered[0].AlreadyManaged)

	// 1. Adopt while vault is NOT initialized: non-secret files sync, secret file is locked & NOT written plaintext!
	summary, report, err := svcA.AdoptPersona(personaapp.AdoptPersonaCommand{
		Platform:  domain.PlatformOrca,
		LocalPath: botDirA,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.SyncStatusLockedSecret, summary.SyncStatus)
	assert.Equal(t, []string{".orca/bot-tools.json"}, report.LockedSecrets)

	// Verify neither plaintext nor encrypted bot-tools.json leaked into mirror while locked.
	_, err = os.Stat(repoA.MirrorFilePath(summary.ID, ".orca/bot-tools.json", false))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(repoA.MirrorFilePath(summary.ID, ".orca/bot-tools.json", true))
	assert.True(t, os.IsNotExist(err))
	// Noise must not be mirrored either.
	_, err = os.Stat(repoA.MirrorFilePath(summary.ID, ".DS_Store", false))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(repoA.MirrorFilePath(summary.ID, ".env", false))
	assert.True(t, os.IsNotExist(err))

	// 2. Initialize Master Password Vault and sync -> bot-tools.json is encrypted into .sfenc in mirror.
	require.NoError(t, vaultA.Initialize("my-master-secret"))
	report2, err := svcA.SyncPersona(summary.ID)
	require.NoError(t, err)
	assert.Empty(t, report2.LockedSecrets)
	assert.Contains(t, report2.LocalToMirror, ".orca/bot-tools.json")

	encPath := repoA.MirrorFilePath(summary.ID, ".orca/bot-tools.json", true)
	encBytes, err := os.ReadFile(encPath)
	require.NoError(t, err)
	assert.False(t, strings.Contains(string(encBytes), "top-secret-token"))

	// 3. Simulate restoring synced files (vault.json + personas/<id>/persona.json + files/) onto Device B (no *local.json!).
	dataDirB := t.TempDir()
	require.NoError(t, copySyncedOnly(dataDirA, dataDirB))

	orcaRootB := filepath.Join(t.TempDir(), "orca-bots-b")
	vaultB := vault.NewManager(dataDirB)
	repoB := repository.NewFilesystemRepository(dataDirB, filepath.Join(dataDirB, "runtime", "persona-backups"))
	svcB := personaapp.NewService(repoB, vaultB, nil)
	_, err = svcB.SavePlatformRoots(domain.PlatformRoots{Orca: orcaRootB})
	require.NoError(t, err)

	// Device B starts locked and unbound.
	listB, err := svcB.ListPersonas()
	require.NoError(t, err)
	require.Len(t, listB, 1)
	assert.False(t, listB[0].Bound)
	assert.Equal(t, domain.SyncStatusUnbound, listB[0].SyncStatus)

	// Unlock Device B with the same master password and bind/restore to Orca root!
	require.NoError(t, vaultB.Unlock("my-master-secret"))
	restoredSummary, restoredReport, err := svcB.BindRestoredPersona(personaapp.BindPersonaCommand{
		PersonaID: summary.ID,
	})
	require.NoError(t, err)
	assert.True(t, restoredSummary.Bound)
	assert.Equal(t, domain.SyncStatusSynced, restoredSummary.SyncStatus)
	assert.Contains(t, restoredReport.MirrorToLocal, ".orca/bot-tools.json")
	assert.Contains(t, restoredReport.MirrorToLocal, "skills/bug-reproduction/SKILL.md")

	restoredBotDir := filepath.Join(orcaRootB, "bug-investigation")
	gotTools, err := os.ReadFile(filepath.Join(restoredBotDir, ".orca", "bot-tools.json"))
	require.NoError(t, err)
	assert.Contains(t, string(gotTools), "top-secret-token")

	// Verify Orca projection symlinks were reconstructed pointing to Device B's local skill dir!
	agentsLink := filepath.Join(restoredBotDir, ".agents", "skills", "bug-reproduction")
	claudeLink := filepath.Join(restoredBotDir, ".claude", "skills", "bug-reproduction")
	expectedTarget := filepath.Join(restoredBotDir, "skills", "bug-reproduction")
	assert.True(t, link.PointsTo(agentsLink, expectedTarget), "expected .agents/skills symlink to point to %s", expectedTarget)
	assert.True(t, link.PointsTo(claudeLink, expectedTarget), "expected .claude/skills symlink to point to %s", expectedTarget)
}

func TestThreeWaySyncConflictsAndLibrarySkills(t *testing.T) {
	dataDir := t.TempDir()
	botDir := filepath.Join(t.TempDir(), "my-bot")
	writeTestFile(t, filepath.Join(botDir, "bot.json"), `{"id":"2","name":"Helper","agent":"pi"}`)
	writeTestFile(t, filepath.Join(botDir, "MEMORY.md"), "Line 1\n")

	libSkillDir := filepath.Join(t.TempDir(), "library-skill")
	writeTestFile(t, filepath.Join(libSkillDir, "SKILL.md"), "---\nname: code-audit\ndescription: Audit code\n---\nCheck everything.")

	vaultMgr := vault.NewManager(dataDir)
	repo := repository.NewFilesystemRepository(dataDir, filepath.Join(dataDir, "runtime", "persona-backups"))
	svc := personaapp.NewService(repo, vaultMgr, fakeSkillSources{
		dirs: map[string]struct{ name, dir string }{
			"sk-1": {name: "code-audit", dir: libSkillDir},
		},
	})

	summary, _, err := svc.AdoptPersona(personaapp.AdoptPersonaCommand{
		Platform:  domain.PlatformOrca,
		LocalPath: botDir,
	})
	require.NoError(t, err)

	// Add skill from SkillFlow library -> copied into skills/code-audit, mirrored, and Orca symlinks created.
	detail, err := svc.AddSkillsFromLibrary(summary.ID, []string{"sk-1"})
	require.NoError(t, err)
	require.Len(t, detail.Skills, 1)
	assert.Equal(t, "code-audit", detail.Skills[0].Name)
	assert.True(t, link.PointsTo(filepath.Join(botDir, ".agents", "skills", "code-audit"), filepath.Join(botDir, "skills", "code-audit")))

	// Simulate true conflict: both Local and Mirror modify MEMORY.md differently after sync.
	writeTestFile(t, filepath.Join(botDir, "MEMORY.md"), "Local Bot Edit\n")
	writeTestFile(t, repo.MirrorFilePath(summary.ID, "MEMORY.md", false), "Remote Cloud Edit\n")

	report, err := svc.SyncPersona(summary.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"MEMORY.md"}, report.Conflicts)

	// Neither side should have been overwritten!
	localMem, _ := os.ReadFile(filepath.Join(botDir, "MEMORY.md"))
	mirrorMem, _ := os.ReadFile(repo.MirrorFilePath(summary.ID, "MEMORY.md", false))
	assert.Equal(t, "Local Bot Edit\n", string(localMem))
	assert.Equal(t, "Remote Cloud Edit\n", string(mirrorMem))

	// Resolve with manual_merge.
	resolvedDetail, err := svc.ResolveConflict(personaapp.ResolveConflictCommand{
		PersonaID:     summary.ID,
		RelPath:       "MEMORY.md",
		Resolution:    "manual_merge",
		MergedContent: "Local Bot Edit\nRemote Cloud Edit\n",
	})
	require.NoError(t, err)
	assert.Empty(t, resolvedDetail.Conflicts)
	assert.Equal(t, domain.SyncStatusSynced, resolvedDetail.SyncStatus)

	localMem, _ = os.ReadFile(filepath.Join(botDir, "MEMORY.md"))
	mirrorMem, _ = os.ReadFile(repo.MirrorFilePath(summary.ID, "MEMORY.md", false))
	assert.Equal(t, "Local Bot Edit\nRemote Cloud Edit\n", string(localMem))
	assert.Equal(t, "Local Bot Edit\nRemote Cloud Edit\n", string(mirrorMem))

	// Remove skill -> removes from local, mirror, and cleans up Orca projection symlinks!
	afterRemove, err := svc.RemovePersonaSkill(summary.ID, "code-audit")
	require.NoError(t, err)
	assert.Empty(t, afterRemove.Skills)
	assert.False(t, link.IsLink(filepath.Join(botDir, ".agents", "skills", "code-audit")))
	assert.False(t, link.IsLink(filepath.Join(botDir, ".claude", "skills", "code-audit")))
}

func TestCrossOSCRLFDoesNotCauseFalseConflicts(t *testing.T) {
	dataDir := t.TempDir()
	botDir := filepath.Join(t.TempDir(), "cross-os-bot")
	writeTestFile(t, filepath.Join(botDir, "bot.json"), `{"id":"3","name":"CrossOS","agent":"pi"}`)
	writeTestFile(t, filepath.Join(botDir, "AGENTS.md"), "# Rules\nLine 1\nLine 2\n")

	vaultMgr := vault.NewManager(dataDir)
	repo := repository.NewFilesystemRepository(dataDir, filepath.Join(dataDir, "runtime", "persona-backups"))
	svc := personaapp.NewService(repo, vaultMgr, nil)

	summary, _, err := svc.AdoptPersona(personaapp.AdoptPersonaCommand{
		Platform:  domain.PlatformOrca,
		LocalPath: botDir,
	})
	require.NoError(t, err)

	// Simulate Windows Git checkout converting Mirror file to CRLF while local has LF.
	writeTestFile(t, repo.MirrorFilePath(summary.ID, "AGENTS.md", false), "# Rules\r\nLine 1\r\nLine 2\r\n")

	report, err := svc.SyncPersona(summary.ID)
	require.NoError(t, err)
	assert.Empty(t, report.Conflicts)
	assert.Empty(t, report.MirrorToLocal)
	assert.Empty(t, report.LocalToMirror)
}

func copySyncedOnly(srcRoot, dstRoot string) error {
	return filepath.WalkDir(srcRoot, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == srcRoot {
			return err
		}
		rel, err := filepath.Rel(srcRoot, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if relSlash == "runtime" || relSlash == "cache" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dstRoot, rel), 0755)
		}
		if strings.HasSuffix(d.Name(), "local.json") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dstRoot, rel), data, 0644)
	})
}
