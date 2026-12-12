# Built-in Agent Skill Directories

This file records the built-in agent directory defaults used by SkillFlow. These paths match `core/agentintegration/domain/defaults.go`.

| Agent | Reference | Default push directory | Default scan directories |
|------|-----------|------------------------|--------------------------|
| Claude Code | [docs](https://code.claude.com/docs/en/skills) | `~/.claude/skills/` | `~/.claude/skills/`, `~/.claude/plugins/marketplaces/` |
| OpenCode | [docs](https://opencode.ai/docs/zh-cn/skills/) | `~/.config/opencode/skills/` | `~/.config/opencode/skills/`, `~/.agents/skills/` |
| Codex | [docs](https://developers.openai.com/codex/skills) | `~/.agents/skills/` | `~/.agents/skills/` |
| Antigravity (App + CLI) | [docs](https://antigravity.google/docs/skills) | `~/.gemini/config/skills/` | `~/.gemini/config/skills/`, `~/.gemini/skills/` (legacy, CLI-only), `~/.agents/skills/` |
| OpenClaw | [docs](https://docs.openclaw.ai/tools/skills) | `~/.openclaw/skills/` | `~/.openclaw/skills/`, `~/.openclaw/workspace/skills/` |
| Copilot | [docs](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills) | `~/.copilot/skills/` | `~/.claude/skills/`, `~/.agents/skills/`, runtime-detected `~/.copilot/pkg/universal/<version>/builtin-skills/` when present |
| Pi | [docs](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/skills.md) | `~/.pi/agent/skills/` | `~/.pi/agent/skills/`, `~/.agents/skills/` |
| DeepSeek Harness | [docs](https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/subsystems/skills.md) | `~/.dsh/skills/` | `~/.dsh/skills/`, `~/.agents/skills/` |

Antigravity App and the `agy` CLI share `~/.gemini/config/skills/`. The legacy `~/.gemini/skills/` path is scanned for compatibility but is read only by the CLI, not by the App. Workspace skills use `.agents/skills/` (the old `.gemini/skills/` path is no longer discovered).

Pi implements the Agent Skills specification (`SKILL.md` directories). Its agent directory defaults to `~/.pi/agent` and can be overridden with `PI_CODING_AGENT_DIR`; SkillFlow's defaults assume the standard location. DeepSeek Harness (DSH) resolves its home from `$DSH_HOME` (default `~/.dsh`) and the shared agents home from `$DSH_AGENTS_HOME` (default `~/.agents`); SkillFlow's defaults assume the standard locations. Both agents also discover project-level skills (`.pi/skills/`, `.dsh/skills/`, `.agents/skills/`), which SkillFlow does not scan — scan directories are global only, as for all built-in agents.
