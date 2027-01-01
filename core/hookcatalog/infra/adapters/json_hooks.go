package adapters

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/shinerio/skillflow/core/hookcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
	"github.com/shinerio/skillflow/core/platform/json5util"
)

type jsonHooksDialect struct {
	id         string
	capability domain.AgentCapability
	allowJSON5 bool
	copilotFmt bool
	openClaw   bool
	eventMap   map[domain.HookEvent]string
	reverseMap map[string]domain.HookEvent
}

func newDialect(id string, cap domain.AgentCapability, allowJSON5, copilotFmt, openClaw bool, evMap map[domain.HookEvent]string) *jsonHooksDialect {
	rev := make(map[string]domain.HookEvent, len(evMap))
	for k, v := range evMap {
		rev[strings.ToLower(v)] = k
	}
	return &jsonHooksDialect{
		id:         id,
		capability: cap,
		allowJSON5: allowJSON5,
		copilotFmt: copilotFmt,
		openClaw:   openClaw,
		eventMap:   evMap,
		reverseMap: rev,
	}
}

func NewClaudeHooksAdapter() *jsonHooksDialect {
	return newDialect(
		"claude-code",
		domain.AgentCapability{
			AgentKind:         "claude-code",
			Maturity:          domain.MaturityVerified,
			SupportsHooks:     true,
			SupportedEvents:   domain.AllHookEvents(),
			SupportedHandlers: []domain.HookHandlerType{domain.HandlerCommand, domain.HandlerHTTP, domain.HandlerPrompt},
			BlockingSemantics: "exit 2 or stdout JSON permissionDecision=deny",
			Notes:             "Merges .hooks.<Event>[] inside ~/.claude/settings.json while preserving all other fields.",
		},
		false, false, false,
		map[domain.HookEvent]string{
			domain.EventSessionStart:      "SessionStart",
			domain.EventSessionEnd:        "SessionEnd",
			domain.EventUserPromptSubmit:  "UserPromptSubmit",
			domain.EventPreToolUse:        "PreToolUse",
			domain.EventPostToolUse:       "PostToolUse",
			domain.EventPermissionRequest: "PermissionRequest",
			domain.EventStop:              "Stop",
			domain.EventError:             "PostToolUseFailure",
		},
	)
}

func NewStandardHooksAdapter() *jsonHooksDialect {
	d := NewClaudeHooksAdapter()
	d.id = "standard"
	d.capability.AgentKind = "custom"
	d.capability.Notes = "Claude-compatible JSON hooks adapter for custom agents."
	return d
}

func NewAntigravityHooksAdapter() *jsonHooksDialect {
	return newDialect(
		"antigravity",
		domain.AgentCapability{
			AgentKind:     "antigravity",
			Maturity:      domain.MaturityExperimental,
			SupportsHooks: true,
			SupportedEvents: []domain.HookEvent{
				domain.EventSessionStart,
				domain.EventSessionEnd,
				domain.EventUserPromptSubmit,
				domain.EventPreToolUse,
				domain.EventPostToolUse,
				domain.EventStop,
				domain.EventError,
			},
			SupportedHandlers: []domain.HookHandlerType{domain.HandlerCommand},
			BlockingSemantics: "exit 2 or stdout deny decision",
			Notes:             "Experimental adapter for ~/.gemini/config/hooks.json; verify against your Antigravity version.",
		},
		false, false, false,
		map[domain.HookEvent]string{
			domain.EventSessionStart:     "SessionStart",
			domain.EventSessionEnd:       "SessionEnd",
			domain.EventUserPromptSubmit: "UserPromptSubmit",
			domain.EventPreToolUse:       "PreToolUse",
			domain.EventPostToolUse:      "PostToolUse",
			domain.EventStop:             "Stop",
			domain.EventError:            "Error",
		},
	)
}

