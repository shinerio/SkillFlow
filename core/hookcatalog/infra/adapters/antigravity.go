package adapters

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/shinerio/skillflow/core/hookcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
)

// AntigravityHooksAdapter implements the official Antigravity hooks.json schema
// (~/.gemini/config/hooks.json and .agents/hooks.json):
//
//   - Top-level JSON keys are named hook IDs (no outer "hooks" wrapper).
//   - PreToolUse and PostToolUse use grouped entries: [{ "matcher": "...", "hooks": [handler...] }].
//   - SessionStart, PreInvocation, PostInvocation, and Stop use flat handler arrays: [handler...].
//   - Only "command" handlers are supported; non-zero exit codes fail open, so blocking uses
//     exit 0 + strict camelCase stdout JSON ({decision: "deny"|"continue", reason: "..."}).
type AntigravityHooksAdapter struct {
	capability domain.AgentCapability
	eventMap   map[domain.HookEvent]string
	reverseMap map[string]domain.HookEvent
}

var antigravityGroupedEvents = map[string]bool{
	"PreToolUse":  true,
	"PostToolUse": true,
}

var antigravityKnownEventKeys = map[string]bool{
	"SessionStart":   true,
	"PreToolUse":     true,
	"PostToolUse":    true,
	"PreInvocation":  true,
	"PostInvocation": true,
	"Stop":           true,
}

func NewAntigravityHooksAdapter() *AntigravityHooksAdapter {
	evMap := map[domain.HookEvent]string{
		domain.EventSessionStart: "SessionStart",
		domain.EventPreToolUse:   "PreToolUse",
		domain.EventPostToolUse:  "PostToolUse",
		domain.EventStop:         "Stop",
	}
	rev := make(map[string]domain.HookEvent, len(evMap))
	for k, v := range evMap {
		rev[strings.ToLower(v)] = k
	}
	return &AntigravityHooksAdapter{
		capability: domain.AgentCapability{
			AgentKind:     "antigravity",
			Maturity:      domain.MaturityVerified,
			SupportsHooks: true,
			SupportedEvents: []domain.HookEvent{
				domain.EventSessionStart,
				domain.EventPreToolUse,
				domain.EventPostToolUse,
				domain.EventStop,
			},
			SupportedHandlers: []domain.HookHandlerType{domain.HandlerCommand},
			BlockingSemantics: `exit 0 + stdout JSON {"decision":"deny"|"continue","reason":"..."} (non-zero exit fails open)`,
			Notes:             "Verified adapter for ~/.gemini/config/hooks.json (top-level named hook map; grouped PreToolUse/PostToolUse, flat SessionStart/Stop).",
		},
		eventMap:   evMap,
		reverseMap: rev,
	}
}

func (a *AntigravityHooksAdapter) Dialect() string {
	return "antigravity"
}

func (a *AntigravityHooksAdapter) Capability() domain.AgentCapability {
	return a.capability
}

type agNamedEntry struct {
	NamedKey string
	Entry    nativeEntry
}

func (a *AntigravityHooksAdapter) ReadHooks(configPath string) ([]domain.ObservedNativeHook, error) {
	if strings.TrimSpace(configPath) == "" {
		return nil, nil
	}
	var out []domain.ObservedNativeHook
	err := configfile.WithPathLock(configPath, func() error {
		root, exists, err := readJSONRoot(configPath)
		if err != nil || !exists {
			return err
		}
		entries := a.extractNamedEntries(root)
		out = make([]domain.ObservedNativeHook, 0, len(entries))
		for _, item := range entries {
			e := item.Entry
			obs := domain.ObservedNativeHook{
				NativeEvent:    e.NativeEvent,
				CanonicalEvent: a.reverseMap[strings.ToLower(e.NativeEvent)],
				Matcher:        e.Matcher,
				HandlerType:    e.HandlerType,
				Command:        e.Target,
				Signature:      e.Signature,
			}
			if raw, ok := e.RawObject.(map[string]any); ok {
				if t, ok := asInt(raw["timeout"]); ok {
					obs.TimeoutSec = t
				}
			}
			out = append(out, obs)
		}
		return nil
	})
	return out, err
}

