package probe

import (
	"context"
	"strings"

	"github.com/shinerio/skillflow/core/platform/hostfs"
	"github.com/shinerio/skillflow/core/remotehost/domain"
)

// ProbeAgents inspects the remote host over rfs for all built-in agents and
// reports which ones appear to exist on disk.
func ProbeAgents(ctx context.Context, rfs hostfs.FS, configured []domain.RemoteAgentProfile) []domain.DiscoveredRemoteAgent {
	configuredKinds := map[string]bool{}
	for _, a := range configured {
		configuredKinds[strings.ToLower(strings.TrimSpace(a.Kind))] = true
		configuredKinds[strings.ToLower(strings.TrimSpace(a.Name))] = true
	}

	kinds := domain.BuiltinAgentKinds()
	out := make([]domain.DiscoveredRemoteAgent, 0, len(kinds))
	for _, kind := range kinds {
		def := domain.DefaultRemoteAgentProfile(kind, rfs.RemoteOS(), rfs.HomeDir())
		exists := probeAnyExists(ctx, rfs, []string{
			def.PushDir,
			def.MemoryPath,
			rfs.Dir(def.MemoryPath),
			def.AgentsDir,
			def.MCPConfigPath,
			def.HooksConfigPath,
		})
		out = append(out, domain.DiscoveredRemoteAgent{
			Kind:              def.Kind,
			Name:              def.Name,
			ScanDirs:          def.ScanDirs,
			PushDir:           def.PushDir,
			MemoryPath:        def.MemoryPath,
			RulesDir:          def.RulesDir,
			AgentsDir:         def.AgentsDir,
			MCPConfigPath:     def.MCPConfigPath,
			HooksConfigPath:   def.HooksConfigPath,
			ExistsOnHost:      exists,
			AlreadyConfigured: configuredKinds[strings.ToLower(kind)],
		})
	}
	return out
}

func probeAnyExists(ctx context.Context, rfs hostfs.FS, paths []string) bool {
	home := rfs.ExpandPath("~")
	seen := map[string]struct{}{}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		expanded := rfs.ExpandPath(p)
		// Avoid treating $HOME itself (parent of ~/.claude.json) as proof of agent existence.
		if expanded == "" || expanded == home || expanded == "/" || expanded == "." {
			continue
		}
		if _, dup := seen[expanded]; dup {
			continue
		}
		seen[expanded] = struct{}{}
		if _, err := rfs.Stat(ctx, expanded); err == nil {
			return true
		}
	}
	return false
}
