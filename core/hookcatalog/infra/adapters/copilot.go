package adapters

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/shinerio/skillflow/core/hookcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
)

// CopilotHooksAdapter implements the official GitHub Copilot CLI hooks schema
// (~/.copilot/hooks/*.json and .github/hooks/*.json):
//
//   - Top-level: { "version": 1, "hooks": { "<camelCaseEvent>": [ { "type": "command", "bash": "...", "powershell": "...", "timeoutSec": 10 } ] } }
//   - Flat array per event (no matcher/hooks wrapper).
//   - Dual-OS command fields ("bash" for Unix, "powershell" for Windows) and "timeoutSec".
//   - Supported events: sessionStart, sessionEnd, userPromptSubmitted, preToolUse, postToolUse, errorOccurred.
type CopilotHooksAdapter struct {
	capability domain.AgentCapability
	eventMap   map[domain.HookEvent]string
	reverseMap map[string]domain.HookEvent
}

func NewCopilotHooksAdapter() *CopilotHooksAdapter {
	evMap := map[domain.HookEvent]string{
		domain.EventSessionStart:     "sessionStart",
		domain.EventSessionEnd:       "sessionEnd",
		domain.EventUserPromptSubmit: "userPromptSubmitted",
		domain.EventPreToolUse:       "preToolUse",
		domain.EventPostToolUse:      "postToolUse",
		domain.EventError:            "errorOccurred",
	}
	rev := make(map[string]domain.HookEvent, len(evMap))
	for k, v := range evMap {
		rev[strings.ToLower(v)] = k
	}
	return &CopilotHooksAdapter{
		capability: domain.AgentCapability{
			AgentKind:     "copilot",
			Maturity:      domain.MaturityVerified,
			SupportsHooks: true,
			SupportedEvents: []domain.HookEvent{
				domain.EventSessionStart,
				domain.EventSessionEnd,
				domain.EventUserPromptSubmit,
				domain.EventPreToolUse,
				domain.EventPostToolUse,
				domain.EventError,
			},
			SupportedHandlers: []domain.HookHandlerType{domain.HandlerCommand},
			BlockingSemantics: `stdout JSON {"hookSpecificOutput":{"hookEventName":"preToolUse","permissionDecision":"deny"}}`,
			Notes:             "Verified adapter writing versioned drop-in ~/.copilot/hooks/sf-managed.json (flat arrays with bash/powershell and timeoutSec).",
		},
		eventMap:   evMap,
		reverseMap: rev,
	}
}

func (a *CopilotHooksAdapter) Dialect() string {
	return "copilot"
}

func (a *CopilotHooksAdapter) Capability() domain.AgentCapability {
	return a.capability
}

func (a *CopilotHooksAdapter) ReadHooks(configPath string) ([]domain.ObservedNativeHook, error) {
	if strings.TrimSpace(configPath) == "" {
		return nil, nil
	}
	var out []domain.ObservedNativeHook
	err := configfile.WithPathLock(configPath, func() error {
		root, exists, err := readJSONRoot(configPath)
		if err != nil || !exists {
			return err
		}
		entries := a.extractEntries(root)
		out = make([]domain.ObservedNativeHook, 0, len(entries))
		for _, e := range entries {
			obs := domain.ObservedNativeHook{
				NativeEvent:    e.NativeEvent,
				CanonicalEvent: a.reverseMap[strings.ToLower(e.NativeEvent)],
				HandlerType:    domain.HandlerCommand,
				Command:        e.Target,
				Signature:      e.Signature,
			}
			if raw, ok := e.RawObject.(map[string]any); ok {
				if t, ok := asInt(raw["timeoutSec"]); ok {
					obs.TimeoutSec = t
				}
			}
			out = append(out, obs)
		}
		return nil
	})
	return out, err
}

func (a *CopilotHooksAdapter) ApplyHooks(req gateway.ApplyRequest) (*gateway.ApplyResult, error) {
	if strings.TrimSpace(req.ConfigPath) == "" {
		return nil, fmt.Errorf("copilot hooks config path is empty")
	}
	desired, warnings := a.compileDesired(req)
	var res *gateway.ApplyResult
	err := configfile.WithPathLock(req.ConfigPath, func() error {
		root, exists, err := readJSONRoot(req.ConfigPath)
		if err != nil {
			return err
		}
		beforeBytes, _ := json.Marshal(root)
		existing := a.extractEntries(root)
		outcome := planSurgicalReconcile(
			req.AgentName, existing, desired, req.PrevManaged, req.PreserveHookIDs, req.ForceOverwrite,
		)
		finalEntries := append(append([]nativeEntry{}, outcome.KeptUnmanaged...), outcome.DesiredToWrite...)
		a.applyEntriesToRoot(root, finalEntries)
		afterBytes, _ := json.Marshal(root)
		changed := !exists || !bytes.Equal(beforeBytes, afterBytes)
		if !req.DryRun && changed {
			if err := writeJSONRoot(req.ConfigPath, req.BackupDir, req.AgentName, root); err != nil {
				return err
			}
		}
		res = &gateway.ApplyResult{
			ManagedSignatures: outcome.NextManaged,
			Conflicts:         outcome.Conflicts,
			Warnings:          warnings,
			HasFileChanges:    changed,
		}
		return nil
	})
	return res, err
}

