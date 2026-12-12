package gateway

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/shinerio/skillflow/core/agentintegration/infra/link"
	"github.com/shinerio/skillflow/core/config"
	skilldomain "github.com/shinerio/skillflow/core/skillcatalog/domain"
)

type FilesystemAdapter struct {
	name             string
	defaultSkillsDir string
}

func NewFilesystemAdapter(name, defaultSkillsDir string) *FilesystemAdapter {
	return &FilesystemAdapter{name: name, defaultSkillsDir: defaultSkillsDir}
}

func (f *FilesystemAdapter) Name() string { return f.name }

func (f *FilesystemAdapter) Pull(ctx context.Context, sourceDir string) ([]*skilldomain.InstalledSkill, error) {
	return f.PullWithMaxDepth(ctx, sourceDir, config.DefaultRepoScanMaxDepth)
}

func (f *FilesystemAdapter) PullWithMaxDepth(_ context.Context, sourceDir string, maxDepth int) ([]*skilldomain.InstalledSkill, error) {
	if _, err := os.Stat(sourceDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("目录不存在: %s", sourceDir)
	}
	if maxDepth < 0 {
		maxDepth = 0
	}
	var skills []*skilldomain.InstalledSkill
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if !entry.IsDir() && isSkillMd(entry.Name()) {
				skills = append(skills, &skilldomain.InstalledSkill{
					Name:   filepath.Base(dir),
					Path:   dir,
					Source: skilldomain.SourceManual,
				})
				return
			}
		}
		if depth >= maxDepth {
			return
		}
		for _, entry := range entries {
			// Linked skill directories (symlink or Windows junction) must be
			// traversed too; DirEntry.IsDir() alone reports false for them.
			if link.EntryIsDirLike(dir, entry) {
				walk(filepath.Join(dir, entry.Name()), depth+1)
			}
		}
	}
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if link.EntryIsDirLike(sourceDir, entry) {
			walk(filepath.Join(sourceDir, entry.Name()), 0)
		}
	}
	return skills, nil
}

func isSkillMd(name string) bool {
	return strings.ToLower(name) == "skill.md"
}
