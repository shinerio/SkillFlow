package upgrade

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	agentdomain "github.com/shinerio/skillflow/core/agentintegration/domain"
	"github.com/shinerio/skillflow/core/platform/pathutil"
	"github.com/shinerio/skillflow/core/shared/logicalkey"
)

// migrateInstallState runs the issue-104 install-model cutover:
//
//  1. One-time adoption: existing pushed copies (real directories named after
//     installed skills inside agent push dirs) are recorded as managed copy
//     installs. The registry file's existence is the one-shot marker — once it
//     exists, adoption never runs again, so content the user later places in a
//     push dir manually stays unmanaged and is never force-updated.
//  2. ContentHash backfill: installed-skill meta files gain the content
//     fingerprint used by forced-update local-edit protection.
func migrateInstallState(dataDir string) error {
	if err := adoptLegacyPushedCopies(dataDir); err != nil {
		return err
	}
	return backfillContentHash(dataDir)
}

func adoptLegacyPushedCopies(dataDir string) error {
	registryPath := filepath.Join(dataDir, "agent_installs_local.json")
	if _, err := os.Stat(registryPath); err == nil {
		return nil // one-shot: already cut over
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	registry := agentdomain.InstallRegistry{
		CutoverDone: true,
		Installs:    map[string]map[string]agentdomain.SkillInstall{},
	}

	pushDirs := localConfigPushDirs(dataDir)
	skills := installedSkillMeta(dataDir)
	now := time.Now()
	for _, skill := range skills {
		for agentName, pushDir := range pushDirs {
			target := filepath.Join(pushDir, skill.Name)
			info, err := os.Lstat(target)
			if err != nil || !info.IsDir() {
				// Missing, symlink, or junction: runtime reconciliation
				// adopts owned links; only real directories are adopted here.
				continue
			}
			if registry.Installs[skill.ID] == nil {
				registry.Installs[skill.ID] = map[string]agentdomain.SkillInstall{}
			}
			registry.Installs[skill.ID][agentName] = agentdomain.SkillInstall{
				Mode:        agentdomain.InstallModeCopy,
				InstalledAt: now,
			}
		}
	}

	encoded, err := json.MarshalIndent(registry, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomically(registryPath, encoded, 0o644)
}

type cutoverSkillMeta struct {
	ID       string
	Name     string
	Path     string
	Category string
}

func installedSkillMeta(dataDir string) []cutoverSkillMeta {
	entries, err := os.ReadDir(filepath.Join(dataDir, "meta"))
	if err != nil {
		return nil
	}
	var skills []cutoverSkillMeta
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dataDir, "meta", entry.Name()))
		if err != nil {
			continue
		}
		var meta cutoverSkillMeta
		if err := json.Unmarshal(data, &meta); err != nil {
			continue
		}
		if meta.ID == "" || meta.Name == "" {
			continue
		}
		skills = append(skills, meta)
	}
	return skills
}

func localConfigPushDirs(dataDir string) map[string]string {
	data, err := os.ReadFile(filepath.Join(dataDir, "config_local.json"))
	if err != nil {
		return nil
	}
	var payload struct {
		Agents []struct {
			Name    string `json:"name"`
			PushDir string `json:"pushDir"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil
	}
	dirs := map[string]string{}
	for _, agent := range payload.Agents {
		if agent.Name == "" || agent.PushDir == "" {
			continue
		}
		dirs[agent.Name] = agent.PushDir
	}
	return dirs
}

// backfillContentHash adds the content fingerprint to installed-skill meta
// files that predate issue 104. It runs on every startup but only writes when
// a fingerprint is missing, so it is idempotent and cheap.
func backfillContentHash(dataDir string) error {
	metaDir := filepath.Join(dataDir, "meta")
	entries, err := os.ReadDir(metaDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		path := filepath.Join(metaDir, entry.Name())
		if err := backfillMetaContentHash(dataDir, path); err != nil {
			return fmt.Errorf("backfill content hash for %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func backfillMetaContentHash(dataDir, metaPath string) error {
	data, err := os.ReadFile(metaPath)
	if err != nil {
		// Match skillcatalog ListAll tolerance: unreadable meta files are
		// skipped at runtime, so the cutover must not abort startup on them.
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		// Corrupt/empty meta file: ListAll skips it; leave it untouched.
		return nil
	}
	if hash, _ := payload["ContentHash"].(string); hash != "" {
		return nil
	}
	name, _ := payload["Name"].(string)
	category, _ := payload["Category"].(string)
	storedPath, _ := payload["Path"].(string)
	if name == "" {
		return nil
	}
	expected := filepath.Join(dataDir, "skills", category, name)
	resolved, _ := pathutil.ResolveStoredPath(dataDir, storedPath, expected)
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return nil // library copy missing; nothing to fingerprint
	}
	hash, err := logicalkey.ContentFromDir(resolved)
	if err != nil || hash == "" {
		return nil
	}
	payload["ContentHash"] = hash
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomically(metaPath, encoded, 0o644)
}