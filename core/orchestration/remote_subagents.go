package orchestration

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/shinerio/skillflow/core/platform/hostfs"
	remotehostapp "github.com/shinerio/skillflow/core/remotehost/app"
	remotehostdomain "github.com/shinerio/skillflow/core/remotehost/domain"
	"github.com/shinerio/skillflow/core/shared/targetkey"
	subagentapp "github.com/shinerio/skillflow/core/subagentcatalog/app"
	subagentdomain "github.com/shinerio/skillflow/core/subagentcatalog/domain"
)

type RemoteSubagentTarget struct {
	AgentName   string `json:"agentName"`
	DisplayName string `json:"displayName,omitempty"`
	AgentKind   string `json:"agentKind,omitempty"`
	HostID      string `json:"hostId,omitempty"`
	HostName    string `json:"hostName,omitempty"`
	IsLocal     bool   `json:"isLocal"`
	HostState   string `json:"hostState,omitempty"`
	Dir         string `json:"dir"`
	DirExists   bool   `json:"dirExists"`
}

type RemoteSubagentOps struct {
	hosts *remotehostapp.Service
}

func NewRemoteSubagentOps(hosts *remotehostapp.Service) *RemoteSubagentOps {
	return &RemoteSubagentOps{hosts: hosts}
}

func (r *RemoteSubagentOps) ListInstallTargets() []RemoteSubagentTarget {
	if r == nil || r.hosts == nil {
		return nil
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return nil
	}
	var out []RemoteSubagentTarget
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		state := string(r.hosts.RuntimeState(h.ID))
		for _, ag := range h.Agents {
			if !ag.Enabled || strings.TrimSpace(ag.AgentsDir) == "" {
				continue
			}
			out = append(out, RemoteSubagentTarget{
				AgentName:   targetkey.Remote(h.ID, ag.Name).Key(),
				DisplayName: ag.Name,
				AgentKind:   ag.Kind,
				HostID:      h.ID,
				HostName:    h.Name,
				IsLocal:     false,
				HostState:   state,
				Dir:         ag.AgentsDir,
				DirExists:   state == string(remotehostdomain.StateConnected),
			})
		}
	}
	return out
}

func (r *RemoteSubagentOps) InstallSubagents(ctx context.Context, svc *subagentapp.Service, names []string, targetKeys []string) (int, error) {
	if r == nil || r.hosts == nil || len(names) == 0 || len(targetKeys) == 0 {
		return 0, nil
	}
	cards := make([]struct {
		name string
		data []byte
	}, 0, len(names))
	for _, name := range names {
		item, err := svc.GetSubagent(name)
		if err != nil {
			return 0, err
		}
		data, err := os.ReadFile(item.FilePath)
		if err != nil {
			return 0, err
		}
		cards = append(cards, struct {
			name string
			data []byte
		}{name: item.Name, data: data})
	}

	byHost := map[string][]string{}
	for _, tk := range targetKeys {
		ref := targetkey.Parse(tk)
		if ref.IsLocal() {
			continue
		}
		byHost[ref.HostID] = append(byHost[ref.HostID], ref.AgentName)
	}

	total := 0
	for hostID, agentNames := range byHost {
		rfs, host, err := r.hosts.OpenHostFS(ctx, hostID)
		if err != nil {
			return total, err
		}
		agentByName := map[string]remotehostdomain.RemoteAgentProfile{}
		for _, ag := range host.Agents {
			agentByName[ag.Name] = ag
		}
		installedByAgent := map[string][]string{}
		for _, agName := range agentNames {
			ag, ok := agentByName[agName]
			if !ok || strings.TrimSpace(ag.AgentsDir) == "" {
				continue
			}
			remoteDir := rfs.ExpandPath(ag.AgentsDir)
			for _, card := range cards {
				dst := rfs.Join(remoteDir, subagentdomain.InstallFileName(card.name))
				if err := rfs.WriteFileAtomic(ctx, dst, card.data, 0644); err != nil {
					return total, fmt.Errorf("write remote subagent %s to %s:%s: %w", card.name, host.Name, agName, err)
				}
				installedByAgent[agName] = append(installedByAgent[agName], card.name)
				total++
			}
		}
		if len(installedByAgent) > 0 {
			_, _ = r.hosts.UpdateManagedState(ctx, hostID, func(st *remotehostdomain.RemoteManagedState) error {
				for agName, slugs := range installedByAgent {
					st.SubagentInstalls[agName] = mergeUniqueStrings(st.SubagentInstalls[agName], slugs)
				}
				return nil
			})
		}
	}
	return total, nil
}

