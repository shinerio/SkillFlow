package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/agentintegration/domain"
	installrepoport "github.com/shinerio/skillflow/core/agentintegration/app/port/installrepo"
	linkport "github.com/shinerio/skillflow/core/agentintegration/app/port/link"
	"github.com/shinerio/skillflow/core/agentintegration/infra/installrepo"
	"github.com/shinerio/skillflow/core/agentintegration/infra/link"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
)

type installFixture struct {
	service *Service
	store   *installrepo.FilesystemStore
	libDir  string
	pushDir string
	skill   *skilldomain.InstalledSkill
	profile domain.AgentProfile
}

func newInstallFixture(t *testing.T) *installFixture {
	t.Helper()
	base := t.TempDir()
	libDir := filepath.Join(base, "skills", "Default", "demo")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(libDir, "SKILL.md"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	pushDir := filepath.Join(base, "agent", "skills")
	store := installrepo.NewFilesystemStore(base)
	service := NewServiceWithInstallRepository(nil, store, link.Links{})
	return &installFixture{
		service: service,
		store:   store,
		libDir:  libDir,
		pushDir: pushDir,
		skill:   &skilldomain.InstalledSkill{ID: "sk1", Name: "demo", Path: libDir},
		profile: domain.AgentProfile{Name: "claude-code", PushDir: pushDir, Enabled: true},
	}
}

func (f *installFixture) profiles() []domain.AgentProfile {
	return []domain.AgentProfile{f.profile}
}

func (f *installFixture) target() string {
	return filepath.Join(f.pushDir, f.skill.Name)
}

func (f *installFixture) install(t *testing.T, mode domain.InstallMode) []domain.InstallResult {
	t.Helper()
	results, err := f.service.InstallSkillToAgents(context.Background(), f.profiles(), f.skill, []string{"claude-code"}, mode)
	if err != nil {
		t.Fatal(err)
	}
	return results
}

func (f *installFixture) records(t *testing.T) map[string]map[string]domain.SkillInstall {
	t.Helper()
	records, err := f.service.InstallRecords()
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func writeSkillContent(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readContent(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInstallSymlinkCreatesLinkAndRecord(t *testing.T) {
	f := newInstallFixture(t)
	results := f.install(t, domain.InstallModeSymlink)
	if len(results) != 1 || results[0].Mode != domain.InstallModeSymlink || results[0].Downgraded {
		t.Fatalf("unexpected results: %+v", results)
	}
	if !link.IsLink(f.target()) || !link.PointsTo(f.target(), f.libDir) {
		t.Fatal("target must be a link to the library dir")
	}
	if f.records(t)["sk1"]["claude-code"].Mode != domain.InstallModeSymlink {
		t.Fatal("record mode must be symlink")
	}
}

func TestInstallCopyCreatesRealDir(t *testing.T) {
	f := newInstallFixture(t)
	results := f.install(t, domain.InstallModeCopy)
	if results[0].Mode != domain.InstallModeCopy {
		t.Fatalf("results: %+v", results)
	}
	info, err := os.Lstat(f.target())
	if err != nil || !info.IsDir() {
		t.Fatal("target must be a real directory")
	}
	if readContent(t, filepath.Join(f.target(), "SKILL.md")) != "v1" {
		t.Fatal("content must be copied")
	}
}

func TestInstallOverwritesUnmanagedContent(t *testing.T) {
	f := newInstallFixture(t)
	writeSkillContent(t, f.target(), "user-own-content")
	results := f.install(t, domain.InstallModeSymlink)
	if !results[0].OverwroteUnmanaged {
		t.Fatal("must report unmanaged overwrite")
	}
	if readContent(t, filepath.Join(f.target(), "SKILL.md")) != "v1" {
		t.Fatal("library content must win")
	}
}

func TestInstallRefreshesManagedCopyWithoutUnmanagedFlag(t *testing.T) {
	f := newInstallFixture(t)
	f.install(t, domain.InstallModeCopy)
	writeSkillContent(t, f.libDir, "v2")
	results := f.install(t, domain.InstallModeCopy)
	if results[0].OverwroteUnmanaged {
		t.Fatal("managed refresh must not flag unmanaged overwrite")
	}
	if readContent(t, filepath.Join(f.target(), "SKILL.md")) != "v2" {
		t.Fatal("managed copy must be refreshed")
	}
}

func TestUninstallSymlinkKeepsLibrary(t *testing.T) {
	f := newInstallFixture(t)
	f.install(t, domain.InstallModeSymlink)
	if err := f.service.UninstallSkillFromAgents(f.profiles(), f.skill, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(f.target()); !os.IsNotExist(err) {
		t.Fatal("link must be removed")
	}
	if readContent(t, filepath.Join(f.libDir, "SKILL.md")) != "v1" {
		t.Fatal("library content must survive uninstall")
	}
	if len(f.records(t)["sk1"]) != 0 {
		t.Fatal("record must be dropped")
	}
}

func TestUninstallCopyRemovesDir(t *testing.T) {
	f := newInstallFixture(t)
	f.install(t, domain.InstallModeCopy)
	if err := f.service.UninstallSkillFromAgents(f.profiles(), f.skill, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(f.target()); !os.IsNotExist(err) {
		t.Fatal("copy dir must be removed")
	}
}

func TestUninstallNeverDeletesUnmanagedDir(t *testing.T) {
	f := newInstallFixture(t)
	writeSkillContent(t, f.target(), "user-content")
	if err := f.service.UninstallSkillFromAgents(f.profiles(), f.skill, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	if readContent(t, filepath.Join(f.target(), "SKILL.md")) != "user-content" {
		t.Fatal("unmanaged content must not be deleted")
	}
}

func TestStatusReportsManagedAndUnmanagedStates(t *testing.T) {
	f := newInstallFixture(t)
	states, err := f.service.SkillInstallStatus(f.profiles(), f.skill)
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 || states[0].Installed || states[0].UnmanagedExists {
		t.Fatalf("fresh state: %+v", states)
	}

	writeSkillContent(t, f.target(), "user-content")
	states, err = f.service.SkillInstallStatus(f.profiles(), f.skill)
	if err != nil {
		t.Fatal(err)
	}
	if states[0].Installed || !states[0].UnmanagedExists {
		t.Fatalf("unmanaged dir state: %+v", states[0])
	}

	f.install(t, domain.InstallModeSymlink)
	states, err = f.service.SkillInstallStatus(f.profiles(), f.skill)
	if err != nil {
		t.Fatal(err)
	}
	if !states[0].Installed || states[0].Mode != domain.InstallModeSymlink || states[0].UnmanagedExists {
		t.Fatalf("installed state: %+v", states[0])
	}
}

func TestStatusAdoptsOwnedLinkWithoutRecord(t *testing.T) {
	f := newInstallFixture(t)
	if err := os.MkdirAll(f.pushDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.libDir, f.target()); err != nil {
		t.Fatal(err)
	}
	states, err := f.service.SkillInstallStatus(f.profiles(), f.skill)
	if err != nil {
		t.Fatal(err)
	}
	if !states[0].Installed {
		t.Fatal("owned link must be adopted")
	}
	if f.records(t)["sk1"]["claude-code"].Mode != domain.InstallModeSymlink {
		t.Fatal("adoption must persist a symlink record")
	}
}

func TestStatusFlagsForeignLink(t *testing.T) {
	f := newInstallFixture(t)
	foreign := filepath.Join(t.TempDir(), "foreign")
	writeSkillContent(t, foreign, "foreign")
	if err := os.MkdirAll(f.pushDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(foreign, f.target()); err != nil {
		t.Fatal(err)
	}
	states, err := f.service.SkillInstallStatus(f.profiles(), f.skill)
	if err != nil {
		t.Fatal(err)
	}
	if states[0].Installed || !states[0].ForeignLink || !states[0].UnmanagedExists {
		t.Fatalf("foreign link state: %+v", states[0])
	}
}

func TestReconcileDropsDeadRecordButGuardsMissingPushDirRoot(t *testing.T) {
	f := newInstallFixture(t)
	f.install(t, domain.InstallModeCopy)
	if err := os.RemoveAll(f.target()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SkillInstallStatus(f.profiles(), f.skill); err != nil {
		t.Fatal(err)
	}
	if len(f.records(t)["sk1"]) != 0 {
		t.Fatal("dead record must be dropped")
	}

	// Reinstall, then remove the whole push dir root (unmounted drive guard).
	f.install(t, domain.InstallModeCopy)
	if err := os.RemoveAll(f.pushDir); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SkillInstallStatus(f.profiles(), f.skill); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.records(t)["sk1"]["claude-code"]; !ok {
		t.Fatal("record must survive while push dir root is missing")
	}
}

func TestReconcileRepairsStaleManagedLink(t *testing.T) {
	f := newInstallFixture(t)
	f.install(t, domain.InstallModeSymlink)

	// Simulate category move: library dir relocates, old link goes stale.
	newLib := filepath.Join(filepath.Dir(filepath.Dir(f.libDir)), "Moved", "demo")
	if err := os.MkdirAll(filepath.Dir(newLib), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(f.libDir, newLib); err != nil {
		t.Fatal(err)
	}
	f.skill.Path = newLib

	states, err := f.service.SkillInstallStatus(f.profiles(), f.skill)
	if err != nil {
		t.Fatal(err)
	}
	if !states[0].Installed {
		t.Fatalf("stale link must be repaired, got %+v", states[0])
	}
	if !link.PointsTo(f.target(), newLib) {
		t.Fatal("link must point at the relocated library dir")
	}
}

func TestRefreshManagedInstallsOnlyTouchesRecordedCopies(t *testing.T) {
	f := newInstallFixture(t)
	f.install(t, domain.InstallModeCopy)
	writeSkillContent(t, f.libDir, "v2")

	// Unmanaged same-name dir in another agent must not be touched.
	otherPush := filepath.Join(t.TempDir(), "other")
	writeSkillContent(t, filepath.Join(otherPush, "demo"), "user-content")
	profiles := append(f.profiles(), domain.AgentProfile{Name: "opencode", PushDir: otherPush, Enabled: true})

	if err := f.service.RefreshManagedInstalls(context.Background(), profiles, f.skill); err != nil {
		t.Fatal(err)
	}
	if readContent(t, filepath.Join(f.target(), "SKILL.md")) != "v2" {
		t.Fatal("recorded copy must be refreshed")
	}
	if readContent(t, filepath.Join(otherPush, "demo", "SKILL.md")) != "user-content" {
		t.Fatal("unmanaged content must not be refreshed")
	}
}

func TestRefreshManagedInstallsSkipsHealthySymlink(t *testing.T) {
	f := newInstallFixture(t)
	f.install(t, domain.InstallModeSymlink)
	writeSkillContent(t, f.libDir, "v2")
	if err := f.service.RefreshManagedInstalls(context.Background(), f.profiles(), f.skill); err != nil {
		t.Fatal(err)
	}
	if !link.IsLink(f.target()) {
		t.Fatal("healthy symlink must stay a link")
	}
	if readContent(t, filepath.Join(f.target(), "SKILL.md")) != "v2" {
		t.Fatal("library update must propagate through the link")
	}
}

func TestCleanupSkillInstallsRemovesLinksKeepsCopies(t *testing.T) {
	f := newInstallFixture(t)
	f.install(t, domain.InstallModeSymlink)

	otherPush := filepath.Join(t.TempDir(), "other")
	otherProfile := domain.AgentProfile{Name: "opencode", PushDir: otherPush, Enabled: true}
	profiles := append(f.profiles(), otherProfile)
	if _, err := f.service.InstallSkillToAgents(context.Background(), profiles, f.skill, []string{"opencode"}, domain.InstallModeCopy); err != nil {
		t.Fatal(err)
	}

	if err := f.service.CleanupSkillInstalls(profiles, f.skill); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(f.target()); !os.IsNotExist(err) {
		t.Fatal("managed symlink must be removed on library delete")
	}
	if readContent(t, filepath.Join(otherPush, "demo", "SKILL.md")) != "v1" {
		t.Fatal("copy install must be kept on library delete")
	}
	if len(f.records(t)["sk1"]) != 0 {
		t.Fatal("all records must be dropped")
	}
}

func TestReconcileInstallsPrunesVanishedSkillsAndAgents(t *testing.T) {
	f := newInstallFixture(t)
	f.install(t, domain.InstallModeCopy)
	if err := f.service.ReconcileInstalls(f.profiles(), nil); err != nil {
		t.Fatal(err)
	}
	if len(f.records(t)) != 0 {
		t.Fatal("records for vanished skills must be pruned")
	}

	f.install(t, domain.InstallModeCopy)
	if err := f.service.ReconcileInstalls(nil, []*skilldomain.InstalledSkill{f.skill}); err != nil {
		t.Fatal(err)
	}
	if len(f.records(t)["sk1"]) != 0 {
		t.Fatal("records for vanished agents must be pruned")
	}
}

// failingLinks simulates a platform where link creation is not permitted.
type failingLinks struct{}

func (failingLinks) Create(string, string) error { return os.ErrPermission }
func (failingLinks) IsLink(path string) bool     { return link.IsLink(path) }
func (failingLinks) Resolve(path string) (string, error) {
	return link.Resolve(path)
}
func (failingLinks) PointsTo(a, b string) bool { return link.PointsTo(a, b) }
func (failingLinks) Remove(path string) error  { return link.Remove(path) }

var _ linkport.Links = failingLinks{}
var _ installrepoport.Repository = (*installrepo.FilesystemStore)(nil)

func TestInstallFallsBackToCopyWhenLinkCreationFails(t *testing.T) {
	f := newInstallFixture(t)
	f.service = NewServiceWithInstallRepository(nil, f.store, failingLinks{})
	results := f.install(t, domain.InstallModeSymlink)
	if !results[0].Downgraded || results[0].Mode != domain.InstallModeCopy {
		t.Fatalf("expected copy downgrade, got %+v", results[0])
	}
	info, err := os.Lstat(f.target())
	if err != nil || !info.IsDir() {
		t.Fatal("fallback must produce a real directory")
	}
	if f.records(t)["sk1"]["claude-code"].Mode != domain.InstallModeCopy {
		t.Fatal("record must reflect the actual copy mode")
	}
}