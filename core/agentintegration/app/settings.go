package app

import (
	"github.com/shinerio/skillflow/core/agentintegration/domain"
)

const (
	DefaultRepoScanMaxDepth = 5
	MinRepoScanMaxDepth     = 1
	MaxRepoScanMaxDepth     = 20
)

type SharedAgentSettings struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type SharedSettings struct {
	RepoScanMaxDepth int                   `json:"repoScanMaxDepth"`
	Agents           []SharedAgentSettings `json:"agents"`
}

type LocalAgentSettings struct {
	Name          string   `json:"name"`
	ScanDirs      []string `json:"scanDirs"`
	PushDir       string   `json:"pushDir"`
	MemoryPath    string   `json:"memoryPath"`
	RulesDir      string   `json:"rulesDir"`
	AgentsDir       string   `json:"agentsDir"`
	MCPConfigPath   string   `json:"mcpConfigPath"`
	HooksConfigPath string   `json:"hooksConfigPath"`
	Custom          bool     `json:"custom"`
	Enabled       bool     `json:"enabled"`
}

type LocalSettings struct {
	Agents []LocalAgentSettings `json:"agents"`
}

type Settings struct {
	Shared SharedSettings
	Local  LocalSettings
}

func DefaultProfiles() []domain.AgentProfile {
	names := domain.BuiltinAgentNames()
	profiles := make([]domain.AgentProfile, 0, len(names))
	for _, name := range names {
		profiles = append(profiles, domain.DefaultProfile(name))
	}
	return profiles
}

func DefaultSharedSettings() SharedSettings {
	profiles := DefaultProfiles()
	agents := make([]SharedAgentSettings, 0, len(profiles))
	for _, profile := range profiles {
		agents = append(agents, SharedAgentSettings{
			Name:    profile.Name,
			Enabled: profile.Enabled,
		})
	}
	return SharedSettings{
		RepoScanMaxDepth: DefaultRepoScanMaxDepth,
		Agents:           agents,
	}
}

func DefaultLocalSettings() LocalSettings {
	profiles := DefaultProfiles()
	agents := make([]LocalAgentSettings, 0, len(profiles))
	for _, profile := range profiles {
		agents = append(agents, LocalAgentSettings{
			Name:          profile.Name,
			ScanDirs:      append([]string(nil), profile.ScanDirs...),
			PushDir:       profile.PushDir,
			MemoryPath:    profile.MemoryPath,
			RulesDir:      profile.RulesDir,
			AgentsDir:       profile.AgentsDir,
			MCPConfigPath:   profile.MCPConfigPath,
			HooksConfigPath: profile.HooksConfigPath,
		})
	}
	return LocalSettings{
		Agents: agents,
	}
}

func DefaultSettings() Settings {
	return Settings{
		Shared: DefaultSharedSettings(),
		Local:  DefaultLocalSettings(),
	}
}

func NormalizeRepoScanMaxDepth(depth int) int {
	if depth < MinRepoScanMaxDepth {
		return DefaultRepoScanMaxDepth
	}
	if depth > MaxRepoScanMaxDepth {
		return MaxRepoScanMaxDepth
	}
	return depth
}
