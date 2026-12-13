package adapters

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/shinerio/skillflow/core/agentintegration/infra/link"
	"github.com/shinerio/skillflow/core/personacatalog/domain"
	"github.com/shinerio/skillflow/core/platform/fscopy"
)

type PlatformAdapter interface {
	Platform() domain.Platform
	DefaultRootDir() string
	Discover(rootDir string) ([]domain.DiscoveredPersona, error)
	ReadMetadata(localDir string) (name, slug, agent, avatar string)
	ReconcileLocalArtifacts(localDir string) error
}

var (
	winEnvVarPattern    = regexp.MustCompile(`%([A-Za-z_][A-Za-z0-9_]*)%`)
	orcaStarterSoulLine = regexp.MustCompile(`^Describe .+ here: what it is for, how it talks, and what it must never do\.$`)
)

const orcaMemorySeedIntro = "One line per fact, newest first. Longer notes go in memory/<topic>.md."

func DefaultPlatformRoots() domain.PlatformRoots {
	home, _ := os.UserHomeDir()
	return DefaultPlatformRootsFor(runtime.GOOS, home, os.Getenv)
}

// DefaultPlatformRootsFor computes OS-specific default discovery and restore
// roots across macOS, Windows, and Linux, honoring official environment
// overrides (OPENCLAW_WORKSPACE_DIR, HERMES_HOME).
func DefaultPlatformRootsFor(goos, home string, getenv func(string) string) domain.PlatformRoots {
	get := func(key string) string {
		if getenv == nil {
			return ""
		}
		return strings.TrimSpace(getenv(key))
	}

	orcaRoot := filepath.Join(home, ".orca", "bots")

	openClawRoot := get("OPENCLAW_WORKSPACE_DIR")
	if openClawRoot == "" {
		openClawRoot = filepath.Join(home, ".openclaw", "workspace")
	}

	hermesRoot := get("HERMES_HOME")
	if hermesRoot == "" {
		if goos == "windows" {
			if localAppData := get("LOCALAPPDATA"); localAppData != "" {
				hermesRoot = filepath.Join(localAppData, "hermes")
			} else {
				hermesRoot = filepath.Join(home, ".hermes")
			}
		} else {
			hermesRoot = filepath.Join(home, ".hermes")
		}
	}

	return domain.PlatformRoots{
		Orca:     filepath.Clean(orcaRoot),
		OpenClaw: filepath.Clean(openClawRoot),
		Hermes:   filepath.Clean(hermesRoot),
	}
}

func ExpandPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	// Expand Windows %VAR% references when present.
	expanded := winEnvVarPattern.ReplaceAllStringFunc(trimmed, func(match string) string {
		name := match[1 : len(match)-1]
		if val := os.Getenv(name); val != "" {
			return val
		}
		return match
	})
	// Expand $VAR / ${VAR} references when present (without corrupting literal paths).
	if strings.Contains(expanded, "$") {
		expanded = os.Expand(expanded, func(key string) string {
			if val, ok := os.LookupEnv(key); ok {
				return val
			}
			return "$" + key
		})
	}
	if expanded == "~" || strings.HasPrefix(expanded, "~/") || strings.HasPrefix(expanded, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if expanded == "~" {
				return home
			}
			return filepath.Clean(filepath.Join(home, expanded[2:]))
		}
	}
	return filepath.Clean(expanded)
}

func Resolve(platform domain.Platform) PlatformAdapter {
	switch platform {
	case domain.PlatformOrca:
		return OrcaAdapter{}
	case domain.PlatformOpenClaw:
		return OpenClawAdapter{}
	case domain.PlatformHermes:
		return HermesAdapter{}
	default:
		return CustomAdapter{}
	}
}

// --- Orca Adapter ---

type OrcaAdapter struct{}

type orcaBotJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Agent  string `json:"agent"`
	Avatar string `json:"avatar"`
}

func (OrcaAdapter) Platform() domain.Platform { return domain.PlatformOrca }

func (OrcaAdapter) DefaultRootDir() string {
	return DefaultPlatformRoots().Orca
}

