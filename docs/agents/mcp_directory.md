# Built-in Agent MCP Configuration Files

This file records the default global MCP configuration file paths used by SkillFlow's built-in agent profiles. These paths match the defaults in `core/agentintegration/domain/defaults.go`.

| Agent | Default MCP config file | Format & Root key |
|-------|-------------------------|-------------------|
| Claude Code | `~/.claude.json` | JSON (`mcpServers.<name>`) |
| Antigravity (App + CLI) | `~/.gemini/config/mcp_config.json` | JSON (`mcpServers.<name>`, Streamable HTTP & Stdio) |
| Codex | `~/.codex/config.toml` | TOML (`[mcp_servers.<name>]`) |
| OpenCode | `~/.config/opencode/opencode.json` | JSON (`mcp.<name>`, `command` array + `environment`) |
| Copilot | `~/.copilot/mcp-config.json` | JSON (`mcpServers.<name>`) |
| OpenClaw | `~/.openclaw/openclaw.json` | JSON / JSON5 (`mcp.servers.<name>`) |

Custom agents configured with a non-empty `mcpConfigPath` use the standard `mcpServers` JSON format (compatible with Cursor `~/.cursor/mcp.json`, Windsurf `~/.codeium/windsurf/mcp_config.json`, Claude Desktop, etc.).
