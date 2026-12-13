# Built-in Agent Memory Directories

This file records the default memory directories used by SkillFlow's built-in agent profiles. These paths match the defaults in `core/agentintegration/domain/defaults.go`.

| Agent | Reference | Default Main directories          | Rules directories              |
|------|-----------|-----------------------------------|--------------------------------|
| Claude Code | [docs](https://code.claude.com/docs/en/memory) | `~/.claude/CLAUDE.md`             | `~/.claude/rules/`             |
| OpenCode | [docs](https://opencode.ai/docs/zh-cn/rules/) | `~/.config/opencode/AGENTS.md`    | `~/.config/opencode/rules/`    |
| Codex | [docs](https://developers.openai.com/codex/guides/agents-md) | `~/.codex/AGENTS.md`   | `~/.codex/rules/`              |
| Antigravity (App + CLI) | [docs](https://antigravity.google/docs/rules) | `~/.gemini/GEMINI.md` | `~/.gemini/config/rules/` |
| OpenClaw | [docs](https://docs.openclaw.ai/concepts/system-prompt) | `~/.openclaw/workspace/AGENTS.md` | `~/.openclaw/workspace/rules/` |
| Copilot | [docs](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-custom-instructions) | `~/.copilot/copilot-instructions.md` | `~/.copilot/rules/` |
| Pi | [docs](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/configuration.md) | `~/.pi/agent/AGENTS.md` | `~/.pi/agent/rules/` |
| DeepSeek Harness | [docs](https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/context/agent-instructions/README.md) | `~/.dsh/AGENTS.md` | `~/.dsh/rules/` |

Antigravity App and the `agy` CLI share `~/.gemini/config/rules/`. Antigravity silently ignores rule files without a valid `trigger` frontmatter key, so SkillFlow writes `trigger: always_on` into every managed `sf-*.md` module. `~/.gemini/GEMINI.md` remains valid as the global context file; `~/.gemini/config/GEMINI.md` and `AGENTS.md` variants are also recognized.

Codex, OpenClaw, Copilot, Pi, and DeepSeek Harness do not auto-discover markdown rule files from a `rules/` directory natively (in Codex, `~/.codex/rules/` is natively reserved for execpolicy `.rules` files; in OpenClaw, `AGENTS.md` is loaded across sessions while `MEMORY.md` holds curated long-term memory; Copilot, Pi, and DeepSeek Harness have no first-party rules-directory convention). SkillFlow stores managed `sf-*.md` module files in their configured `rulesDir` and inserts explicit `@path` references into the agent's main memory file (`AGENTS.md` or `copilot-instructions.md`).