func (r *RemoteSubagentOps) UninstallSubagents(ctx context.Context, names []string, targetKeys []string) error {
	if r == nil || r.hosts == nil || len(names) == 0 || len(targetKeys) == 0 {
		return nil
	}
	byHost := map[string][]string{}
	for _, tk := range targetKeys {
		ref := targetkey.Parse(tk)
		if ref.IsLocal() {
			continue
		}
		byHost[ref.HostID] = append(byHost[ref.HostID], ref.AgentName)
	}
	removeSet := map[string]struct{}{}
	for _, n := range names {
		removeSet[n] = struct{}{}
	}
	for hostID, agentNames := range byHost {
		rfs, host, err := r.hosts.OpenHostFS(ctx, hostID)
		if err != nil {
			return err
		}
		agentByName := map[string]remotehostdomain.RemoteAgentProfile{}
		for _, ag := range host.Agents {
			agentByName[ag.Name] = ag
		}
		for _, agName := range agentNames {
			ag, ok := agentByName[agName]
			if !ok || strings.TrimSpace(ag.AgentsDir) == "" {
				continue
			}
			remoteDir := rfs.ExpandPath(ag.AgentsDir)
			for _, slug := range names {
				fp := rfs.Join(remoteDir, subagentdomain.InstallFileName(slug))
				if err := rfs.Remove(ctx, fp); err != nil && !hostfs.IsNotExist(err) {
					return err
				}
			}
		}
		_, _ = r.hosts.UpdateManagedState(ctx, hostID, func(st *remotehostdomain.RemoteManagedState) error {
			for _, agName := range agentNames {
				cur := st.SubagentInstalls[agName]
				next := make([]string, 0, len(cur))
				for _, slug := range cur {
					if _, rm := removeSet[slug]; !rm {
						next = append(next, slug)
					}
				}
				if len(next) == 0 {
					delete(st.SubagentInstalls, agName)
				} else {
					st.SubagentInstalls[agName] = next
				}
			}
			return nil
		})
	}
	return nil
}

func (r *RemoteSubagentOps) CollectInstallStatus(into map[string][]string) {
	if r == nil || r.hosts == nil || into == nil {
		return
	}
	hosts, err := r.hosts.ListVisibleRawHosts()
	if err != nil {
		return
	}
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		cached, _ := r.hosts.CachedManagedState(h.ID)
		if cached == nil {
			continue
		}
		for agName, slugs := range cached.SubagentInstalls {
			tkey := targetkey.Remote(h.ID, agName).Key()
			for _, slug := range slugs {
				into[slug] = mergeUniqueStrings(into[slug], []string{tkey})
			}
		}
	}
}

