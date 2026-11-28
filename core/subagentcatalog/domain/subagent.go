package domain

import (
	"errors"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultCategoryName = "Default"
	FileName            = "agent.md"
	MetaFileName        = "subagent.json"
)

var (
	ErrSubagentNotFound = errors.New("subagent not found")
	ErrSubagentExists   = errors.New("subagent already exists")
	ErrInvalidName      = errors.New("invalid subagent name")
	ErrEmptyContent     = errors.New("subagent content is empty")
	ErrCategoryNotEmpty = errors.New("category not empty")
	ErrMissingFrontmatter = errors.New("subagent frontmatter missing name or description")
)

// Subagent is a reusable agent persona card. Name is the unique slug used as
// the directory name in the library and the file name when installed into a
// target agent's agents directory. DisplayName is the persona name from the
// agent markdown frontmatter.
type Subagent struct {
	Name        string    `json:"name"`
	DisplayName string    `json:"displayName,omitempty"`
	Description string    `json:"description,omitempty"`
	Category    string    `json:"category"`
	Color       string    `json:"color,omitempty"`
	Emoji       string    `json:"emoji,omitempty"`
	Vibe        string    `json:"vibe,omitempty"`
	Path        string    `json:"path"`
	FilePath    string    `json:"filePath"`
	Source      string    `json:"source,omitempty"`
	SourceURL   string    `json:"sourceURL,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Frontmatter is the YAML frontmatter block of an agent markdown file, as
// used by Claude Code subagents and compatible tools.
type Frontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Color       string `yaml:"color"`
	Emoji       string `yaml:"emoji"`
	Vibe        string `yaml:"vibe"`
}

func NormalizeSubagentName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidName
	}
	if err := validatePathSegment(trimmed); err != nil {
		return "", err
	}
	return trimmed, nil
}

func NormalizeCategoryName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, DefaultCategoryName) {
		return DefaultCategoryName, nil
	}
	if err := validatePathSegment(trimmed); err != nil {
		return "", err
	}
	return trimmed, nil
}

// ParseFrontmatter extracts and parses the leading YAML frontmatter block of
// an agent markdown file. It reports ok=false when the content has no valid
// frontmatter block.
func ParseFrontmatter(content string) (Frontmatter, bool) {
	fm := extractFrontmatter(content)
	if fm == "" {
		return Frontmatter{}, false
	}
	var parsed Frontmatter
	if err := yaml.Unmarshal([]byte(fm), &parsed); err != nil {
		return Frontmatter{}, false
	}
	return parsed, true
}

// IsAgentMarkdown reports whether the markdown content looks like a valid
// agent definition: it must carry a frontmatter block with both name and
// description set.
func IsAgentMarkdown(content string) bool {
	fm, ok := ParseFrontmatter(content)
	if !ok {
		return false
	}
	return strings.TrimSpace(fm.Name) != "" && strings.TrimSpace(fm.Description) != ""
}

// SlugFromFileBase derives a subagent slug from an agent markdown file base
// name, stripping the extension.
func SlugFromFileBase(base string) string {
	name := strings.TrimSpace(base)
	if ext := filepath.Ext(name); strings.EqualFold(ext, ".md") && len(ext) < len(name) {
		name = strings.TrimSuffix(name, ext)
	}
	return name
}

func SubagentDir(root, category, name string) string {
	return filepath.Join(root, category, name)
}

func extractFrontmatter(content string) string {
	lines := strings.Split(content, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	var end int
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end == 0 {
		return ""
	}
	return strings.Join(lines[1:end], "\n")
}

func validatePathSegment(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "." || trimmed == ".." {
		return ErrInvalidName
	}
	if strings.Contains(trimmed, "/") || strings.Contains(trimmed, string(filepath.Separator)) {
		return ErrInvalidName
	}
	invalidChars := `<>:"\\|?*`
	if strings.ContainsAny(trimmed, invalidChars) {
		return ErrInvalidName
	}
	if strings.HasSuffix(trimmed, ".") || strings.HasSuffix(trimmed, " ") {
		return ErrInvalidName
	}
	switch strings.ToUpper(trimmed) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return ErrInvalidName
	}
	return nil
}