func NewCodexHooksAdapter() *jsonHooksDialect {
	return newDialect(
		"codex",
		domain.AgentCapability{
			AgentKind:     "codex",
			Maturity:      domain.MaturityExperimental,
			SupportsHooks: true,
			SupportedEvents: []domain.HookEvent{
				domain.EventSessionStart,
				domain.EventSessionEnd,
				domain.EventUserPromptSubmit,
				domain.EventPreToolUse,
				domain.EventPostToolUse,
				domain.EventStop,
			},
			SupportedHandlers: []domain.HookHandlerType{domain.HandlerCommand},
			BlockingSemantics: "exit 2 with failClosed option",
			Notes:             "Experimental adapter targeting ~/.codex/hooks.json (independent of MCP config.toml).",
		},
		false, false, false,
		map[domain.HookEvent]string{
			domain.EventSessionStart:     "SessionStart",
			domain.EventSessionEnd:       "SessionEnd",
			domain.EventUserPromptSubmit: "UserPromptSubmit",
			domain.EventPreToolUse:       "PreToolUse",
			domain.EventPostToolUse:      "PostToolUse",
			domain.EventStop:             "Stop",
		},
	)
}

func NewCopilotHooksAdapter() *jsonHooksDialect {
	return newDialect(
		"copilot",
		domain.AgentCapability{
			AgentKind:     "copilot",
			Maturity:      domain.MaturityExperimental,
			SupportsHooks: true,
			SupportedEvents: []domain.HookEvent{
				domain.EventSessionStart,
				domain.EventSessionEnd,
				domain.EventUserPromptSubmit,
				domain.EventPreToolUse,
				domain.EventPostToolUse,
				domain.EventStop,
				domain.EventError,
			},
			SupportedHandlers: []domain.HookHandlerType{domain.HandlerCommand},
			BlockingSemantics: "exit 2",
			Notes:             "Experimental adapter writing versioned drop-in file ~/.copilot/hooks/sf-managed.json.",
		},
		false, true, false,
		map[domain.HookEvent]string{
			domain.EventSessionStart:     "sessionStart",
			domain.EventSessionEnd:       "sessionEnd",
			domain.EventUserPromptSubmit: "userPromptSubmitted",
			domain.EventPreToolUse:       "preToolUse",
			domain.EventPostToolUse:      "postToolUse",
			domain.EventStop:             "stop",
			domain.EventError:            "errorOccurred",
		},
	)
}

func NewOpenClawHooksAdapter() *jsonHooksDialect {
	return newDialect(
		"openclaw",
		domain.AgentCapability{
			AgentKind:     "openclaw",
			Maturity:      domain.MaturityExperimental,
			SupportsHooks: true,
			SupportedEvents: []domain.HookEvent{
				domain.EventSessionStart,
				domain.EventSessionEnd,
				domain.EventUserPromptSubmit,
				domain.EventPreToolUse,
				domain.EventPostToolUse,
				domain.EventStop,
				domain.EventError,
			},
			SupportedHandlers: []domain.HookHandlerType{domain.HandlerCommand, domain.HandlerHTTP},
			BlockingSemantics: "exit 2 or webhook deny",
			Notes:             "Experimental JSON5-read / normalized-JSON-write adapter for ~/.openclaw/openclaw.json (entry-level lossless; JSON5 comments normalized on write).",
		},
		true, false, true,
		map[domain.HookEvent]string{
			domain.EventSessionStart:     "session.start",
			domain.EventSessionEnd:       "session.end",
			domain.EventUserPromptSubmit: "prompt.submit",
			domain.EventPreToolUse:       "tool.before",
			domain.EventPostToolUse:      "tool.after",
			domain.EventStop:             "session.stop",
			domain.EventError:            "session.error",
		},
	)
}

func (a *jsonHooksDialect) Dialect() string {
	return a.id
}

func (a *jsonHooksDialect) Capability() domain.AgentCapability {
	return a.capability
}

func (a *jsonHooksDialect) ReadHooks(configPath string) ([]domain.ObservedNativeHook, error) {
	if strings.TrimSpace(configPath) == "" {
		return nil, nil
	}
	var out []domain.ObservedNativeHook
	err := configfile.WithPathLock(configPath, func() error {
		root, exists, err := a.readRoot(configPath)
		if err != nil || !exists {
			return err
		}
		entries := a.extractEntries(root)
		out = make([]domain.ObservedNativeHook, 0, len(entries))
		for _, e := range entries {
			obs := domain.ObservedNativeHook{
				NativeEvent:    e.NativeEvent,
				CanonicalEvent: a.reverseMap[strings.ToLower(e.NativeEvent)],
				Matcher:        e.Matcher,
				HandlerType:    e.HandlerType,
				Signature:      e.Signature,
			}
			switch e.HandlerType {
			case domain.HandlerHTTP:
				obs.URL = e.Target
			case domain.HandlerPrompt:
				obs.Prompt = e.Target
			default:
				obs.Command = e.Target
			}
			if raw, ok := e.RawObject.(map[string]any); ok {
				if t, ok := asInt(raw["timeout"]); ok {
					obs.TimeoutSec = t
				} else if t, ok := asInt(raw["timeoutSec"]); ok {
					obs.TimeoutSec = t
				}
				if fc, ok := raw["failClosed"].(bool); ok {
					obs.FailClosed = fc
				}
				if hdrs := extractStringMap(raw["headers"]); len(hdrs) > 0 {
					obs.Headers = hdrs
				}
				if env := extractStringMap(raw["env"]); len(env) > 0 {
					obs.Env = env
				}
			}
			out = append(out, obs)
		}
		return nil
	})
	return out, err
}

