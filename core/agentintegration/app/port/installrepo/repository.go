package installrepo

import "github.com/shinerio/skillflow/core/agentintegration/domain"

// Repository persists the device-local install registry.
type Repository interface {
	Load() (domain.InstallRegistry, error)
	Save(domain.InstallRegistry) error
}