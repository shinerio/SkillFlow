package discovery

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/shinerio/skillflow/core/subagentcatalog/domain"
)

// DirScanner discovers agent markdown files inside a source directory such
// as a cloned agent collection repository (for example agency-agents).
type DirScanner struct{}

func NewDirScanner() DirScanner {
	return DirScanner{}
}

// ScanAgentFiles walks srcDir up to maxDepth levels and returns every
// markdown file whose frontmatter looks like a valid agent definition. The
// category is the first path segment under srcDir, falling back to the
// default category for files at the root. Results are sorted by name.
func (DirScanner) ScanAgentFiles(srcDir string, maxDepth int) ([]domain.AgentFileCandidate, error) {
	if maxDepth < 1 {
		maxDepth = 1
	}
	candidates := make([]domain.AgentFileCandidate, 0)
	if _, err := os.Stat(srcDir); err != nil {
		if os.IsNotExist(err) {
			return candidates, nil
		}
		return nil, err
	}
	if err := scanAgentDir(srcDir, srcDir, "", 1, maxDepth, &candidates); err != nil {
		return nil, err
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Name < candidates[j].Name
	})
	return candidates, nil
}

func scanAgentDir(root, dir, category string, depth, maxDepth int, out *[]domain.AgentFileCandidate) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		entryPath := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			if depth >= maxDepth {
				continue
			}
			nextCategory := category
			if nextCategory == "" {
				nextCategory = entry.Name()
			}
			if err := scanAgentDir(root, entryPath, nextCategory, depth+1, maxDepth, out); err != nil {
				return err
			}
			continue
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".md") || strings.EqualFold(entry.Name(), "skill.md") {
			continue
		}
		candidate, ok, err := buildCandidate(root, entryPath, category)
		if err != nil {
			return err
		}
		if ok {
			*out = append(*out, candidate)
		}
	}
	return nil
}

func buildCandidate(root, filePath, category string) (domain.AgentFileCandidate, bool, error) {
	name := domain.SlugFromFileBase(filepath.Base(filePath))
	if name == "" {
		return domain.AgentFileCandidate{}, false, nil
	}
	if _, err := domain.NormalizeSubagentName(name); err != nil {
		return domain.AgentFileCandidate{}, false, nil
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return domain.AgentFileCandidate{}, false, nil
	}
	content := string(data)
	if !domain.IsAgentMarkdown(content) {
		return domain.AgentFileCandidate{}, false, nil
	}
	if category == "" {
		category = domain.DefaultCategoryName
	}
	normalized, err := domain.NormalizeCategoryName(category)
	if err != nil {
		return domain.AgentFileCandidate{}, false, nil
	}
	return domain.AgentFileCandidate{
		Name:     name,
		Category: normalized,
		Path:     filePath,
		Content:  content,
	}, true, nil
}
