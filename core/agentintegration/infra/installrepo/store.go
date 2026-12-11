// Package installrepo persists the device-local skill install registry.
// The file name must keep the *local.json suffix so the backup path filter
// excludes it from cloud backup and git sync.
package installrepo

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/shinerio/skillflow/core/agentintegration/domain"
)

const FileName = "agent_installs_local.json"

type FilesystemStore struct {
	path string
}

func NewFilesystemStore(dataDir string) *FilesystemStore {
	return &FilesystemStore{path: filepath.Join(dataDir, FileName)}
}

func (s *FilesystemStore) Path() string { return s.path }

func (s *FilesystemStore) Load() (domain.InstallRegistry, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.InstallRegistry{Installs: map[string]map[string]domain.SkillInstall{}}, nil
		}
		return domain.InstallRegistry{}, err
	}
	var registry domain.InstallRegistry
	if err := json.Unmarshal(data, &registry); err != nil {
		return domain.InstallRegistry{}, err
	}
	if registry.Installs == nil {
		registry.Installs = map[string]map[string]domain.SkillInstall{}
	}
	return registry, nil
}

func (s *FilesystemStore) Save(registry domain.InstallRegistry) error {
	if registry.Installs == nil {
		registry.Installs = map[string]map[string]domain.SkillInstall{}
	}
	data, err := json.MarshalIndent(registry, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(s.path), FileName+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempPath, 0o644); err != nil {
		return err
	}
	return os.Rename(tempPath, s.path)
}