func (a OrcaAdapter) Discover(rootDir string) ([]domain.DiscoveredPersona, error) {
	root := ExpandPath(rootDir)
	if root == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	policy := domain.DefaultPolicy(domain.PlatformOrca)
	out := make([]domain.DiscoveredPersona, 0)
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		botDir := filepath.Join(root, entry.Name())
		if !looksLikeOrcaBot(botDir) {
			continue
		}
		name, slug, agent, avatar := a.ReadMetadata(botDir)
		fileCount, skillCount, hasSecrets := countManagedLocalFiles(botDir, policy)
		out = append(out, domain.DiscoveredPersona{
			Platform:   domain.PlatformOrca,
			Slug:       slug,
			Name:       name,
			Agent:      agent,
			Avatar:     avatar,
			LocalPath:  botDir,
			FileCount:  fileCount,
			SkillCount: skillCount,
			HasSecrets: hasSecrets,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

func (OrcaAdapter) ReadMetadata(localDir string) (name, slug, agent, avatar string) {
	slug = filepath.Base(filepath.Clean(localDir))
	name = slug
	raw, err := os.ReadFile(filepath.Join(localDir, "bot.json"))
	if err != nil {
		return name, slug, "", ""
	}
	var parsed orcaBotJSON
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return name, slug, "", ""
	}
	if strings.TrimSpace(parsed.Name) != "" {
		name = strings.TrimSpace(parsed.Name)
	}
	return name, slug, strings.TrimSpace(parsed.Agent), strings.TrimSpace(parsed.Avatar)
}

// ReadOrcaBotID returns the host-local Orca bot ID from <localDir>/bot.json.
// When a bot is deleted and recreated in Orca at the same folder path, Orca
// assigns a new ID so SkillFlow can recognize it as a fresh target rather than
// treating its untouched starter files as user edits.
func ReadOrcaBotID(localDir string) string {
	raw, err := os.ReadFile(filepath.Join(localDir, "bot.json"))
	if err != nil {
		return ""
	}
	var parsed orcaBotJSON
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.ID)
}

// ReconcileLocalArtifacts keeps Orca's runtime skill projection directories
// (.agents/skills/<name> and .claude/skills/<name>) in sync with <bot>/skills/<name>.
// Because those projection symlinks contain machine-specific absolute paths,
// they are excluded from cloud backup and reconstructed locally on each host.
func (OrcaAdapter) ReconcileLocalArtifacts(localDir string) error {
	skillsRoot := filepath.Join(localDir, "skills")
	skillNames := listSkillSubdirs(skillsRoot)
	skillSet := make(map[string]string, len(skillNames))
	for _, name := range skillNames {
		skillSet[name] = filepath.Join(skillsRoot, name)
	}

	projectionDirs := []string{
		filepath.Join(localDir, ".agents", "skills"),
		filepath.Join(localDir, ".claude", "skills"),
	}

	for _, projDir := range projectionDirs {
		// Clean stale links pointing into <localDir>/skills/ for deleted skills.
		if entries, err := os.ReadDir(projDir); err == nil {
			for _, entry := range entries {
				entryPath := filepath.Join(projDir, entry.Name())
				if !link.IsLink(entryPath) {
					continue
				}
				target, err := link.Resolve(entryPath)
				if err != nil {
					// Dangling link inside Orca projection dir -> check raw readlink
					if rawTarget, rerr := os.Readlink(entryPath); rerr == nil && strings.Contains(filepath.ToSlash(rawTarget), "/skills/") {
						if _, ok := skillSet[entry.Name()]; !ok {
							_ = link.Remove(entryPath)
						}
					}
					continue
				}
				if isPathUnderDir(target, skillsRoot) {
					if _, ok := skillSet[entry.Name()]; !ok {
						_ = link.Remove(entryPath)
					}
				}
			}
		}

		if len(skillNames) == 0 {
			continue
		}
		if err := os.MkdirAll(projDir, 0755); err != nil {
			return err
		}
		for _, skillName := range skillNames {
			target := skillSet[skillName]
			dst := filepath.Join(projDir, skillName)
			if link.IsLink(dst) {
				if link.PointsTo(dst, target) {
					continue
				}
				_ = link.Remove(dst)
			} else if _, err := os.Lstat(dst); err == nil {
				// Leave unmanaged real directory untouched if user created it manually.
				continue
			}
			if err := link.Create(target, dst); err != nil {
				// Windows fallback when symlinks/junctions are restricted.
				if copyErr := fscopy.Dir(target, dst); copyErr != nil {
					return copyErr
				}
			}
		}
	}
	return nil
}

func looksLikeOrcaBot(dir string) bool {
	// Orca always generates bot.json when registering a bot in profile-state.db.
	// Requiring bot.json ensures discovery only matches real Orca-registered bots
	// and ignores orphan directories that Orca does not know about.
	_, err := os.Stat(filepath.Join(dir, "bot.json"))
	return err == nil
}

// IsOrcaStarterSeed reports whether content matches the untouched boilerplate
// Orca seeds into a newly created bot's SOUL.md or MEMORY.md (bot-home.ts).
// Recognizing untouched starter files lets first-time cross-host restore apply
// the backed-up SOUL.md / MEMORY.md cleanly without false merge conflicts.
func IsOrcaStarterSeed(relPath string, content []byte) bool {
	normalized := strings.TrimSpace(strings.ReplaceAll(string(content), "\r\n", "\n"))
	if normalized == "" {
		return false
	}
	switch relPath {
	case "SOUL.md":
		lines := strings.Split(normalized, "\n")
		nonEmpty := make([]string, 0, len(lines))
		for _, line := range lines {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				nonEmpty = append(nonEmpty, trimmed)
			}
		}
		return len(nonEmpty) == 2 && strings.HasPrefix(nonEmpty[0], "# ") && orcaStarterSoulLine.MatchString(nonEmpty[1])
	case "MEMORY.md":
		return normalized == "# Memory\n\n"+orcaMemorySeedIntro
	default:
		return false
	}
}

