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
	// Noise and Orca-generated host files must not be mirrored.
	for _, excluded := range []string{".DS_Store", ".env", "bot.json", "AGENTS.md", "CLAUDE.md"} {
		_, err = os.Stat(repoA.MirrorFilePath(summary.ID, excluded, false))
		assert.True(t, os.IsNotExist(err), "expected %s to be excluded from Orca mirror", excluded)
	}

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

	// Unlock Device B with the same master password.
	require.NoError(t, vaultB.Unlock("my-master-secret"))

	// Restoring an Orca persona before creating the Bot in Orca (no bot.json) must fail
	// without creating an empty directory.
	_, _, err = svcB.BindRestoredPersona(personaapp.BindPersonaCommand{
		PersonaID: summary.ID,
	})
	assert.ErrorIs(t, err, domain.ErrOrcaBotNotRegistered)
	restoredBotDir := filepath.Join(orcaRootB, "bug-investigation")
	_, statErr := os.Stat(restoredBotDir)
	assert.True(t, os.IsNotExist(statErr), "must not create an empty Orca dir before Orca creates the bot")

	// Simulate creating the Bot in Orca on Device B first (writes bot.json), then restore!
	writeTestFile(t, filepath.Join(restoredBotDir, "bot.json"), `{"id":"host-b-bot","name":"Bug 调查","agent":"antigravity"}`)
	restoredSummary, restoredReport, err := svcB.BindRestoredPersona(personaapp.BindPersonaCommand{
		PersonaID: summary.ID,
	})
	require.NoError(t, err)
	assert.True(t, restoredSummary.Bound)
	assert.Equal(t, domain.SyncStatusSynced, restoredSummary.SyncStatus)
	assert.Contains(t, restoredReport.MirrorToLocal, ".orca/bot-tools.json")
	assert.Contains(t, restoredReport.MirrorToLocal, "skills/bug-reproduction/SKILL.md")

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
	writeTestFile(t, filepath.Join(botDir, "SOUL.md"), "# Rules\nLine 1\nLine 2\n")

	vaultMgr := vault.NewManager(dataDir)
	repo := repository.NewFilesystemRepository(dataDir, filepath.Join(dataDir, "runtime", "persona-backups"))
	svc := personaapp.NewService(repo, vaultMgr, nil)

	summary, _, err := svc.AdoptPersona(personaapp.AdoptPersonaCommand{
		Platform:  domain.PlatformOrca,
		LocalPath: botDir,
	})
	require.NoError(t, err)

	// Simulate Windows Git checkout converting Mirror file to CRLF while local has LF.
	writeTestFile(t, repo.MirrorFilePath(summary.ID, "SOUL.md", false), "# Rules\r\nLine 1\r\nLine 2\r\n")

	report, err := svc.SyncPersona(summary.ID)
	require.NoError(t, err)
	assert.Empty(t, report.Conflicts)
	assert.Empty(t, report.MirrorToLocal)
	assert.Empty(t, report.LocalToMirror)
}