func (a *jsonHooksDialect) ApplyHooks(req gateway.ApplyRequest) (*gateway.ApplyResult, error) {
	if strings.TrimSpace(req.ConfigPath) == "" {
		return nil, fmt.Errorf("agent %s has no hooks config path configured", req.AgentName)
	}
	targetOS := strings.ToLower(strings.TrimSpace(req.TargetOS))
	if targetOS == "" {
		targetOS = runtime.GOOS
	}

	var result *gateway.ApplyResult
	err := configfile.WithPathLock(req.ConfigPath, func() error {
		root, _, err := a.readRoot(req.ConfigPath)
		if err != nil {
			return err
		}
		existing := a.extractEntries(root)
		desired, warnings := a.compileDesired(req.AgentName, targetOS, req.Desired, req.AllowSecretPush)
		if a.capability.Maturity == domain.MaturityExperimental && len(desired) > 0 {
			warnings = append(warnings, domain.CompatibilityWarning{
				Code:    "experimental_adapter",
				Message: a.capability.Notes,
			})
		}

		plan := planSurgicalReconcile(req.AgentName, existing, desired, req.PrevManaged, req.PreserveHookIDs, req.ForceOverwrite)
		result = &gateway.ApplyResult{
			ManagedSignatures: plan.NextManaged,
			Conflicts:         plan.Conflicts,
			Warnings:          warnings,
			HasFileChanges:    plan.HasChanges,
		}
		if req.DryRun || !plan.HasChanges {
			return nil
		}

		allEntries := make([]nativeEntry, 0, len(plan.KeptUnmanaged)+len(plan.DesiredToWrite))
		allEntries = append(allEntries, plan.KeptUnmanaged...)
		allEntries = append(allEntries, plan.DesiredToWrite...)
		a.applyEntriesToRoot(root, allEntries)
		return a.writeRoot(req.ConfigPath, req.BackupDir, req.AgentName, root)
	})
	return result, err
}

