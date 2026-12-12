package domain

import (
	"fmt"
	"strings"
	"time"
)

type StarRepoKind string

const (
	StarRepoKindSkill    StarRepoKind = "skill"
	StarRepoKindSubagent StarRepoKind = "subagent"
	StarRepoKindMCP      StarRepoKind = "mcp"
)

func ParseStarRepoKind(raw string) (StarRepoKind, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(StarRepoKindSkill):
		return StarRepoKindSkill, nil
	case string(StarRepoKindSubagent):
		return StarRepoKindSubagent, nil
	case string(StarRepoKindMCP):
		return StarRepoKindMCP, nil
	default:
		return "", fmt.Errorf("invalid starred repo kind: %q", raw)
	}
}

func NormalizeStarRepoKind(kind StarRepoKind) StarRepoKind {
	parsed, err := ParseStarRepoKind(string(kind))
	if err != nil {
		return StarRepoKindSkill
	}
	return parsed
}

type StarRepo struct {
	Kind      StarRepoKind `json:"kind"`
	URL       string       `json:"url"`
	Name      string       `json:"name"`
	Source    string       `json:"source"`
	LocalDir  string       `json:"localDir"`
	LastSync  time.Time    `json:"lastSync"`
	SyncError string       `json:"syncError,omitempty"`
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
