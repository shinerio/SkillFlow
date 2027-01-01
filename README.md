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

**SkillFlow** is a cross-platform desktop app (plus a single-binary headless Linux Web server) for managing reusable **Skills**, **Prompts**, **Memories**, **Subagents**, **Personas**, **MCP Servers**, and **Hooks** across AI coding tools. Instead of scattering configs across `~/.claude`, `~/.codex`, `~/.gemini/config`, `~/.orca/bots`, and cloud notes, you curate your AI workflow assets once and keep every agent and every machine in sync.

<p align="center">
  <a href="docs/videos/SkillFlow-1080p.mp4?raw=true">
    <picture>
      <source media="(prefers-reduced-motion: reduce)" srcset="docs/screenshots/social-preview.png">
      <img src="docs/videos/SkillFlow.webp" alt="A 30-second tour of SkillFlow's skills, MCP servers, memories, prompts, subagents, and personas" width="800">
    </picture>
  </a>
</p>

<p align="center">
  <strong>SkillFlow in 30 seconds</strong> · Download with sound (Chinese captions) ·
  <a href="docs/videos/SkillFlow-1080p.mp4?raw=true">1080p</a> ·
  <a href="docs/videos/SkillFlow-4K.mp4?raw=true">4K</a>
</p>

<details>
<summary>View the app overview</summary>

![SkillFlow Overview](docs/screenshots/social-preview.png)

</details>

## Table of Contents

