package repository

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	portrepo "github.com/shinerio/skillflow/core/mcpcatalog/app/port/repository"
	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
)

const (
	mcpDirName         = "mcp"
	serversFileName    = "servers.json"
	localStateFileName = "mcp_local.json"
)

type persistedServersFile struct {
	Servers []*domain.MCPServer `json:"servers"`
}

type FilesystemRepository struct {
	dataDir string
}

func NewFilesystemRepository(dataDir string) *FilesystemRepository {
	return &FilesystemRepository{dataDir: dataDir}
}

func (r *FilesystemRepository) serversPath() string {
	return filepath.Join(r.dataDir, mcpDirName, serversFileName)
}

func (r *FilesystemRepository) localPath() string {
	return filepath.Join(r.dataDir, mcpDirName, localStateFileName)
}

func (r *FilesystemRepository) ListServers() ([]*domain.MCPServer, error) {
	path := r.serversPath()
	var result []*domain.MCPServer
	err := configfile.WithPathLock(path, func() error {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			result = []*domain.MCPServer{}
			return nil
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		if len(strings.TrimSpace(string(data))) == 0 {
			result = []*domain.MCPServer{}
			return nil
		}
		var doc persistedServersFile
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		result = make([]*domain.MCPServer, 0, len(doc.Servers))
		for _, srv := range doc.Servers {
			if srv == nil {
				continue
			}
			cp := srv.Clone()
			// Ensure secret keys never leak from persisted plain maps even if hand-edited.
			_ = cp.NormalizeAndValidate()
			result = append(result, cp)
		}
		sort.Slice(result, func(i, j int) bool {
			return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
		})
		return nil
	})
	return result, err
}

func (r *FilesystemRepository) SaveServers(servers []*domain.MCPServer) error {
	path := r.serversPath()
	return configfile.WithPathLock(path, func() error {
		cleaned := make([]*domain.MCPServer, 0, len(servers))
		for _, srv := range servers {
			if srv == nil {
				continue
			}
			cp := srv.Clone()
			if err := cp.NormalizeAndValidate(); err != nil {
				return err
			}
			cleaned = append(cleaned, cp)
		}
		sort.Slice(cleaned, func(i, j int) bool {
			return strings.ToLower(cleaned[i].Name) < strings.ToLower(cleaned[j].Name)
		})
		doc := persistedServersFile{Servers: cleaned}
		out, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal %s: %w", path, err)
		}
		return configfile.WriteAtomicWithBackup(path, append(out, '\n'), "", "", 0o644)
	})
}

func (r *FilesystemRepository) LoadLocalData() (*portrepo.LocalData, error) {
	path := r.localPath()
	var out *portrepo.LocalData
	err := configfile.WithPathLock(path, func() error {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			out = portrepo.NewLocalData()
			return nil
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		if len(strings.TrimSpace(string(data))) == 0 {
			out = portrepo.NewLocalData()
			return nil
		}
		var parsed portrepo.LocalData
		if err := json.Unmarshal(data, &parsed); err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		normalizeLocalData(&parsed)
		out = &parsed
		return nil
	})
	return out, err
}

func (r *FilesystemRepository) SaveLocalData(data *portrepo.LocalData) error {
	path := r.localPath()
	return configfile.WithPathLock(path, func() error {
		if data == nil {
			data = portrepo.NewLocalData()
		}
		cp := *data
		normalizeLocalData(&cp)
		out, err := json.MarshalIndent(cp, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal %s: %w", path, err)
		}
		return configfile.WriteAtomicWithBackup(path, append(out, '\n'), "", "", 0o600)
	})
}

func normalizeLocalData(d *portrepo.LocalData) {
	if d.Secrets == nil {
		d.Secrets = map[string]domain.ServerSecrets{}
	}
	for name, sec := range d.Secrets {
		if sec.IsEmpty() {
			delete(d.Secrets, name)
		}
	}
	if d.PushConfigs == nil {
		d.PushConfigs = map[string]domain.AgentPushConfig{}
	}
	for agent, cfg := range d.PushConfigs {
		cfg.Mode = domain.NormalizePushMode(string(cfg.Mode))
		d.PushConfigs[agent] = cfg
	}
	if d.PushState == nil {
		d.PushState = map[string]domain.AgentPushState{}
	}
	for agent, st := range d.PushState {
		st.ManagedServers = uniqueSortedStrings(st.ManagedServers)
		d.PushState[agent] = st
	}
}

func uniqueSortedStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}
