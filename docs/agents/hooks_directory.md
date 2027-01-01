# Built-in Agent Hooks Configuration Files

This file records the default global hooks configuration file paths and adapter capabilities used by SkillFlow's built-in agent profiles (`core/agentintegration/domain/defaults.go` and `core/hookcatalog/infra/adapters/`).

| Agent | Default hooks config file | Format & Root key | Maturity | Supported Handlers | Blocking Semantics (`pre_tool_use`) |
|-------|---------------------------|-------------------|----------|--------------------|-------------------------------------|
| Claude Code | `~/.claude/settings.json` | JSON (`.hooks.<Event>[]`) | Verified | `command`, `http`, `prompt` | `exit 2` or stdout JSON `permissionDecision: "deny"` |
| OpenCode | `~/.config/opencode/opencode.json` + `~/.config/opencode/plugins/` | TypeScript SDK bridge (`skillflow-hooks.ts` + `sf-hooks-manifest.json`), registered in `opencode.json` `plugin[]` | Verified (Bridge) | `command`, `http` | Bridge throws `Error` on `exit 2` or `permissionDecision: "deny"` |
| Antigravity | `~/.gemini/config/hooks.json` | JSON (`.hooks.<Event>[]`) | Experimental | `command` | `exit 2` or stdout deny decision |
| Codex | `~/.codex/hooks.json` | JSON (`.hooks.<Event>[]`, supports `timeout` / `failClosed`) | Experimental | `command` | `exit 2` + `failClosed` |
| Copilot | `~/.copilot/hooks/sf-managed.json` | JSON (dedicated managed drop-in, `version: 1`) | Experimental | `command` | `exit 2` |
| OpenClaw | `~/.openclaw/openclaw.json` | JSON5 read / normalized JSON write (`hooks.entries[]`) | Experimental | `command`, `http` | `exit 2` or webhook deny |
| Pi | — | No declarative global hooks file | Unsupported | — | Unsupported |
| DeepSeek Harness | — | No declarative global hooks file | Unsupported | — | Unsupported |

Custom agents configured with a non-empty `hooksConfigPath` use the Claude-compatible Standard JSON adapter (`.hooks.<Event>[]`).

> **Note on OpenClaw JSON5**: SkillFlow parses JSON5 comments and trailing commas via `json5util.NormalizeToJSON` and writes back formatted standard JSON. Unmanaged hooks and non-hooks fields (such as `mcp.servers`) are preserved at the entry level, while JSON5 comments and trailing commas are normalized on write.
