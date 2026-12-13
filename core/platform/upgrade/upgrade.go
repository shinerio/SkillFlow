package upgrade

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func Run(dataDir string) error {
	if err := migrateJSONFile(filepath.Join(dataDir, "config.json"), migrateSharedConfig); err != nil {
		return err
	}
	if err := migrateJSONFile(filepath.Join(dataDir, "config_local.json"), func(payload map[string]any) (bool, error) {
		return migrateLocalConfig(payload, dataDir)
	}); err != nil {
		return err
	}
	if err := migrateStarReposFile(filepath.Join(dataDir, "star_repos.json")); err != nil {
		return err
	}
	if err := migrateJSONFile(filepath.Join(dataDir, "memory", "memory_local.json"), migrateMemoryLocalConfig); err != nil {
		return err
	}
	if err := migrateInstallState(dataDir); err != nil {
		return err
	}
	return nil
}

func migrateJSONFile(path string, migrate func(map[string]any) (bool, error)) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}

	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}

	changed, err := migrate(payload)
	if err != nil {
		return fmt.Errorf("migrate %s: %w", filepath.Base(path), err)
	}
	if !changed {
		return nil
	}

	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", filepath.Base(path), err)
	}

	return writeFileAtomically(path, encoded, 0o644)
}

const (
	legacyGeminiAgentName = "gemini-cli"
	antigravityAgentName  = "antigravity"
	gitCloudProviderName  = "git"
)

func migrateSharedConfig(payload map[string]any) (bool, error) {
	changed := renameKey(payload, "tools", "agents")
	if names, renamed := renameAgentNames(payload["agents"]); renamed {
		payload["agents"] = names
		changed = true
	}
	if _, ok := payload["skillStatusVisibility"]; ok {
		delete(payload, "skillStatusVisibility")
		changed = true
	}
	changed = pruneRemovedCloudProvidersShared(payload) || changed
	return changed, nil
}

func migrateLocalConfig(payload map[string]any, dataDir string) (bool, error) {
	changed := false
	changed = renameKey(payload, "tools", "agents") || changed
	if names, renamed := renameAgentNames(payload["agents"]); renamed {
		payload["agents"] = names
		changed = true
	}
	// issue #104 / UI simplification: auto-push, auto-update, and agent skill
	// group/enablement management are removed; strip obsolete local keys.
	for _, key := range []string{"autoPushTools", "autoPushAgents", "autoUpdateSkills", "agentSkillManagement"} {
		if _, ok := payload[key]; ok {
			delete(payload, key)
			changed = true
		}
	}
	changed = pruneRemovedCloudProvidersLocal(payload) || changed
	changed = remapAntigravityPaths(payload) || changed
	if _, ok := payload["repoCacheDir"]; !ok || isEmptyJSONValue(payload["repoCacheDir"]) {
		payload["repoCacheDir"] = filepath.ToSlash(filepath.Join(dataDir, "cache", "repos"))
		changed = true
	}
	if _, ok := payload["skillsStorageDir"]; ok {
		delete(payload, "skillsStorageDir")
		changed = true
	}
	return changed, nil
}

func pruneRemovedCloudProvidersShared(payload map[string]any) bool {
	changed := false
	hasGitProfile := false
	if profiles, ok := payload["cloudProfiles"].(map[string]any); ok {
		for key := range profiles {
			if strings.TrimSpace(key) == gitCloudProviderName {
				hasGitProfile = true
				continue
			}
			delete(profiles, key)
			changed = true
		}
		if len(profiles) == 0 {
			delete(payload, "cloudProfiles")
			changed = true
		}
	}
	if cloud, ok := payload["cloud"].(map[string]any); ok {
		provider, _ := cloud["provider"].(string)
		trimmed := strings.TrimSpace(provider)
		if trimmed != "" && trimmed != gitCloudProviderName {
			if hasGitProfile {
				cloud["provider"] = gitCloudProviderName
			} else {
				cloud["provider"] = ""
			}
			cloud["enabled"] = false
			delete(cloud, "bucketName")
			delete(cloud, "remotePath")
			delete(cloud, "credentials")
			changed = true
		}
	}
	return changed
}

func pruneRemovedCloudProvidersLocal(payload map[string]any) bool {
	changed := false
	if credsByProvider, ok := payload["cloudCredentialsByProvider"].(map[string]any); ok {
		for key := range credsByProvider {
			if strings.TrimSpace(key) == gitCloudProviderName {
				continue
			}
			delete(credsByProvider, key)
			changed = true
		}
		if len(credsByProvider) == 0 {
			delete(payload, "cloudCredentialsByProvider")
			changed = true
		}
	}
	return changed
}

func migrateMemoryLocalConfig(payload map[string]any) (bool, error) {
	changed := false
	if _, ok := payload["modules"]; ok {
		delete(payload, "modules")
		changed = true
	}
	for _, key := range []string{"pushConfigs", "moduleStates", "pushState"} {
		entries, ok := payload[key].(map[string]any)
		if !ok {
			continue
		}
		if renameMapKey(entries, legacyGeminiAgentName, antigravityAgentName) {
			changed = true
		}
	}
	return changed, nil
}

