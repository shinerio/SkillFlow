# Built-in Agent Hooks Configuration Files

This file records the verified global hooks configuration file paths, native schemas, and adapter capabilities used by SkillFlow's built-in agent profiles (`core/agentintegration/domain/defaults.go` and `core/hookcatalog/infra/adapters/`).

| Agent | Default hooks config file | Format & Root key | Maturity | Supported Handlers | Blocking / Continuation Semantics |
|-------|---------------------------|-------------------|----------|--------------------|-----------------------------------|
| Claude Code | `~/.claude/settings.json` | JSON (`.hooks.<Event>[]`, grouped `matcher` + `hooks[]`) | Verified | `command`, `http`, `prompt` | `exit 2` + `stderr` or stdout JSON `hookSpecificOutput.permissionDecision: "deny"` / Stop `decision: "block"` |
| Antigravity | `~/.gemini/config/hooks.json` | JSON (top-level named hook map, no `"hooks"` wrapper; grouped `PreToolUse`/`PostToolUse`, flat `SessionStart`/`Stop`) | Verified | `command` | **`exit 0`** + strict camelCase stdout JSON `{"decision":"deny"\|"continue","reason":"..."}` (non-zero fails open) |
| Codex | `~/.codex/hooks.json` | JSON (`.hooks.<Event>[]`, grouped `matcher` + `hooks[]`, `type`/`command`/`timeout`) | Verified | `command` | `exit 2` + `stderr` or stdout JSON `{"decision":"block","reason":"..."}` (re-trust via `/hooks` in Codex TUI) |
| OpenCode | `~/.config/opencode/opencode.json` + `~/.config/opencode/plugins/` | Auto-discovered TypeScript SDK bridge (`plugins/skillflow-hooks.ts` + `plugins/sf-hooks-manifest.json`; `event` hook for `session.*`, top-level functional hooks for `tool.execute.*`) | Verified (Bridge) | `command`, `http` | Bridge throws on `exit 2` / `deny`; `session.idle` injects continuation prompt via `client.session.prompt` |
| Copilot | `~/.copilot/hooks/sf-managed.json` | JSON (`version: 1`, `.hooks.<camelCaseEvent>[]` flat arrays with dual `bash` + `powershell` + `timeoutSec`) | Verified | `command` | `preToolUse` stdout JSON `hookSpecificOutput.permissionDecision: "deny"` |
| OpenClaw | — | Gateway JS/TS internal hooks (`~/.openclaw/hooks/<name>/HOOK.md` + `handler.ts` for `command:*`/`gateway:*`) — no declarative tool-hooks JSON schema | Unsupported | — | Unsupported |
| Pi | — | TypeScript extensions (`~/.pi/agent/extensions/*.ts`) — no declarative global hooks file | Unsupported | — | Unsupported |
| DeepSeek Harness | — | No declarative global hooks file | Unsupported | — | Unsupported |

Custom agents configured with a non-empty `hooksConfigPath` use the Claude-compatible Standard JSON adapter (`.hooks.<Event>[]`).
