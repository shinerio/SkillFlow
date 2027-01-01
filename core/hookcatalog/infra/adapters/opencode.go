package adapters

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/shinerio/skillflow/core/hookcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/hookcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
	"github.com/shinerio/skillflow/core/platform/json5util"
)

const (
	openCodePluginsSubdir  = "plugins"
	openCodeBridgeFileName = "skillflow-hooks.ts"
	openCodeManifestName   = "sf-hooks-manifest.json"
)

var openCodeEventMap = map[domain.HookEvent]string{
	domain.EventSessionStart:      "session.created",
	domain.EventSessionEnd:        "session.deleted",
	domain.EventUserPromptSubmit:  "chat.message",
	domain.EventPreToolUse:        "tool.execute.before",
	domain.EventPostToolUse:       "tool.execute.after",
	domain.EventPermissionRequest: "permission.ask",
	domain.EventStop:              "session.idle",
	domain.EventError:             "session.error",
}

type openCodeManifest struct {
	Version int                `json:"version"`
	Rules   []openCodeHookRule `json:"rules"`
}

type openCodeHookRule struct {
	HookID      string            `json:"hookId"`
	Name        string            `json:"name"`
	Event       string            `json:"event"`
	Matcher     string            `json:"matcher,omitempty"`
	HandlerType string            `json:"handlerType"`
	Command     string            `json:"command,omitempty"`
	URL         string            `json:"url,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	TimeoutSec  int               `json:"timeoutSec,omitempty"`
	FailClosed  bool              `json:"failClosed,omitempty"`
	Signature   string            `json:"signature"`
}

type OpenCodeHooksAdapter struct {
	capability domain.AgentCapability
	reverseMap map[string]domain.HookEvent
}

func NewOpenCodeHooksAdapter() *OpenCodeHooksAdapter {
	rev := make(map[string]domain.HookEvent, len(openCodeEventMap))
	for k, v := range openCodeEventMap {
		rev[strings.ToLower(v)] = k
	}
	return &OpenCodeHooksAdapter{
		capability: domain.AgentCapability{
			AgentKind:         "opencode",
			Maturity:          domain.MaturityVerified,
			SupportsHooks:     true,
			SupportedEvents:   domain.AllHookEvents(),
			SupportedHandlers: []domain.HookHandlerType{domain.HandlerCommand, domain.HandlerHTTP},
			BlockingSemantics: "bridge throws on exit 2 / deny; session.idle injects continuation prompt via client.session.prompt",
			Notes:             "Verified adapter generating auto-discovered ~/.config/opencode/plugins/skillflow-hooks.ts + sf-hooks-manifest.json.",
		},
		reverseMap: rev,
	}
}

func (a *OpenCodeHooksAdapter) Dialect() string {
	return "opencode"
}

func (a *OpenCodeHooksAdapter) Capability() domain.AgentCapability {
	return a.capability
}

func (a *OpenCodeHooksAdapter) ReadHooks(configPath string) ([]domain.ObservedNativeHook, error) {
	if strings.TrimSpace(configPath) == "" {
		return nil, nil
	}
	var out []domain.ObservedNativeHook
	err := configfile.WithPathLock(configPath, func() error {
		manifestPath := filepath.Join(filepath.Dir(configPath), openCodePluginsSubdir, openCodeManifestName)
		data, err := os.ReadFile(manifestPath)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		var manifest openCodeManifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			return err
		}
		out = make([]domain.ObservedNativeHook, 0, len(manifest.Rules))
		for _, r := range manifest.Rules {
			ht := domain.HookHandlerType(r.HandlerType)
			sig := r.Signature
			if sig == "" {
				sig = openCodeRuleSignature(r)
			}
			out = append(out, domain.ObservedNativeHook{
				NativeEvent:    r.Event,
				CanonicalEvent: a.reverseMap[strings.ToLower(r.Event)],
				Matcher:        r.Matcher,
				HandlerType:    ht,
				Command:        r.Command,
				URL:            r.URL,
				Headers:        r.Headers,
				Env:            r.Env,
				TimeoutSec:     r.TimeoutSec,
				FailClosed:     r.FailClosed,
				Signature:      sig,
			})
		}
		return nil
	})
	return out, err
}

func openCodeRuleSignature(r openCodeHookRule) string {
	target := r.Command
	if domain.HookHandlerType(r.HandlerType) == domain.HandlerHTTP {
		target = r.URL
	}
	var extras []string
	if r.TimeoutSec > 0 {
		extras = append(extras, "timeout="+strconv.Itoa(r.TimeoutSec))
	}
	if r.FailClosed {
		extras = append(extras, "failClosed=true")
	}
	if len(r.Headers) > 0 {
		extras = append(extras, "headers="+domain.CanonicalMapDigest(r.Headers))
	}
	if len(r.Env) > 0 {
		extras = append(extras, "env="+domain.CanonicalMapDigest(r.Env))
	}
	return domain.ComputeEntrySignature(r.Event, r.Matcher, r.HandlerType, target, extras...)
}

func (a *OpenCodeHooksAdapter) ApplyHooks(req gateway.ApplyRequest) (*gateway.ApplyResult, error) {
	if strings.TrimSpace(req.ConfigPath) == "" {
		return nil, fmt.Errorf("agent %s has no hooks config path configured", req.AgentName)
	}
	targetOS := strings.ToLower(strings.TrimSpace(req.TargetOS))
	if targetOS == "" {
		targetOS = runtime.GOOS
	}

	preserveSet := make(map[string]bool, len(req.PreserveHookIDs))
	for _, id := range req.PreserveHookIDs {
		if strings.TrimSpace(id) != "" {
			preserveSet[strings.TrimSpace(id)] = true
		}
	}

	var warnings []domain.CompatibilityWarning
	compiledRules := make([]openCodeHookRule, 0, len(req.Desired))
	sigs := make([]domain.ManagedSignature, 0, len(req.Desired))

	for _, rh := range req.Desired {
		if preserveSet[rh.Hook.ID] {
			continue
		}
		ev, matcher, handler, enabled := rh.Hook.EffectiveForAgent(req.AgentName, "opencode")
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
		nativeEv, ok := openCodeEventMap[ev]
		if !ok {
			warnings = append(warnings, domain.CompatibilityWarning{
				HookID:   rh.Hook.ID,
				HookName: rh.Hook.Name,
				Code:     "unsupported_event",
				Message:  fmt.Sprintf("opencode bridge does not support event %q", ev),
			})
			continue
		}
		if !a.capability.SupportsHandler(handler.Type) {
			warnings = append(warnings, domain.CompatibilityWarning{
				HookID:   rh.Hook.ID,
				HookName: rh.Hook.Name,
				Code:     "unsupported_handler",
				Message:  fmt.Sprintf("opencode bridge does not support handler type %q", handler.Type),
			})
			continue
		}
		compiledMatcher := domain.ExpandCapabilities("opencode", matcher.Capabilities, matcher.Pattern)
		mergedEnv := mergeMaps(rh.Hook.Env, rh.SecretEnv)
		mergedHeaders := mergeMaps(handler.Headers, rh.SecretHeaders)
		baseCmd := adaptCommandForOS(handler.Command, rh.HookDir, rh.Scripts, targetOS)
		cmd := domain.ExpandHookDir(baseCmd, rh.HookDir)
		safeTarget := cmd
		if handler.Type == domain.HandlerHTTP {
			safeTarget = handler.URL
		}
		rule := openCodeHookRule{
			HookID:      rh.Hook.ID,
			Name:        rh.Hook.Name,
			Event:       nativeEv,
			Matcher:     compiledMatcher,
			HandlerType: string(handler.Type),
			Command:     cmd,
			URL:         handler.URL,
			Headers:     mergedHeaders,
			Env:         mergedEnv,
			TimeoutSec:  handler.TimeoutSec,
			FailClosed:  handler.FailClosed,
		}
		rule.Signature = openCodeRuleSignature(rule)
		compiledRules = append(compiledRules, rule)
		sigs = append(sigs, domain.ManagedSignature{
			HookID:      rh.Hook.ID,
			NativeEvent: nativeEv,
			Matcher:     compiledMatcher,
			HandlerType: string(handler.Type),
			Target:      safeTarget,
			Signature:   rule.Signature,
		})
	}

	relPlugin := openCodePluginsSubdir + "/" + openCodeBridgeFileName
	relManifest := openCodePluginsSubdir + "/" + openCodeManifestName
	bridgeBytes := []byte(openCodeBridgeTemplate)

	var res *gateway.ApplyResult
	err := configfile.WithPathLock(req.ConfigPath, func() error {
		baseDir := filepath.Dir(req.ConfigPath)
		pluginsDir := filepath.Join(baseDir, openCodePluginsSubdir)
		bridgePath := filepath.Join(pluginsDir, openCodeBridgeFileName)
		manifestPath := filepath.Join(pluginsDir, openCodeManifestName)

		// Preserve existing rules belonging to vault-locked hooks (matched by HookID or signature,
		// so a hook renamed while unlocked and later pushed while locked is still preserved).
		preservedHookBySig := make(map[string]string)
		for _, pm := range req.PrevManaged {
			if preserveSet[pm.HookID] && pm.Signature != "" {
				preservedHookBySig[pm.Signature] = pm.HookID
			}
		}
		rules := make([]openCodeHookRule, 0, len(compiledRules)+len(preserveSet))
		if len(preserveSet) > 0 {
			prevBytes, rErr := os.ReadFile(manifestPath)
			if rErr != nil {
				if !os.IsNotExist(rErr) || len(preservedHookBySig) > 0 {
					return fmt.Errorf("read existing opencode manifest to preserve locked hooks: %w", rErr)
				}
			} else if len(strings.TrimSpace(string(prevBytes))) > 0 {
				var prevManifest openCodeManifest
				if uErr := json.Unmarshal(prevBytes, &prevManifest); uErr != nil {
					return fmt.Errorf("parse existing opencode manifest to preserve locked hooks: %w", uErr)
				}
				for _, pr := range prevManifest.Rules {
					matchedID := ""
					if preserveSet[pr.HookID] {
						matchedID = pr.HookID
					} else if renamedID, ok := preservedHookBySig[pr.Signature]; ok {
						matchedID = renamedID
						pr.HookID = renamedID
					}
					if matchedID != "" {
						rules = append(rules, pr)
						safeT := pr.Command
						if domain.HookHandlerType(pr.HandlerType) == domain.HandlerHTTP {
							safeT = pr.URL
						}
						sigs = append(sigs, domain.ManagedSignature{
							HookID:      matchedID,
							NativeEvent: pr.Event,
							Matcher:     pr.Matcher,
							HandlerType: pr.HandlerType,
							Target:      safeT,
							Signature:   pr.Signature,
						})
					}
				}
			}
		}
		rules = append(rules, compiledRules...)

		// OpenCode auto-discovers local plugins from ~/.config/opencode/plugins/*.ts.
		// Accept both JSON and JSONC comments (opencode.json / opencode.jsonc) via json5util.
		// Only touch opencode.json if a legacy ./plugins/skillflow-hooks.ts entry needs cleanup.
		root := map[string]any{}
		configChanged := false
		if data, readErr := os.ReadFile(req.ConfigPath); readErr == nil && len(strings.TrimSpace(string(data))) > 0 {
			normalized, normErr := json5util.NormalizeToJSON(data)
			if normErr != nil {
				return fmt.Errorf("parse %s: %w", req.ConfigPath, normErr)
			}
			if unmErr := json.Unmarshal(normalized, &root); unmErr != nil {
				return fmt.Errorf("parse %s: %w", req.ConfigPath, unmErr)
			}
			for _, field := range []string{"plugin", "plugins"} {
				existingList := readStringSlice(root[field])
				if len(existingList) == 0 {
					continue
				}
				nextList := make([]string, 0, len(existingList))
				removed := false
				for _, item := range existingList {
					if strings.HasSuffix(strings.ReplaceAll(item, `\`, "/"), "/"+openCodeBridgeFileName) {
						removed = true
						continue
					}
					nextList = append(nextList, item)
				}
				if removed {
					configChanged = true
					if len(nextList) == 0 {
						delete(root, field)
					} else {
						root[field] = nextList
					}
				}
			}
		} else if readErr != nil && !os.IsNotExist(readErr) {
			return readErr
		}

		var manifestBytes []byte
		if len(rules) > 0 {
			manifest := openCodeManifest{Version: 1, Rules: rules}
			var mErr error
			manifestBytes, mErr = json.MarshalIndent(manifest, "", "  ")
			if mErr != nil {
				return mErr
			}
			manifestBytes = append(manifestBytes, '\n')
		}

		sidecarChanged := false
		hadSidecars := false
		if len(rules) > 0 {
			prevManifest, _ := os.ReadFile(manifestPath)
			prevBridge, _ := os.ReadFile(bridgePath)
			if !bytes.Equal(prevManifest, manifestBytes) || !bytes.Equal(prevBridge, bridgeBytes) {
				sidecarChanged = true
			}
		} else {
			if _, err := os.Stat(manifestPath); err == nil {
				sidecarChanged = true
				hadSidecars = true
			}
			if _, err := os.Stat(bridgePath); err == nil {
				sidecarChanged = true
				hadSidecars = true
			}
		}

		hasChanges := configChanged || sidecarChanged
		res = &gateway.ApplyResult{
			ManagedSignatures: sigs,
			Warnings:          warnings,
			HasFileChanges:    configChanged,
		}
		if len(rules) > 0 {
			res.SidecarFiles = map[string][]byte{
				relManifest: manifestBytes,
				relPlugin:   bridgeBytes,
			}
		} else if hadSidecars || len(req.PrevManaged) > 0 {
			res.SidecarDeletes = []string{relManifest, relPlugin}
		}

		if req.DryRun || !hasChanges {
			return nil
		}

		if len(rules) > 0 {
			if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
				return fmt.Errorf("create opencode plugins dir: %w", err)
			}
			if err := configfile.WriteAtomicWithBackup(manifestPath, manifestBytes, req.BackupDir, req.AgentName, 0o600); err != nil {
				return err
			}
			if err := configfile.WriteAtomicWithBackup(bridgePath, bridgeBytes, req.BackupDir, req.AgentName, 0o644); err != nil {
				return err
			}
		} else {
			if rmErr := os.Remove(manifestPath); rmErr != nil && !os.IsNotExist(rmErr) {
				return fmt.Errorf("remove opencode manifest %s: %w", manifestPath, rmErr)
			}
			if rmErr := os.Remove(bridgePath); rmErr != nil && !os.IsNotExist(rmErr) {
				return fmt.Errorf("remove opencode bridge %s: %w", bridgePath, rmErr)
			}
		}

		if configChanged {
			out, mErr := json.MarshalIndent(root, "", "  ")
			if mErr != nil {
				return mErr
			}
			if err := configfile.WriteAtomicWithBackup(req.ConfigPath, append(out, '\n'), req.BackupDir, req.AgentName, 0o600); err != nil {
				return err
			}
		}
		return nil
	})
	return res, err
}

func readStringSlice(raw any) []string {
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

const openCodeBridgeTemplate = `// Managed by SkillFlow HookCatalog. Do not edit manually.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

interface HookRule {
  hookId: string;
  name: string;
  event: string;
  matcher?: string;
  handlerType: "command" | "http";
  command?: string;
  url?: string;
  headers?: Record<string, string>;
  env?: Record<string, string>;
  timeoutSec?: number;
  failClosed?: boolean;
}

class HookBlockedError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "HookBlockedError";
  }
}