func (a *AntigravityHooksAdapter) ApplyHooks(req gateway.ApplyRequest) (*gateway.ApplyResult, error) {
	if strings.TrimSpace(req.ConfigPath) == "" {
		return nil, fmt.Errorf("antigravity hooks config path is empty")
	}
	desired, warnings := a.compileDesired(req)
	var res *gateway.ApplyResult
	err := configfile.WithPathLock(req.ConfigPath, func() error {
		root, exists, err := readJSONRoot(req.ConfigPath)
		if err != nil {
			return err
		}
		beforeBytes, _ := json.Marshal(root)

		existingNamed := a.extractNamedEntries(root)
		existingFlat := make([]nativeEntry, 0, len(existingNamed))
		namedKeyBySig := make(map[string]string, len(existingNamed))
		for _, item := range existingNamed {
			existingFlat = append(existingFlat, item.Entry)
			namedKeyBySig[item.Entry.Signature] = item.NamedKey
		}

		outcome := planSurgicalReconcile(
			req.AgentName, existingFlat, desired, req.PrevManaged, req.PreserveHookIDs, req.ForceOverwrite,
		)
		finalEntries := append(append([]nativeEntry{}, outcome.KeptUnmanaged...), outcome.DesiredToWrite...)
		newSigs := outcome.NextManaged
		conflicts := outcome.Conflicts

		// Rebuild top-level named hooks map while preserving every untouched unmanaged named hook verbatim.
		managedPrevSigs := make(map[string]bool, len(req.PrevManaged))
		for _, ps := range req.PrevManaged {
			managedPrevSigs[ps.Signature] = true
		}
		newManagedSigs := make(map[string]domain.ManagedSignature, len(newSigs))
		for _, ms := range newSigs {
			newManagedSigs[ms.Signature] = ms
		}

		// Start from a shallow clone of existing root, removing entries that were managed by SkillFlow
		// so unmanaged user named hooks (and their disabled flags or PreInvocation/PostInvocation blocks) remain intact.
		nextRoot := make(map[string]any, len(root))
		for k, v := range root {
			spec, ok := v.(map[string]any)
			if !ok {
				nextRoot[k] = v
				continue
			}
			// Check whether this named hook had any entry that was managed (or overwritten as drift).
			kept := a.stripManagedFromNamedSpec(spec, managedPrevSigs, finalEntries)
			if kept != nil {
				nextRoot[k] = kept
			}
		}

		// Insert all desired / preserved managed entries grouped by their hook ID (or preserved named key).
		managedByKey := map[string][]nativeEntry{}
		managedKeyOrder := make([]string, 0)
		for _, e := range finalEntries {
			ms, isManaged := newManagedSigs[e.Signature]
			if !isManaged {
				continue
			}
			// If this entry already existed under an unmanaged spec that was preserved above, don't duplicate.
			if prevKey, existed := namedKeyBySig[e.Signature]; existed {
				if _, stillInRoot := nextRoot[prevKey]; stillInRoot && !managedPrevSigs[e.Signature] {
					continue
				}
			}
			key := ms.HookID
			if key == "" {
				key = e.HookID
			}
			if key == "" {
				key = "skillflow-hook"
			}
			// Avoid clobbering an unmanaged user named hook with the same top-level key.
			if _, collision := nextRoot[key]; collision {
				key = "sf-" + key
			}
			if _, exists := managedByKey[key]; !exists {
				managedKeyOrder = append(managedKeyOrder, key)
			}
			managedByKey[key] = append(managedByKey[key], e)
		}
		sort.Strings(managedKeyOrder)
		for _, key := range managedKeyOrder {
			nextRoot[key] = a.buildNamedSpec(managedByKey[key])
		}

		afterBytes, _ := json.Marshal(nextRoot)
		changed := !exists || !bytes.Equal(beforeBytes, afterBytes)
		if !req.DryRun && changed {
			if err := writeJSONRoot(req.ConfigPath, req.BackupDir, req.AgentName, nextRoot); err != nil {
				return err
			}
		}
		res = &gateway.ApplyResult{
			ManagedSignatures: newSigs,
			Conflicts:         conflicts,
			Warnings:          warnings,
			HasFileChanges:    changed,
		}
		return nil
	})
	return res, err
}

