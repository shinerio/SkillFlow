package discovery

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/json5util"
)

const (
	defaultMaxScanDepth = 5
	maxScanFileBytes    = 2 * 1024 * 1024 // 2 MiB safety cap
)

// RepoCandidate represents one MCP server definition discovered inside a cloned
// Git repository (either from an MCP JSON config file or from an MCP JSON code
// block in a Markdown file such as README.md).
type RepoCandidate struct {
	ID        string
	SubPath   string
	FilePath  string
	Candidate domain.ParsedCandidate
}

type RepoScanner struct{}

func NewRepoScanner() RepoScanner {
	return RepoScanner{}
}

var skippedDirs = map[string]struct{}{
	".git":         {},
	"node_modules": {},
	"dist":         {},
	"build":        {},
	"vendor":       {},
	"target":       {},
	".next":        {},
	".nuxt":        {},
	"__pycache__":  {},
	".venv":        {},
	"venv":         {},
	"coverage":     {},
}

var allowedHiddenDirs = map[string]struct{}{
	".vscode": {},
	".cursor": {},
	".claude": {},
}

var mcpContainerDirs = map[string]struct{}{
	"mcp":         {},
	"mcps":        {},
	"mcp-configs": {},
	"mcp_configs": {},
	"mcp-servers": {},
	"mcp_servers": {},
}

var skippedJSONFiles = map[string]struct{}{
	"package-lock.json":   {},
	"npm-shrinkwrap.json": {},
	"tsconfig.json":       {},
	"jsconfig.json":       {},
	"composer.json":       {},
	"composer.lock":       {},
	"renovate.json":       {},
	".eslintrc.json":      {},
	".prettierrc.json":    {},
}

