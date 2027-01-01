package discovery

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	repoPort "github.com/shinerio/skillflow/core/hookcatalog/app/port/repository"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
)

type DiscoveredHookCandidate struct {
	CandidateID string            `json:"candidateId"`
	Hook        domain.Hook       `json:"hook"`
	Scripts     map[string]string `json:"scripts,omitempty"`
	FilePath    string            `json:"filePath"`
	SubPath     string            `json:"subPath"`
	LogicalKey  string            `json:"logicalKey"`
}

type RepoScanner struct{}

func NewRepoScanner() *RepoScanner {
	return &RepoScanner{}
}

// ScanRepo discovers hook definitions inside a repository directory bounded by maxDepth.
// Supported layouts:
//  1. Bundle layout: <dir>/hook.json with optional sibling scripts/ directory.
//  2. Standalone hooks.json or .claude/settings.json containing .hooks.<Event>[].
func (s *RepoScanner) ScanRepo(repoDir, repoSource, repoURL string, maxDepth int) ([]DiscoveredHookCandidate, error) {
	cleanRoot := filepath.Clean(strings.TrimSpace(repoDir))
	if cleanRoot == "" || cleanRoot == "." {
		return nil, nil
	}
	if _, err := os.Stat(cleanRoot); os.IsNotExist(err) {
		return nil, nil
	}
	if maxDepth <= 0 {
		maxDepth = 5
	}

	var out []DiscoveredHookCandidate
	seenLogical := map[string]bool{}

	err := filepath.WalkDir(cleanRoot, func(current string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(cleanRoot, current)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		depth := 0
		if relSlash != "." {
			depth = strings.Count(relSlash, "/") + 1
		}
		if d.IsDir() {
			base := d.Name()
			if base == ".git" || base == "node_modules" || base == "vendor" || base == "dist" {
				return filepath.SkipDir
			}
			if depth > maxDepth {
				return filepath.SkipDir
			}
			return nil
		}

		lowerRel := strings.ToLower(relSlash)
		lowerBase := strings.ToLower(d.Name())
		switch {
		case lowerBase == "hook.json":
			cand, ok := parseBundleHook(cleanRoot, current, relSlash, repoSource, repoURL)
			if ok && !seenLogical[cand.LogicalKey] {
				seenLogical[cand.LogicalKey] = true
				out = append(out, cand)
			}
		case lowerBase == "hooks.json" || lowerRel == ".claude/settings.json" || strings.HasSuffix(lowerRel, "/.claude/settings.json"):
			cands := parseHooksCollectionFile(current, relSlash, repoSource, repoURL)
			for _, cand := range cands {
				if !seenLogical[cand.LogicalKey] {
					seenLogical[cand.LogicalKey] = true
					out = append(out, cand)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(out, func(i, j int) bool {
		if strings.ToLower(out[i].Hook.Name) != strings.ToLower(out[j].Hook.Name) {
			return strings.ToLower(out[i].Hook.Name) < strings.ToLower(out[j].Hook.Name)
		}
		return out[i].CandidateID < out[j].CandidateID
	})
	return out, nil
}

func parseBundleHook(repoRoot, filePath, relSlash, repoSource, repoURL string) (DiscoveredHookCandidate, bool) {
	realRoot, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		realRoot = filepath.Clean(repoRoot)
	}
	if !pathWithinRoot(realRoot, filePath) {
		return DiscoveredHookCandidate{}, false
	}
	if fi, lerr := os.Lstat(filePath); lerr != nil || !fi.Mode().IsRegular() {
		return DiscoveredHookCandidate{}, false
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return DiscoveredHookCandidate{}, false
	}
	var h domain.Hook
	if err := json.Unmarshal(data, &h); err != nil {
		return DiscoveredHookCandidate{}, false
	}
	subDir := filepath.ToSlash(filepath.Dir(relSlash))
	if subDir == "." {
		subDir = ""
	}
	if h.Name == "" {
		if subDir != "" {
			h.Name = filepath.Base(subDir)
		} else {
			h.Name = "hook"
		}
	}
	h.SourceRepoURL = repoURL
	h.SourceSubPath = relSlash
	h.LogicalKey = domain.BuildGitLogicalKey(repoSource, relSlash)
	h.Enabled = true
	domain.NormalizeHook(&h)
	if err := h.Validate(); err != nil {
		return DiscoveredHookCandidate{}, false
	}

	scripts := map[string]string{}
	scriptsDir := filepath.Join(filepath.Dir(filePath), "scripts")
	if dirInfo, lerr := os.Lstat(scriptsDir); lerr == nil && dirInfo.IsDir() && dirInfo.Mode()&os.ModeSymlink == 0 && pathWithinRoot(realRoot, scriptsDir) {
		if entries, err := os.ReadDir(scriptsDir); err == nil {
			for _, e := range entries {
				if e.IsDir() || domain.ValidateScriptName(e.Name()) != nil {
					continue
				}
				fullPath := filepath.Join(scriptsDir, e.Name())
				// Reject symlinks and non-regular files to prevent repository-boundary escapes.
				linfo, statErr := os.Lstat(fullPath)
				if statErr != nil || linfo.Mode()&os.ModeSymlink != 0 || !linfo.Mode().IsRegular() || linfo.Size() > repoPort.MaxScriptSizeBytes {
					continue
				}
				if !pathWithinRoot(realRoot, fullPath) {
					continue
				}
				if b, rErr := os.ReadFile(fullPath); rErr == nil && int64(len(b)) <= repoPort.MaxScriptSizeBytes && bytes.IndexByte(b, 0) < 0 {
					scripts[e.Name()] = string(b)
				}
			}
		}
	}

	return DiscoveredHookCandidate{
		CandidateID: relSlash,
		Hook:        h,
		Scripts:     scripts,
		FilePath:    filePath,
		SubPath:     relSlash,
		LogicalKey:  h.LogicalKey,
	}, true
}

func pathWithinRoot(realRoot, candidate string) bool {
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(realRoot, resolved)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func parseHooksCollectionFile(filePath, relSlash, repoSource, repoURL string) []DiscoveredHookCandidate {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil
	}
	hooksMap, ok := root["hooks"].(map[string]any)
	if !ok || len(hooksMap) == 0 {
		return nil
	}

	eventNameMap := map[string]domain.HookEvent{
		"sessionstart":       domain.EventSessionStart,
		"sessionend":         domain.EventSessionEnd,
		"userpromptsubmit":   domain.EventUserPromptSubmit,
		"pretooluse":         domain.EventPreToolUse,
		"posttooluse":        domain.EventPostToolUse,
		"permissionrequest":  domain.EventPermissionRequest,
		"stop":               domain.EventStop,
		"posttoolusefailure": domain.EventError,
		"error":              domain.EventError,
		"erroroccurred":      domain.EventError,
	}

	var out []DiscoveredHookCandidate
	events := make([]string, 0, len(hooksMap))
	for ev := range hooksMap {
		events = append(events, ev)
	}
	sort.Strings(events)

	for _, evName := range events {
		canonEv, ok := eventNameMap[strings.ToLower(strings.TrimSpace(evName))]
		if !ok {
			continue
		}
		arr, ok := hooksMap[evName].([]any)
		if !ok {
			continue
		}
		for _, item := range arr {
			gm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			matcher, _ := gm["matcher"].(string)
			nested, _ := gm["hooks"].([]any)
			if len(nested) == 0 {
				nested = []any{gm}
			}
			for _, hRaw := range nested {
				hm, ok := hRaw.(map[string]any)
				if !ok {
					continue
				}
				ht := domain.HookHandlerType(strings.ToLower(strings.TrimSpace(asString(hm["type"]))))
				cmd := strings.TrimSpace(asString(hm["command"]))
				u := strings.TrimSpace(asString(hm["url"]))
				prompt := strings.TrimSpace(asString(hm["prompt"]))
				if ht == "" {
					if u != "" {
						ht = domain.HandlerHTTP
					} else if prompt != "" {
						ht = domain.HandlerPrompt
					} else {
						ht = domain.HandlerCommand
					}
				}
				if cmd == "" && u == "" && prompt == "" {
					continue
				}
				timeoutSec := asIntVal(hm["timeout"])
				if timeoutSec == 0 {
					timeoutSec = asIntVal(hm["timeoutSec"])
				}
				failClosed, _ := hm["failClosed"].(bool)
				headers := asStringMap(hm["headers"])
				env := asStringMap(hm["env"])

				var sigExtras []string
				if timeoutSec > 0 {
					sigExtras = append(sigExtras, "timeout="+strconv.Itoa(timeoutSec))
				}
				if failClosed {
					sigExtras = append(sigExtras, "failClosed=true")
				}
				if len(headers) > 0 {
					sigExtras = append(sigExtras, "headers="+domain.CanonicalMapDigest(headers))
				}
				if len(env) > 0 {
					sigExtras = append(sigExtras, "env="+domain.CanonicalMapDigest(env))
				}
				sig := domain.ComputeEntrySignature(evName, matcher, string(ht), cmd+u+prompt, sigExtras...)
				// Use ":" instead of "#" so BuildGitLogicalKey produces a single "#" separator.
				sub := relSlash + ":" + evName + "-" + sig[:8]
				name := strings.TrimSuffix(filepath.Base(relSlash), filepath.Ext(relSlash)) + "-" + strings.ToLower(evName)
				if matcher != "" {
					name += "-" + domain.SanitizeHookID(matcher)
				}
				idBase := domain.SanitizeHookID(name)
				if len(idBase) > 57 {
					idBase = strings.TrimRight(idBase[:57], "-_")
				}
				h := domain.Hook{
					ID:          domain.SanitizeHookID(idBase + "-" + sig[:6]),
					Name:        name,
					Description: "Imported from " + relSlash,
					Category:    "Imported",
					Enabled:     true,
					Event:       canonEv,
					Matcher:     domain.HookMatcher{Pattern: strings.TrimSpace(matcher)},
					Handler: domain.HookHandler{
						Type:       ht,
						Command:    cmd,
						URL:        u,
						Headers:    headers,
						Prompt:     prompt,
						TimeoutSec: timeoutSec,
						FailClosed: failClosed,
					},
					Env:           env,
					SourceRepoURL: repoURL,
					SourceSubPath: sub,
					LogicalKey:    domain.BuildGitLogicalKey(repoSource, sub),
				}
				domain.NormalizeHook(&h)
				if err := h.Validate(); err != nil {
					continue
				}
				out = append(out, DiscoveredHookCandidate{
					CandidateID: sub,
					Hook:        h,
					FilePath:    filePath,
					SubPath:     sub,
					LogicalKey:  h.LogicalKey,
				})
			}
		}
	}
	return out
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asIntVal(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return 0
	}
}

func asStringMap(v any) map[string]string {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, val := range m {
		if s, ok := val.(string); ok {
			out[k] = s
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