func (a *AntigravityHooksAdapter) compileDesired(req gateway.ApplyRequest) ([]nativeEntry, []domain.CompatibilityWarning) {
	targetOS := strings.ToLower(strings.TrimSpace(req.TargetOS))
	if targetOS == "" {
		targetOS = runtime.GOOS
	}
	desired := make([]nativeEntry, 0, len(req.Desired))
	warnings := make([]domain.CompatibilityWarning, 0)

	for _, rh := range req.Desired {
		if !rh.Hook.Enabled {
			continue
		}
		ev, matcher, handler, enabled := rh.Hook.EffectiveForAgent(req.AgentName, "antigravity")
		if !enabled {
			continue
		}
		if rh.HasSecrets() && !req.AllowSecretPush {
			warnings = append(warnings, domain.CompatibilityWarning{
				HookID:   rh.Hook.ID,
				HookName: rh.Hook.Name,
				Code:     "secret_push_blocked",
				Message:  fmt.Sprintf("hook %q contains secrets and secret push is disabled for this target", rh.Hook.Name),
			})
			continue
		}
		nativeEv, ok := a.eventMap[ev]
		if !ok {
			warnings = append(warnings, domain.CompatibilityWarning{
				HookID:   rh.Hook.ID,
				HookName: rh.Hook.Name,
				Code:     "unsupported_event",
				Message:  fmt.Sprintf("antigravity does not support event %q", ev),
			})
			continue
		}
		if !a.capability.SupportsHandler(handler.Type) {
			warnings = append(warnings, domain.CompatibilityWarning{
				HookID:   rh.Hook.ID,
				HookName: rh.Hook.Name,
				Code:     "unsupported_handler",
				Message:  fmt.Sprintf("antigravity only supports command handlers (got %q)", handler.Type),
			})
			continue
		}

		compiledMatcher := ""
		if antigravityGroupedEvents[nativeEv] {
			compiledMatcher = domain.ExpandCapabilities("antigravity", matcher.Capabilities, matcher.Pattern)
		}
		mergedEnv := mergeMaps(rh.Hook.Env, rh.SecretEnv)
		baseCmd := adaptCommandForOS(handler.Command, rh.HookDir, rh.Scripts, targetOS)
		expandedCmd := domain.ExpandHookDir(baseCmd, rh.HookDir)
		safeTarget := expandedCmd
		if len(mergedEnv) > 0 {
			expandedCmd = prependInlineEnv(mergedEnv, expandedCmd, targetOS)
		}
		rawObj := map[string]any{
			"type":    "command",
			"command": expandedCmd,
		}
		if handler.TimeoutSec > 0 {
			rawObj["timeout"] = handler.TimeoutSec
		}

		sig := computeObjectSignature(nativeEv, compiledMatcher, domain.HandlerCommand, expandedCmd, rawObj)
		desired = append(desired, nativeEntry{
			NativeEvent: nativeEv,
			Matcher:     compiledMatcher,
			HandlerType: domain.HandlerCommand,
			Target:      expandedCmd,
			SafeTarget:  safeTarget,
			Signature:   sig,
			RawObject:   rawObj,
			HookID:      rh.Hook.ID,
			HookName:    rh.Hook.Name,
		})
	}
	return desired, warnings
}

