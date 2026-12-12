package adapters

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/shinerio/skillflow/core/mcpcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
	"github.com/shinerio/skillflow/core/platform/json5util"
)

type jsonDialect string

const (
	dialectClaude      jsonDialect = "claude-code"
	dialectAntigravity jsonDialect = "antigravity"
	dialectCopilot     jsonDialect = "copilot"
	dialectOpenCode    jsonDialect = "opencode"
	dialectOpenClaw    jsonDialect = "openclaw"
	dialectPi          jsonDialect = "pi"
	dialectStandard    jsonDialect = "standard"
)

type JSONConfigAdapter struct {
	dialect    jsonDialect
	allowJSON5 bool
	mapPath    []string
}

func NewClaudeAdapter() *JSONConfigAdapter {
	return &JSONConfigAdapter{dialect: dialectClaude, mapPath: []string{"mcpServers"}}
}

func NewAntigravityAdapter() *JSONConfigAdapter {
	return &JSONConfigAdapter{dialect: dialectAntigravity, mapPath: []string{"mcpServers"}}
}

func NewCopilotAdapter() *JSONConfigAdapter {
	return &JSONConfigAdapter{dialect: dialectCopilot, mapPath: []string{"mcpServers"}}
}

func NewOpenCodeAdapter() *JSONConfigAdapter {
	return &JSONConfigAdapter{dialect: dialectOpenCode, mapPath: []string{"mcp"}}
}

func NewOpenClawAdapter() *JSONConfigAdapter {
	return &JSONConfigAdapter{dialect: dialectOpenClaw, allowJSON5: true, mapPath: []string{"mcp", "servers"}}
}

// NewPiAdapter targets pi's ~/.pi/agent/mcp.json. The mcpServers map and
// server-entry shape match the Claude dialect; pi rejects the legacy SSE
// transport, so SSE entries carry a warning.
func NewPiAdapter() *JSONConfigAdapter {
	return &JSONConfigAdapter{dialect: dialectPi, mapPath: []string{"mcpServers"}}
}

func NewStandardJSONAdapter() *JSONConfigAdapter {
	return &JSONConfigAdapter{dialect: dialectStandard, mapPath: []string{"mcpServers"}}
}