// ScanRepo walks repoDir up to maxDepth levels and discovers MCP server definitions.
func (RepoScanner) ScanRepo(repoDir string, maxDepth int) ([]RepoCandidate, error) {
	if maxDepth <= 0 {
		maxDepth = defaultMaxScanDepth
	}
	if _, err := os.Stat(repoDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []RepoCandidate{}, nil
		}
		return nil, err
	}

	var jsonFiles []string
	var mdFiles []string
	if err := collectFiles(repoDir, repoDir, 0, maxDepth, &jsonFiles, &mdFiles); err != nil {
		return nil, err
	}
	sort.Strings(jsonFiles)
	sort.Strings(mdFiles)

	seenSignatures := make(map[string]struct{})
	seenIDs := make(map[string]int)
	var out []RepoCandidate

	appendCandidate := func(filePath string, parsed domain.ParsedCandidate) {
		rel, err := filepath.Rel(repoDir, filePath)
		if err != nil {
			return
		}
		subPath := filepath.ToSlash(rel)
		if strings.TrimSpace(parsed.Server.Description) == "" {
			if desc := siblingPackageDescription(repoDir, filepath.Dir(filePath)); desc != "" {
				parsed.Server.Description = desc
			}
		}
		sig := candidateSignature(parsed.Server)
		if _, dup := seenSignatures[sig]; dup {
			return
		}
		seenSignatures[sig] = struct{}{}

		baseID := subPath + "::" + parsed.Server.Name
		seenIDs[baseID]++
		id := baseID
		if seenIDs[baseID] > 1 {
			id = fmt.Sprintf("%s#%d", baseID, seenIDs[baseID])
		}
		out = append(out, RepoCandidate{
			ID:        id,
			SubPath:   subPath,
			FilePath:  filePath,
			Candidate: parsed,
		})
	}

	// Process JSON config files first so explicit configs take priority over README examples.
	for _, filePath := range jsonFiles {
		items := scanJSONFile(repoDir, filePath)
		for _, item := range items {
			appendCandidate(filePath, item)
		}
	}

	for _, filePath := range mdFiles {
		items := scanMarkdownFile(filePath)
		for _, item := range items {
			appendCandidate(filePath, item)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		ni := strings.ToLower(out[i].Candidate.Server.Name)
		nj := strings.ToLower(out[j].Candidate.Server.Name)
		if ni != nj {
			return ni < nj
		}
		if out[i].SubPath != out[j].SubPath {
			return out[i].SubPath < out[j].SubPath
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func collectFiles(repoDir, dir string, depth, maxDepth int, jsonFiles, mdFiles *[]string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		name := entry.Name()
		lower := strings.ToLower(name)
		entryPath := filepath.Join(dir, name)
		if entry.IsDir() {
			if _, skip := skippedDirs[lower]; skip {
				continue
			}
			if strings.HasPrefix(name, ".") {
				if _, allow := allowedHiddenDirs[lower]; !allow {
					continue
				}
			}
			if depth >= maxDepth {
				continue
			}
			if err := collectFiles(repoDir, entryPath, depth+1, maxDepth, jsonFiles, mdFiles); err != nil {
				return err
			}
			continue
		}

		ext := strings.ToLower(filepath.Ext(name))
		if strings.HasPrefix(name, ".") && lower != ".mcp.json" {
			continue
		}
		switch ext {
		case ".json", ".jsonc":
			if shouldSkipJSONFile(lower) {
				continue
			}
			*jsonFiles = append(*jsonFiles, entryPath)
		case ".md":
			*mdFiles = append(*mdFiles, entryPath)
		}
	}
	return nil
}

func shouldSkipJSONFile(lowerBase string) bool {
	if _, skip := skippedJSONFiles[lowerBase]; skip {
		return true
	}
	if strings.HasPrefix(lowerBase, "tsconfig.") && strings.HasSuffix(lowerBase, ".json") {
		return true
	}
	return false
}

func isDedicatedMCPFile(repoDir, filePath string) bool {
	lowerBase := strings.ToLower(filepath.Base(filePath))
	if lowerBase == "package.json" {
		return false
	}
	if lowerBase == ".mcp.json" || lowerBase == "mcp.json" || strings.Contains(lowerBase, "mcp") {
		return true
	}
	rel, err := filepath.Rel(repoDir, filepath.Dir(filePath))
	if err != nil || rel == "." {
		return false
	}
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if _, ok := mcpContainerDirs[strings.ToLower(seg)]; ok {
			return true
		}
	}
	return false
}

func readBoundedFile(filePath string) ([]byte, bool) {
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() || info.Size() == 0 || info.Size() > maxScanFileBytes {
		return nil, false
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, false
	}
	return data, true
}

func scanJSONFile(repoDir, filePath string) []domain.ParsedCandidate {
	data, ok := readBoundedFile(filePath)
	if !ok {
		return nil
	}
	normalized, err := json5util.NormalizeToJSON(data)
	if err != nil {
		return nil
	}
	var root map[string]any
	if err := json.Unmarshal(normalized, &root); err != nil || len(root) == 0 {
		return nil
	}

	hasWrapper := hasExplicitMCPWrapper(root)
	dedicated := isDedicatedMCPFile(repoDir, filePath)
	if !hasWrapper && !dedicated {
		return nil
	}
	// Never parse bare package.json metadata unless it explicitly contains an MCP wrapper.
	if strings.EqualFold(filepath.Base(filePath), "package.json") && !hasWrapper {
		return nil
	}

	return parseRootWithDescriptions(root, string(normalized), dedicated)
}

func scanMarkdownFile(filePath string) []domain.ParsedCandidate {
	data, ok := readBoundedFile(filePath)
	if !ok {
		return nil
	}
	blocks := extractFencedJSONBlocks(string(data))
	if len(blocks) == 0 {
		return nil
	}
	var out []domain.ParsedCandidate
	for _, block := range blocks {
		normalized, err := json5util.NormalizeToJSON([]byte(block))
		if err != nil {
			continue
		}
		var root map[string]any
		if err := json.Unmarshal(normalized, &root); err != nil || len(root) == 0 {
			continue
		}
		if !hasExplicitMCPWrapper(root) {
			continue
		}
		out = append(out, parseRootWithDescriptions(root, string(normalized), false)...)
	}
	return out
}

func parseRootWithDescriptions(root map[string]any, rawJSON string, allowBare bool) []domain.ParsedCandidate {
	if !hasExplicitMCPWrapper(root) && !allowBare {
		return nil
	}
	parsed, err := domain.ParseJSONSnippet(rawJSON)
	if err != nil || len(parsed) == 0 {
		return nil
	}
	descriptions := extractDescriptions(root)
	valid := make([]domain.ParsedCandidate, 0, len(parsed))
	for _, item := range parsed {
		// Reject accidental non-MCP metadata entries in bare objects.
		if !hasExplicitMCPWrapper(root) && isLikelyPackageMetadataKey(item.Server.Name) {
			continue
		}
		if desc := strings.TrimSpace(descriptions[item.Server.Name]); desc != "" {
			item.Server.Description = desc
		}
		valid = append(valid, item)
	}
	return valid
}

func hasExplicitMCPWrapper(root map[string]any) bool {
	if sub, ok := root["mcpServers"].(map[string]any); ok && looksLikeMCPServerMap(sub) {
		return true
	}
	if sub, ok := root["servers"].(map[string]any); ok && looksLikeMCPServerMap(sub) {
		return true
	}
	if mcpSub, ok := root["mcp"].(map[string]any); ok {
		if nested, ok := mcpSub["servers"].(map[string]any); ok && looksLikeMCPServerMap(nested) {
			return true
		}
		if looksLikeMCPServerMap(mcpSub) {
			return true
		}
	}
	return false
}

func looksLikeMCPServerMap(m map[string]any) bool {
	for k, v := range m {
		if strings.HasPrefix(k, "$") {
			continue
		}
		child, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if looksLikeMCPServerObject(child) {
			return true
		}
	}
	return false
}

func looksLikeMCPServerObject(obj map[string]any) bool {
	if cmd, ok := obj["command"].(string); ok && strings.TrimSpace(cmd) != "" {
		return true
	}
	if cmdArr, ok := obj["command"].([]any); ok && len(cmdArr) > 0 {
		return true
	}
	for _, key := range []string{"url", "serverUrl"} {
		if u, ok := obj[key].(string); ok {
			trimmed := strings.ToLower(strings.TrimSpace(u))
			if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
				return true
			}
		}
	}
	return false
}

