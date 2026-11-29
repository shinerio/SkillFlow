package repository

import "github.com/shinerio/skillflow/core/subagentcatalog/domain"

// SubagentRepository persists subagent cards on the local filesystem.
type SubagentRepository interface {
	ListCategories() ([]string, error)
	ListAll() ([]*domain.Subagent, error)
	Get(name string) (*domain.Subagent, error)
	Create(name, category, content, source, sourceURL string) (*domain.Subagent, error)
	// Update overwrites an existing subagent's content and metadata in place.
	// If the subagent does not exist it is created. Category may change when
	// the source repository reorganizes; the old directory is removed when the
	// category differs. CreatedAt is preserved, UpdatedAt is refreshed.
	Update(name, category, content, source, sourceURL string) (*domain.Subagent, error)
	Delete(name string) error
	// DeleteBySource removes every subagent whose Source matches the given
	// provenance identifier (case-insensitive). Cards with an empty Source are
	// never removed. Returns the number of deleted cards.
	DeleteBySource(source string) (int, error)
}