func (a *JSONConfigAdapter) ReadServers(configPath string) ([]domain.ObservedAgentServer, error) {
	if strings.TrimSpace(configPath) == "" {
		return nil, nil
	}
	var out []domain.ObservedAgentServer
	err := configfile.WithPathLock(configPath, func() error {
		root, exists, err := a.readRoot(configPath)
		if err != nil {
			return err
		}
		if !exists {
			return nil
		}
		serversMap := a.locateServersMap(root)
		if len(serversMap) == 0 {
			return nil
		}
		names := make([]string, 0, len(serversMap))
		for k := range serversMap {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, name := range names {
			rawObj, ok := serversMap[name].(map[string]any)
			if !ok {
				continue
			}
			obs, err := domain.DecodeRawServerObject(name, rawObj)
			if err != nil {
				continue
			}
			out = append(out, obs)
		}
		return nil
	})
	return out, err
}

func (a *JSONConfigAdapter) ApplyServers(req gateway.ApplyRequest) (*gateway.ApplyResult, error) {
	if strings.TrimSpace(req.ConfigPath) == "" {
		return nil, fmt.Errorf("agent %s has no MCP config path configured", req.AgentName)
	}
	var res *gateway.ApplyResult
	err := configfile.WithPathLock(req.ConfigPath, func() error {
		root, _, err := a.readRoot(req.ConfigPath)
		if err != nil {
			return err
		}
		serversMap := a.ensureServersMap(root)
		existingNames := make(map[string]bool, len(serversMap))
		for k, v := range serversMap {
			if _, ok := v.(map[string]any); ok {
				existingNames[k] = true
			}
		}

		plan := buildReconcilePlan(existingNames, req)
		var warnings []string

		for _, delName := range plan.ToDelete {
			delete(serversMap, delName)
		}
		for _, srv := range plan.ToWrite {
			existingObj, _ := serversMap[srv.Name].(map[string]any)
			encoded, warn := a.encodeEntry(srv, existingObj)
			if warn != "" {
				warnings = append(warnings, warn)
			}
			serversMap[srv.Name] = encoded
		}

		res = &gateway.ApplyResult{
			ManagedServers: plan.NextManaged,
			Conflicts:      plan.Conflicts,
			Warnings:       warnings,
		}
		if req.DryRun || !plan.HasFileChanges {
			return nil
		}
		return a.writeRoot(req.ConfigPath, req.BackupDir, req.AgentName, root)
	})
	return res, err
}

func (a *JSONConfigAdapter) RemoveServer(configPath, backupDir, agentName, serverName string) (bool, error) {
	if strings.TrimSpace(configPath) == "" {
		return false, fmt.Errorf("agent %s has no MCP config path configured", agentName)
	}
	removed := false
	err := configfile.WithPathLock(configPath, func() error {
		root, exists, err := a.readRoot(configPath)
		if err != nil || !exists {
			return err
		}
		serversMap := a.locateServersMap(root)
		if len(serversMap) == 0 {
			return nil
		}
		if _, ok := serversMap[serverName]; !ok {
			return nil
		}
		delete(serversMap, serverName)
		removed = true
		return a.writeRoot(configPath, backupDir, agentName, root)
	})
	return removed, err
}

func (a *JSONConfigAdapter) readRoot(configPath string) (map[string]any, bool, error) {
	data, err := os.ReadFile(configPath)
	if os.IsNotExist(err) {
		return map[string]any{}, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", configPath, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return map[string]any{}, true, nil
	}
	payload := data
	if a.allowJSON5 {
		normalized, normErr := json5util.NormalizeToJSON(data)
		if normErr != nil {
			return nil, true, fmt.Errorf("parse %s: %w", configPath, normErr)
		}
		payload = normalized
	}
	root := map[string]any{}
	if err := json.Unmarshal(payload, &root); err != nil {
		return nil, true, fmt.Errorf("parse %s (refusing to overwrite malformed config): %w", configPath, err)
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, true, nil
}

func (a *JSONConfigAdapter) writeRoot(configPath, backupDir, agentName string, root map[string]any) error {
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", configPath, err)
	}
	return configfile.WriteAtomicWithBackup(configPath, append(out, '\n'), backupDir, agentName, 0o600)
}

func (a *JSONConfigAdapter) locateServersMap(root map[string]any) map[string]any {
	cur := root
	for i, seg := range a.mapPath {
		next, ok := cur[seg].(map[string]any)
		if !ok {
			// OpenClaw fallback: also read top-level mcpServers if mcp.servers is absent.
			if a.dialect == dialectOpenClaw && i == 0 {
				if alt, altOK := root["mcpServers"].(map[string]any); altOK {
					return alt
				}
			}
			return nil
		}
		cur = next
	}
	return cur
}

func (a *JSONConfigAdapter) ensureServersMap(root map[string]any) map[string]any {
	cur := root
	for _, seg := range a.mapPath {
		next, ok := cur[seg].(map[string]any)
		if !ok || next == nil {
			next = map[string]any{}
			cur[seg] = next
		}
		cur = next
	}
	return cur
}

func (a *JSONConfigAdapter) encodeEntry(srv domain.ResolvedMCPServer, existing map[string]any) (map[string]any, string) {
	switch a.dialect {
	case dialectOpenCode:
		if srv.Transport == domain.TransportStdio {
			cmd := make([]string, 0, 1+len(srv.Args))
			cmd = append(cmd, srv.Command)
			cmd = append(cmd, srv.Args...)
			entry := map[string]any{
				"type":    "local",
				"enabled": true,
				"command": cmd,
			}
			if len(srv.Env) > 0 {
				entry["environment"] = srv.Env
			}
			return entry, ""
		}
		entry := map[string]any{
			"type":    "remote",
			"enabled": true,
			"url":     srv.URL,
		}
		if len(srv.Headers) > 0 {
			entry["headers"] = srv.Headers
		}
		return entry, ""

	case dialectAntigravity:
		if srv.Transport == domain.TransportStdio {
			entry := map[string]any{
				"command": srv.Command,
			}
			if len(srv.Args) > 0 {
				entry["args"] = srv.Args
			}
			if len(srv.Env) > 0 {
				entry["env"] = srv.Env
			}
			return entry, ""
		}
		entry := map[string]any{
			"url": srv.URL,
		}
		if len(srv.Headers) > 0 {
			entry["headers"] = srv.Headers
		}
		var warn string
		if srv.Transport == domain.TransportSSE {
			warn = fmt.Sprintf("server %q uses legacy SSE transport; Antigravity only natively supports Streamable HTTP", srv.Name)
		}
		return entry, warn

	case dialectCopilot:
		var tools any = []string{"*"}
		if existing != nil {
			if prevTools, ok := existing["tools"]; ok && prevTools != nil {
				tools = prevTools
			}
		}
		if srv.Transport == domain.TransportStdio {
			entry := map[string]any{
				"type":    "stdio",
				"command": srv.Command,
				"tools":   tools,
			}
			if len(srv.Args) > 0 {
				entry["args"] = srv.Args
			}
			if len(srv.Env) > 0 {
				entry["env"] = srv.Env
			}
			return entry, ""
		}
		entry := map[string]any{
			"type":  string(srv.Transport),
			"url":   srv.URL,
			"tools": tools,
		}
		if len(srv.Headers) > 0 {
			entry["headers"] = srv.Headers
		}
		return entry, ""

	case dialectOpenClaw:
		if srv.Transport == domain.TransportStdio {
			entry := map[string]any{
				"transport": "stdio",
				"command":   srv.Command,
			}
			if len(srv.Args) > 0 {
				entry["args"] = srv.Args
			}
			if len(srv.Env) > 0 {
				entry["env"] = srv.Env
			}
			return entry, ""
		}
		entry := map[string]any{
			"transport": string(srv.Transport),
			"url":       srv.URL,
		}
		if len(srv.Headers) > 0 {
			entry["headers"] = srv.Headers
		}
		return entry, ""

	case dialectClaude, dialectPi:
		if srv.Transport == domain.TransportStdio {
			entry := map[string]any{
				"type":    "stdio",
				"command": srv.Command,
			}
			if len(srv.Args) > 0 {
				entry["args"] = srv.Args
			}
			if len(srv.Env) > 0 {
				entry["env"] = srv.Env
			}
			return entry, ""
		}
		entry := map[string]any{
			"type": string(srv.Transport),
			"url":  srv.URL,
		}
		if len(srv.Headers) > 0 {
			entry["headers"] = srv.Headers
		}
		var warn string
		if a.dialect == dialectPi && srv.Transport == domain.TransportSSE {
			warn = fmt.Sprintf("server %q uses legacy SSE transport; pi only supports stdio and Streamable HTTP", srv.Name)
		}
		return entry, warn

	default: // dialectStandard (Cursor, Windsurf, Claude Desktop, generic mcpServers JSON)
		if srv.Transport == domain.TransportStdio {
			entry := map[string]any{
				"command": srv.Command,
			}
			if len(srv.Args) > 0 {
				entry["args"] = srv.Args
			}
			if len(srv.Env) > 0 {
				entry["env"] = srv.Env
			}
			return entry, ""
		}
		entry := map[string]any{
			"type": string(srv.Transport),
			"url":  srv.URL,
		}
		if len(srv.Headers) > 0 {
			entry["headers"] = srv.Headers
		}
		return entry, ""
	}
}