function loadManifest(): HookRule[] {
  try {
    const dir = dirname(fileURLToPath(import.meta.url));
    const raw = readFileSync(join(dir, "sf-hooks-manifest.json"), "utf8");
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed?.rules) ? parsed.rules : [];
  } catch {
    return [];
  }
}

function matchesTool(rule: HookRule, toolName?: string): boolean {
  if (!rule.matcher) return true;
  if (!toolName) return false;
  try {
    return new RegExp(rule.matcher, "i").test(toolName);
  } catch {
    return false;
  }
}

function responseSignalsDeny(text: string): boolean {
  try {
    const parsed = JSON.parse(text);
    if (
      parsed?.permissionDecision === "deny" ||
      parsed?.decision === "deny" ||
      parsed?.decision === "block"
    ) {
      return true;
    }
  } catch {
    // fallback to string check for non-JSON output
  }
  return (
    text.includes('"permissionDecision":"deny"') ||
    text.includes('"permissionDecision": "deny"') ||
    text.includes('"decision":"block"') ||
    text.includes('"decision": "block"')
  );
}

function extractBlockReason(stdout: string, stderr: string): string {
  try {
    const parsed = JSON.parse(stdout);
    if (typeof parsed?.reason === "string" && parsed.reason.trim()) {
      return parsed.reason.trim();
    }
    if (typeof parsed?.permissionDecisionReason === "string" && parsed.permissionDecisionReason.trim()) {
      return parsed.permissionDecisionReason.trim();
    }
  } catch {
    // plain text output
  }
  return stderr.trim() || stdout.trim() || "exit 2";
}