// --- OpenClaw Adapter ---

type OpenClawAdapter struct{}

func (OpenClawAdapter) Platform() domain.Platform { return domain.PlatformOpenClaw }

func (OpenClawAdapter) DefaultRootDir() string {
	return DefaultPlatformRoots().OpenClaw
}

func (a OpenClawAdapter) Discover(rootDir string) ([]domain.DiscoveredPersona, error) {
	root := ExpandPath(rootDir)
	if root == "" {
		return nil, nil
	}
	candidates := make([]string, 0, 4)
	if looksLikeOpenClawWorkspace(root) {
		candidates = append(candidates, root)
	}
	// Also scan sibling ~/.openclaw/workspace-* directories when pointing at default ~/.openclaw/workspace.
	parent := filepath.Dir(root)
	if entries, err := os.ReadDir(parent); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "workspace-") {
				continue
			}
			cand := filepath.Join(parent, entry.Name())
			if looksLikeOpenClawWorkspace(cand) {
				candidates = append(candidates, cand)
			}
		}
	}
	policy := domain.DefaultPolicy(domain.PlatformOpenClaw)
	seen := map[string]struct{}{}
	out := make([]domain.DiscoveredPersona, 0, len(candidates))
	for _, dir := range candidates {
		cleaned := filepath.Clean(dir)
		if _, dup := seen[cleaned]; dup {
			continue
		}
		seen[cleaned] = struct{}{}
		name, slug, agent, avatar := a.ReadMetadata(cleaned)
		fileCount, skillCount, hasSecrets := countManagedLocalFiles(cleaned, policy)
		out = append(out, domain.DiscoveredPersona{
			Platform:   domain.PlatformOpenClaw,
			Slug:       slug,
			Name:       name,
			Agent:      agent,
			Avatar:     avatar,
			LocalPath:  cleaned,
			FileCount:  fileCount,
			SkillCount: skillCount,
			HasSecrets: hasSecrets,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

func (OpenClawAdapter) ReadMetadata(localDir string) (name, slug, agent, avatar string) {
	base := filepath.Base(filepath.Clean(localDir))
	if base == "workspace" {
		return "OpenClaw Default", "openclaw-default", "openclaw", ""
	}
	slug = strings.TrimPrefix(base, "workspace-")
	return slug, slug, "openclaw", ""
}

func (OpenClawAdapter) ReconcileLocalArtifacts(string) error { return nil }

func looksLikeOpenClawWorkspace(dir string) bool {
	for _, marker := range []string{"SOUL.md", "AGENTS.md", "MEMORY.md"} {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return true
		}
	}
	return false
}

// --- Hermes Agent Adapter ---

type HermesAdapter struct{}

func (HermesAdapter) Platform() domain.Platform { return domain.PlatformHermes }

func (HermesAdapter) DefaultRootDir() string {
	return DefaultPlatformRoots().Hermes
}

func (a HermesAdapter) Discover(rootDir string) ([]domain.DiscoveredPersona, error) {
	root := ExpandPath(rootDir)
	if root == "" {
		return nil, nil
	}
	candidates := make([]string, 0, 4)
	if looksLikeHermesHome(root) {
		candidates = append(candidates, root)
	}
	profilesDir := filepath.Join(root, "profiles")
	if entries, err := os.ReadDir(profilesDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			cand := filepath.Join(profilesDir, entry.Name())
			if looksLikeHermesHome(cand) {
				candidates = append(candidates, cand)
			}
		}
	}
	policy := domain.DefaultPolicy(domain.PlatformHermes)
	out := make([]domain.DiscoveredPersona, 0, len(candidates))
	for _, dir := range candidates {
		name, slug, agent, avatar := a.ReadMetadata(dir)
		fileCount, skillCount, hasSecrets := countManagedLocalFiles(dir, policy)
		out = append(out, domain.DiscoveredPersona{
			Platform:   domain.PlatformHermes,
			Slug:       slug,
			Name:       name,
			Agent:      agent,
			Avatar:     avatar,
			LocalPath:  dir,
			FileCount:  fileCount,
			SkillCount: skillCount,
			HasSecrets: hasSecrets,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

func (HermesAdapter) ReadMetadata(localDir string) (name, slug, agent, avatar string) {
	cleaned := filepath.Clean(localDir)
	base := filepath.Base(cleaned)
	parentBase := filepath.Base(filepath.Dir(cleaned))
	if !strings.EqualFold(parentBase, "profiles") && (strings.EqualFold(base, ".hermes") || strings.EqualFold(base, "hermes")) {
		return "Hermes Default", "hermes-default", "hermes", ""
	}
	return base, base, "hermes", ""
}

func (HermesAdapter) ReconcileLocalArtifacts(string) error { return nil }

func looksLikeHermesHome(dir string) bool {
	for _, marker := range []string{"SOUL.md", "memories", "config.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return true
		}
	}
	return false
}

// --- Custom Adapter ---

type CustomAdapter struct{}

func (CustomAdapter) Platform() domain.Platform                           { return domain.PlatformCustom }
func (CustomAdapter) DefaultRootDir() string                              { return "" }
func (CustomAdapter) Discover(string) ([]domain.DiscoveredPersona, error) { return nil, nil }
func (CustomAdapter) ReadMetadata(localDir string) (name, slug, agent, avatar string) {
	base := filepath.Base(filepath.Clean(localDir))
	return base, base, "", ""
}
func (CustomAdapter) ReconcileLocalArtifacts(string) error { return nil }

// --- Helpers ---

func listSkillSubdirs(skillsRoot string) []string {
	entries, err := os.ReadDir(skillsRoot)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !link.EntryIsDirLike(skillsRoot, entry) {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names
}

func isPathUnderDir(target, parent string) bool {
	rel, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func countManagedLocalFiles(localDir string, policy domain.FilePolicy) (fileCount, skillCount int, hasSecrets bool) {
	skillDirs := map[string]struct{}{}
	_ = filepath.WalkDir(localDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == localDir {
			return nil
		}
		rel, err := filepath.Rel(localDir, p)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == ".agents" || d.Name() == ".claude" {
				return filepath.SkipDir
			}
			return nil
		}
		if !policy.ShouldInclude(relSlash) {
			return nil
		}
		fileCount++
		if policy.IsEncrypted(relSlash) {
			hasSecrets = true
		}
		if strings.HasPrefix(relSlash, "skills/") {
			parts := strings.Split(relSlash, "/")
			if len(parts) >= 3 {
				skillDirs[parts[1]] = struct{}{}
			}
		}
		return nil
	})
	return fileCount, len(skillDirs), hasSecrets
}
