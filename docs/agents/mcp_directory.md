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
| Pi | `~/.pi/agent/mcp.json` | JSON (`mcpServers.<name>`, Stdio & Streamable HTTP; SkillFlow writes legacy SSE with a warning because Pi rejects it) |
| DeepSeek Harness | — | No first-party MCP config file (Cordis YAML overlays / settings UI) |

Custom agents configured with a non-empty `mcpConfigPath` use the standard `mcpServers` JSON format (compatible with Cursor `~/.cursor/mcp.json`, Windsurf `~/.codeium/windsurf/mcp_config.json`, Claude Desktop, etc.).

DeepSeek Harness configures MCP servers through Cordis YAML overlays (`$DSH_HOME/cordis.patch.yml`, profile overlays, or its settings UI) rather than a dedicated JSON/TOML file, so SkillFlow leaves its built-in `mcpConfigPath` empty and MCP push is unavailable for it by default. Users who point `mcpConfigPath` at a custom file get the standard `mcpServers` JSON format, which DSH does not read natively.
