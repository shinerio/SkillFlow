package domain

import (
	"strings"
	"time"

	"github.com/shinerio/skillflow/core/shared/logicalkey"
)

type SourceType string

const (
	SourceGitHub SourceType = "github"
	SourceManual SourceType = "manual"
)

type InstalledSkill struct {
	ID            string
	Name          string
	Path          string
	Category      string
	Source        SourceType
	SourceURL     string
	SourceSubPath string
	SourceSHA     string
	LatestSHA     string
	// ContentHash is the canonical content fingerprint of the library copy,
	// recorded at import/update time. Forced updates compare it against the
	// live directory to detect user edits before overwriting.
	ContentHash   string
	InstalledAt   time.Time
	UpdatedAt     time.Time
	LastCheckedAt time.Time
	// LastUpdateError / LastUpdateErrorAt are device-local diagnostics for the
	// most recent failed forced update; cleared on the next success.
	LastUpdateError   string
	LastUpdateErrorAt time.Time
}

func (s *InstalledSkill) IsGitHub() bool { return s.Source == SourceGitHub }

func (s *InstalledSkill) IsManual() bool { return s.Source == SourceManual }

func (s *InstalledSkill) HasUpdate() bool {
	return s.IsGitHub() && s.LatestSHA != "" && s.LatestSHA != s.SourceSHA
}

func LogicalKey(sk *InstalledSkill) (string, error) {
	if sk == nil {
		return "", nil
	}
	if sk.IsGitHub() {
		if logicalKey, err := logicalkey.GitFromRepoURL(sk.SourceURL, sk.SourceSubPath); err == nil && strings.TrimSpace(logicalKey) != "" {
			return logicalKey, nil
		}
	}
	if strings.TrimSpace(sk.Path) == "" {
		return "", nil
	}
	return logicalkey.ContentFromDir(sk.Path)
}