func (a *jsonHooksDialect) compileDesired(agentName, targetOS string, hooks []domain.ResolvedHook, allowSecretPush bool) ([]nativeEntry, []domain.CompatibilityWarning) {
	var desired []nativeEntry
	var warnings []domain.CompatibilityWarning

	for _, rh := range hooks {
		ev, matcher, handler, enabled := rh.Hook.EffectiveForAgent(agentName, a.id, a.capability.AgentKind)
		if !enabled {
			continue
		}
		if rh.HasSecrets() && !allowSecretPush {
			warnings = append(warnings, domain.CompatibilityWarning{
				HookID:   rh.Hook.ID,
				HookName: rh.Hook.Name,
				Code:     "secret_push_blocked",
				Message:  fmt.Sprintf("hook %q contains secrets and secret push is disabled for this target", rh.Hook.Name),
			})
			continue
		}
		nativeEv, ok := a.eventMap[ev]
		if !ok || nativeEv == "" {
			warnings = append(warnings, domain.CompatibilityWarning{
				HookID:   rh.Hook.ID,
				HookName: rh.Hook.Name,
				Code:     "unsupported_event",
				Message:  fmt.Sprintf("agent %s does not support event %q", a.id, ev),
			})
			continue
		}
		if !a.capability.SupportsHandler(handler.Type) {
			warnings = append(warnings, domain.CompatibilityWarning{
				HookID:   rh.Hook.ID,
				HookName: rh.Hook.Name,
				Code:     "unsupported_handler",
				Message:  fmt.Sprintf("agent %s does not support handler type %q", a.id, handler.Type),
			})
			continue
		}

		compiledMatcher := domain.ExpandCapabilities(a.id, matcher.Capabilities, matcher.Pattern)
		mergedEnv := mergeMaps(rh.Hook.Env, rh.SecretEnv)
		mergedHeaders := mergeMaps(handler.Headers, rh.SecretHeaders)

		var target string
		var safeTarget string
		rawObj := map[string]any{
			"type": string(handler.Type),
		}
		switch handler.Type {
		case domain.HandlerCommand:
			baseCmd := adaptCommandForOS(handler.Command, rh.HookDir, rh.Scripts, targetOS)
			expandedCmd := domain.ExpandHookDir(baseCmd, rh.HookDir)
			safeTarget = expandedCmd
			if len(mergedEnv) > 0 && !a.openClaw {
				expandedCmd = prependInlineEnv(mergedEnv, expandedCmd, targetOS)
			}
			target = expandedCmd
			rawObj["command"] = expandedCmd
			if a.openClaw && len(mergedEnv) > 0 {
				rawObj["env"] = mergedEnv
			}
		case domain.HandlerHTTP:
			target = handler.URL
			safeTarget = handler.URL
			rawObj["url"] = handler.URL
			if len(mergedHeaders) > 0 {
				rawObj["headers"] = mergedHeaders
			}
		case domain.HandlerPrompt:
			target = handler.Prompt
			safeTarget = handler.Prompt
			rawObj["prompt"] = handler.Prompt
		}
		if handler.TimeoutSec > 0 {
			rawObj["timeout"] = handler.TimeoutSec
		}
		if a.id == "codex" && handler.FailClosed {
			rawObj["failClosed"] = true
		}

		sig := computeObjectSignature(nativeEv, compiledMatcher, handler.Type, target, rawObj)
		desired = append(desired, nativeEntry{
			NativeEvent: nativeEv,
			Matcher:     compiledMatcher,
			HandlerType: handler.Type,
			Target:      target,
			SafeTarget:  safeTarget,
			Signature:   sig,
			RawObject:   rawObj,
			HookID:      rh.Hook.ID,
			HookName:    rh.Hook.Name,
		})
	}
	return desired, warnings
}