- [Why SkillFlow?](#why-skillflow)
- [Download & Install](#download--install)
- [Supported Agents](#supported-agents)
- [Feature Tour & Usage Guide](#feature-tour--usage-guide)
  - [1. Agents](#1-agents)
  - [2. Skills](#2-skills)
  - [3. Memory](#3-memory)
  - [4. MCP](#4-mcp)
  - [5. Subagents](#5-subagents)
  - [6. Prompts](#6-prompts)
  - [7. Starred Repos](#7-starred-repos)
  - [8. Cloud Backup](#8-cloud-backup)
  - [9. Settings & Personalization](#9-settings--personalization)
- [Headless Linux Server](#headless-linux-server)
- [Skill Format](#skill-format)
- [Documentation & Contributing](#documentation--contributing)

---

## Why SkillFlow?

- **📦 Turn discoveries into durable assets**: Stop letting great skills, prompts, and rules rot in browser bookmarks. Organize, version, update, and retire them in one local library.
- **🔄 Break AI tool silos**: Reuse the exact same skills, memories, personas, and MCP servers across **Claude Code**, **Codex**, **Antigravity**, **OpenCode**, **GitHub Copilot**, **OpenClaw**, **Pi**, **DeepSeek Harness**, and custom agents (such as Cursor / Windsurf).
- **🔌 Central MCP hub with secret gating**: Paste README JSON snippets or adopt existing local configs in one click; sync server structures safely via cloud backup while keeping secrets strictly local and gated before surgical merge into JSON, JSON5, and TOML agent configs.
- **🪝 Unified Hooks management**: Define deterministic agent lifecycle hooks once with semantic tool capabilities, synced companion scripts, Vault-encrypted secrets, built-in security guardrails, closed-loop adoption, drift detection, remote SSH/SFTP sync, and trusted-code local/server dry-run testing with secret redaction.
- **🧠 Modular memory system**: Maintain one shared **Main Memory** plus toggleable **Module Memories**, automatically synced to each agent in **Merge** (non-destructive) or **Takeover** mode.
- **⚡ Stay fresh automatically**: Track Git skill repositories and let upstream updates apply themselves — library copies and every managed agent install are force-updated hands-free, with your local edits backed up first.
- **🤖 Personas & Master Password Encrypted Sync**: Manage and two-way sync stateful **Orca** bots, **OpenClaw** workspaces, and **Hermes Agent** profiles (`AGENTS.md`, `SOUL.md`, independent memory, self-contained `skills/`, and sensitive configs encrypted via an in-memory-only master password) with three-way conflict resolution and cross-host restoration.
- **🌐 Remote Host Management over SSH/SFTP**: Manage Skills, Memories, Subagents, MCP servers, Hooks, and multi-host Personas on remote Linux, macOS, and Windows servers directly over SSH/SFTP with zero remote daemon installation, Vault-encrypted credentials, TOFU host-key verification, and multi-controller state synchronization.
- **☁️ Consistent across devices**: Back up all sync-safe assets to a **Git repository** while keeping machine paths local and encrypting sensitive payloads with a master password that never touches disk.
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

For remote Linux machines without a desktop environment, download the release tarball `skillflow-server_<version>_linux_amd64.tar.gz` (or `arm64.tar.gz`) from Releases, extract the `skillflow-server` binary, and launch it on port `7390`:

```bash
tar -xzf skillflow-server_<version>_linux_amd64.tar.gz
chmod +x skillflow-server
SKILLFLOW_MASTER_PASSWORD="your-master-password" ./skillflow-server --listen 0.0.0.0:7390 --data-dir ~/.skillflow
```

Then open `http://<host>:7390/` in any browser and sign in with your Master Password (once `vault.json` is initialized or synced, `SKILLFLOW_MASTER_PASSWORD` is no longer needed on restart). See **[docs/server/README-server.md](docs/server/README-server.md)** for `systemd --user` deployment and TLS reverse-proxy guidance.

---

## Supported Agents

SkillFlow ships with built-in adapters for popular AI coding agents:

| Agent | Skill Sync | Memory & Rules Sync | Subagent Personas | MCP Distribution |
|-------|:----------:|:-------------------:|:-----------------:|:----------------:|
| **Claude Code** | ✅ | ✅ (`CLAUDE.md` + `rules/`) | ✅ (`~/.claude/agents`) | ✅ (`~/.claude.json`) |
| **Codex** | ✅ | ✅ (`AGENTS.md` + `rules/`) | Configurable | ✅ (`~/.codex/config.toml`) |
| **Antigravity** (App + CLI) | ✅ | ✅ (`GEMINI.md` + `rules/`) | ✅ (`~/.gemini/config/agents`) | ✅ (`~/.gemini/config/mcp_config.json`) |
| **OpenCode** | ✅ | ✅ (`AGENTS.md` + `rules/`) | ✅ (`~/.config/opencode/agents`) | ✅ (`~/.config/opencode/opencode.json`) |
| **GitHub Copilot** | ✅ | ✅ (`copilot-instructions.md`) | ✅ (`~/.copilot/agents`) | ✅ (`~/.copilot/mcp-config.json`) |
| **OpenClaw** | ✅ | ✅ (`workspace/AGENTS.md` + `workspace/rules/`) | Configurable | ✅ (`~/.openclaw/openclaw.json`) |
| **Pi** | ✅ | ✅ (`AGENTS.md`) | Configurable | ✅ (`~/.pi/agent/mcp.json`) |
| **DeepSeek Harness** | ✅ | ✅ (`AGENTS.md`) | Configurable | Configurable (no first-party MCP file) |
| **Custom Agents** | ✅ | ✅ | ✅ (optional) | ✅ (optional, standard `mcpServers` JSON) |

You can add unlimited **Custom Agents** in **Settings → Agent Paths** by specifying local skill, memory, subagent, and MCP paths.

---

## Feature Tour & Usage Guide

### 1. Agents

Inspect what is actually installed inside each AI tool across four focused tabs — **Skills**, **Memory**, **MCP**, and **Subagents** — and pull discoveries back into your libraries.

![Agents](docs/screenshots/en/agents.png)

**How to use:**
1. **Per-agent Skills & Pull**: Pick any enabled agent in the left sidebar to inspect skills discovered in its push and scan directories, view skill details, or click **Manual Pull** to import agent-local skills into **Skills**.
2. **Live Memory & MCP inspection**: Switch the top segmented control to **Memory** or **MCP** to verify real on-disk memory files and active MCP servers (with one-click reverse import for unmanaged local MCP entries).
3. **Agent Subagents**: Switch to **Subagents** to inspect persona files already installed in that agent's directory, remove them, or import unmanaged local personas back into **Subagents**.

---

### 2. Skills

Your central local library for organizing skills and installing them to every enabled agent.

![Skills](docs/screenshots/en/dashboard.png)

**How to use:**
1. **Import skills**: Click **Import** (or drag a skill folder straight onto the app window; on Web, click **Upload folder**).
2. **Organize by scenario**: Create categories in the left sidebar and drag skill cards onto any category to move them.
3. **Install to agents**: Click a skill card to open its detail modal and full `SKILL.md`, then use **Manage install** to check/uncheck target agents (e.g. `claude-code`, `codex`, `antigravity`) and install or uninstall in one confirmation. The install mode — **symlink** (default) or **copy** — is a global choice in Settings.
4. **Batch Delete**: Use **Batch Del** for multi-select cleanup; managed symlinks are removed with the skill while copy installs are kept.
5. **Updates are fully automatic**: Startup refresh, starred-repo refresh, and a 24-hour poll force-update Git-backed skills and all their managed installs — no update buttons, no toggles. Local edits are backed up before being overwritten, and a status strip reports what was updated.

---

### 3. Memory

Author your global engineering principles and modular rules once, then sync them consistently across every AI coding tool.

![Memory](docs/screenshots/en/memory.png)

**How to use:**
1. **Edit Main Memory**: Click the **Main Memory** card to open the wide side drawer with **Edit / Preview** Markdown tabs and an **Open in Editor** shortcut.
2. **Build Module Memories**: Click **+ New Module** to create topic-focused rule files (e.g. `coding-style`, `git-workflow`, `testing-rules`). Toggle **Enable / Disable** on any card to include or exclude it from auto-sync without deleting it.
3. **Choose per-agent Auto Sync**:
   - **Auto Merge**: Writes SkillFlow content inside `<skillflow-managed>` and `<skillflow-module>` blocks while preserving your own custom notes outside those tags.
   - **Auto Takeover**: SkillFlow manages the entire agent memory file and synced `sf-*.md` rule files.
4. **Selective Batch Push**: Click **Batch Push** to push a custom subset of modules to specific agents and track live sync status (`Synced` / `Pending` / `Never Pushed`) at a glance.

---

### 4. MCP

Maintain one central catalog of MCP servers with secret gating, then surgically merge them into each agent's JSON, JSON5, or TOML config.

![MCP](docs/screenshots/en/mcp.png)

**How to use:**
1. **Add or adopt servers**: Click **+ Add Server** to author or paste README JSON snippets (auto-detecting `stdio`, `http`, or `sse`), or click **Scan Local** to discover and adopt existing servers from installed agents.
2. **Keep secrets strictly local**: Server definitions live in cloud-synced `mcp/servers.json`, while API keys and tokens stay in local-only `mcp/mcp_local.json`. Servers with missing required secrets are gated until configured.
3. **Distribute safely to agents**: Choose **Merge** (non-destructive surgical update) or **Takeover** per agent, toggle individual servers, or run **Push Now** to write directly to Claude Code, Codex (`config.toml`), Antigravity, OpenCode, Copilot, OpenClaw, Pi, and custom agents.

---

### 5. Subagents

Browse, manage, and install reusable AI persona definitions (subagents) with a single click.

![Subagents](docs/screenshots/en/subagents.png)

**How to use:**
1. **Built-in persona collections**: Out of the box, SkillFlow syncs curated agent collections (`agency-agents` for English, `agency-agents-zh` for Chinese). Use the **Auto / 中文 / English** toggle to follow your UI language or pin a source, and click **Check for updates** anytime.
2. **Import your own personas**: Click **Import Folder** to recursively scan any local directory containing markdown agent definitions with YAML frontmatter (`name` + `description`).
3. **One-click agent installation**: Click a card to read the full persona prompt, or click the gear icon (**Manage install**) to check/uncheck target agents (`Claude Code`, `Antigravity`, `OpenCode`, `Copilot`, or custom agents) and install/remove `<slug>.md` in one pass.

---

### 6. Prompts

Turn ad-hoc prompts into a structured, searchable, cloud-synced prompt library with reusable template parameters.

![Prompts](docs/screenshots/en/prompts.png)

**How to use:**
1. **Author rich & parameterized prompts**: Click **+ Add Prompt** to write a prompt with name, category, optional description, up to 3 reference image URLs, clickable markdown web links, and `{{param_name}}` template placeholders (inserted via **Insert Parameter**).
2. **Find fast with boolean search**: Filter prompts by category, A–Z / Z–A sorting, or logical expressions like `review and golang` or `translate or polish`.
3. **One-click copy or fill-on-copy**: Hover any card to copy immediately — if the prompt contains `{{...}}` placeholders, a **Fill Parameters** dialog opens so you can fill values and copy the rendered prompt.
4. **Share with teammates**: Click **Export** to export **All**, the **Current Category**, or hand-picked cards as a JSON bundle; click **Import** to merge shared bundles with per-conflict or apply-to-all resolution.

---

### 7. Starred Repos

Watch Git repositories of community or team **Skills**, **Subagents**, and **MCP servers** — or create **custom groups** for any other repository collections — with **level-2 subgroups** and per-repository **Markdown notes** synced across devices.

![Starred Repos](docs/screenshots/en/starred.png)

**How to use:**
1. **Built-in & custom groups with level-2 subgroups**: Track Git repos across **Skills**, **Subagents**, **MCP**, or your own custom top-level groups via **+ Add Repository**, and organize repos inside any group using **level-2 subgroups** (drag-and-drop or quick move). Popular starter skill repos are pre-seeded on first launch.
2. **Markdown notes & flexible browsing**: Attach a **Markdown note** to any starred repository (with rendered preview and editor drawer); in built-in panels, switch between **Folder** and **Flat** views (filtered by subgroup) or preview Subagent / MCP details.
3. **Import to your libraries**: Enter **Batch Import** mode to import selected items into **Skills**, **Subagents**, or **MCP** (direct push to agents is disallowed); install or distribute them to agents afterwards from each library page. Skill repo refreshes also auto-update imported skills.

---

### 8. Cloud Backup

Keep your skills, prompts, memories, subagents, MCP servers, and sync-safe settings mirrored across machines with zero secret leakage.

![Cloud Backup](docs/screenshots/en/backup.png)

**How to use:**
1. **Configure your Git repository** in **Settings → Cloud Storage** (GitHub, GitLab, Gitee, or any self-hosted Git service).
2. **Hands-free synchronization**: Enable **Auto Backup** to automatically sync after every create/edit/delete action and optionally on a periodic interval.
3. **Transparent diffs & conflict recovery**: Click **Backup Now** or **Pull Remote** anytime to inspect the exact per-run change list (`Added` / `Modified` / `Deleted`). If a Git conflict occurs, resolve it interactively with **Keep Local**, **Keep Remote**, or **Resolve Manually**.
4. **Device-safe by design**: Machine-specific paths, proxy configs, MCP secrets, and Git credentials stay strictly in local-only files and are never uploaded.

---

### 9. Settings & Personalization

Configure agent paths, Git backup, network proxies, language, themes, and web access from one clean surface.

![Settings](docs/screenshots/en/settings.png)

**How to use:**
1. **Agent Paths**: Enable/disable built-in agents, customize push/scan/memory/rules/subagent/MCP paths, or click **Add Custom Agent** for any other CLI or IDE agent.
2. **Cloud Storage**: Configure your Git backup repository URL, branch, authentication credentials, and auto-backup interval.
3. **Proxy with instant connectivity test**: Choose **No proxy**, **System proxy**, or **Manual** (`http://`, `https://`, `socks5://`) and click **Test Connection** to verify reachability and latency before saving.
4. **General & Appearance**: Switch between **English** and **中文**, pick from 4 Precision Craft themes (**Titanium**, **Forge**, **Telemetry**, **Blueprint**) via Settings or the top-right sidebar palette menu, choose the **Skill Install Mode** (symlink / copy), toggle **Launch at login**, adjust scan depth, or press `Ctrl+S` / `Cmd+S` to save immediately.

---

## Headless Linux Server

Running SkillFlow on a Linux server or dev container gives you the exact same React UI and backend capabilities in your browser:

- **Token-protected access**: Configure `SKILLFLOW_WEB_TOKEN`, `--token-file`, or set a token in **Settings → General → Web access** (stored hashed in `config_local.json`, HttpOnly `SameSite=Strict` session cookies).
- **Web-adapted file workflows**: Upload skill folders directly from your browser via **Upload folder**, browse server directories with the built-in directory picker (for custom paths and subagent imports), and import/export prompt JSON bundles.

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