async function runRules(eventName: string, payload: Record<string, unknown>, toolName?: string) {
  const rules = loadManifest().filter((r) => r.event === eventName && matchesTool(r, toolName));
  const stdinJson = JSON.stringify({ event: eventName, tool_name: toolName, ...payload });
  for (const rule of rules) {
    const timeoutMs = Math.min(Math.max((rule.timeoutSec || 10) * 1000, 1000), 600000);
    if (rule.handlerType === "http" && rule.url) {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), timeoutMs);
      let blockedMessage: string | null = null;
      try {
        const res = await fetch(rule.url, {
          method: "POST",
          headers: { "content-type": "application/json", ...(rule.headers || {}) },
          body: stdinJson,
          signal: controller.signal,
        });
        const text = await res.text();
        if (res.status === 403 || responseSignalsDeny(text)) {
          blockedMessage = "Blocked by SkillFlow hook " + rule.name + ": " + text;
        }
      } catch (err) {
        if (rule.failClosed) throw err;
      } finally {
        clearTimeout(timer);
      }
      if (blockedMessage) {
        throw new HookBlockedError(blockedMessage);
      }
      continue;
    }
    if (rule.handlerType === "command" && rule.command) {
      const res = spawnSync(rule.command, {
        shell: true,
        input: stdinJson,
        encoding: "utf8",
        timeout: timeoutMs,
        env: { ...process.env, ...(rule.env || {}) },
      });
      const stdout = String(res.stdout || "");
      const stderr = String(res.stderr || "");
      if (res.status === 2 || responseSignalsDeny(stdout)) {
        throw new HookBlockedError(extractBlockReason(stdout, stderr));
      }
      if (res.status !== 0 && rule.failClosed) {
        throw new Error("SkillFlow hook " + rule.name + " failed (failClosed): " + (stderr.trim() || "exit " + res.status));
      }
    }
  }
}