func (a *AntigravityHooksAdapter) extractNamedEntries(root map[string]any) []agNamedEntry {
	keys := make([]string, 0, len(root))
	for k := range root {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out []agNamedEntry
	for _, namedKey := range keys {
		spec, ok := root[namedKey].(map[string]any)
		if !ok {
			continue
		}
		evKeys := make([]string, 0, len(spec))
		for ek := range spec {
			if antigravityKnownEventKeys[ek] {
				evKeys = append(evKeys, ek)
			}
		}
		sort.Strings(evKeys)
		for _, ev := range evKeys {
			arr, ok := spec[ev].([]any)
			if !ok {
				continue
			}
			for _, item := range arr {
				obj, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if antigravityGroupedEvents[ev] {
					matcher := stringVal(obj["matcher"])
					if inner, ok := obj["hooks"].([]any); ok {
						for _, hItem := range inner {
							hm, ok := hItem.(map[string]any)
							if !ok {
								continue
							}
							ht, target := extractHandlerTarget(hm)
							if target == "" {
								continue
							}
							out = append(out, agNamedEntry{
								NamedKey: namedKey,
								Entry: nativeEntry{
									NativeEvent: ev,
									Matcher:     matcher,
									HandlerType: ht,
									Target:      target,
									SafeTarget:  redactInlineEnvValues(target),
									Signature:   computeObjectSignature(ev, matcher, ht, target, hm),
									RawObject:   hm,
								},
							})
						}
						continue
					}
				}
				// Flat handler array (SessionStart, PreInvocation, PostInvocation, Stop).
				ht, target := extractHandlerTarget(obj)
				if target == "" {
					continue
				}
				out = append(out, agNamedEntry{
					NamedKey: namedKey,
					Entry: nativeEntry{
						NativeEvent: ev,
						Matcher:     "",
						HandlerType: ht,
						Target:      target,
						SafeTarget:  redactInlineEnvValues(target),
						Signature:   computeObjectSignature(ev, "", ht, target, obj),
						RawObject:   obj,
					},
				})
			}
		}
	}
	return out
}

// stripManagedFromNamedSpec removes entries that belong to SkillFlow (previous managed sigs
// or entries removed/replaced during reconcile) from an existing named hook spec.
// Returns nil when the named hook has no remaining unmanaged entries.
func (a *AntigravityHooksAdapter) stripManagedFromNamedSpec(spec map[string]any, prevManagedSigs map[string]bool, finalEntries []nativeEntry) map[string]any {
	finalSigSet := make(map[string]bool, len(finalEntries))
	for _, e := range finalEntries {
		finalSigSet[e.Signature] = true
	}

	next := cloneMap(spec)
	hasAnyEventHandler := false
	for ev := range antigravityKnownEventKeys {
		rawArr, ok := spec[ev].([]any)
		if !ok {
			continue
		}
		if antigravityGroupedEvents[ev] {
			keptGroups := make([]any, 0, len(rawArr))
			for _, gItem := range rawArr {
				gm, ok := gItem.(map[string]any)
				if !ok {
					continue
				}
				matcher := stringVal(gm["matcher"])
				inner, ok := gm["hooks"].([]any)
				if !ok {
					continue
				}
				keptInner := make([]any, 0, len(inner))
				for _, hItem := range inner {
					hm, ok := hItem.(map[string]any)
					if !ok {
						continue
					}
					ht, target := extractHandlerTarget(hm)
					sig := computeObjectSignature(ev, matcher, ht, target, hm)
					if prevManagedSigs[sig] || !finalSigSet[sig] {
						continue
					}
					keptInner = append(keptInner, hm)
				}
				if len(keptInner) > 0 {
					grp := cloneMap(gm)
					grp["hooks"] = keptInner
					keptGroups = append(keptGroups, grp)
					hasAnyEventHandler = true
				}
			}
			if len(keptGroups) == 0 {
				delete(next, ev)
			} else {
				next[ev] = keptGroups
			}
		} else {
			keptFlat := make([]any, 0, len(rawArr))
			for _, hItem := range rawArr {
				hm, ok := hItem.(map[string]any)
				if !ok {
					continue
				}
				ht, target := extractHandlerTarget(hm)
				sig := computeObjectSignature(ev, "", ht, target, hm)
				if prevManagedSigs[sig] || !finalSigSet[sig] {
					continue
				}
				keptFlat = append(keptFlat, hm)
				hasAnyEventHandler = true
			}
			if len(keptFlat) == 0 {
				delete(next, ev)
			} else {
				next[ev] = keptFlat
			}
		}
	}
	if !hasAnyEventHandler {
		return nil
	}
	return next
}

func (a *AntigravityHooksAdapter) buildNamedSpec(entries []nativeEntry) map[string]any {
	spec := map[string]any{
		"enabled": true,
	}
	byEvent := map[string][]nativeEntry{}
	for _, e := range entries {
		byEvent[e.NativeEvent] = append(byEvent[e.NativeEvent], e)
	}
	evKeys := make([]string, 0, len(byEvent))
	for k := range byEvent {
		evKeys = append(evKeys, k)
	}
	sort.Strings(evKeys)

	for _, ev := range evKeys {
		list := byEvent[ev]
		if antigravityGroupedEvents[ev] {
			matcherOrder := make([]string, 0)
			byMatcher := map[string][]any{}
			for _, e := range list {
				if _, ok := byMatcher[e.Matcher]; !ok {
					matcherOrder = append(matcherOrder, e.Matcher)
				}
				obj := cloneMap(e.RawObject)
				delete(obj, "matcher")
				byMatcher[e.Matcher] = append(byMatcher[e.Matcher], obj)
			}
			groups := make([]any, 0, len(matcherOrder))
			for _, m := range matcherOrder {
				grp := map[string]any{"hooks": byMatcher[m]}
				if m != "" {
					grp["matcher"] = m
				} else {
					grp["matcher"] = "*"
				}
				groups = append(groups, grp)
			}
			spec[ev] = groups
		} else {
			flat := make([]any, 0, len(list))
			for _, e := range list {
				obj := cloneMap(e.RawObject)
				delete(obj, "matcher")
				flat = append(flat, obj)
			}
			spec[ev] = flat
		}
	}
	return spec
}

func readJSONRoot(configPath string) (map[string]any, bool, error) {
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
	root := map[string]any{}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, true, fmt.Errorf("parse %s (refusing to overwrite malformed config): %w", configPath, err)
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, true, nil
}

func writeJSONRoot(configPath, backupDir, agentName string, root map[string]any) error {
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", configPath, err)
	}
	return configfile.WriteAtomicWithBackup(configPath, append(out, '\n'), backupDir, agentName, 0o600)
}

func computeCopilotSignature(nativeEvent string, rawObj map[string]any) string {
	bashCmd := stringVal(rawObj["bash"])
	psCmd := stringVal(rawObj["powershell"])
	var extras []string
	if psCmd != "" {
		extras = append(extras, "ps="+psCmd)
	}
	if t, ok := asInt(rawObj["timeoutSec"]); ok && t > 0 {
		extras = append(extras, "timeout="+strconv.Itoa(t))
	}
	return domain.ComputeEntrySignature(nativeEvent, "", string(domain.HandlerCommand), bashCmd, extras...)
}
