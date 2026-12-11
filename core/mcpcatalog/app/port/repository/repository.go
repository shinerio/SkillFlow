package repository

import "github.com/shinerio/skillflow/core/mcpcatalog/domain"

type LocalData struct {
	Secrets     map[string]domain.ServerSecrets   `json:"secrets,omitempty"`
	PushConfigs map[string]domain.AgentPushConfig `json:"pushConfigs,omitempty"`
	PushState   map[string]domain.AgentPushState  `json:"pushState,omitempty"`
}

func NewLocalData() *LocalData {
	return &LocalData{
		Secrets:     map[string]domain.ServerSecrets{},
		PushConfigs: map[string]domain.AgentPushConfig{},
		PushState:   map[string]domain.AgentPushState{},
	}
}

type ServerRepository interface {
	ListServers() ([]*domain.MCPServer, error)
	SaveServers(servers []*domain.MCPServer) error
	LoadLocalData() (*LocalData, error)
	SaveLocalData(data *LocalData) error
}
