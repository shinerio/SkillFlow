<div align="center">

<img src="cmd/skillflow/frontend/src/assets/branding/skillflow-wordmark-icon.png" alt="SkillFlow Logo" width="76" />

# SkillFlow

**Master once. Apply everywhere.**

[![GitHub Release](https://img.shields.io/github/v/release/shinerio/SkillFlow?color=3b82f6&label=Release)](https://github.com/shinerio/SkillFlow/releases/latest)
[![Platforms](https://img.shields.io/badge/Platforms-macOS%20%7C%20Windows%20%7C%20Linux%20Web-10b981)](#download--install)
[![License](https://img.shields.io/github/license/shinerio/SkillFlow?color=6366f1)](LICENSE)
[![Ask DeepWiki](https://img.shields.io/badge/DeepWiki-Ask-8A2BE2)](https://deepwiki.com/shinerio/SkillFlow)

🌐 [中文](README_zh.md) | **English**

</div>

---

**SkillFlow** is a cross-platform desktop app (plus a single-binary headless Linux Web server) for managing reusable **Skills**, **Prompts**, **Memories**, **Subagents**, and **MCP Servers** across AI coding tools. Instead of scattering configs across `~/.claude`, `~/.codex`, `~/.gemini/config`, and cloud notes, you curate your AI workflow assets once and keep every agent and every machine in sync.

![SkillFlow Demo](docs/skillflow.gif)

## Table of Contents

- [Why SkillFlow?](#why-skillflow)
- [Download & Install](#download--install)
- [Supported Agents](#supported-agents)
- [Feature Tour & Usage Guide](#feature-tour--usage-guide)
  - [1. My Skills](#1-my-skills)
  - [2. My Prompts](#2-my-prompts)
  - [3. My Memory](#3-my-memory)
  - [4. My Subagents](#4-my-subagents)
  - [5. My Agents](#5-my-agents)
  - [6. Starred Repos](#6-starred-repos)
  - [7. Cloud Backup](#7-cloud-backup)
  - [8. Settings & Personalization](#8-settings--personalization)
- [Headless Linux Server](#headless-linux-server)
- [Skill Format](#skill-format)
- [Documentation & Contributing](#documentation--contributing)

---

## Why SkillFlow?

- **📦 Turn discoveries into durable assets**: Stop letting great skills, prompts, and rules rot in browser bookmarks. Organize, version, update, and retire them in one local library.
- **🔄 Break AI tool silos**: Reuse the exact same skills, memories, personas, and MCP servers across **Claude Code**, **Codex**, **Antigravity**, **OpenCode**, **GitHub Copilot**, **OpenClaw**, **Pi**, **DeepSeek Harness**, and custom agents (such as Cursor / Windsurf).
- **🔌 Central MCP hub with secret gating**: Paste README JSON snippets or adopt existing local configs in one click; sync server structures safely via cloud backup while keeping secrets strictly local and gated before surgical merge into JSON, JSON5, and TOML agent configs.
- **🧠 Modular memory system**: Maintain one shared **Main Memory** plus toggleable **Module Memories**, automatically synced to each agent in **Merge** (non-destructive) or **Takeover** mode.
- **⚡ Stay fresh automatically**: Track Git skill repositories and let upstream updates apply themselves — library copies and every managed agent install are force-updated hands-free, with your local edits backed up first.
- **☁️ Consistent across devices**: Back up all sync-safe assets to **Git** or **Object Storage** (S3, OSS, COS, OBS, Azure Blob, GCS) while keeping machine paths and credentials strictly local.
- **🖥️ Desktop & Headless Linux parity**: Native desktop experience on macOS and Windows with tray residency, plus a single static HTTP server binary for remote Linux workstations and servers.

---

## Download & Install

### Desktop App

Download the latest installer from **[GitHub Releases](https://github.com/shinerio/SkillFlow/releases/latest)**:

| Platform | File | Notes |
|----------|------|-------|
| **macOS (Apple Silicon)** | `SkillFlow-macos-apple-silicon.dmg` | Menu-bar daemon residency; open release link for updates |
| **macOS (Intel)** | `SkillFlow-macos-intel.dmg` | Menu-bar daemon residency; open release link for updates |
| **Windows (x64)** | `SkillFlow-windows.exe` | System tray residency + one-click in-app auto-update |

### Headless Linux Web Server

For remote Linux machines without a desktop environment, grab the static `skillflow-server` package (`linux/amd64` or `linux/arm64`) from Releases and launch it on port `7390`:

```bash
chmod +x skillflow-server
SKILLFLOW_WEB_TOKEN="your-secret-token" ./skillflow-server --listen 0.0.0.0:7390 --data-dir ~/.skillflow
```

Then open `http://<host>:7390/` in any browser and sign in with your access token. See **[docs/server/README-server.md](docs/server/README-server.md)** for `systemd --user` deployment and TLS reverse-proxy guidance.

---

## Supported Agents

SkillFlow ships with built-in adapters for popular AI coding agents:

| Agent | Skill Sync | Memory & Rules Sync | Subagent Personas | MCP Distribution |
|-------|:----------:|:-------------------:|:-----------------:|:----------------:|
| **Claude Code** | ✅ | ✅ (`CLAUDE.md` + `rules/`) | ✅ (`~/.claude/agents`) | ✅ (`~/.claude.json`) |
| **Codex** | ✅ (+ enable/disable) | ✅ (`AGENTS.md` + `rules/`) | Configurable | ✅ (`~/.codex/config.toml`) |
| **Antigravity** (App + CLI) | ✅ | ✅ (`GEMINI.md` + `rules/`) | ✅ (`~/.gemini/config/agents`) | ✅ (`~/.gemini/config/mcp_config.json`) |
| **OpenCode** | ✅ | ✅ (`AGENTS.md` + `rules/`) | ✅ (`~/.config/opencode/agents`) | ✅ (`~/.config/opencode/opencode.json`) |
| **GitHub Copilot** | ✅ | ✅ (`copilot-instructions.md`) | ✅ (`~/.copilot/agents`) | ✅ (`~/.copilot/mcp-config.json`) |
| **OpenClaw** | ✅ | ✅ | Configurable | ✅ (`~/.openclaw/openclaw.json`) |
| **Pi** | ✅ | ✅ (`AGENTS.md`) | Configurable | ✅ (`~/.pi/agent/mcp.json`) |
| **DeepSeek Harness** | ✅ | ✅ (`AGENTS.md`) | Configurable | Configurable (no first-party MCP file) |
| **Custom Agents** | ✅ | ✅ | ✅ (optional) | ✅ (optional, standard `mcpServers` JSON) |

You can add unlimited **Custom Agents** in **Settings → Agent Paths** by specifying local skill, memory, and subagent directories.

---

## Feature Tour & Usage Guide

### 1. My Skills

Your central local library for organizing skills and installing them to every enabled agent.

![My Skills](docs/screenshots/en/dashboard.png)

**How to use:**
1. **Import skills**: Click **Import** (or drag a skill folder straight onto the app window; on Web, click **Upload folder**).
2. **Organize by scenario**: Create categories in the left sidebar and drag skill cards onto any category to move them.
3. **Install to agents**: Click a skill card to view its details and SKILL.md, then use **Manage install** to check/uncheck target agents (e.g. `claude-code`, `codex`, `antigravity`) and install or uninstall in one confirmation. The install mode — **symlink** (default) or **copy** — is a global choice in Settings.
4. **Batch Delete**: Use **Batch Del** for multi-select cleanup; managed symlinks are removed with the skill while copy installs are kept.
5. **Updates are fully automatic**: Startup refresh, starred-repo refresh, and a 24-hour poll force-update Git-backed skills and all their managed installs — no update buttons, no toggles. Local edits are backed up before being overwritten, and a status strip reports what was updated.

---

### 2. My Prompts

Turn ad-hoc prompts into a structured, searchable, cloud-synced prompt library.

![My Prompts](docs/screenshots/en/prompts.png)

**How to use:**
1. **Author rich prompts**: Click **+ Add Prompt** to write a system prompt with name, category, optional description, up to 3 reference image URLs, and clickable markdown web links.
2. **Find fast with boolean search**: Filter prompts by category, A–Z / Z–A sorting, or logical expressions like `review and golang` or `translate or polish`.
3. **One-click copy**: Hover any card to copy the full prompt to your clipboard, or click the card to view and edit the complete text.
4. **Share with teammates**: Click **Export** to export **All**, the **Current Category**, or hand-picked cards as a JSON bundle; click **Import** to merge shared bundles with per-conflict or apply-to-all resolution.

---

### 3. My Memory

Author your global engineering principles and modular rules once, then sync them consistently across every AI coding tool.

![My Memory](docs/screenshots/en/memory.png)

**How to use:**
1. **Edit Main Memory**: Click the **Main Memory** card to open the wide side drawer with **Edit / Preview** Markdown tabs and an **Open in Editor** shortcut.
2. **Build Module Memories**: Click **+ New Module** to create topic-focused rule files (e.g. `coding-style`, `git-workflow`, `testing-rules`). Toggle **Enable / Disable** on any card to include or exclude it from auto-sync without deleting it.
3. **Choose per-agent Auto Sync**:
   - **Auto Merge**: Writes SkillFlow content inside `<skillflow-managed>` and `<skillflow-module>` blocks while preserving your own custom notes outside those tags.
   - **Auto Takeover**: SkillFlow manages the entire agent memory file and synced `sf-*.md` rule files.
4. **Selective Batch Push**: Click **Batch Push** to push a custom subset of modules to specific agents and track live sync status (`Synced` / `Pending` / `Never Pushed`) at a glance.

---

### 4. My Subagents

Browse, manage, and install reusable AI persona definitions (subagents) with a single click.

![My Subagents](docs/screenshots/en/subagents.png)

**How to use:**
1. **Built-in persona collections**: Out of the box, SkillFlow syncs curated agent collections (`agency-agents` for English, `agency-agents-zh` for Chinese). Use the **Auto / 中文 / English** toggle to follow your UI language or pin a source, and click **Check for updates** anytime.
2. **Import your own personas**: Click **Import Folder** to recursively scan any local directory containing markdown agent definitions with YAML frontmatter (`name` + `description`).
3. **One-click agent installation**: Click a card to read the full persona prompt, or click the gear icon (**Manage install**) to check/uncheck target agents (`Claude Code`, `Antigravity`, `OpenCode`, `Copilot`, or custom agents) and install/remove `<slug>.md` in one pass.

---

### 5. My Agents

Inspect what is actually installed inside each AI tool, organize skills across agents, pull discoveries back, and verify synced memories on disk.

![My Agents](docs/screenshots/en/agents.png)

**How to use:**
1. **Cross-agent overview (`All`)**: See every skill name discovered across all enabled agents, create global groups (`Engineering`, `Frontend`, `DevOps`), and drag cards into sidebar groups.
2. **Per-agent Skills & Enablement**: Pick any agent on the left to inspect its push and scan directories, **Manual Pull** agent-local skills into **My Skills**, or switch to **Manage Enablement** to enable/disable individual skills or entire groups (including Codex `config.toml` integration).
3. **Live Memory & MCP inspection**: Switch the top segmented control to **Memory** or **MCP** to verify real on-disk memory files and active MCP servers (with one-click reverse import for unmanaged local MCP entries).

---

### 6. Starred Repos

Watch Git repositories of community or team **Skills**, **Subagents**, and **MCP servers** across three dedicated panels and cherry-pick only what you need — no need to clone everything manually.

![Starred Repos](docs/screenshots/en/starred.png)

**How to use:**
1. **Switch between Skills, Subagents, and MCP**: Track Git repos separately under each panel via **+ Add Repository** (HTTPS or SSH; private repos prompt for HTTP credentials or guide SSH setup). Popular starter skill repos are pre-seeded on first launch.
2. **Browse your way**: Switch between **Folder** view (repo cards with host and item count) and **Flat** view (all discovered items across repos in one searchable grid), or click a Subagent / MCP card to preview details.
3. **Import to your libraries**: Enter **Batch Import** mode to import selected items into **My Skills**, **My Subagents**, or **My MCP** (direct push to agents is disallowed); install or distribute them to agents afterwards from each library page. Skill repo refreshes also auto-update imported skills.

---

### 7. Cloud Backup

Keep your skills, prompts, memories, subagents, and sync-safe settings mirrored across machines with zero secret leakage.

![Cloud Backup](docs/screenshots/en/backup.png)

**How to use:**
1. **Choose your backend** in **Settings → Cloud Storage**:
   - **Git Repository** (GitHub, GitLab, Gitee, self-hosted Git)
   - **Object Storage**: AWS S3, Aliyun OSS, Azure Blob Storage, Google Cloud Storage, Tencent COS, Huawei OBS
2. **Hands-free synchronization**: Enable **Auto Backup** to automatically sync after every create/edit/delete action and optionally on a periodic interval.
3. **Transparent diffs & conflict recovery**: Click **Backup Now** or **Pull Remote / Restore from Cloud** anytime to inspect the exact per-run change list (`Added` / `Modified` / `Deleted`). If a Git conflict occurs, resolve it interactively with **Keep Local**, **Keep Remote**, or **Resolve Manually**.
4. **Device-safe by design**: Machine-specific paths, proxy configs, and cloud secrets stay strictly in local-only `config_local.json` and are never uploaded.

---

### 8. Settings & Personalization

Configure agent paths, cloud profiles, network proxies, language, themes, and web access from one clean surface.

![Settings](docs/screenshots/en/settings.png)

**How to use:**
1. **Agent Paths**: Enable/disable built-in agents, customize push/scan/memory/rules/subagent paths, or click **Add Custom Agent** for any other CLI or IDE agent.
2. **Cloud Storage**: Switch between providers without losing drafts — each provider retains its own saved profile.
3. **Proxy with instant connectivity test**: Choose **No proxy**, **System proxy**, or **Manual** (`http://`, `https://`, `socks5://`) and click **Test Connection** to verify reachability and latency before saving.
4. **General & Appearance**: Switch between **English** and **中文**, pick from 4 visual themes (**Young**, **Dark**, **Light**, **Sport**) via Settings or the top-left sidebar palette icon, choose the **Skill Install Mode** (symlink / copy), toggle **Launch at login**, adjust scan depth, or press `Ctrl+S` / `Cmd+S` to save immediately.

---

## Headless Linux Server

Running SkillFlow on a Linux server or dev container gives you the exact same React UI and backend capabilities in your browser:

- **Token-protected access**: Configure `SKILLFLOW_WEB_TOKEN`, `--token-file`, or set a token in **Settings → General → Web access** (stored hashed in `config_local.json`, HttpOnly `SameSite=Strict` session cookies).
- **Web-adapted file workflows**: Upload skill or subagent folders directly from your browser (folder picker, drag-and-drop, or ZIP), browse server directories with the built-in directory picker, and import/export prompt JSON bundles.

Full setup guide: **[docs/server/README-server.md](docs/server/README-server.md)**.

---

## Skill Format

A valid skill directory contains a root `skill.md` (case-insensitive, e.g. `SKILL.md`) with optional YAML frontmatter:

```text
my-skill/
  SKILL.md
  ...optional scripts, templates, or references
```

---

## Documentation & Contributing

- Complete UI/UX feature reference: **[docs/features.md](docs/features.md)**
- Persisted files and config schema: **[docs/config.md](docs/config.md)**
- Headless Linux server deployment: **[docs/server/README-server.md](docs/server/README-server.md)**
- Building from source & contributing: **[contributing.md](contributing.md)**