// adaptCommandForOS converts `sh "${HOOK_DIR}/scripts/<name>.sh"` to PowerShell
// when targeting Windows and a matching `<name>.ps1` companion script exists in the bundle.
func adaptCommandForOS(cmd, hookDir string, scripts []string, targetOS string) string {
	if targetOS != "windows" {
		return cmd
	}
	trimmed := strings.TrimSpace(cmd)
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "sh ") && !strings.HasPrefix(lower, "bash ") {
		return cmd
	}
	for _, sc := range scripts {
		if !strings.HasSuffix(strings.ToLower(sc), ".sh") {
			continue
		}
		ps1 := strings.TrimSuffix(sc, path.Ext(sc)) + ".ps1"
		hasPS1 := false
		for _, cand := range scripts {
			if strings.EqualFold(cand, ps1) {
				hasPS1 = true
				ps1 = cand
				break
			}
		}
		if !hasPS1 {
			continue
		}
		if strings.Contains(trimmed, "scripts/"+sc) || strings.Contains(trimmed, `scripts\`+sc) {
			return fmt.Sprintf(`powershell -NoProfile -ExecutionPolicy Bypass -File "${HOOK_DIR}\scripts\%s"`, ps1)
		}
	}
	return cmd
}

func computeObjectSignature(nativeEvent, matcher string, ht domain.HookHandlerType, target string, rawObj map[string]any) string {
	var extras []string
	if t, ok := asInt(rawObj["timeout"]); ok && t > 0 {
		extras = append(extras, "timeout="+strconv.Itoa(t))
	} else if t, ok := asInt(rawObj["timeoutSec"]); ok && t > 0 {
		extras = append(extras, "timeout="+strconv.Itoa(t))
	}
	if fc, ok := rawObj["failClosed"].(bool); ok && fc {
		extras = append(extras, "failClosed=true")
	}
	if hdrs := extractStringMap(rawObj["headers"]); len(hdrs) > 0 {
		extras = append(extras, "headers="+domain.CanonicalMapDigest(hdrs))
	}
	if env := extractStringMap(rawObj["env"]); len(env) > 0 {
		extras = append(extras, "env="+domain.CanonicalMapDigest(env))
	}
	return domain.ComputeEntrySignature(nativeEvent, matcher, string(ht), target, extras...)
}

func (a *jsonHooksDialect) extractEntries(root map[string]any) []nativeEntry {
	var out []nativeEntry
	hooksObj, ok := root["hooks"].(map[string]any)
	if !ok || hooksObj == nil {
		return out
	}

	if a.openClaw {
		entriesArr, _ := hooksObj["entries"].([]any)
		for _, item := range entriesArr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			ev := stringVal(m["event"])
			matcher := stringVal(m["matcher"])
			ht, target := extractHandlerTarget(m)
			if ev == "" || target == "" {
				continue
			}
			out = append(out, nativeEntry{
				NativeEvent: ev,
				Matcher:     matcher,
				HandlerType: ht,
				Target:      target,
				SafeTarget:  redactInlineEnvValues(target),
				Signature:   computeObjectSignature(ev, matcher, ht, target, m),
				RawObject:   m,
			})
		}
		return out
	}

	events := make([]string, 0, len(hooksObj))
	for ev := range hooksObj {
		events = append(events, ev)
	}
	sort.Strings(events)

	for _, ev := range events {
		arr, ok := hooksObj[ev].([]any)
		if !ok {
			continue
		}
		for _, groupItem := range arr {
			groupMap, ok := groupItem.(map[string]any)
			if !ok {
				continue
			}
			matcher := stringVal(groupMap["matcher"])
			if nested, hasNested := groupMap["hooks"].([]any); hasNested {
				for _, hItem := range nested {
					hm, ok := hItem.(map[string]any)
					if !ok {
						continue
					}
					ht, target := extractHandlerTarget(hm)
					if target == "" {
						continue
					}
					out = append(out, nativeEntry{
						NativeEvent: ev,
						Matcher:     matcher,
						HandlerType: ht,
						Target:      target,
						SafeTarget:  redactInlineEnvValues(target),
						Signature:   computeObjectSignature(ev, matcher, ht, target, hm),
						RawObject:   hm,
					})
				}
				continue
			}
			ht, target := extractHandlerTarget(groupMap)
			if target == "" {
				continue
			}
			// Strip top-level matcher from flat object so re-serialization into a group doesn't duplicate "matcher".
			cleaned := cloneMap(groupMap)
			delete(cleaned, "matcher")
			out = append(out, nativeEntry{
				NativeEvent: ev,
				Matcher:     matcher,
				HandlerType: ht,
				Target:      target,
				SafeTarget:  redactInlineEnvValues(target),
				Signature:   computeObjectSignature(ev, matcher, ht, target, cleaned),
				RawObject:   cleaned,
			})
		}
	}
	return out
}

func (a *jsonHooksDialect) applyEntriesToRoot(root map[string]any, entries []nativeEntry) {
	if a.copilotFmt {
		root["version"] = 1
	}

	if a.openClaw {
		hooksObj, ok := root["hooks"].(map[string]any)
		if !ok || hooksObj == nil {
			hooksObj = map[string]any{}
			root["hooks"] = hooksObj
		}
		out := make([]any, 0, len(entries))
		for _, e := range entries {
			obj := cloneMap(e.RawObject)
			obj["event"] = e.NativeEvent
			if e.Matcher != "" {
				obj["matcher"] = e.Matcher
			}
			out = append(out, obj)
		}
		hooksObj["entries"] = out
		return
	}

	byEvent := map[string][]nativeEntry{}
	eventOrder := make([]string, 0)
	for _, e := range entries {
		if _, exists := byEvent[e.NativeEvent]; !exists {
			eventOrder = append(eventOrder, e.NativeEvent)
		}
		byEvent[e.NativeEvent] = append(byEvent[e.NativeEvent], e)
	}
	sort.Strings(eventOrder)

	hooksMap := make(map[string]any, len(eventOrder))
	for _, ev := range eventOrder {
		matcherOrder := make([]string, 0)
		byMatcher := map[string][]any{}
		for _, e := range byEvent[ev] {
			if _, exists := byMatcher[e.Matcher]; !exists {
				matcherOrder = append(matcherOrder, e.Matcher)
			}
			obj := cloneMap(e.RawObject)
			delete(obj, "matcher")
			byMatcher[e.Matcher] = append(byMatcher[e.Matcher], obj)
		}
		groups := make([]any, 0, len(matcherOrder))
		for _, m := range matcherOrder {
			grp := map[string]any{
				"hooks": byMatcher[m],
			}
			if m != "" {
				grp["matcher"] = m
			}
			groups = append(groups, grp)
		}
		hooksMap[ev] = groups
	}

	if len(hooksMap) == 0 {
		delete(root, "hooks")
	} else {
		root["hooks"] = hooksMap
	}
}

func (a *jsonHooksDialect) readRoot(configPath string) (map[string]any, bool, error) {
	data, err := os.ReadFile(configPath)
	if os.IsNotExist(err) {
		return map[string]any{}, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", configPath, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return map[string]any{}, true, nil
	}
	payload := data
	if a.allowJSON5 {
		normalized, normErr := json5util.NormalizeToJSON(data)
		if normErr != nil {
			return nil, true, fmt.Errorf("parse %s: %w", configPath, normErr)
		}
		payload = normalized
	}
	root := map[string]any{}
	if err := json.Unmarshal(payload, &root); err != nil {
		return nil, true, fmt.Errorf("parse %s (refusing to overwrite malformed config): %w", configPath, err)
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, true, nil
}

func (a *jsonHooksDialect) writeRoot(configPath, backupDir, agentName string, root map[string]any) error {
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", configPath, err)
	}
	return configfile.WriteAtomicWithBackup(configPath, append(out, '\n'), backupDir, agentName, 0o600)
}

func extractHandlerTarget(m map[string]any) (domain.HookHandlerType, string) {
	ht := domain.HookHandlerType(strings.ToLower(strings.TrimSpace(stringVal(m["type"]))))
	if ht == "" {
		if stringVal(m["url"]) != "" {
			ht = domain.HandlerHTTP
		} else if stringVal(m["prompt"]) != "" {
			ht = domain.HandlerPrompt
		} else {
			ht = domain.HandlerCommand
		}
	}
	switch ht {
	case domain.HandlerHTTP:
		return domain.HandlerHTTP, stringVal(m["url"])
	case domain.HandlerPrompt:
		return domain.HandlerPrompt, stringVal(m["prompt"])
	default:
		cmd := stringVal(m["command"])
		if cmd == "" {
			cmd = stringVal(m["bash"])
		}
		return domain.HandlerCommand, cmd
	}
}

func extractStringMap(raw any) map[string]string {
	switch m := raw.(type) {
	case map[string]string:
		if len(m) == 0 {
			return nil
		}
		out := make(map[string]string, len(m))
		for k, v := range m {
			out[k] = v
		}
		return out
	case map[string]any:
		if len(m) == 0 {
			return nil
		}
		out := make(map[string]string, len(m))
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	default:
		return nil
	}
}

// prependInlineEnv safely injects validated environment variables into a shell command.
// On POSIX, wraps with `env K='V' sh -c '<cmd>'` so builtins and compound commands work cleanly.
// On Windows, emits `cmd.exe`-compatible `set "K=V" && <cmd>`.
func prependInlineEnv(env map[string]string, cmd, targetOS string) string {
	keys := make([]string, 0, len(env))
	for k := range env {
		if domain.IsValidEnvKey(k) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return cmd
	}
	sort.Strings(keys)

	if targetOS == "windows" {
		parts := make([]string, 0, len(keys)+1)
		for _, k := range keys {
			val := strings.ReplaceAll(env[k], `"`, `\"`)
			parts = append(parts, fmt.Sprintf(`set "%s=%s"`, k, val))
		}
		parts = append(parts, cmd)
		return strings.Join(parts, " && ")
	}

	parts := make([]string, 0, len(keys)+4)
	parts = append(parts, "env")
	for _, k := range keys {
		escaped := strings.ReplaceAll(env[k], `'`, `'\''`)
		parts = append(parts, fmt.Sprintf("%s='%s'", k, escaped))
	}
	escapedCmd := strings.ReplaceAll(cmd, `'`, `'\''`)
	parts = append(parts, "sh", "-c", fmt.Sprintf("'%s'", escapedCmd))
	return strings.Join(parts, " ")
}

func mergeMaps(base, extra map[string]string) map[string]string {
	if len(base) == 0 && len(extra) == 0 {
		return nil
	}
	out := make(map[string]string, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func cloneMap(raw any) map[string]any {
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func stringVal(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	default:
		return 0, false
	}
}