func (a *CopilotHooksAdapter) compileDesired(req gateway.ApplyRequest) ([]nativeEntry, []domain.CompatibilityWarning) {
	desired := make([]nativeEntry, 0, len(req.Desired))
	warnings := make([]domain.CompatibilityWarning, 0)

	for _, rh := range req.Desired {
		if !rh.Hook.Enabled {
			continue
		}
		ev, _, handler, enabled := rh.Hook.EffectiveForAgent(req.AgentName, "copilot")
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
				Message:  fmt.Sprintf("copilot CLI does not support event %q", ev),
			})
			continue
		}
		if !a.capability.SupportsHandler(handler.Type) {
			warnings = append(warnings, domain.CompatibilityWarning{
				HookID:   rh.Hook.ID,
				HookName: rh.Hook.Name,
				Code:     "unsupported_handler",
				Message:  fmt.Sprintf("copilot CLI hooks adapter supports command handlers only (got %q)", handler.Type),
			})
			continue
		}

		mergedEnv := mergeMaps(rh.Hook.Env, rh.SecretEnv)
		bashBase := domain.ExpandHookDir(handler.Command, rh.HookDir)
		safeTarget := bashBase
		bashCmd := bashBase
		if len(mergedEnv) > 0 {
			bashCmd = prependInlineEnv(mergedEnv, bashCmd, "linux")
		}

		psBase := domain.ExpandHookDir(adaptCommandForOS(handler.Command, rh.HookDir, rh.Scripts, "windows"), rh.HookDir)
		psCmd := psBase
		if len(mergedEnv) > 0 {
			psCmd = prependInlineEnv(mergedEnv, psCmd, "windows")
		}

		rawObj := map[string]any{
			"type": "command",
			"bash": bashCmd,
		}
		if psCmd != "" {
			rawObj["powershell"] = psCmd
		}
		if handler.TimeoutSec > 0 {
			rawObj["timeoutSec"] = handler.TimeoutSec
		}

		sig := computeCopilotSignature(nativeEv, rawObj)
		desired = append(desired, nativeEntry{
			NativeEvent: nativeEv,
			HandlerType: domain.HandlerCommand,
			Target:      bashCmd,
			SafeTarget:  safeTarget,
			Signature:   sig,
			RawObject:   rawObj,
			HookID:      rh.Hook.ID,
			HookName:    rh.Hook.Name,
		})
	}
	return desired, warnings
}

func (a *CopilotHooksAdapter) extractEntries(root map[string]any) []nativeEntry {
	hooksObj, ok := root["hooks"].(map[string]any)
	if !ok {
		return nil
	}
	events := make([]string, 0, len(hooksObj))
	for ev := range hooksObj {
		events = append(events, ev)
	}
	sort.Strings(events)

	var out []nativeEntry
	for _, ev := range events {
		arr, ok := hooksObj[ev].([]any)
		if !ok {
			continue
		}
		for _, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			cmd := stringVal(m["bash"])
			if cmd == "" {
				cmd = stringVal(m["powershell"])
			}
			if cmd == "" {
				cmd = stringVal(m["command"])
			}
			if cmd == "" {
				continue
			}
			out = append(out, nativeEntry{
				NativeEvent: ev,
				HandlerType: domain.HandlerCommand,
				Target:      cmd,
				SafeTarget:  redactInlineEnvValues(cmd),
				Signature:   computeCopilotSignature(ev, m),
				RawObject:   m,
			})
		}
	}
	return out
}

func (a *CopilotHooksAdapter) applyEntriesToRoot(root map[string]any, entries []nativeEntry) {
	root["version"] = 1
	byEvent := map[string][]any{}
	eventOrder := make([]string, 0)
	for _, e := range entries {
		if _, exists := byEvent[e.NativeEvent]; !exists {
			eventOrder = append(eventOrder, e.NativeEvent)
		}
		byEvent[e.NativeEvent] = append(byEvent[e.NativeEvent], cloneMap(e.RawObject))
	}
	sort.Strings(eventOrder)

	hooksMap := make(map[string]any, len(eventOrder))
	if existingHooks, ok := root["hooks"].(map[string]any); ok {
		for ev, rawVal := range existingHooks {
			arr, ok := rawVal.([]any)
			if !ok {
				if len(byEvent[ev]) == 0 {
					hooksMap[ev] = rawVal
				}
				continue
			}
			var unrecognized []any
			for _, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					unrecognized = append(unrecognized, item)
					continue
				}
				if stringVal(m["bash"]) == "" && stringVal(m["powershell"]) == "" && stringVal(m["command"]) == "" {
					unrecognized = append(unrecognized, cloneMap(m))
				}
			}
			combined := make([]any, 0, len(unrecognized)+len(byEvent[ev]))
			combined = append(combined, unrecognized...)
			combined = append(combined, byEvent[ev]...)
			if len(combined) > 0 || len(arr) == 0 {
				hooksMap[ev] = combined
			}
		}
	}
	for _, ev := range eventOrder {
		if _, exists := hooksMap[ev]; !exists {
			hooksMap[ev] = byEvent[ev]
		}
	}
	root["hooks"] = hooksMap
}
