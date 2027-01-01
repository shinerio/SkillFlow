package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

type StarRepoKind string

const (
	StarRepoKindSkill    StarRepoKind = "skill"
	StarRepoKindSubagent StarRepoKind = "subagent"
	StarRepoKindMCP      StarRepoKind = "mcp"
	StarRepoKindHook     StarRepoKind = "hook"
)

func BuiltinStarRepoKinds() []StarRepoKind {
	return []StarRepoKind{
		StarRepoKindSkill,
		StarRepoKindSubagent,
		StarRepoKindMCP,
		StarRepoKindHook,
	}
}

func (k StarRepoKind) IsBuiltin() bool {
	switch k {
	case StarRepoKindSkill, StarRepoKindSubagent, StarRepoKindMCP, StarRepoKindHook:
		return true
	default:
		return false
	}
}

func IsBuiltinStarRepoKind(kind StarRepoKind) bool {
	return kind.IsBuiltin()
}

func DefaultStarRepoGroups() []StarRepoGroup {
	return []StarRepoGroup{
		{ID: StarRepoKindSkill, Builtin: true},
		{ID: StarRepoKindSubagent, Builtin: true},
		{ID: StarRepoKindMCP, Builtin: true},
		{ID: StarRepoKindHook, Builtin: true},
	}
}

func ParseStarRepoKind(raw string) (StarRepoKind, error) {
	trimmed := strings.TrimSpace(raw)
	switch strings.ToLower(trimmed) {
	case "", string(StarRepoKindSkill):
		return StarRepoKindSkill, nil
	case string(StarRepoKindSubagent):
		return StarRepoKindSubagent, nil
	case string(StarRepoKindMCP):
		return StarRepoKindMCP, nil
	case string(StarRepoKindHook):
		return StarRepoKindHook, nil
	case "all":
		return "", fmt.Errorf("invalid starred repo kind: %q", raw)
	}
	for _, r := range trimmed {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '/' || r == '\\' || r == ':' {
			return "", fmt.Errorf("invalid starred repo kind: %q", raw)
		}
	}
	return StarRepoKind(trimmed), nil
}

func NormalizeStarRepoKind(kind StarRepoKind) StarRepoKind {
	parsed, err := ParseStarRepoKind(string(kind))
	if err != nil {
		return StarRepoKindSkill
	}
	return parsed
}

type StarRepoGroup struct {
	ID        StarRepoKind `json:"id"`
	Name      string       `json:"name,omitempty"`
	Builtin   bool         `json:"builtin"`
	SubGroups []string     `json:"subGroups,omitempty"`
}

type StarRepo struct {
	Kind      StarRepoKind `json:"kind"`
	SubGroup  string       `json:"subGroup,omitempty"`
	Note      string       `json:"note,omitempty"`
	URL       string       `json:"url"`
	Name      string       `json:"name"`
	Source    string       `json:"source"`
	LocalDir  string       `json:"localDir"`
	LastSync  time.Time    `json:"lastSync"`
	SyncError string       `json:"syncError,omitempty"`
}

type StarRepoCatalog struct {
	Groups []StarRepoGroup `json:"groups"`
	Repos  []StarRepo      `json:"repos"`
}

type SourceSkillCandidate struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	SubPath    string `json:"subPath"`
	RepoURL    string `json:"repoUrl"`
	RepoName   string `json:"repoName"`
	Source     string `json:"source"`
	LogicalKey string `json:"logicalKey,omitempty"`
}