function extractSessionID(payload: Record<string, unknown>): string {
  const props = (payload?.properties && typeof payload.properties === "object")
    ? (payload.properties as Record<string, unknown>)
    : payload;
  return String(props?.sessionID || props?.sessionId || props?.id || "");
}

const idleContinuationRounds = new Map<string, number>();
const MAX_IDLE_CONTINUATIONS = 5;

export const SkillFlowHooksPlugin = async (ctx?: {
  client?: { session?: { prompt?: (args: Record<string, unknown>) => Promise<unknown> } };
}) => ({
  // Passive lifecycle events are dispatched via the unified OpenCode event hook.
  event: async ({ event }: { event?: { type?: string; properties?: Record<string, unknown> } }) => {
    const evType = String(event?.type || "");
    if (!evType) return;
    const payload: Record<string, unknown> = {
      type: evType,
      properties: event?.properties || {},
    };
    const sid = extractSessionID(payload);
    if (evType === "session.deleted" && sid) {
      idleContinuationRounds.delete(sid);
    }
    if (evType === "session.idle") {
      try {
        await runRules("session.idle", payload);
      } catch (err) {
        if (err instanceof HookBlockedError) {
          const promptFn = ctx?.client?.session?.prompt;
          const round = sid ? (idleContinuationRounds.get(sid) || 0) : 0;
          if (sid && typeof promptFn === "function" && round < MAX_IDLE_CONTINUATIONS) {
            idleContinuationRounds.set(sid, round + 1);
            await promptFn({
              path: { id: sid },
              body: { parts: [{ type: "text", text: err.message }] },
            });
            return;
          }
        }
        throw err;
      }
      return;
    }
    if (evType === "session.created" || evType === "session.deleted" || evType === "session.error") {
      await runRules(evType, payload);
    }
  },
  // Active functional hooks remain top-level handlers in OpenCode's plugin SDK.
  "chat.message": async (input: Record<string, unknown>) => {
    const sid = extractSessionID(input);
    if (sid) idleContinuationRounds.delete(sid);
    return runRules("chat.message", input);
  },
  "tool.execute.before": async (input: Record<string, unknown>, output?: Record<string, unknown>) => {
    const args = (output && typeof output === "object" && "args" in output)
      ? (output as Record<string, unknown>).args
      : input?.args;
    return runRules(
      "tool.execute.before",
      { ...input, tool_input: args ?? {}, output: output ?? {} },
      String(input?.tool || input?.toolName || ""),
    );
  },
  "tool.execute.after": async (input: Record<string, unknown>, output?: Record<string, unknown>) => {
    const args = (output && typeof output === "object" && "args" in output)
      ? (output as Record<string, unknown>).args
      : input?.args;
    return runRules(
      "tool.execute.after",
      { ...input, tool_input: args ?? {}, output: output ?? {} },
      String(input?.tool || input?.toolName || ""),
    );
  },
  "permission.ask": async (input: Record<string, unknown>) =>
    runRules("permission.ask", input, String(input?.tool || input?.toolName || "")),
});

export default SkillFlowHooksPlugin;
`