func isLikelyPackageMetadataKey(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "repository", "bugs", "author", "funding", "homepage", "scripts", "dependencies", "devdependencies":
		return true
	default:
		return false
	}
}

func extractDescriptions(root map[string]any) map[string]string {
	out := map[string]string{}
	collectFromMap := func(m map[string]any) {
		for k, v := range m {
			child, ok := v.(map[string]any)
			if !ok {
				continue
			}
			if desc, ok := child["description"].(string); ok && strings.TrimSpace(desc) != "" {
				out[strings.TrimSpace(k)] = strings.TrimSpace(desc)
			}
		}
	}
	if sub, ok := root["mcpServers"].(map[string]any); ok {
		collectFromMap(sub)
		return out
	}
	if sub, ok := root["servers"].(map[string]any); ok {
		collectFromMap(sub)
		return out
	}
	if mcpSub, ok := root["mcp"].(map[string]any); ok {
		if nested, ok := mcpSub["servers"].(map[string]any); ok {
			collectFromMap(nested)
			return out
		}
		collectFromMap(mcpSub)
		return out
	}
	if name, ok := root["name"].(string); ok {
		if desc, ok := root["description"].(string); ok && strings.TrimSpace(desc) != "" {
			out[strings.TrimSpace(name)] = strings.TrimSpace(desc)
		}
	}
	collectFromMap(root)
	return out
}

func extractFencedJSONBlocks(markdown string) []string {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	var blocks []string
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	isJSONFence := false
	var buf strings.Builder

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inFence {
			char, length, info := parseFenceOpen(trimmed)
			if length >= 3 {
				inFence = true
				fenceChar = char
				fenceLen = length
				lang := ""
				if fields := strings.Fields(info); len(fields) > 0 {
					lang = strings.ToLower(strings.TrimSpace(fields[0]))
				}
				isJSONFence = lang == "" || lang == "json" || lang == "jsonc" || lang == "json5"
				buf.Reset()
			}
			continue
		}
		if isFenceClose(trimmed, fenceChar, fenceLen) {
			if isJSONFence {
				content := strings.TrimSpace(buf.String())
				if strings.HasPrefix(content, "{") {
					blocks = append(blocks, content)
				}
			}
			inFence = false
			isJSONFence = false
			buf.Reset()
			continue
		}
		if isJSONFence {
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
	}
	return blocks
}

func parseFenceOpen(trimmed string) (byte, int, string) {
	if len(trimmed) < 3 {
		return 0, 0, ""
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, ""
	}
	i := 0
	for i < len(trimmed) && trimmed[i] == ch {
		i++
	}
	if i < 3 {
		return 0, 0, ""
	}
	info := strings.TrimSpace(trimmed[i:])
	if ch == '`' && strings.Contains(info, "`") {
		return 0, 0, ""
	}
	return ch, i, info
}

func isFenceClose(trimmed string, ch byte, minLen int) bool {
	if len(trimmed) < minLen {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != ch {
			return false
		}
	}
	return true
}

func siblingPackageDescription(repoDir, dir string) string {
	cleanRepo := filepath.Clean(repoDir)
	cleanDir := filepath.Clean(dir)
	if cleanRepo == cleanDir {
		return ""
	}
	pkgPath := filepath.Join(cleanDir, "package.json")
	data, ok := readBoundedFile(pkgPath)
	if !ok {
		return ""
	}
	var pkg struct {
		Description string `json:"description"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return ""
	}
	return strings.TrimSpace(pkg.Description)
}

func candidateSignature(srv domain.MCPServer) string {
	type canonical struct {
		Name             string            `json:"name"`
		Transport        string            `json:"transport"`
		Command          string            `json:"command,omitempty"`
		Args             []string          `json:"args,omitempty"`
		Env              map[string]string `json:"env,omitempty"`
		SecretEnvKeys    []string          `json:"secretEnvKeys,omitempty"`
		URL              string            `json:"url,omitempty"`
		Headers          map[string]string `json:"headers,omitempty"`
		SecretHeaderKeys []string          `json:"secretHeaderKeys,omitempty"`
	}
	raw, _ := json.Marshal(canonical{
		Name:             srv.Name,
		Transport:        string(srv.Transport),
		Command:          srv.Command,
		Args:             srv.Args,
		Env:              srv.Env,
		SecretEnvKeys:    srv.SecretEnvKeys,
		URL:              srv.URL,
		Headers:          srv.Headers,
		SecretHeaderKeys: srv.SecretHeaderKeys,
	})
	return string(raw)
}
