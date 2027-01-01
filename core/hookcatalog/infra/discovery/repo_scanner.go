package discovery

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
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
			cand, ok := parseBundleHook(current, relSlash, repoSource, repoURL)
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

func parseBundleHook(filePath, relSlash, repoSource, repoURL string) (DiscoveredHookCandidate, bool) {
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
	if entries, err := os.ReadDir(scriptsDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || domain.ValidateScriptName(e.Name()) != nil {
				continue
			}
			info, statErr := e.Info()
			if statErr != nil || info.Size() > repoPort.MaxScriptSizeBytes {
				continue
			}
			if b, rErr := os.ReadFile(filepath.Join(scriptsDir, e.Name())); rErr == nil && bytes.IndexByte(b, 0) < 0 {
				scripts[e.Name()] = string(b)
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

				sig := domain.ComputeEntrySignature(evName, matcher, string(ht), cmd+u+prompt)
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