func TestOrcaRestorePreservesHostGeneratedFilesAndReplacesStarterSeeds(t *testing.T) {
	// Source host A
	dataDirA := t.TempDir()
	botDirA := filepath.Join(t.TempDir(), "orca-a", "review")
	writeTestFile(t, filepath.Join(botDirA, "bot.json"), `{"id":"host-a-id","name":"Review","agent":"claude","avatar":"mascot:R1"}`)
	writeTestFile(t, filepath.Join(botDirA, "AGENTS.md"), "# Review\nmacOS generated AGENTS\n")
	writeTestFile(t, filepath.Join(botDirA, "CLAUDE.md"), "@AGENTS.md\n")
	writeTestFile(t, filepath.Join(botDirA, "SOUL.md"), "# Review\n\nStrict Go & TypeScript reviewer.\n")
	writeTestFile(t, filepath.Join(botDirA, "MEMORY.md"), "# Memory\n\n- 2026-12-13 Always check error handling.\n")

	repoA := repository.NewFilesystemRepository(dataDirA, filepath.Join(dataDirA, "runtime", "persona-backups"))
	svcA := personaapp.NewService(repoA, vault.NewManager(dataDirA), nil)

	summaryA, _, err := svcA.AdoptPersona(personaapp.AdoptPersonaCommand{
		Platform:  domain.PlatformOrca,
		LocalPath: botDirA,
	})
	require.NoError(t, err)
	assert.Equal(t, "Review", summaryA.Name)
	assert.Equal(t, "claude", summaryA.Agent)

	// Simulate legacy mirror files (from v2.0.0) still containing bot.json / AGENTS.md / CLAUDE.md.
	writeTestFile(t, repoA.MirrorFilePath(summaryA.ID, "bot.json", false), `{"id":"host-a-id","name":"Review"}`)
	writeTestFile(t, repoA.MirrorFilePath(summaryA.ID, "AGENTS.md", false), "# Review\nlegacy mirror AGENTS\n")

	// Target host B: user creates a fresh Orca bot first (Orca generates host-b bot.json + starter SOUL.md/MEMORY.md).
	dataDirB := t.TempDir()
	require.NoError(t, copySyncedOnly(dataDirA, dataDirB))

	orcaRootB := filepath.Join(t.TempDir(), "orca-b")
	botDirB := filepath.Join(orcaRootB, "review")
	writeTestFile(t, filepath.Join(botDirB, "bot.json"), `{"id":"host-b-id","name":"Review","agent":"claude"}`)
	writeTestFile(t, filepath.Join(botDirB, "AGENTS.md"), "# Review\nLinux generated AGENTS\n")
	writeTestFile(t, filepath.Join(botDirB, "CLAUDE.md"), "@AGENTS.md\n")
	writeTestFile(t, filepath.Join(botDirB, "SOUL.md"), "# Review\n\nDescribe Review here: what it is for, how it talks, and what it must never do.\n")
	writeTestFile(t, filepath.Join(botDirB, "MEMORY.md"), "# Memory\n\nOne line per fact, newest first. Longer notes go in memory/<topic>.md.\n")
	// Orphan directory without bot.json must NOT be discovered as an Orca bot.
	writeTestFile(t, filepath.Join(orcaRootB, "orphan", "SOUL.md"), "# Orphan\n")

	repoB := repository.NewFilesystemRepository(dataDirB, filepath.Join(dataDirB, "runtime", "persona-backups"))
	svcB := personaapp.NewService(repoB, vault.NewManager(dataDirB), nil)
	_, err = svcB.SavePlatformRoots(domain.PlatformRoots{Orca: orcaRootB})
	require.NoError(t, err)

	discoveredB, err := svcB.DiscoverPersonas()
	require.NoError(t, err)
	require.Len(t, discoveredB, 1)
	assert.Equal(t, "review", discoveredB[0].Slug)

	restoredSummary, restoredReport, err := svcB.BindRestoredPersona(personaapp.BindPersonaCommand{
		PersonaID: summaryA.ID,
		LocalPath: botDirB,
	})
	require.NoError(t, err)
	assert.Empty(t, restoredReport.Conflicts)
	assert.Equal(t, domain.SyncStatusSynced, restoredSummary.SyncStatus)
	assert.Contains(t, restoredReport.MirrorToLocal, "SOUL.md")
	assert.Contains(t, restoredReport.MirrorToLocal, "MEMORY.md")

	// Host B's bot.json and AGENTS.md must remain untouched!
	gotBotJSON, err := os.ReadFile(filepath.Join(botDirB, "bot.json"))
	require.NoError(t, err)
	assert.Contains(t, string(gotBotJSON), "host-b-id")
	gotAgents, err := os.ReadFile(filepath.Join(botDirB, "AGENTS.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Review\nLinux generated AGENTS\n", string(gotAgents))

	// Starter SOUL.md and MEMORY.md must have been replaced with Host A's content!
	gotSoul, err := os.ReadFile(filepath.Join(botDirB, "SOUL.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Review\n\nStrict Go & TypeScript reviewer.\n", string(gotSoul))
	gotMem, err := os.ReadFile(filepath.Join(botDirB, "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Memory\n\n- 2026-12-13 Always check error handling.\n", string(gotMem))

	// Verify customized local SOUL.md on another target host STILL triggers a conflict rather than silent overwrite.
	dataDirC := t.TempDir()
	require.NoError(t, copySyncedOnly(dataDirA, dataDirC))
	botDirC := filepath.Join(t.TempDir(), "orca-c", "review")
	writeTestFile(t, filepath.Join(botDirC, "bot.json"), `{"id":"host-c-id","name":"Review","agent":"claude"}`)
	writeTestFile(t, filepath.Join(botDirC, "SOUL.md"), "# Review\n\nCustom local instructions that must not be overwritten.\n")

	repoC := repository.NewFilesystemRepository(dataDirC, filepath.Join(dataDirC, "runtime", "persona-backups"))
	svcC := personaapp.NewService(repoC, vault.NewManager(dataDirC), nil)
	_, reportC, err := svcC.BindRestoredPersona(personaapp.BindPersonaCommand{
		PersonaID: summaryA.ID,
		LocalPath: botDirC,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"SOUL.md"}, reportC.Conflicts)
}

func TestStaleVaultOrUndecryptableMirrorDoesNotLoopMirrorAhead(t *testing.T) {
	password := "shared-master-secret"

	// Host A creates an encrypted persona backup.
	dataDirA := t.TempDir()
	botDirA := filepath.Join(t.TempDir(), "orca-a", "bot")
	writeTestFile(t, filepath.Join(botDirA, "bot.json"), `{"id":"a","name":"Bot","agent":"claude"}`)
	writeTestFile(t, filepath.Join(botDirA, "SOUL.md"), "# Bot\n\nHelpful assistant.\n")
	writeTestFile(t, filepath.Join(botDirA, ".orca", "bot-tools.json"), `{"servers":[{"name":"mcp","args":["Bearer secret"]}]}`)

	vaultA := vault.NewManager(dataDirA)
	require.NoError(t, vaultA.Initialize(password))
	repoA := repository.NewFilesystemRepository(dataDirA, filepath.Join(dataDirA, "runtime", "persona-backups"))
	svcA := personaapp.NewService(repoA, vaultA, nil)
	summaryA, _, err := svcA.AdoptPersona(personaapp.AdoptPersonaCommand{
		Platform:  domain.PlatformOrca,
		LocalPath: botDirA,
	})
	require.NoError(t, err)

	// Host B initialized its OWN vault before restoring Host A's Git backup (stale DEK scenario).
	dataDirB := t.TempDir()
	vaultB := vault.NewManager(dataDirB)
	require.NoError(t, vaultB.Initialize(password))
	require.NoError(t, copySyncedOnly(dataDirA, dataDirB))

	botDirB := filepath.Join(t.TempDir(), "orca-b", "bot")
	writeTestFile(t, filepath.Join(botDirB, "bot.json"), `{"id":"b","name":"Bot","agent":"claude"}`)
	repoB := repository.NewFilesystemRepository(dataDirB, filepath.Join(dataDirB, "runtime", "persona-backups"))
	svcB := personaapp.NewService(repoB, vaultB, nil)

	// Bind on Host B while vaultB auto-locked due to vault.json replacement -> must show locked_secret, NOT mirror_ahead!
	restoredB, reportB, err := svcB.BindRestoredPersona(personaapp.BindPersonaCommand{
		PersonaID: summaryA.ID,
		LocalPath: botDirB,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.SyncStatusLockedSecret, restoredB.SyncStatus)
	assert.Equal(t, 0, restoredB.MirrorAhead)
	assert.Equal(t, []string{".orca/bot-tools.json"}, reportB.LockedSecrets)

	// Unlock with the master password -> sync succeeds and transitions to Synced.
	require.NoError(t, vaultB.Unlock(password))
	reportB2, err := svcB.SyncPersona(summaryA.ID)
	require.NoError(t, err)
	assert.Empty(t, reportB2.LockedSecrets)
	assert.Contains(t, reportB2.MirrorToLocal, ".orca/bot-tools.json")

	listB, err := svcB.ListPersonas()
	require.NoError(t, err)
	require.Len(t, listB, 1)
	assert.Equal(t, domain.SyncStatusSynced, listB[0].SyncStatus)
	assert.Equal(t, 0, listB[0].MirrorAhead)
	assert.Empty(t, listB[0].LastSyncError)

	// Corrupt the encrypted mirror file -> SyncPersona MUST return an error (never fake success)
	// and ListPersonas MUST NOT falsely report MirrorAhead.
	writeTestFile(t, repoB.MirrorFilePath(summaryA.ID, ".orca/bot-tools.json", true), `{"version":1,"alg":"aes-256-gcm","nonce":"AAAA","ciphertext":"BBBB"}`)
	_, err = svcB.SyncPersona(summaryA.ID)
	assert.Error(t, err)

	listCorrupt, err := svcB.ListPersonas()
	require.NoError(t, err)
	require.Len(t, listCorrupt, 1)
	assert.Equal(t, 0, listCorrupt[0].MirrorAhead)
	assert.NotEqual(t, domain.SyncStatusMirrorAhead, listCorrupt[0].SyncStatus)
	assert.NotEmpty(t, listCorrupt[0].LastSyncError)
}

func TestPersonaLocalAutoSyncToggleAndManualSyncIndependence(t *testing.T) {
	dataDir := t.TempDir()
	botDirA := filepath.Join(t.TempDir(), "orca", "bot-a")
	botDirB := filepath.Join(t.TempDir(), "orca", "bot-b")
	writeTestFile(t, filepath.Join(botDirA, "bot.json"), `{"id":"a","name":"Bot A","agent":"claude"}`)
	writeTestFile(t, filepath.Join(botDirA, "SOUL.md"), "# Bot A\nv1\n")
	writeTestFile(t, filepath.Join(botDirB, "bot.json"), `{"id":"b","name":"Bot B","agent":"claude"}`)
	writeTestFile(t, filepath.Join(botDirB, "SOUL.md"), "# Bot B\nv1\n")

	repo := repository.NewFilesystemRepository(dataDir, filepath.Join(dataDir, "runtime", "persona-backups"))
	svc := personaapp.NewService(repo, vault.NewManager(dataDir), nil)

	sumA, _, err := svc.AdoptPersona(personaapp.AdoptPersonaCommand{Platform: domain.PlatformOrca, LocalPath: botDirA})
	require.NoError(t, err)
	assert.True(t, sumA.AutoSync)

	sumB, _, err := svc.AdoptPersona(personaapp.AdoptPersonaCommand{Platform: domain.PlatformOrca, LocalPath: botDirB})
	require.NoError(t, err)
	assert.True(t, sumB.AutoSync)

	// Disable auto-sync for Bot A locally.
	updatedA, err := svc.SetAutoSync(sumA.ID, false)
	require.NoError(t, err)
	assert.False(t, updatedA.AutoSync)

	// Modify both local bots.
	writeTestFile(t, filepath.Join(botDirA, "SOUL.md"), "# Bot A\nv2-local\n")
	writeTestFile(t, filepath.Join(botDirB, "SOUL.md"), "# Bot B\nv2-local\n")

	// Auto-sync (SyncAllPersonas / CollectAllForBackup / ApplyAfterRestore) must only sync Bot B.
	reports, err := svc.SyncAllPersonas()
	require.NoError(t, err)
	require.Len(t, reports, 1)
	assert.Equal(t, sumB.ID, reports[0].PersonaID)
	assert.Equal(t, []string{"SOUL.md"}, reports[0].LocalToMirror)

	mirrorA, err := os.ReadFile(repo.MirrorFilePath(sumA.ID, "SOUL.md", false))
	require.NoError(t, err)
	assert.Equal(t, "# Bot A\nv1\n", string(mirrorA), "Bot A must remain untouched by auto-sync")
	mirrorB, err := os.ReadFile(repo.MirrorFilePath(sumB.ID, "SOUL.md", false))
	require.NoError(t, err)
	assert.Equal(t, "# Bot B\nv2-local\n", string(mirrorB))

	// Manual SyncPersona on Bot A must still work regardless of AutoSync == false.
	manualReport, err := svc.SyncPersona(sumA.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"SOUL.md"}, manualReport.LocalToMirror)
	mirrorA, err = os.ReadFile(repo.MirrorFilePath(sumA.ID, "SOUL.md", false))
	require.NoError(t, err)
	assert.Equal(t, "# Bot A\nv2-local\n", string(mirrorA))

	// Verify autoSync preference is strictly local-only (not copied into synced data for Host 2).
	dataDir2 := t.TempDir()
	require.NoError(t, copySyncedOnly(dataDir, dataDir2))
	botDirA2 := filepath.Join(t.TempDir(), "orca-host2", "bot-a")
	writeTestFile(t, filepath.Join(botDirA2, "bot.json"), `{"id":"a2","name":"Bot A","agent":"claude"}`)
	repo2 := repository.NewFilesystemRepository(dataDir2, filepath.Join(dataDir2, "runtime", "persona-backups"))
	svc2 := personaapp.NewService(repo2, vault.NewManager(dataDir2), nil)
	restoredA2, _, err := svc2.BindRestoredPersona(personaapp.BindPersonaCommand{PersonaID: sumA.ID, LocalPath: botDirA2})
	require.NoError(t, err)
	assert.True(t, restoredA2.AutoSync, "second host maintains its own local auto-sync setting")
}

func TestDeletingLocalDirOrRebindingNeverWipesMirrorOrLeavesEmptyFolder(t *testing.T) {
	dataDir := t.TempDir()
	botDir := filepath.Join(t.TempDir(), "orca", "review")
	writeTestFile(t, filepath.Join(botDir, "bot.json"), `{"id":"r1","name":"Review","agent":"claude"}`)
	writeTestFile(t, filepath.Join(botDir, "SOUL.md"), "# Review\n\nReal prompt content.\n")
	writeTestFile(t, filepath.Join(botDir, "MEMORY.md"), "# Memory\n\n- Important fact.\n")

	repo := repository.NewFilesystemRepository(dataDir, filepath.Join(dataDir, "runtime", "persona-backups"))
	svc := personaapp.NewService(repo, vault.NewManager(dataDir), nil)

	sum, _, err := svc.AdoptPersona(personaapp.AdoptPersonaCommand{Platform: domain.PlatformOrca, LocalPath: botDir})
	require.NoError(t, err)

	// 1. Delete the local bot directory directly on disk -> SyncPersona must NOT recreate an empty
	//    folder or delete mirror files, and ListPersonas must report Unbound!
	require.NoError(t, os.RemoveAll(botDir))

	_, err = svc.SyncPersona(sum.ID)
	assert.ErrorIs(t, err, domain.ErrLocalDirMissing)
	_, statErr := os.Stat(botDir)
	assert.True(t, os.IsNotExist(statErr), "SyncPersona must not create an empty folder when local dir was deleted")

	// Mirror files must still be completely intact!
	mirrorSoul, err := os.ReadFile(repo.MirrorFilePath(sum.ID, "SOUL.md", false))
	require.NoError(t, err)
	assert.Equal(t, "# Review\n\nReal prompt content.\n", string(mirrorSoul))

	list, err := svc.ListPersonas()
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.False(t, list[0].Bound)
	assert.Equal(t, domain.SyncStatusUnbound, list[0].SyncStatus)

	// 2. Recreate the Bot in Orca (bot.json + starter files) and re-bind via BindRestoredPersona:
	//    stale sync_state_local.json must be cleared so all mirror files restore cleanly instead of wiping mirror!
	writeTestFile(t, filepath.Join(botDir, "bot.json"), `{"id":"r2","name":"Review","agent":"claude"}`)
	writeTestFile(t, filepath.Join(botDir, "SOUL.md"), "# Review\n\nDescribe Review here: what it is for, how it talks, and what it must never do.\n")
	writeTestFile(t, filepath.Join(botDir, "MEMORY.md"), "# Memory\n\nOne line per fact, newest first. Longer notes go in memory/<topic>.md.\n")

	rebound, rep, err := svc.BindRestoredPersona(personaapp.BindPersonaCommand{PersonaID: sum.ID, LocalPath: botDir})
	require.NoError(t, err)
	assert.True(t, rebound.Bound)
	assert.Equal(t, domain.SyncStatusSynced, rebound.SyncStatus)
	assert.Empty(t, rep.DeletedFromMirror)
	assert.Contains(t, rep.MirrorToLocal, "SOUL.md")
	assert.Contains(t, rep.MirrorToLocal, "MEMORY.md")

	gotSoul, err := os.ReadFile(filepath.Join(botDir, "SOUL.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Review\n\nReal prompt content.\n", string(gotSoul))

	// 3. Unbind with DeletePersona(deleteMirror=false, deleteLocal=true) then recreate Orca bot & re-restore:
	require.NoError(t, svc.DeletePersona(sum.ID, false, true))
	writeTestFile(t, filepath.Join(botDir, "bot.json"), `{"id":"r3","name":"Review","agent":"claude"}`)
	rebound2, rep2, err := svc.BindRestoredPersona(personaapp.BindPersonaCommand{PersonaID: sum.ID, LocalPath: botDir})
	require.NoError(t, err)
	assert.True(t, rebound2.Bound)
	assert.Empty(t, rep2.DeletedFromMirror)
	assert.Contains(t, rep2.MirrorToLocal, "SOUL.md")
	gotSoul2, err := os.ReadFile(filepath.Join(botDir, "SOUL.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Review\n\nReal prompt content.\n", string(gotSoul2))
}

func TestRecreatedOrcaBotPreservesCloudNameAndReplacesStarterSoul(t *testing.T) {
	// Source host A
	dataDirA := t.TempDir()
	botDirA := filepath.Join(t.TempDir(), "orca-a", "github-repo")
	realSoul := "# github repo解说员\n\n调研我发给你的github仓库。\n"
	writeTestFile(t, filepath.Join(botDirA, "bot.json"), `{"id":"host-a-id","name":"github repo解说员","agent":"pi","avatar":"mascot:J1"}`)
	writeTestFile(t, filepath.Join(botDirA, "SOUL.md"), realSoul)
	writeTestFile(t, filepath.Join(botDirA, "MEMORY.md"), "# Memory\n\n- 2026-12-13 Keep concise.\n")

	repoA := repository.NewFilesystemRepository(dataDirA, filepath.Join(dataDirA, "runtime", "persona-backups"))
	svcA := personaapp.NewService(repoA, vault.NewManager(dataDirA), nil)
	sumA, _, err := svcA.AdoptPersona(personaapp.AdoptPersonaCommand{Platform: domain.PlatformOrca, LocalPath: botDirA})
	require.NoError(t, err)
	assert.Equal(t, "github repo解说员", sumA.Name)

	// Target host B: user creates bot named "github-repo" (different from cloud name "github repo解说员").
	dataDirB := t.TempDir()
	require.NoError(t, copySyncedOnly(dataDirA, dataDirB))
	orcaRootB := filepath.Join(t.TempDir(), "orca-b")
	botDirB := filepath.Join(orcaRootB, "github-repo")
	starterSoul := "# github-repo\n\nDescribe github-repo here: what it is for, how it talks, and what it must never do.\n"
	writeTestFile(t, filepath.Join(botDirB, "bot.json"), `{"id":"host-b-v1","name":"github-repo","agent":"pi"}`)
	writeTestFile(t, filepath.Join(botDirB, "SOUL.md"), starterSoul)
	writeTestFile(t, filepath.Join(botDirB, "MEMORY.md"), "# Memory\n\nOne line per fact, newest first. Longer notes go in memory/<topic>.md.\n")

	repoB := repository.NewFilesystemRepository(dataDirB, filepath.Join(dataDirB, "runtime", "persona-backups"))
	svcB := personaapp.NewService(repoB, vault.NewManager(dataDirB), nil)
	_, err = svcB.SavePlatformRoots(domain.PlatformRoots{Orca: orcaRootB})
	require.NoError(t, err)

	// 1. DiscoverPersonas must match this local bot to the existing unbound cloud persona.
	discovered, err := svcB.DiscoverPersonas()
	require.NoError(t, err)
	require.Len(t, discovered, 1)
	assert.Equal(t, sumA.ID, discovered[0].MatchedPersonaID)
	assert.Equal(t, "github repo解说员", discovered[0].MatchedPersonaName)

	// 2. BindRestoredPersona must keep cloud display name and replace starter SOUL.md.
	boundB, repB, err := svcB.BindRestoredPersona(personaapp.BindPersonaCommand{PersonaID: sumA.ID, LocalPath: botDirB})
	require.NoError(t, err)
	assert.Equal(t, "github repo解说员", boundB.Name)
	assert.Contains(t, repB.MirrorToLocal, "SOUL.md")
	gotSoulB, err := os.ReadFile(filepath.Join(botDirB, "SOUL.md"))
	require.NoError(t, err)
	assert.Equal(t, realSoul, string(gotSoulB))

	// 3. Even if the user later deletes and recreates the Orca bot in place (new bot.json id + starter SOUL.md),
	//    ReadPersonaFile must show the real cloud SOUL.md (not the starter) and SyncPersona must restore cloud SOUL.md!
	writeTestFile(t, filepath.Join(botDirB, "bot.json"), `{"id":"host-b-v2","name":"github-repo","agent":"pi"}`)
	writeTestFile(t, filepath.Join(botDirB, "SOUL.md"), starterSoul)

	previewSoul, err := svcB.ReadPersonaFile(sumA.ID, "SOUL.md")
	require.NoError(t, err)
	assert.Equal(t, realSoul, previewSoul)

	repB2, err := svcB.SyncPersona(sumA.ID)
	require.NoError(t, err)
	assert.Empty(t, repB2.LocalToMirror)
	assert.Contains(t, repB2.MirrorToLocal, "SOUL.md")
	gotSoulB2, err := os.ReadFile(filepath.Join(botDirB, "SOUL.md"))
	require.NoError(t, err)
	assert.Equal(t, realSoul, string(gotSoulB2))

	// 4. Even if bot.json id stayed the same, an untouched starter SOUL.md must NEVER overwrite a real Mirror SOUL.md!
	writeTestFile(t, filepath.Join(botDirB, "SOUL.md"), starterSoul)
	repB3, err := svcB.SyncPersona(sumA.ID)
	require.NoError(t, err)
	assert.Empty(t, repB3.LocalToMirror)
	assert.Contains(t, repB3.MirrorToLocal, "SOUL.md")
	gotSoulB3, err := os.ReadFile(filepath.Join(botDirB, "SOUL.md"))
	require.NoError(t, err)
	assert.Equal(t, realSoul, string(gotSoulB3))

	// Verify cloud persona name is STILL preserved!
	listB, err := svcB.ListPersonas()
	require.NoError(t, err)
	require.Len(t, listB, 1)
	assert.Equal(t, "github repo解说员", listB[0].Name)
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
