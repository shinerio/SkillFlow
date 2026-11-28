package repository

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/shinerio/skillflow/core/subagentcatalog/domain"
)

type FilesystemStorage struct {
	root string
}

type subagentMeta struct {
	Name        string    `json:"name"`
	DisplayName string    `json:"displayName,omitempty"`
	Description string    `json:"description,omitempty"`
	Color       string    `json:"color,omitempty"`
	Emoji       string    `json:"emoji,omitempty"`
	Vibe        string    `json:"vibe,omitempty"`
	Source      string    `json:"source,omitempty"`
	SourceURL   string    `json:"sourceURL,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func NewFilesystemStorage(root string) *FilesystemStorage {
	return &FilesystemStorage{root: filepath.Clean(root)}
}

func (s *FilesystemStorage) ListCategories() ([]string, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	categories := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		categoryPath := filepath.Join(s.root, entry.Name())
		if fileExists(filepath.Join(categoryPath, domain.FileName)) {
			continue
		}
		if !hasSubagentEntry(categoryPath) {
			continue
		}
		categories = append(categories, entry.Name())
	}
	sort.Strings(categories)
	return categories, nil
}

func (s *FilesystemStorage) ListAll() ([]*domain.Subagent, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	items := make([]*domain.Subagent, 0)
	for _, categoryEntry := range entries {
		if !categoryEntry.IsDir() || strings.HasPrefix(categoryEntry.Name(), ".") {
			continue
		}
		categoryName := categoryEntry.Name()
		categoryPath := filepath.Join(s.root, categoryName)
		if fileExists(filepath.Join(categoryPath, domain.FileName)) {
			continue
		}
		subagentEntries, err := os.ReadDir(categoryPath)
		if err != nil {
			return nil, err
		}
		for _, subagentEntry := range subagentEntries {
			if !subagentEntry.IsDir() {
				continue
			}
			item, err := s.readSubagentDir(categoryName, filepath.Join(categoryPath, subagentEntry.Name()))
			if err != nil {
				if errors.Is(err, os.ErrNotExist) || errors.Is(err, domain.ErrSubagentNotFound) {
					continue
				}
				return nil, err
			}
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		left := items[i]
		right := items[j]
		if left.Category != right.Category {
			return left.Category < right.Category
		}
		return strings.ToLower(left.Name) < strings.ToLower(right.Name)
	})
	return items, nil
}

func (s *FilesystemStorage) Get(name string) (*domain.Subagent, error) {
	subagentName, err := domain.NormalizeSubagentName(name)
	if err != nil {
		return nil, err
	}
	items, err := s.ListAll()
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.Name == subagentName {
			return item, nil
		}
	}
	return nil, domain.ErrSubagentNotFound
}

func (s *FilesystemStorage) Create(name, category, content, source, sourceURL string) (*domain.Subagent, error) {
	subagentName, err := domain.NormalizeSubagentName(name)
	if err != nil {
		return nil, err
	}
	subagentCategory, err := domain.NormalizeCategoryName(category)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(content) == "" {
		return nil, domain.ErrEmptyContent
	}
	if !domain.IsAgentMarkdown(content) {
		return nil, domain.ErrMissingFrontmatter
	}
	if _, err := s.Get(subagentName); err == nil {
		return nil, domain.ErrSubagentExists
	} else if !errors.Is(err, domain.ErrSubagentNotFound) {
		return nil, err
	}
	frontmatter, _ := domain.ParseFrontmatter(content)
	meta := subagentMeta{
		Name:        subagentName,
		DisplayName: strings.TrimSpace(frontmatter.Name),
		Description: strings.TrimSpace(frontmatter.Description),
		Color:       strings.TrimSpace(frontmatter.Color),
		Emoji:       strings.TrimSpace(frontmatter.Emoji),
		Vibe:        strings.TrimSpace(frontmatter.Vibe),
		Source:      strings.TrimSpace(source),
		SourceURL:   strings.TrimSpace(sourceURL),
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	subagentDir := s.subagentDir(subagentCategory, subagentName)
	if err := s.writeSubagentFiles(subagentDir, meta, content); err != nil {
		return nil, err
	}
	return s.readSubagentDir(subagentCategory, subagentDir)
}

func (s *FilesystemStorage) Delete(name string) error {
	current, err := s.Get(name)
	if err != nil {
		return err
	}
	return os.RemoveAll(current.Path)
}

// DeleteBySource removes every subagent whose Source matches the given
// provenance identifier (case-insensitive). Cards with an empty Source are
// never removed. Returns the number of deleted cards.
func (s *FilesystemStorage) DeleteBySource(source string) (int, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return 0, nil
	}
	items, err := s.ListAll()
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, item := range items {
		if strings.EqualFold(item.Source, source) {
			if err := os.RemoveAll(item.Path); err != nil {
				return deleted, err
			}
			deleted++
		}
	}
	return deleted, nil
}

// Update overwrites an existing subagent's content and metadata. If the
// subagent does not exist it is created. When the category changes the old
// directory is removed after the new one is written. CreatedAt is preserved
// from the existing record; UpdatedAt is refreshed.
func (s *FilesystemStorage) Update(name, category, content, source, sourceURL string) (*domain.Subagent, error) {
	subagentName, err := domain.NormalizeSubagentName(name)
	if err != nil {
		return nil, err
	}
	subagentCategory, err := domain.NormalizeCategoryName(category)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(content) == "" {
		return nil, domain.ErrEmptyContent
	}
	if !domain.IsAgentMarkdown(content) {
		return nil, domain.ErrMissingFrontmatter
	}
	frontmatter, _ := domain.ParseFrontmatter(content)
	now := time.Now()
	createdAt := now
	existing, err := s.Get(subagentName)
	if err == nil {
		createdAt = existing.CreatedAt
	} else if !errors.Is(err, domain.ErrSubagentNotFound) {
		return nil, err
	}
	meta := subagentMeta{
		Name:        subagentName,
		DisplayName: strings.TrimSpace(frontmatter.Name),
		Description: strings.TrimSpace(frontmatter.Description),
		Color:       strings.TrimSpace(frontmatter.Color),
		Emoji:       strings.TrimSpace(frontmatter.Emoji),
		Vibe:        strings.TrimSpace(frontmatter.Vibe),
		Source:      strings.TrimSpace(source),
		SourceURL:   strings.TrimSpace(sourceURL),
		CreatedAt:   createdAt,
		UpdatedAt:   now,
	}
	newDir := s.subagentDir(subagentCategory, subagentName)
	if err := s.writeSubagentFiles(newDir, meta, content); err != nil {
		return nil, err
	}
	// Remove the old directory when the category changed.
	if existing != nil && existing.Path != "" && filepath.Clean(existing.Path) != filepath.Clean(newDir) {
		_ = os.RemoveAll(existing.Path)
	}
	return s.readSubagentDir(subagentCategory, newDir)
}

func (s *FilesystemStorage) readSubagentDir(category, dir string) (*domain.Subagent, error) {
	contentPath := filepath.Join(dir, domain.FileName)
	contentBytes, err := os.ReadFile(contentPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, domain.ErrSubagentNotFound
		}
		return nil, err
	}
	metaPath := filepath.Join(dir, domain.MetaFileName)
	metaBytes, err := os.ReadFile(metaPath)
	var meta subagentMeta
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		frontmatter, _ := domain.ParseFrontmatter(string(contentBytes))
		info, statErr := os.Stat(contentPath)
		if statErr != nil {
			return nil, statErr
		}
		meta = subagentMeta{
			Name:        filepath.Base(dir),
			DisplayName: strings.TrimSpace(frontmatter.Name),
			Description: strings.TrimSpace(frontmatter.Description),
			Color:       strings.TrimSpace(frontmatter.Color),
			Emoji:       strings.TrimSpace(frontmatter.Emoji),
			Vibe:        strings.TrimSpace(frontmatter.Vibe),
			CreatedAt:   info.ModTime(),
			UpdatedAt:   info.ModTime(),
		}
		if err := s.writeSubagentFiles(dir, meta, string(contentBytes)); err != nil {
			return nil, err
		}
	} else if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return nil, err
	}
	if meta.Name == "" {
		meta.Name = filepath.Base(dir)
	}
	if meta.CreatedAt.IsZero() {
		meta.CreatedAt = time.Now()
	}
	if meta.UpdatedAt.IsZero() {
		meta.UpdatedAt = meta.CreatedAt
	}
	categoryName, err := domain.NormalizeCategoryName(category)
	if err != nil {
		return nil, err
	}
	return &domain.Subagent{
		Name:        meta.Name,
		DisplayName: meta.DisplayName,
		Description: meta.Description,
		Category:    categoryName,
		Color:       meta.Color,
		Emoji:       meta.Emoji,
		Vibe:        meta.Vibe,
		Path:        dir,
		FilePath:    contentPath,
		Source:      meta.Source,
		SourceURL:   meta.SourceURL,
		CreatedAt:   meta.CreatedAt,
		UpdatedAt:   meta.UpdatedAt,
	}, nil
}

func (s *FilesystemStorage) writeSubagentFiles(dir string, meta subagentMeta, content string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, domain.FileName), []byte(content), 0644); err != nil {
		return err
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, domain.MetaFileName), data, 0644)
}

func (s *FilesystemStorage) subagentDir(category, name string) string {
	return domain.SubagentDir(s.root, category, name)
}

func hasSubagentEntry(categoryPath string) bool {
	entries, err := os.ReadDir(categoryPath)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return true
		}
	}
	return false
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