func (r *RemoteSubagentOps) GetAgentPreview(ctx context.Context, svc *subagentapp.Service, targetKey string) (*subagentapp.AgentSubagentsPreview, error) {
	ref := targetkey.Parse(targetKey)
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return nil, err
	}
	var ag *remotehostdomain.RemoteAgentProfile
	for i := range host.Agents {
		if strings.EqualFold(host.Agents[i].Name, ref.AgentName) {
			cp := host.Agents[i]
			ag = &cp
			break
		}
	}
	if ag == nil {
		return nil, fmt.Errorf("agent %s not found on host %s", ref.AgentName, host.Name)
	}
	preview := &subagentapp.AgentSubagentsPreview{
		AgentName: ref.Key(),
		AgentsDir: ag.AgentsDir,
		Subagents: []subagentapp.AgentSubagentEntry{},
	}
	if strings.TrimSpace(ag.AgentsDir) == "" {
		return preview, nil
	}
	remoteDir := rfs.ExpandPath(ag.AgentsDir)
	preview.AgentsDir = remoteDir
	entries, err := rfs.ReadDir(ctx, remoteDir)
	if err != nil {
		if hostfs.IsNotExist(err) {
			return preview, nil
		}
		return nil, err
	}
	preview.DirExists = true

	inLibrary := map[string]struct{}{}
	if items, listErr := svc.ListSubagents(); listErr == nil {
		for _, item := range items {
			inLibrary[item.Name] = struct{}{}
		}
	}

	var list []subagentapp.AgentSubagentEntry
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		items, readErr := rfs.ReadDir(ctx, dir)
		if readErr != nil {
			return
		}
		for _, item := range items {
			if strings.HasPrefix(item.Name, ".") {
				continue
			}
			full := rfs.Join(dir, item.Name)
			if item.IsDir {
				if depth < subagentapp.DefaultImportScanDepth {
					walk(full, depth+1)
				}
				continue
			}
			if !strings.EqualFold(path.Ext(item.Name), ".md") || strings.EqualFold(item.Name, "skill.md") {
				continue
			}
			data, fErr := rfs.ReadFile(ctx, full)
			if fErr != nil {
				continue
			}
			content := string(data)
			slug := subagentdomain.SlugFromFileBase(item.Name)
			entry := subagentapp.AgentSubagentEntry{
				Name:     slug,
				FilePath: full,
				Content:  content,
			}
			if fm, ok := subagentdomain.ParseFrontmatter(content); ok {
				entry.DisplayName = strings.TrimSpace(fm.Name)
				entry.Description = strings.TrimSpace(fm.Description)
				entry.Emoji = strings.TrimSpace(fm.Emoji)
				entry.Vibe = strings.TrimSpace(fm.Vibe)
			}
			if _, ok := inLibrary[slug]; ok {
				entry.InLibrary = true
			}
			if _, err := subagentdomain.NormalizeSubagentName(slug); err == nil && subagentdomain.IsAgentMarkdown(content) {
				entry.Importable = true
			}
			list = append(list, entry)
		}
	}
	_ = entries
	walk(remoteDir, 1)
	sort.Slice(list, func(i, j int) bool {
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
	preview.Subagents = list
	return preview, nil
}

func (r *RemoteSubagentOps) RemoveAgentSubagent(ctx context.Context, targetKey, remoteFilePath string) error {
	ref := targetkey.Parse(targetKey)
	rfs, host, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return err
	}
	var agentsDir string
	canonAgentName := ref.AgentName
	for _, ag := range host.Agents {
		if strings.EqualFold(ag.Name, ref.AgentName) {
			agentsDir = rfs.ExpandPath(ag.AgentsDir)
			canonAgentName = ag.Name
			break
		}
	}
	if agentsDir == "" {
		return fmt.Errorf("agent %s has no agentsDir on host %s", ref.AgentName, host.Name)
	}
	cleanFile := rfs.ExpandPath(remoteFilePath)
	prefix := strings.TrimSuffix(agentsDir, "/") + "/"
	if !strings.HasPrefix(cleanFile, prefix) {
		return fmt.Errorf("file %q is outside remote agentsDir %q", remoteFilePath, agentsDir)
	}
	if err := rfs.Remove(ctx, cleanFile); err != nil && !hostfs.IsNotExist(err) {
		return err
	}
	slug := subagentdomain.SlugFromFileBase(rfs.Base(cleanFile))
	_, _ = r.hosts.UpdateManagedState(ctx, ref.HostID, func(st *remotehostdomain.RemoteManagedState) error {
		cur := st.SubagentInstalls[canonAgentName]
		next := make([]string, 0, len(cur))
		for _, s := range cur {
			if s != slug {
				next = append(next, s)
			}
		}
		if len(next) == 0 {
			delete(st.SubagentInstalls, canonAgentName)
		} else {
			st.SubagentInstalls[canonAgentName] = next
		}
		return nil
	})
	return nil
}

func (r *RemoteSubagentOps) ImportAgentSubagent(ctx context.Context, svc *subagentapp.Service, targetKey, remoteFilePath string) (string, error) {
	ref := targetkey.Parse(targetKey)
	rfs, _, err := r.hosts.OpenHostFS(ctx, ref.HostID)
	if err != nil {
		return "", err
	}
	cleanFile := rfs.ExpandPath(remoteFilePath)
	data, err := rfs.ReadFile(ctx, cleanFile)
	if err != nil {
		return "", err
	}
	tmpDir, err := os.MkdirTemp("", "sf-remote-subagent-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)

	localFile := filepath.Join(tmpDir, rfs.Base(cleanFile))
	if err := os.WriteFile(localFile, data, 0644); err != nil {
		return "", err
	}
	return svc.ImportAgentSubagent(tmpDir, localFile, ref.Key())
}

func mergeUniqueStrings(base, extra []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(base)+len(extra))
	for _, s := range base {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	for _, s := range extra {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