func renameMapKey(entries map[string]any, oldKey, newKey string) bool {
	legacy, ok := entries[oldKey]
	if !ok {
		return false
	}
	if _, exists := entries[newKey]; !exists {
		entries[newKey] = legacy
	}
	delete(entries, oldKey)
	return true
}

func migrateStarReposFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}

	var payload []map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}

	changed := false
	for _, repo := range payload {
		if _, ok := repo["localDir"]; ok {
			delete(repo, "localDir")
			changed = true
		}
		rawKind, _ := repo["kind"].(string)
		switch strings.ToLower(strings.TrimSpace(rawKind)) {
		case "skill", "subagent", "mcp":
			normalized := strings.ToLower(strings.TrimSpace(rawKind))
			if rawKind != normalized {
				repo["kind"] = normalized
				changed = true
			}
		default:
			repo["kind"] = "skill"
			changed = true
		}
	}
	if !changed {
		return nil
	}

	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", filepath.Base(path), err)
	}
	return writeFileAtomically(path, encoded, 0o644)
}

// renameAgentNames renames the legacy Gemini CLI built-in entry in an agents
// array. If an Antigravity entry already exists, the legacy duplicate is
// dropped so the migration stays idempotent.
func renameAgentNames(value any) ([]any, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	hasNew := false
	for _, item := range items {
		if entry, ok := item.(map[string]any); ok {
			if custom, _ := entry["custom"].(bool); custom {
				continue
			}
			if name, _ := entry["name"].(string); name == antigravityAgentName {
				hasNew = true
			}
		}
	}

	result := make([]any, 0, len(items))
	changed := false
	for _, item := range items {
		if entry, ok := item.(map[string]any); ok {
			if custom, _ := entry["custom"].(bool); custom {
				result = append(result, item)
				continue
			}
			if name, _ := entry["name"].(string); name == legacyGeminiAgentName {
				changed = true
				if hasNew {
					continue
				}
				entry["name"] = antigravityAgentName
				hasNew = true
			}
		}
		result = append(result, item)
	}
	return result, changed
}

// remapAntigravityPaths updates stored Gemini CLI defaults to the shared
// ~/.gemini/config locations. Custom paths are left untouched.
func remapAntigravityPaths(payload map[string]any) bool {
	agents, ok := payload["agents"].([]any)
	if !ok {
		return false
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}

	oldSkills := filepath.Join(home, ".gemini", "skills")
	newSkills := filepath.Join(home, ".gemini", "config", "skills")
	oldRules := filepath.Join(home, ".gemini", "rules")
	newRules := filepath.Join(home, ".gemini", "config", "rules")
	oldAgents := filepath.Join(home, ".gemini", "agents")
	newAgents := filepath.Join(home, ".gemini", "config", "agents")

	changed := false
	for _, item := range agents {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if custom, _ := entry["custom"].(bool); custom {
			continue
		}
		if name, _ := entry["name"].(string); name != antigravityAgentName {
			continue
		}
		if path, ok := entry["pushDir"].(string); ok && sameConfigPath(path, oldSkills) {
			entry["pushDir"] = newSkills
			changed = true
		}
		if path, ok := entry["rulesDir"].(string); ok && sameConfigPath(path, oldRules) {
			entry["rulesDir"] = newRules
			changed = true
		}
		if path, ok := entry["agentsDir"].(string); ok && sameConfigPath(path, oldAgents) {
			entry["agentsDir"] = newAgents
			changed = true
		}
		if dirs, ok := entry["scanDirs"].([]any); ok {
			next := make([]any, 0, len(dirs))
			seen := make(map[string]bool, len(dirs))
			converted := false
			for _, dir := range dirs {
				path, ok := dir.(string)
				if !ok {
					next = append(next, dir)
					continue
				}
				if sameConfigPath(path, oldSkills) {
					path = newSkills
					converted = true
				}
				key := filepath.ToSlash(filepath.Clean(path))
				if seen[key] {
					converted = true
					continue
				}
				seen[key] = true
				next = append(next, path)
			}
			if converted {
				entry["scanDirs"] = next
				changed = true
			}
		}
	}
	return changed
}

func sameConfigPath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b) ||
		filepath.ToSlash(filepath.Clean(a)) == filepath.ToSlash(filepath.Clean(b))
}

func renameKey(payload map[string]any, oldKey string, newKey string) bool {
	value, ok := payload[oldKey]
	if !ok {
		return false
	}
	if existing, exists := payload[newKey]; !exists || shouldPromoteLegacyValue(existing, value) {
		payload[newKey] = value
	}
	delete(payload, oldKey)
	return true
}

func shouldPromoteLegacyValue(current any, legacy any) bool {
	return isEmptyJSONValue(current) && !isEmptyJSONValue(legacy)
}

func isEmptyJSONValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	default:
		return false
	}
}

func writeFileAtomically(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() {
		_ = os.Remove(tempPath)
	}()

	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempPath, perm); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
