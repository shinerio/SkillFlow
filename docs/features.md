# SkillFlow — Complete Feature Reference

> 🌐 [中文版](features_zh.md) | **English**
>
> This document enumerates every feature, button, interaction, and UX detail in SkillFlow.
> **Keep this file in sync whenever features are added, changed, or removed.**

---

## Table of Contents

1. [Navigation & Shell](#1-navigation--shell)
2. [My Skills (Dashboard)](#2-my-skills-dashboard)
3. [Legacy Push Route](#3-legacy-push-route)
4. [Legacy Pull Route](#4-legacy-pull-route)
5. [Starred Repos](#5-starred-repos)
6. [Cloud Backup](#6-cloud-backup)
7. [Settings](#7-settings)
8. [Skill Card](#8-skill-card)
9. [Skill Tooltip](#9-skill-tooltip)
10. [Shared Dialogs](#10-shared-dialogs)
11. [Backend Events](#11-backend-events)
12. [App Update Dialog](#12-app-update-dialog)
13. [My Agents](#13-my-agents)
14. [My Prompts](#14-my-prompts)
15. [My Memory](#15-my-memory)
16. [My Subagents](#16-my-subagents)
17. [Headless Linux Web (Server Build)](#17-headless-linux-web-server-build)
18. [My MCP](#18-my-mcp)

---

## 1. Navigation & Shell

A fixed left sidebar (w-56) provides navigation throughout the app.

| Route | Icon | Label |
|-------|------|-------|
| `/` | Package | My Skills |
| `/prompts` | FileText | My Prompts |
| `/memory` | Brain | My Memory |
| `/subagents` | Bot | My Subagents |
| `/mcp` | Plug | My MCP |
| `/tools` | Wrench | My Agents |
| `/starred` | Star | Starred Repos |
| `/backup` | Cloud | Cloud Backup |
| `/settings` | Settings | Settings |

- Active route: highlighted with a subtle theme-tinted surface, soft border, and restrained elevation shadow.
- Inactive routes: gray text with hover highlight.
- Top-left of sidebar: the `SkillFlow` wordmark shows the app icon immediately to the left; the icon is slightly taller than the text for clarity and preserves its aspect ratio.
- Top-right of sidebar: **Languages** shortcut button; toggles immediately between **Chinese** and **English**, and persists the preference to `localStorage`.
- Next to it: **Palette** theme shortcut button; cycles immediately through **Dark → Young → Light → Sport**.
- Primary sidebar section now contains the six core work surfaces: **My Skills**, **My Prompts**, **My Memory**, **My Subagents**, **My MCP**, and **My Agents**.
- The lower utility section keeps **Starred Repos**, **Cloud Backup**, **Settings**, and **Feedback**.
- Legacy routes remain valid for compatibility:
  - `/sync/push` redirects to `/`
  - `/sync/pull` redirects to `/tools`
- Bottom-left **Feedback** button: opens the GitHub "new issue" page in the default browser.
- Window close button behavior: clicking the top-left close button closes the current UI process instead of only hiding it. The background `daemon` remains in the tray/menu bar, so `Show SkillFlow` or launching the app again opens a fresh window.
- Primary-page refresh behavior: route transitions remount the page subtree keyed by `location.pathname`, so re-entering pages such as **My Skills**, **My Agents**, **My Prompts**, and **Starred Repos** fetches fresh backend state again without requiring a manual in-page refresh.
- Startup smoothing behavior: after the shell is ready, background startup jobs are staggered instead of launching together, so the first interactive second is less likely to compete with starred refresh (including automatic skill updates), app update checks, and git startup pull at the same time.
- Process residency behavior: when the main window is active, SkillFlow runs a background `daemon` plus a visible `ui` process. When the window is hidden to the tray/menu bar, only the `daemon` remains resident; the `ui` process exits and releases its page memory.
- Window reactivation behavior: when the window is hidden to the tray/menu bar, the UI process exits and releases its in-memory page state. Showing SkillFlow again starts a fresh UI process, so the window reopens from a cold start instead of restoring the previous routed page tree and in-progress interactions.
- Initial window sizing: on launch, SkillFlow first restores the most recently saved window size from local-only `config_local.json`; if none is saved yet, it sizes itself against the current display with a larger desktop-friendly default, clamps to the available screen, and centers the window.
- macOS tray behavior: the background `daemon` keeps a monochrome status icon in the menu-bar status area. Closing the main window or choosing `Hide SkillFlow` exits the `ui` process, but the menu-bar item remains available with `Show SkillFlow`, `Hide SkillFlow`, and `Quit SkillFlow`; `Show SkillFlow` relaunches the UI window from a fresh start when no UI process is active.
- Windows tray behavior: the background `daemon` remains in the system notification area with the app icon. Closing the main window exits the `ui` process; the tray menu can still `Show SkillFlow` to relaunch/focus the UI, or `Exit` to terminate both `daemon` and `ui`.

---

## 2. My Skills (Dashboard)

Central library for managing your skill collection.

### Toolbar

| Control | Action |
|---------|--------|
| **Search input** | Wide search field for real-time case-insensitive filter by skill name; the toolbar wraps on narrower window widths so controls stay visible |
| **Sort toggle** | Two-button toggle for alphabetical order by skill name: **A-Z** or **Z-A** |
| **Batch Delete** (CheckSquare) | Toggles multi-select mode |
| **Import** (FolderOpen) | Opens native folder-picker → `ImportLocal(dir)` |

The toolbar no longer offers **Update** or **Manual Push** buttons, an **Auto Update** toggle, or the "Auto Sync / Manual Push Targets" agent-chip strip: update detection and application are fully automatic (see [Skill Update Flow](#skill-update-flow)), and installs/uninstalls are managed per skill in the **Manage install** dialog. Imports (local folder import, pull from agents, starred-repo import, cloud restore) only add skills to the library; nothing is copied to agents automatically anymore.

### Skill Detail Dialog (click a card)

Clicking a skill card opens a detail dialog, mirroring **My Subagents**:

- The title is the skill name; the subtitle shows **category · source** (GitHub / manual).
- GitHub-backed skills show the **Repository** URL and **Subpath**; manually imported skills show the "manual" source.
- Shows **Imported at** — when the skill entered the library, distinct from when it was installed to an agent.
- If the most recent automatic update failed, a red **Last auto-update failed** block shows the failure time and reason; it clears automatically after a successful update.
- The body previews the full `SKILL.md` content, with **Open directory** and **Copy content** tool buttons in its top-right corner.
- The footer offers **Close** and **Manage install**; clicking **Manage install** switches straight to the install dialog.

### Manage Install Dialog

Opened from the detail dialog footer or the card's hover gear button, mirroring the **My Subagents** install management:

- Lists every **enabled agent with a configured push directory** (built-in + custom): each row shows the agent icon, a checkbox, the directory path, and a **read-only install-mode badge** (Symlink / Copy).
- Checkboxes are pre-filled from the **install records** (the reconciled managed-install state).
- When the target directory already contains **unmanaged same-name content** (including links pointing outside the library), the row shows an amber warning: "Existing content in this directory will be replaced".
- **Same-name conflict**: when a same-named skill from another category is already installed to that agent, the row is disabled with an inline explanation naming the conflicting skill and category; the backend rejects such installs as well.
- A hint at the top states the current **global install mode** (from **Settings → General → Skill Install Mode**): it applies to new installs only; uncheck and re-check an agent to reinstall with the current mode. There is no per-row mode switch, and mixed states produced by Windows fallback are shown truthfully per row.
- Saving opens a **single confirmation** listing how many agents will be installed to / uninstalled from, plus warnings as applicable:
  - uninstalling a copy removes the entire directory, including any files you added;
  - uninstalling a symlink removes only the link; library files are untouched;
  - the replacement warning is repeated when unmanaged content will be overwritten.
- On confirm, the delta is applied: unchecked agents are uninstalled first, then newly checked agents are installed. Missing push directories are created automatically; there is no missing-directory confirmation anymore.
- The install mode follows the global setting; on Windows, when links cannot be created, or for agents that do not follow links, the install falls back to copy with a notice naming the downgraded agents (compatibility matrix: `docs/agents/skill_install_link_compatibility.md`). Rejected same-name conflicts are listed inline in the dialog.
- In Linux Web mode, installs/uninstalls and link creation happen on the server host; the dialog is identical to desktop.

### Deleting a Library Skill

- Deleting skills (hover delete button, context menu, or batch delete) first opens a **confirmation dialog** listing the number of skills to delete, the symlink installs that will be removed, and the copy installs that will be kept, and stating that library file deletion cannot be undone.
- On confirmation, the skills' **managed symlinks and install records** are cleaned up first so no dangling links remain; **copy installs are kept** in the agent directories (they become unmanaged content and are no longer auto-updated).

### Select Mode (activated by "Batch Delete")

| Control | Action |
|---------|--------|
| **Select All / Deselect All** | Toggles all currently filtered skills |
| **Delete (n)** (Trash2, red) | `DeleteSkills(ids)` — disabled when nothing selected |
| **Cancel** | Exits select mode and clears selections |

### Category Sidebar

- Lists all categories; clicking one filters the skill grid.
- **"All" button** — shows every skill regardless of category.
- **Drag-and-drop target** — dragging a skill card onto a category moves it there.
- **Drop highlight** — the target category is highlighted more prominently while dragging a skill card over it.
- **Right-click context menu** on each category:
  - **Rename** — shows inline text input; confirm with Enter, cancel with Escape; calls `RenameCategory()`. (Not available for `Default`.)
  - **Delete** — deletes the category immediately when it is empty; if it still contains skills, shows a blocking dialog telling the user to clear the category first. (`Default` remains undeletable.)
- **New Category** (Plus icon at bottom) — shows inline text input; confirm with Enter or blur, cancel with Escape; calls `CreateCategory()`.
- Moving a skill to another category or renaming a category immediately rebuilds the affected managed symlinks, so agent-side installs stay valid.

### Skill Grid

- Grid layout: 3 columns, 4 on wide screens.
- List performance behavior: page entry now prefers a local derived snapshot for installed skills when dependencies still match, and route transitions use a lighter fade-only animation to reduce navigation jank.
- Dense-list animation fallback: when the visible Dashboard list exceeds 18 cards, staggered per-card entry motion is disabled automatically and cards render immediately instead of animating one-by-one.
- Card bottom status row: source badge (GitHub / manual) + **installed-agent icon row** (up to 4 icons, overflow collapsed into `+N`) + a green status dot (installed) or "Not installed" text; the data source is the **install records** (`installedAgents`), not directory presence.
- **Click a card** — opens the skill detail dialog; **hover actions** — Manage install (gear) and Delete.
- **Empty state** — "No Skills found" message with usage hint.
- **Right-click skill menu** — includes move-to-category actions for every category other than the current one, plus delete; there is no update item anymore.
- **Drag-and-drop** — drag a skill card to a category in the sidebar to move it; when drag starts, a smaller floating card follows the cursor; once a sidebar category is targeted, the original card collapses into a thin line until drag ends. Dragging a folder from the OS file manager onto the window imports it directly.
- **Window-level drag overlay** — semi-transparent indigo overlay with "Release to import Skill" message activates when a file is dragged over the window.
- **Hover tooltip** — appears after 300 ms hovering over a card (see [Skill Tooltip](#9-skill-tooltip)).

### Skill Update Flow

Updates are fully automatic: there is no update button, no auto-update toggle, and no "updatable" intermediate state.

- **Scope**: every GitHub-backed skill in the library (whether or not it is installed to any agent); manually imported skills do not participate.
- **Triggers**: the startup starred-repo refresh, single-repo / refresh-all actions in **Starred Repos**, and a fixed **24-hour** polling timer (it does not run while the app is closed).
- When an update is detected it is **force-applied immediately**:
  1. Content-fingerprint comparison: if the library copy contains user edits, the old content is first backed up to `skill_update_backups/` under the app data directory (the 3 most recent backups per skill are kept), then overwritten.
  2. The library copy is overwritten atomically (its path does not change).
  3. `SourceSHA` advances to the latest SHA.
  4. **Symlink installs** pick up the new content automatically (link health is verified and repaired when needed); **copy installs** are force-refreshed from the install records.
  5. A `skills.updated` event is emitted; auto-backup is triggered when cloud backup is enabled.
- **Status strip**: the Dashboard aggregates debounced update results into one green strip — "Auto-updated N skill(s)" (or "Auto-updated N skill(s); local edits backed up first for M" when backups happened) — which can be dismissed manually.
- **Failure visibility**: failed skills show a red strip — "Auto-update failed for \"name\": reason" — deduplicated per skill + reason and dismissible; the failure reason and time are also persisted into skill metadata and shown in the detail dialog's **Last auto-update failed** block, clearing after a successful update. No failure badge lingers on cards.
- **Concurrency protection**: automatic updates and install/uninstall/delete/refresh operations on the same skill are serialized behind a per-skill lock, so they never interleave.
- Cache-based checks are grouped by the unified logical git key (normalized repo source + subpath); when the local repo cache is missing, SkillFlow does not fall back to a direct GitHub API lookup — the normal repo-cache sync path must refresh that clone first.

```text
Triggers: startup starred refresh / Starred Repos refresh (one · all) / 24h poll
         |
         v
(on poll) refresh cached repo clones -> compare cached subpath SHA with library SourceSHA per logical key
         |
         +--> no update -> nothing to do
         |
         +--> update found -> force-apply immediately (no toggle, no confirmation):
                1. local edits? -> back up to skill_update_backups/ first (keep 3 per skill)
                2. atomically overwrite the library copy (path unchanged)
                3. SourceSHA = latest SHA
                4. symlink installs propagate / copy installs refreshed from records
                5. emit skills.updated -> debounced aggregation + green status strip
                6. trigger auto-backup (when cloud backup is enabled)
```

---

## 3. Legacy Push Route

The standalone **Push to Agents** page is no longer a primary navigation destination.

- `/sync/push` is preserved as a compatibility route.
- Opening it now redirects to **My Skills** (`/`).
- The old manual-push flow has been removed; skill installs are now managed per skill through the **Manage install** dialog in **My Skills**.

---

## 4. Legacy Pull Route

The standalone **Pull from Agents** page is no longer a primary navigation destination.

- `/sync/pull` is preserved as a compatibility route.
- Opening it now redirects to **My Agents** (`/tools`).
- Manual pull behavior now lives in the **My Agents** skills panel through the inline **Manual Pull** mode for the currently selected agent.

---

## 5. Starred Repos

Browse watched Git repositories across three switchable functional panels — **Skills**, **Subagents**, and **MCP** — and import items on demand into **My Skills**, **My Subagents**, or **My MCP** respectively. Direct push to agents is intentionally disallowed from Starred Repos across all three panels.

### Panel Tabs

| Tab | Discovery Rule | Import Destination |
|-----|----------------|--------------------|
| **Skills** (`/starred`) | Recursively scans directories containing `SKILL.md` / `skill.md` (case-insensitive, including repo root and nested `plugins/<plugin>/skills/<name>` paths) | **My Skills** (`ImportStarSkills`) |
| **Subagents** (`/starred/subagent`) | Recursively scans `.md` files with valid YAML frontmatter (`name` + `description`), skipping `SKILL.md` | **My Subagents** (`ImportStarSubagents`) |
| **MCP** (`/starred/mcp`) | Discovers MCP server definitions from `.mcp.json` / `mcp.json` / dedicated MCP JSON files and fenced JSON code blocks containing `mcpServers` / `servers` / `mcp` inside Markdown files (e.g. `README.md`), stripping placeholder secret values automatically | **My MCP** (`ImportStarMCPServers`) |

- The same Git repository URL can be starred independently in multiple tabs (for example a monorepo containing skills, subagents, and MCP configs); all tabs share one local clone cache under `repoCacheDir` and deduplicate Git updates.
- Recursive repo scanning is bounded by the configurable **Remote Repo Recursive Scan Depth** setting in **Settings → General** (default `5`, saved range `1-20`).

### View Modes

| Mode | Icon | Description |
|------|------|-------------|
| **Folder** | Folder | Grid of repo cards for the active panel; click a card to drill into its discovered items |
| **Flat** | LayoutGrid | All discovered items across all repos in the active panel shown in a single grid |

### Toolbar (Normal Mode)

| Button | Action |
|--------|--------|
| **Panel Tabs** (`Skills` / `Subagents` / `MCP`) | Switches between the three starred repository panels (top-level view) |
| **Search input** | Visible in flat view and repo detail view; filters the current grid by name/description/command |
| **Sort toggle** | Visible in flat view and repo detail view; switches the current grid between **A-Z** and **Z-A** |
| **Batch Import** (CheckSquare) | Enters select mode when an item grid is visible |
| **Update All** (RefreshCw) | `UpdateStarredReposByKind(kind)` — clones/pulls all repos in the active panel; icon spins while syncing |
| **Add Repo** (Plus, indigo) | Opens "Add Repository" dialog for the active panel (`AddStarredRepoByKind`) |

### Toolbar (Select Mode)

| Button | Action |
|--------|--------|
| **Select All / Deselect All** | Toggles all visible items |
| **Import to My Skills / My Subagents / My MCP (n)** | Opens the library import dialog for the active panel |
| **Cancel** | Exits select mode |

Select mode across all three panels keeps only library import (**Import to My Skills**, **Import to My Subagents**, **Import to My MCP**). Direct push to agents is not allowed; install or distribute items to agents afterwards from **My Skills**, **My Subagents**, or **My MCP**.

### Repo Card (Folder View)

- Click to open the discovered item list for that repo (`/starred/<kind>/<repoEncoded>`).
- Card header highlights the repo host (for example `github.com`) and shows a compact count (`N skills` / `N subagents` / `N MCP`).
- **Open in Browser** (ExternalLink icon) — opens repo URL in default browser.
- **Update** (RefreshCw icon) — `UpdateStarredRepo(url)` — pulls latest commits.
- **Delete** (Trash2 icon, red on hover) — `RemoveStarredRepoByKind(kind, url)` — removes from the active panel's starred list.
- Shows last sync time and any sync error below the repo name.

### Builtin Starter Repos Initialization

- Builtin starter repos are only seeded when `star_repos.json` does not exist yet (first initialization on a device/profile), with `kind: "skill"`.
- Current builtin starter repos:
  - `https://github.com/anthropics/skills.git`
  - `https://github.com/ComposioHQ/awesome-claude-skills.git`
  - `https://github.com/affaan-m/everything-claude-code.git`
- Once the user deletes a builtin repo, the persisted list remains authoritative and later app launches will not auto-add that repo again.

### Repo Detail View & Item Preview

- Breadcrumb back button (ChevronLeft) with active kind badge to return to the repo grid.
- Item grid with same select/import behavior as flat view.
- While items are still loading, both the toolbar count label and the content pane show **Loading...** instead of a transient empty state.
- **Skills** cards show **Imported** (resolved by normalized repo source + subpath) and **Installed to N agent(s)** (from managed install records).
- **Subagents** cards show category, **Imported**, and **Installed to N agent(s)**; clicking a card opens a Markdown preview dialog with a library-only **Import to My Subagents** action.
- **MCP** cards show transport (`stdio` / `http` / `sse`), **Imported**, **Secrets needed** (when placeholder secret keys were detected), and **Pushed to N agent(s)**; clicking a card opens a config preview dialog (command/URL, env vars, headers, secret badges) with a library-only **Import to My MCP** action.

### Repo Sync vs Installed Skill Update

- Repo-card **Update** and toolbar **Update All** refresh the locally cached clone for the starred repo, making the latest repo contents visible in **Starred Repos** for browsing and importing newer files.
- After a successful refresh on **Skill** repos, SkillFlow **automatically force-updates** the corresponding imported GitHub-backed library skills and all their managed installs (see [Skill Update Flow](#skill-update-flow)); no manual update button is needed anywhere.
- If cloud restore syncs a newly starred repo onto this device, SkillFlow immediately clones that repo locally so search and import are ready without waiting for a manual update.

```text
                    Cross-page update flow

[Repo card Update / toolbar Update All]
            |
            v
UpdateStarredRepo(url) / UpdateStarredReposByKind(kind)
            |
            v
Refresh cached repo clone -> refresh Starred Repos item list
            |
            v  (Skill repos)
Auto force-update imported library skills (no button, no toggle)
            |
            +--> overwrite library copy (local edits backed up first)
            +--> symlink installs propagate / copy installs refreshed from records
```

### Migrating Legacy Direct-Push Copies

Older versions supported **pushing directly to agents** from Starred Repos without going through the library. That entry has been removed; historical copies that were never imported into the library are **unmanaged content**: they are not auto-updated and are never force-overwritten. Migration path: use **Manual Pull** in **My Agents** to import the copy into the library, then reinstall it to the target agents via **Manage install** in **My Skills**.

### Add Repo Dialog

- URL input (HTTPS or SSH format); Enter key triggers add.
- **"Add"** button — `AddStarredRepoByKind(kind, url)`.
- If the repo requires HTTP authentication, an **HTTP Auth Dialog** appears automatically.
- If SSH auth fails, an **SSH Auth Error Dialog** explains required setup.
- Shows clone-in-progress state ("Cloning…").

### HTTP Auth Dialog

- Username + Password inputs (password is masked); Enter on password field confirms.
- **"Confirm"** — retries with `AddStarredRepoWithCredentialsByKind(kind, url, user, pass)`.
- **"Cancel"** — aborts.
- Shows error if credentials are wrong.

### SSH Auth Error Dialog

- Explains SSH key setup checklist:
  - Key generated with `ssh-keygen`
  - Public key added to GitHub / GitLab
  - SSH agent running (`ssh-add`)
  - Suggestion to use HTTPS instead
- **"Close"** button.

### Import Dialogs (Library-Only)

- **Skills → My Skills**: Category selector dropdown + **"Import n"** (`ImportStarSkills`).
- **Subagents → My Subagents**: Category selector (defaults to **Keep repository category**, or override with any library category) + **Overwrite existing subagents with the same name** checkbox + **"Import n"** (`ImportStarSubagents`).
- **MCP → My MCP**: Local-secret notice when any selected server declares secret keys + **Overwrite existing MCP servers with the same name** checkbox + **"Import n"** (`ImportStarMCPServers`). Importing never auto-pushes to agents.

---

## 6. Cloud Backup

Mirror your skill library to cloud storage. Two backend types are supported: **Object Storage** (Aliyun OSS, AWS S3, Azure Blob Storage, Google Cloud Storage, Tencent COS, Huawei OBS) and **Git Repository**.

### Status

- **Cloud disabled banner** (yellow) — shown when cloud backup is not configured; links to Settings.

### Actions

| Button | Object Storage label | Git label |
|--------|---------------------|-----------|
| **Backup Now** (Upload icon) | Backup Now | Backup Now |
| **Restore / Pull** (Download icon) | Restore from Cloud | Pull Remote |
| **Refresh** (RefreshCw) | Reloads the latest backup change result | Same |

- Backup Now and Restore are disabled when cloud is not configured.
- **"Backup complete / Git sync complete"** (green) / **"Backup/sync failed"** (red) status messages.

### Backup Change List

- After each successful backup or restore, the page shows only the files involved in that operation, not the full remote file set.
- Backup page also shows **Last sync completed at** based on the most recent successful backup/restore event in the current app session.
- Both object storage and Git render the same per-run list with action badges: `Added`, `Modified`, `Deleted`.
- Deleted entries show a deletion label instead of a file size.
- Refresh reloads the latest in-memory backup result for the current app session.
- Scrollable, max-height container.
- **Unified backup scope (all providers)** — backup always uses `AppDataDir` as the Git/cloud working root. Synced content lives there under `skills/`, `meta/`, and `prompts/`, while the local-only directories `cache/`, `runtime/`, `logs/`, `meta_local/`, `skill_update_backups/`, and `.git/`, plus every `*local.json` file such as `config_local.json`, `star_repos_local.json`, and `agent_installs_local.json`, are excluded. The starred-repo clone cache at `repoCacheDir` is local-only and never part of backup scope.
- **Custom object-storage prefix** — object storage providers let the user choose a parent `remotePath`; SkillFlow always writes under `<bucket>/<remotePath>/skillflow/` (or `<bucket>/skillflow/` when the parent path is empty).
- **Provider-specific cloud profiles** — each cloud provider keeps its own bucket/path/credential set; switching providers in Settings restores that provider's saved values instead of overwriting another provider's form state.
- **Portable synced paths** — local paths persisted inside synced metadata (such as `meta/*.json`) are stored as forward-slash relative paths under `AppDataDir`, so restores continue to work across macOS and Windows.
- **Local-only volatile skill metadata** — high-churn per-skill check timestamps (`LastCheckedAt`) are stored in local-only `meta_local/*.local.json` overlays, so they do not create cross-device git/cloud merge churn.
- **Local-only starred-repo sync runtime state** — per-repo `lastSync` and `syncError` are stored in local-only `star_repos_local.json`, so background sync attempts on one device do not churn synced repo metadata on other devices.
- **Local-only path config** — `config_local.json` stores machine-specific filesystem paths such as `repoCacheDir`, agent `ScanDirs` / `PushDir` / `MemoryPath` / `RulesDir`, and proxy settings; it is excluded from backup and git sync.
- **Other local-only device state** — per-device choices and runtime shell state such as launch-at-login registration and the last saved window size remain in `config_local.json`; skill install records (`agent_installs_local.json`, tracking which agents a skill is installed to and with which mode) are likewise device-local. Restoring on one machine therefore does not overwrite another machine's local behavior; skills restored onto a new device show as not installed and need to be reinstalled via **Manage install**.
- **Local-only cloud secrets** — sensitive cloud credentials (for example access key IDs, secret keys, and access tokens) are stored only in per-provider entries inside `config_local.json`; synced `config.json` keeps only non-sensitive cloud settings such as provider, bucket name, remote path, endpoint, repo URL, or branch.
- **Git backup compatibility** — when Git backup uses a parent directory as the working tree, SkillFlow automatically moves any legacy nested `skills/.git` metadata aside so actual skill files remain trackable.
- **Post-restore device compensation** — after a successful cloud restore, newly restored starred repos are cloned locally right away; newly restored library skills are **not** auto-installed to agents (install records are device-local). They show as not installed in **My Skills** and can be reinstalled via **Manage install**.

### Provider Coverage

- Object storage now also supports AWS S3 (bucket + region), Azure Blob Storage (container + account name + optional service URL), and Google Cloud Storage (bucket + service-account JSON or local key file path), in addition to Aliyun OSS, Tencent COS, and Huawei OBS.
- Sync-safe connection fields now include `region`, `account_name`, and `service_url` alongside existing endpoint / repo URL / branch settings. Sensitive values such as account keys and service-account JSON remain local-only in `config_local.json`.

### Auto-Backup

Triggered automatically after any of these mutations (when cloud is enabled):

- Delete skill / bulk delete
- Create / update / delete prompt
- Manual import
- Pull from agent
- Automatic skill update (successful force-overwrite)
- Import from starred repo

Progress events surface in the UI via the Wails event system (`backup.progress`, `backup.completed`, `backup.failed`).

### Git Sync (Git provider only)

When the **git** provider is selected:

- **Repository bootstrap** — if the Skills directory is not a git repo, SkillFlow auto-initializes it and configures `origin` from the configured repo URL.
- **Remote binding self-heal** — if `origin` is missing or changed, SkillFlow auto-adds/updates it before pull/push.
- **Startup pull** — on every app launch, SkillFlow runs `git pull` on the Git backup root directory to fetch the latest remote changes.
- **Staggered startup background work** — the startup pull is still automatic, but it no longer starts in the same burst as every other startup check; SkillFlow spreads those jobs out after the UI becomes interactive.
- **Default branch detection & missing branch handling** — when the Branch field is left empty, SkillFlow detects the remote repository's default branch (`HEAD`, falling back to `main` for empty repositories). If the remote repository is completely empty (first-time setup), pull is skipped without failing; if the remote has other branches while the configured branch does not exist, pull returns an error listing the available remote branches and surfaces the error details on the Backup page (on both desktop and Web).
- **Auto-push after mutations** — same post-mutation trigger as object storage; runs `git add -A && git commit && git push`.
- **Excluded-path cleanup** — on every Git backup push, local-only excluded directories such as `cache/` and `runtime/` are removed from the Git index if an older version ever tracked them.
- **Periodic auto-sync** — controlled by the "Auto-sync interval" setting (in minutes, 0 = disabled). A background timer fires `autoBackup()` on the configured interval.
- **Manual actions with conflict detection** — both **Backup Now** and **Restore / Pull** detect git conflicts/divergence and emit `git.conflict` when user action is required.
- **Conflict resolution dialog** — if `git pull` or `git push` detects a conflict or diverged history, a modal appears:
  - The dialog includes a conflict file list when available.
  - **"Keep Local"** — aborts the merge, force-pushes local state to remote. Calls `ResolveGitConflict(true)`.
  - **"Keep Remote"** — aborts the merge, fetches the configured/detected remote branch, switches and resets local state to `origin/<branch>`, reloads disk state, and runs post-restore compensation (cloning newly restored starred repos). Calls `ResolveGitConflict(false)`.
  - **"Resolve Manually"** — opens the Git backup root in the system file manager so the user can inspect and fix conflicted files directly.
  - The keep-local and keep-remote actions both reload app state from disk (skills/meta/config) and emit `git.sync.completed` on success.
- **State refresh after pull** — after successful startup pull or manual pull, app state is immediately reloaded from disk so changed `meta/` and config files take effect.
- If a conflict is detected during startup (before the UI loads), it is stored as a pending flag and surfaced when the Backup page mounts (`GetGitConflictPending()`).

---

## 7. Settings

Configuration panel with four tabs in this order: Agents, Cloud, Proxy, General.

The Settings page content expands with the window up to a wider desktop-friendly maximum width instead of staying pinned to a narrow fixed column.

### Agents Tab

For each built-in or custom agent:

| Control | Description |
|---------|-------------|
| **Enable toggle** | Enables or disables the agent across the app |
| **Skill Paths section** | Dedicated grouped block for skill distribution paths |
| **Push directory** | Single target directory where skills are installed (as symlinks or copies); supports both manual text entry and folder-picker button (FolderOpen icon), which opens at the current path or nearest existing parent |
| **Scan directories** | Multiple directories searched when pulling; each row has a folder-picker button and a delete button; new directories added with an input + folder-picker + "Add" button, with the picker reopening at the current path or nearest existing parent. Built-in agents may use scan directories that differ from the push directory; Copilot defaults to `~/.copilot/skills` for push and scans its other shared sources separately |
| **Memory Paths section** | Dedicated grouped block for memory-sync paths |
| **Memory file** | Path to the agent's main memory file |
| **Rules directory** | Path to the agent's rules directory. Built-in agents without a first-party rules-directory concept, such as Copilot, Pi, and DeepSeek Harness, keep this field empty by default |
| **Subagent directory** | Path to the agent's markdown persona directory |
| **MCP config file** | Path to the agent's global MCP config file (built-in defaults: `~/.claude.json`, `~/.gemini/config/mcp_config.json`, `~/.codex/config.toml`, `~/.config/opencode/opencode.json`, `~/.copilot/mcp-config.json`, `~/.openclaw/openclaw.json`, `~/.pi/agent/mcp.json`; DeepSeek Harness has no first-party MCP config file and defaults to empty; custom agents become MCP distribution targets once filled in) |
| **Delete agent** (custom agents only) | Removes the custom agent entry |

**Add Custom Agent** entry point (dashed border):

- Opens a centered modal dialog instead of using an inline form.
- The dialog collects:
  - agent name
  - initial skill path (`pushDir`)
  - memory file (`memoryPath`)
  - rules directory (`rulesDir`)
- Creating the agent seeds `scanDirs` with the same initial skill path.
- Additional scan paths are still added later on the agent card inside **Skill Paths**.
- The dialog updates the current in-memory Settings draft; final persistence still happens through **Save Settings**.

### Cloud Tab

| Control | Description |
|---------|-------------|
| **Provider buttons** | Responsive provider cards shown in a wrapping grid. **Git Repo** is always pinned first; the remaining providers keep the backend-returned order. Each provider restores its own saved bucket/path/credential draft when selected |
| **Bucket name** | Object storage bucket name (hidden when git provider is selected) |
| **Remote path** | Object storage parent path (optional). Users enter the parent folder only; SkillFlow always appends `/skillflow/` to build the final backup prefix |
| **Final backup path preview** | Real-time rendered object-storage destination shown as `<bucket>/<remotePath>/skillflow/` so users can verify the exact remote backup location before saving |
| **Credential fields** | Dynamically rendered from `RequiredCredentials()` — text or password inputs per provider. Sync-safe connection fields such as endpoint / repo URL / branch remain in `config.json`, while sensitive credentials such as access keys and tokens are stored only in `config_local.json`. Git fields: repo URL, branch, username, access token |
| **Input normalization** | Aliyun OSS and Huawei OBS bucket fields accept either a plain bucket name or a common full bucket host/URL and normalize it automatically. Tencent COS uses the same bucket + endpoint model as the other object-storage providers. The bucket value always comes from the dedicated bucket field, while the endpoint field may contain either a plain endpoint host or a full bucket host/URL and is preserved as entered for display |
| **Additional provider details** | AWS S3 trims the region field before saving. Azure Blob Storage uses the bucket field as the container name, stores account name and optional service URL as sync-safe fields, and defaults the service URL to `https://<account>.blob.core.windows.net/` when empty. Google Cloud Storage accepts either an inline service-account JSON string or a local key file path, and keeps that credential local-only in `config_local.json`. |
| **Auto-sync interval** | Number input (minutes); 0 = sync only after mutations; positive value starts a background periodic timer |
| **Enable auto backup toggle** | Turns on/off automatic post-mutation backups and the periodic timer |

### General Tab

| Control | Description |
|---------|-------------|
| **Language** | Two buttons, **中文** and **English**, switch the entire frontend language immediately; shares the same state as the sidebar **Languages** button and persists to `localStorage` |
| **Appearance theme** | Four visual presets shown as preview cards: **Young** (default, a softened paper-blue evolution of the previous sky-blue Light palette), **Dark** (refined graphite with muted mist-blue accents), **Light** (a low-saturation gray-white palette inspired by Messor), and **Sport** (mint shell layers with field-green accents for a sharper athletic feel); persisted to `localStorage`; changes apply immediately without restart; legacy stored `Light` preference auto-migrates to `Young` |
| **Skill Install Mode** | Two-way choice: **Symlink (default)** / **Copy**. A strictly global setting: it applies to new installs only, existing installs keep their mode, and unchecking then re-checking an agent in the manage-install dialog reinstalls with the current mode. On Windows, installs fall back to copy with a notice when the system disallows links. Stored in the shared `config.json` and included in cloud backup |
| **App data directory** | Fixed root for installed skills, prompts, metadata, and backup working state on the current device; shown read-only with a one-click open action |
| **Repository cache directory** | Local-only root path for cloned starred repositories; manual text entry + folder-picker button that opens at the current path or nearest existing parent; defaults to `<AppDataDir>/cache/repos` |
| **Skill recursive scan depth** | Maximum recursion depth used when scanning local agent directories and starred repos; default `5`; saved values are clamped to `1-20` to avoid pathological nested trees |
| **Default category** | Fixed system fallback category `Default` (read-only), used when pulling/importing without specifying a category |
| **Log level buttons** | Toggle runtime log level between `debug`, `info`, and `error` (default: `error`); takes effect after saving settings |
| **Launch at login toggle** | Enables/disables OS login-item registration for desktop builds so SkillFlow auto-starts after sign-in on the current device; stored only in local `config_local.json` and excluded from cloud/git sync so cross-host backups never alter another machine's startup state. Desktop builds reconcile on startup and Settings save (already-missing disabled entries are a no-op; enabled entries refresh to the current desktop executable on macOS/Windows). Headless server (`-tags server`) builds never touch OS desktop login items, preserve any existing `launchAtLogin` value in `config_local.json`, and show a desktop-only notice in Web Settings |
| **Open log directory** | One-click open the local log folder in system file manager; missing targets fall back to the nearest existing parent directory |

Log files are stored under the app log directory, with rolling limits:
- At most **2 files** are kept: `skillflow.log` and `skillflow.log.1`.
- Each file is capped at **1MB**.
- When `skillflow.log` reaches the limit, it rotates and overwrites the older backup file.

### Proxy Tab

Proxy settings for all remote operations (repo scan, repo-cache sync):

| Mode | Description |
|------|-------------|
| **No proxy** | Direct connection |
| **System proxy** | Reads `HTTP_PROXY` / `HTTPS_PROXY` environment variables |
| **Manual** | Custom proxy URL (http://, https://, socks5://) |

When Manual is selected, a URL input appears with format hint. Proxy settings are persisted in `config_local.json`, so manual proxy values survive restart and are not included in backup/git sync.

- A dedicated **Test Connection** block lets users verify proxy reachability without saving first.
- The target URL input defaults to `https://github.com`, but users can replace it with any `http` / `https` URL.
- The test uses the current in-memory proxy form state, so unsaved edits are honored immediately; if nothing changed, that state naturally matches the saved config.
- Each test enforces a **5-second timeout** and shows inline feedback with target URL, elapsed time, and either the received HTTP status or the transport error message.
- Receiving an HTTP response still counts as successful connectivity even when the status code is not `2xx` (for example `301` or `403`).

### Save Button

- **"Save Settings"** — `SaveConfig(cfg)`; disabled while saving.
- **Keyboard shortcut** — while the Settings page is open, `Ctrl+S` on Windows/Linux and `Cmd+S` on macOS trigger the same save action and suppress the browser/webview default save shortcut.

---

## 8. Skill Card

Reusable card component shown in **My Skills**, **Starred Repos**, and **My Agents**.

### Variants

**Dashboard card** (`SkillCard`):

| Element | Description |
|---------|-------------|
| **Bottom status row** | Source badge (GitHub / manual) + installed-agent ToolIcon row (up to 4 icons, overflow collapsed into `+N`) + a green status dot (installed) or "Not installed" text; fed by the install records (`installedAgents`) |
| **Skill name** | Two-line clamp; padded to avoid overlap with action buttons |
| **Click the card** | Opens the skill detail dialog (metadata + SKILL.md preview + manage-install entry) |
| **Open folder button** (FolderOpenDot, top-right) | `OpenPath(skill.path)` — opens directory in OS file manager; visible on hover only |
| **Select checkbox** (top-left) | Visible in select mode only |
| **Hover actions** (bottom-right) | Manage install (gear) · Delete — hidden until hover |
| **Drag handle** | Cards are draggable in normal mode; dragged `skillId` moves skill to drop target category |
| **Right-click context menu** | Move to [Category] (one item per other category) · Delete (red) |

The card no longer offers a copy button (copy moved into the detail dialog), an update button, or an "updatable" badge.

**Source-page card** (`SyncSkillCard`, used by Starred Repos and My Agents):

| Element | Description |
|---------|-------------|
| **Status strip** | Source badge plus only the page-selected state badges rendered together in one compact header row; coexisting badges stay on the same line when they fit and automatically wrap to a second row when the card width is too tight |
| **Installed-agents badge** (Starred Repos) | "Installed to N agent(s)", taken from the install records (managed installs) |
| **Pushed-agent indicator** (My Agents) | Shows the exact agents whose `PushDir` already contains this logical skill via small agent-brand icons (excluding the currently selected agent); overflows collapse into a compact count badge while hover still reveals the full list |
| **Skill name** | Two-line clamp |
| **Subtitle** | Category or repo name |
| **Copy button** (hover) | Reads `skill.md` content, copies to clipboard, shows "Copied ✓" for 2 s |
| **Open folder button** (hover) | Same as dashboard card |
| **Selection checkbox** (bottom-right) | Shown when `showSelection = true` |

### Unified Status Semantics

| State | Meaning |
|------|---------|
| **installed** | The logical skill already exists in **My Skills** as at least one installed instance |
| **imported** | External-page wording for **installed**; on GitHub / Starred Repos / agent views it means “already in My Skills” |
| **installedAgents** | The skill's **managed install records** (after reconciliation): which agents it is installed to and with which mode (symlink / copy). The source of truth for the installed state on **My Skills** and **Starred Repos** cards |
| **pushed** | The logical skill already exists in an agent's configured **PushDir** (resolved from directory presence) |
| **pushedAgents** | The exact agent names whose configured **PushDir** currently contains that logical skill; used for icon rendering on the **My Agents** page |
| **seenInAgentScan** | The logical skill was detected in one of an agent's configured **ScanDirs**; this means the agent already has it somewhere, but not necessarily because SkillFlow pushed it. This is currently used for grouping and correlation, not shown as a card badge. |

The "updatable" intermediate state is no longer surfaced: detected updates are force-applied automatically, and neither **My Skills** cards nor the **My Agents** page show an updatable badge anymore. These statuses are resolved by the backend from a unified logical-key model; frontend pages no longer infer them independently from `Name` or `Path`.

```text
                 Unified skill status picture

[GitHub candidate] [Starred skill] [Agent scan candidate]
         \              |               /
          \             |              /
           +---- same logical skill ----+
                        |
                        v
                 [My Skills instance]
                  installed = true
           external pages show imported = true
                        |
                        +---- manage install (symlink/copy) --> installedAgents records
                        |
                        +---- remote newer SHA --------------> automatic forced update (no button)

[Agent ScanDirs] --- detect same logical skill ----> seenInAgentScan = true
```

---

## 9. Skill Tooltip

A floating info panel that appears 300 ms after hovering over any skill card (dashboard only).

### Positioning

- Fixed position, 300 px wide, max 400 px tall.
- Prefers right side of card; falls back to left if near the right window edge.
- Shifts up if near the bottom of the window.

### Content

| Section | Fields shown |
|---------|-------------|
| **Header** | Icon (GitHub / folder) · skill name · source badge · category |
| **Description** | Parsed from `skill.md` YAML frontmatter; shows "No description" if absent; "Loading…" while fetching |
| **Frontmatter fields** | `argument_hint` (Tag icon) · `allowed_tools` (Wrench icon) · `context` (GitBranch icon) |
| **Metadata** | Current SHA (short hash) · imported date |

---

## 10. Shared Dialogs

### 10.1 Conflict Dialog

Shown one conflict at a time when **pulling** skills from an agent or **importing prompts** and a same-named item already exists at the destination.

- Displays: "[Skill name] already exists. How to handle?"
- **"Skip"** — leaves existing file untouched, moves to next conflict.
- **"Overwrite"** — calls the `*Force` variant, replaces only the exact conflicting skill-target pair.
- Auto-closes when the conflict queue is empty.

Skill **installs** no longer use per-pair conflict dialogs: unmanaged same-name content is warned inline in the manage-install dialog and covered by the single confirmation (see [Manage Install Dialog](#manage-install-dialog)). The missing-directory confirmation dialog has been removed: missing push directories are created automatically during install.

---

## 11. Backend Events

Events emitted from the Go backend to the frontend via Wails runtime:

| Event | When fired | Payload |
|-------|-----------|---------|
| `backup.progress` | Each file uploaded | `{ currentFile: string }` |
| `backup.completed` | Backup finished | `{ files: Array<{ path, size, action }> }` |
| `backup.failed` | Backup error | — |
| `skills.updated` | One skill's automatic forced update succeeded | `{ skillId, skillName, trigger, localEditsBackedUp }` |
| `skills.update_failed` | One skill's automatic forced update failed | `{ skillId, skillName, reason, trigger }` |
| `star.sync.progress` | One repo synced | `{ repoURL, repoName, syncError }` |
| `star.sync.done` | All repos synced | — |
| `git.sync.completed` | Git sync succeeded | `{ files: Array<{ path, size, action }> }` when triggered by backup/restore/conflict resolution |
| `git.sync.failed` | Git sync error | — |
| `git.conflict` | Git merge conflict detected | `{ message: string, files?: string[] }` |

The Dashboard listens to `skills.updated` and aggregates the events (debounced) into one list reload plus one green status strip ("Auto-updated N skill(s)"); it listens to `skills.update_failed` and shows a dismissible red strip deduplicated per skill + reason. **My Agents** also listens to `skills.updated` and refreshes automatically.
The Backup page listens to all `git.*` events and surfaces the conflict resolution dialog on `git.conflict`.
`App.tsx` listens to all three `app.update.*` events, parses the emitted `AppUpdateInfo` payload, and drives the update dialog state machine.

---

## 12. App Update Dialog

A centered modal dialog that appears when a new app version is detected. Triggered by both the automatic startup check and the manual check in Settings. Driven by a four-state machine:

| State | Trigger | Dialog content |
|-------|---------|---------------|
| `available` | `app.update.available` event | Version labels + release notes + platform-specific action buttons |
| `downloading` | User clicks "Download & Auto-restart" (Windows only) | Spinner + progress message |
| `ready_to_restart` | `app.update.download.done` event | Completion message + "Restart Now" / "Later" buttons |
| `download_failed` | `app.update.download.fail` event | Error message + "Go to Downloads" button |

### Platform Behavior

Both startup and manual checks surface the same modal dialog.

- **Windows** — Three choices in the `available` state:
  1. **Download & Auto-restart** — downloads the new exe in the background, then prompts restart.
  2. **Open Release Page** — opens the GitHub Releases page in the system browser.
  3. **Skip this version (don't remind on next start)** — persists the skipped version; the startup check will not prompt for this version again. The manual check always shows the dialog regardless.
- **macOS** — Two choices in the `available` state (auto-download not supported):
  1. **Open Release Page** — opens the GitHub Releases page.
  2. **Skip this version (don't remind on next start)** — same skip behavior as Windows.
- The `available` dialog always renders the current version, latest version, and the Release-page action from the same `AppUpdateInfo` payload on both platforms.

### Skip Version Behavior

- The skipped version tag is stored in `AppConfig.SkippedUpdateVersion` and persisted in the shared `config.json` file, so it survives app restarts.
- On app startup, if `latestVersion == skippedUpdateVersion` the `app.update.available` event is **not** emitted and no dialog appears.
- When the user manually clicks "Check for Updates" in Settings, `CheckAppUpdateAndNotify` always emits the event, bypassing the skip — the dialog always appears for manual checks.
- Clicking "Skip this version" calls `SetSkippedUpdateVersion(latestVersion)`.

### Manual Check Button (Settings Page)

A **"Check for Updates"** button in the top-right corner of the Settings page header:

- Displays current app version (`vX.Y.Z`) next to the button.
- Click → calls `CheckAppUpdateAndNotify()`; button shows a spinner while checking.
- If a new version is found, the update dialog opens automatically via the `app.update.available` event.
- If already up-to-date, inline text shows "Already up to date (vX.Y.Z)".
- On error: "Check failed: …" shown inline.

### Controls

| Control | Action |
|---------|--------|
| **Download & Auto-restart** (Windows, `available`) | `DownloadAppUpdate(downloadUrl)` — starts async download |
| **Open Release Page** (`available`) | `OpenURL(releaseUrl)` — opens release page in browser; closes dialog |
| **Skip this version** (`available`) | `SetSkippedUpdateVersion(latestVersion)` — persists skip; closes dialog |
| **Restart Now** (`ready_to_restart`) | `ApplyAppUpdate()` — writes bat script and exits; bat replaces exe and relaunches |
| **Later** (`ready_to_restart`) | Closes dialog without restarting |
| **Go to Downloads** (`download_failed`) | `OpenURL(releaseUrl)` — opens release page in browser; closes dialog |
| **×** (all states except `downloading`) | Closes dialog for the current session |

### Backend Methods

| Method | Description |
|--------|-------------|
| `GetAppVersion()` | Returns current version string (injected by `-ldflags` at build time; `"dev"` in local dev) |
| `CheckAppUpdate()` | Queries GitHub Releases API; returns `AppUpdateInfo` with platform-matched download URL |
| `CheckAppUpdateAndNotify()` | Calls `CheckAppUpdate()` and emits `EventAppUpdateAvailable` if an update is found; always notifies regardless of skipped version |
| `GetSkippedUpdateVersion()` | Returns the version tag stored in config as the user-skipped version |
| `SetSkippedUpdateVersion(version)` | Persists the skipped version tag to config; pass `""` to clear |
| `DownloadAppUpdate(url)` | Downloads new exe to temp file asynchronously; emits `app.update.download.done` or `app.update.download.fail` |
| `ApplyAppUpdate()` | Windows only — writes bat script for post-exit exe replacement, then calls `os.Exit(0)` |

### Version Injection (CI)

GitHub Actions builds inject the tag name at compile time:
```
wails build -ldflags "-X main.Version=${{ github.ref_name }}"
```
The startup check is skipped when `Version == "dev"` (local development).

---

## 13. My Agents

Browse the skills currently present inside each enabled agent.

### Layout

- Left sidebar now starts with a global **All** entry, followed by enabled agents.
- Selecting **All** opens the cross-agent grouping surface for every enabled agent's `pushDir` plus all configured `scanDirs`, using a **left group sidebar + right card grid** layout.
- Main area shows one shared toolbar plus a top segmented control for the skills and memory surfaces when a concrete agent is selected.
- For a concrete agent, the **Skills** surface now has two states: **Browse** and **Enablement Management**.
- The segmented control defaults to **Skills** when a concrete agent page first loads.
- In Chinese mode the segmented labels are localized instead of mixing English into the primary workflow.
- Switching to another agent keeps the current panel selection instead of forcing the page back to **Skills**.

### Toolbar

| Control | Description |
|---------|-------------|
| **Skills / Memory / MCP segmented control** | Shown only for a concrete agent; switches the right-side content surface between grouped skill management, memory preview, and on-disk MCP inspection |
| **Search input** | Filters only the currently active panel in real time |
| **Sort toggle** | Stays shared in the toolbar; in **All** and concrete-agent **Skills** it sorts grouped skill names, and in **Memory** it reorders the visible memory entries within that panel |
| **Create Group** | Shown only in **All**; opens an in-page dialog to create a global skill-name group |
| **Manage Enablement / Back to Browse** | Shown only in a concrete agent's **Skills** surface; switches between the browse surface and the enable/disable management surface |
| **Manual Pull / Batch Delete** | Shown only in **Skills → Browse**; hidden while the enablement-management surface is active |
| **Codex restart hint** | Shown only in Codex **Skills**; reminds the user that enablement changes apply after restart |

The result counter in the toolbar is panel-scoped:
- **All** counts visible grouped skill names only.
- **Skills** counts visible grouped skill names only.
- **Memory** counts visible memory preview entries only.

### All View

- The **All** entry is a cross-agent management surface, not a real agent.
- It aggregates all enabled agents' current skill names from both push paths and scan paths, then collapses them by **skill name**.
- The left sidebar lists **All / Ungrouped / named groups** and shows the current card count for each group.
- The sidebar footer includes **Create Group**. Named groups also support right-click **Rename / Delete** actions.
- The right side is a multi-row card grid. Each card shows the skill name, current global group, which agents contain that name, and the total number of discovered on-disk instances.
- It does not show skill descriptions, frontmatter details, or version differences.
- A skill name can belong to at most one global group.
- Group assignments are intentionally name-based only and ignore version mismatches across agents.
- Users can drag a skill card onto a sidebar group to reassign it, or drop it on **Ungrouped** to clear the assignment.
- Group create, rename, and delete all happen through in-page dialogs instead of browser prompts.

### Memory Panel

- Shown only when the top segmented control is switched to **Memory**.
- Shows the selected agent's currently configured main memory file and rules directory content directly from that agent's filesystem paths.
- Header includes a **Refresh** action so users can re-read the agent's current on-disk memory state without leaving **My Agents**.
- **Memory File** card shows the configured file path, an **Open File** action, and the current file content preview. If the path is missing or the file does not exist yet, the card keeps the configured path area visible and shows the corresponding empty state instead of failing the whole page.
- **Rules Directory** area shows the configured directory path, an **Open Directory** action, and one preview card per flat `.md` file found inside that directory.
- Rule cards mark `sf-*.md` files as **Managed** so users can distinguish SkillFlow-managed module memories from other agent-local rule files.
- The shared search input filters memory preview items only while **Memory** is active, and when nothing matches the panel shows a dedicated empty-search message instead of falling back to the skill empty states.

### MCP Panel

- Shown only when the top segmented control is switched to **MCP**.
- Reads the selected agent's configured **MCP Config File** directly from disk (supporting standard JSON, OpenClaw JSON5, and Codex TOML).
- **MCP Config File** card shows the configured path and an **Open File** action (copies the server path with a visible toast in headless Web mode).
- Each discovered MCP server card displays its transport badge (`STDIO` / `HTTP` / `SSE`), name, command/URL preview, and environment/header key chips (secret keys show a lock icon without exposing raw secret values), along with **Managed** vs **Local** and **In Library** badges.
- Unmanaged entries not yet in the library offer a one-click **Import to My MCP** button (saving structure to the syncable library, routing real secrets into local-only storage, and adopting the entry as managed); every card also supports **Remove** from that agent.

### Skills Panel

- Shown only when the top segmented control is switched to **Skills**.
- The Skills panel now has two states:
  - **Browse**: keeps the existing push-path and scan-path card grids for the selected agent.
  - **Enablement Management**: reorganizes the current agent's manageable skills by the shared global groups and splits them into **Enabled** and **Disabled** card sections.
- Browse keeps the existing multi-column grids so users can inspect real files in the push path and scan paths.
- Pull candidates exclude SkillFlow's **managed installs** (recorded copies or links pointing into the library), so a force pull can never destroy a library skill; the "updatable" pill is no longer shown because updates are force-applied automatically.
- In Enablement Management, each skill card shows the group, path count, and final enablement state for that agent, plus direct **Enable / Disable** and **Open Directory** actions.
- Each real group inside Enablement Management also exposes **Enable Group / Disable Group** actions.
- For Codex, enablement is persisted through `~/.codex/config.toml` `[[skills.config]]` entries. SkillFlow disables a path by writing `enabled = false` and re-enables it by removing the matching disabled entry.
- If multiple Codex skill instances share the same name, SkillFlow enables or disables all of them together.

---

## 14. My Prompts

Store reusable system prompts inside the synced `prompts/` directory.

### Navigation & Storage

- Sidebar adds **My Prompts** directly below **My Agents**.
- Each prompt is stored as `prompts/<category>/<name>/system.md` plus a sidecar `prompts/<category>/<name>/prompt.json` under the backup root, so both object-storage providers and the Git provider sync the same prompt files automatically.
- Prompt names are required, globally unique in the library, and used as the folder key.

### Layout

- The page mirrors **My Skills** with a left category sidebar and a right content pane.
- Categories support **Default** as the built-in fallback group.
- Just like the other primary routes, re-entering **My Prompts** remounts the page and reloads current prompt data instead of keeping a long-lived stale page instance.
- Prompt cards are filtered by selected category, keyword search, and A-Z / Z-A sorting.
- Search supports logical `and` / `or` syntax, for example `review and golang` or `summary or changelog`.

### Category Management

- Categories can be created from the sidebar.
- Non-default categories support rename and delete from the context menu.
- Prompt cards can be dragged onto categories to move them, matching the category-drop behavior from **My Skills**.

### Prompt Cards

- Cards reuse the same visual language as Skill cards (`card-base`, hover glow, compact actions).
- Each card shows **name**, optional **description**, and the opening content excerpt by default.
- Cards no longer show related image thumbnails or saved web-link chips in the list, keeping the prompt grid focused on text scanning.
- When the content is longer than the preview window, the card displays **Click to view more**.
- Top-right action button copies the full prompt content to the desktop clipboard in one click, preserving multi-line content on Windows.
- If the prompt content contains `{{arg_name}}` parameter placeholders, clicking copy first opens a parameter-fill dialog: the number of inputs equals the number of parameters (one `arg_name:` input per line). Pressing Enter or clicking Confirm validates completeness first — any unfilled input turns red with a prompt — and only then substitutes the placeholders with the entered values and copies the result to the clipboard. Content without placeholders copies directly.
- Prompt copy now falls back across desktop runtime, browser clipboard, and document copy APIs so the action still succeeds when one clipboard path is unavailable.
- Bottom-right **Delete** action opens a confirmation dialog before removing both the card and the underlying prompt folder.

### Prompt Editor

- Clicking **Add Prompt** opens a built-in editor with fields for **name** (required), **description** (optional), **category**, and full `system.md` content.
- The editor supports up to **3 related image URLs**. Saved images stay visible in the image panel, while the image add-input row moves to the shared attachment area after the main prompt content for cleaner reading flow.
- Each saved image thumbnail exposes a small delete action in the top-right corner.
- Clicking an editor thumbnail opens an enlarged in-app preview overlay above the editor instead of sending the user to the external browser.
- The editor now keeps the footer reachable inside smaller desktop windows by constraining the body and prompt content area with internal scrolling instead of growing beyond the app window.
- The editor supports **web links** through a single-line markdown input placed in the shared attachment area after the main prompt content. Clicking **Add** appends the parsed link above as a clickable chip using the markdown label text from `[Label](https://example.com/doc)`, then clears the input field.
- The editor content area provides an **Insert Parameter** button that inserts a `{{arg_name}}` parameter placeholder (e.g. `{{arg_1}}`) at the current cursor position, auto-numbering each inserted parameter for use as a template variable.
- Clicking an existing prompt card opens the same editor pre-filled for editing and rename operations.
- Saving writes the prompt body back to `prompts/<category>/<name>/system.md` and writes metadata such as description, image URLs, and web links to `prompts/<category>/<name>/prompt.json`.

### Import / Export

- Toolbar **Import** reads a JSON prompt library file, preserves the imported category for each prompt, and when a prompt name already exists locally it asks whether to **Skip** or **Overwrite** before writing anything.
- The import conflict dialog includes **Apply the same action to the remaining {count} conflicts**, so one decision can be reused for the rest of the current import run without turning it into a saved global preference.
- Toolbar **Export** now expands an inline export bar instead of exporting immediately.
- The export bar supports **All**, the currently selected left-sidebar category, and **Pick**.
- **Pick** supports multi-select export within the current left-sidebar scope. When the sidebar is on **All**, selection spans the whole prompt library; when the sidebar is on a concrete category, selection is limited to that category.
- Exported JSON still preserves each prompt's own category, image URLs, and web links.

---

## 15. My Memory

SkillFlow provides a unified memory management surface for authoring personal AI coding assistant memories once and distributing them to multiple agent tools. The page manages both the shared main memory and reusable module memories, while the agent side can preview the exact synced result.

### Memory Types

- **Main Memory**: A single `main.md` file containing global instructions shared across all configured agents.
- **Module Memories**: Individual topic-focused markdown files (e.g., `coding-style`, `testing-rules`) stored under `rules/` and referenced from the main memory when pushed.

### Page Layout

The My Memory page shows:
- A top toolbar with **Search**, **New Module**, and **Batch Push**.
- A prominent **Main Memory card** with per-agent push status chips.
- A **two-column module grid** where every module card shows a content preview, a global enabled/disabled badge, an enable/disable action, and the module-ref hint.
- A top **Auto Sync** panel (one agent per row) where each enabled agent can be set to `Off`, `Auto Merge`, or `Auto Takeover`. The panel starts collapsed with an active-count summary, supports manual expand/collapse, automatically expands when entering **Batch Push**, restores/collapses when exiting **Batch Push**, and auto-collapses when scrolling the content list.
- A **Batch Push** mode that turns the page into an inline multi-select flow, keeps main memory required, and lets users choose target agents plus one shared push mode for the current push.
- A right-side **Edit Drawer** anchored as a fixed overlay, widened to roughly 72% of the viewport up to a 960 px cap, with Edit / Preview tabs, save, delete, and open-in-editor actions only.
- A **New Module** dialog for creating module memories inline. Module names must match the lowercase `a-z`, `0-9`, `-` format used for exported agent rule files.

### Batch Push Flow

- Clicking **Batch Push** does not open a modal.
- The page enters an inline selection state:
  - the main-memory card is selected and required
  - each module card shows a checkbox in the top-right corner
  - the top panel switches from **Auto Sync** to **Push Target Agents**
  - users multi-select target agents
  - users choose one push mode for the whole operation: **Merge** or **Takeover**
- The push writes the selected module set to the selected agents and rebuilds main-memory module references from that same selection.
- Any previously SkillFlow-managed module files on the target agent that are not part of the current selection are removed during that push, so the agent rules directory matches the chosen module set.
- Explicit module references are rendered as one markdown link per line inside a dedicated `<skillflow-module>...</skillflow-module>` block, for example `[testing](rules/sf-testing.md)`.
- Those module links always use forward-slash relative paths from the agent main-memory file so synced configs stay portable across different machines.
- Antigravity is an exception: its modules are written to `~/.gemini/config/rules/sf-*.md` with `trigger: always_on` frontmatter and are auto-discovered by both the App and the `agy` CLI, so no explicit `<skillflow-module>` block is added to `GEMINI.md`.
- Because push status compares against the full current local memory set, a partial batch push keeps that agent in **Pending** until it matches the current main memory plus the full local module set again.

### Auto Sync Behaviour

- The **Auto Sync** panel is per agent and exposes three modes: `Off`, `Auto Merge`, and `Auto Takeover`.
- Enabling either auto-sync mode immediately pushes the current main memory plus all currently enabled module memories to that agent using the selected mode.
- After auto sync is enabled, editing the main memory, creating a module, saving a module, toggling a module enabled state, or deleting a module automatically syncs the change to every enabled auto-sync agent.
- Disabling a module removes it from the auto-sync baseline: SkillFlow deletes the managed `sf-<name>.md` file from each auto-sync agent and rewrites the main-memory module reference block to exclude it.
- When a module is deleted locally, SkillFlow also removes the corresponding managed `sf-<name>.md` file from each auto-sync agent and rewrites the main-memory module reference block to match.

### Editing Behaviour

- Closing the drawer with unsaved changes shows a confirmation with **Discard**, **Save and Close**, and **Keep Editing**.
- The preview tab renders Markdown instead of raw text.
- Each module drawer includes a delete action that opens a dedicated confirmation dialog with the module name and a short content preview before removal.

### Push Modes (per agent)

| Mode | Behaviour |
|------|-----------|
| **Merge** | SkillFlow writes the main memory inside `<skillflow-managed>...</skillflow-managed>` and writes explicit module refs in a separate `<skillflow-module>...</skillflow-module>` block. Content outside those SkillFlow-managed sections is preserved. Before writing, SkillFlow repairs incomplete managed tags so the next sync can rebuild a clean managed block. |
| **Takeover** | SkillFlow owns the entire memory file and rules directory for the managed memory content. |

### Push Status

Each agent shows one of three statuses:

| Status | Meaning |
|--------|---------|
| ✓ Synced | Last push matches current local main memory plus the current local enabled module set. |
| ⚠ Pending | Local memory has changed since the last full push, or the agent currently reflects only a partial module selection. |
| Never Pushed | The agent has never received a memory push from SkillFlow. |

### Module File Naming

Module memories are written with an `sf-` prefix to the agent rules directory (e.g., `coding-style` → `sf-coding-style.md`).

### Open in External Editor

Each memory drawer provides an **Open in Editor** button that opens the file in the system default text editor. SkillFlow detects file changes and refreshes the content automatically.

### Agent Settings

In **Settings → Agents**, each agent now exposes:
- **Skill Paths** – grouped block containing the push directory plus the editable multi-row scan directory list.
- **Memory Paths** – grouped block containing the main memory file and rules directory.
- **Memory File** – path to the agent's main memory file (default shown; user-overridable).
- **Rules Directory** – path to the agent's rules directory. Built-in agents without a first-party rules-directory concept, such as Copilot, Pi, and DeepSeek Harness, keep this empty by default.

### Agent-side Verification

The **My Agents → Memory** panel lets users inspect the selected agent's current main memory file and flat rules-directory markdown files directly from disk, including `sf-*.md` files marked as **Managed**. This acts as the verification surface for memory auto sync and batch push results.

### Cloud Backup

Memory content files (`memory/main.md` and `memory/rules/*.md`) are included in cloud backup. The local configuration file (`memory/memory_local.json`) is excluded from backup.

---

## 16. My Subagents

Browse, search, and distribute reusable agent persona definitions (subagents) across AI coding agents that accept markdown agent files, such as the agency-agents collection.

### Navigation & Storage

- Sidebar adds **My Subagents** (Bot icon) directly below **My Memory**; the route is `/subagents`.
- Each subagent is stored as `subagents/<category>/<slug>/agent.md` plus a sidecar `subagents/<category>/<slug>/subagent.json` under the backup root, so object-storage and Git backup providers sync subagent files automatically, the same as prompts.
- The slug is the imported markdown file base name (for example `engineering-backend-architect`) and is globally unique in the library.

### Built-in Source

- The page is backed by two built-in agent collection repositories: the English original `github.com/msitarzewski/agency-agents` and the Chinese community edition `github.com/jnMetaCode/agency-agents-zh` (328 agents across 22 departments).
- By default the source follows the active UI language: a Chinese interface uses the Chinese repo, an English interface uses the English repo. The choice is persisted in the config file (`subagentSourceLang`: `""` for auto, `"en"`, or `"zh"`) and is therefore included in cloud backup.
- The toolbar offers a three-way segmented control — **Auto** / **中文** / **English** — to switch the built-in source language. Switching pins the selected language, removes cards previously imported from the other language's built-in repo, and syncs the newly selected source. Manually imported cards (empty or custom source) are preserved.
- On open, if no sync has happened in the last 24 hours (tracked in local storage), the app silently clones or fetches the effective repo and imports every discovered agent markdown file.
- A sync **overwrites** cards whose frontmatter or body changed upstream, **adds** new agents, and reports **unchanged** ones; it never deletes cards that disappeared from the repo (removal stays a manual action).
- The toolbar **Check for updates** button forces a sync of the currently selected source regardless of the 24-hour throttle.
- A status banner reports the outcome: "added N, updated M, unchanged K", "Up to date, N agents total", or the sync error (for example git not installed, network blocked).
- Subagents imported from a built-in repo record that repo's URL as their source (for example `github.com/msitarzewski/agency-agents` or `github.com/jnMetaCode/agency-agents-zh`), so they are distinguishable from manually imported ones.

### Import (Custom Folder)

- Toolbar **Import Folder** opens a native directory picker.
- The import scan walks the selected folder recursively (up to 3 levels) and imports every `*.md` file whose YAML frontmatter contains both `name` and `description`; other markdown files such as README or docs are ignored.
- The category is derived from the first path segment under the selected folder (for example `engineering`, `marketing`, `design` from the agency-agents repo layout); files directly at the root fall back to **Default**.
- Existing subagents with the same slug are skipped, and the status bar reports how many cards were imported.

### Layout & Search

- Left category sidebar shows **All** with the total plus each category with its count; categories are derived from imports, so there is no manual category CRUD on this page.
- The search box filters cards by slug, display name, description, category, and vibe, and supports the same logical `and` / `or` expression syntax as prompts, with A-Z / Z-A sorting.

### Cards

- Each card shows the frontmatter emoji and persona name, a description excerpt, the category badge, and small agent icons for every agent the subagent is currently installed to.
- Cards without installs show **Not installed**; cards with installs show a green status dot.
- Clicking a card opens a detail dialog with the slug, category, source, vibe, and the full agent markdown definition, plus a shortcut button into install management.
- Hover actions: **Manage install** (gear) and **Delete**.

### Install Management

- **Manage install** opens a dialog listing the configured markdown-agent targets. Each target shows a checkbox, the agent icon, and the target directory. Built-in agents default to `~/.claude/agents` (Claude Code), `~/.gemini/config/agents` (Antigravity), `~/.config/opencode/agents` (OpenCode), and `~/.copilot/agents` (Copilot); every directory is editable in **Settings → Agents → Subagent Directory**.
- Antigravity is one built-in target for both the desktop App and the `agy` CLI: they read the same `~/.gemini/config` customizations, so installing a persona once makes it available in both surfaces. Gemini CLI's legacy `~/.gemini/agents` directory is no longer used as the default.
- Checking an agent installs (or refreshes) `<slug>.md` into that agent's agents directory; unchecking removes the file. Confirm applies both directions in one pass.
- The target list is resolved from the agent profiles in Settings: every enabled agent with a subagent directory (configured or default) is offered. Custom agents appear as install targets once their **Subagent Directory** field is filled in, so users can install personas into any AI tool that reads markdown agent files.
- Built-in agents whose subagent directory is left empty fall back to their default directory. Codex, OpenClaw, Pi, and DeepSeek Harness default to empty (their native formats require conversion from markdown, or they have no markdown persona concept), but users can still configure a directory manually if they accept raw markdown install.

### Delete

- Deleting a card removes it from the library only; files already installed into agent directories are not affected, as stated in the confirmation dialog.

---

## 17. Headless Linux Web (Server Build)

- The `server` build (`go build -tags server`) runs the same backend as a headless HTTP daemon on port `7390` by default and serves the same React UI to a remote browser. A non-loopback listener requires an access token (`SKILLFLOW_WEB_TOKEN`, `--token-file`, or a token set in the page); without one the server refuses to start.
- Sign in with the access token on the login page. The server issues an HttpOnly `SameSite=Strict` session cookie valid for 12 hours; browser JavaScript never sees the token. Failed logins are rate-limited to 10 per minute per client IP.
- Settings → General → **Web access** shows the token source and connection security. When the token is stored in `config_local.json`, the current token and a new token can be entered in the page; other browser sessions are signed out while the current one stays active. Environment-variable and token-file sources are shown as externally managed and cannot be changed in the page.
- Business features call the same `/invoke` gateway as the desktop daemon. Real-time events arrive through `/events` and drive backup progress, Git conflict dialogs, skill updates, and memory notifications exactly as in the desktop app.
- File-related features keep the same end result:
  - **Import local skills / subagents**: choose a directory on the server with the directory picker, or upload a folder from the browser (folder picker, drag-and-drop, or ZIP). Uploads are written below `<DataDir>/runtime/uploads/` and cleaned up after import.
  - **Prompt import**: pick a JSON file in the browser; validation, conflict preview, overwrite selection, and cancellation behave the same as desktop.
  - **Prompt export**: exports the same JSON bundle and downloads it in the browser.
  - **Open path / log / data / backup directory**: the server path is copied to the clipboard with a visible notice; a remote browser cannot open the server host's file manager.
- **Skill installs & automatic updates**: the manage-install dialog, the Skill Install Mode setting, and the auto-update status strips are identical to desktop; installs/uninstalls and symlink creation happen on the server host's filesystem, and update events reach the browser through `/events` with the same payload shape.
- Auto-update remains Windows-desktop-only. The update dialog offers a download link and explains that the server binary must be replaced and the service restarted manually, as on macOS.
- **Launch at login** is desktop-only. Headless server builds never create, modify, or remove OS desktop startup items (Windows Startup, macOS LaunchAgents, or XDG autostart), preserve any local desktop `launchAtLogin` value in `config_local.json`, and show a read-only hint in Settings → General directing operators to manage server startup with systemd, Docker, or the host service manager.
- Security headers and same-origin CORS are applied to all responses; `/invoke` is limited to 8MB and `/api/upload` to 256MB. Serve the server behind TLS for any non-local access.

---

## 18. My MCP

Manage Model Context Protocol (MCP) server definitions in one place, sync structure safely across devices, and distribute them non-destructively to all built-in and custom agents.

### Storage & Local Secret Readiness Gate

- **Cloud-synced structure + local-only secrets**: Server definitions and secret key declarations are stored in `<AppDataDir>/mcp/servers.json` (included in cloud backup and Git sync), while secret environment variable and HTTP header values live exclusively in `<AppDataDir>/mcp/mcp_local.json` (never uploaded).
- **Secret readiness gate**: Whenever an MCP server declares secret keys whose values are not yet configured on the current machine, the card displays an amber **Missing Local Secrets** badge and both frontend and backend block pushing that server to any agent. Auto-sync and post-restore compensation safely skip unready servers until the local secret is filled in and saved.

### Three Ways to Add MCP Servers

- **Paste JSON**: Paste `{"mcpServers": {...}}`, OpenCode `{"mcp": {...}}`, VS Code `{"servers": {...}}`, or bare server blocks straight from READMEs (JSON5 comments and trailing commas supported). Sensitive keys (`TOKEN`, `KEY`, `SECRET`, `PAT`, `AUTHORIZATION`, etc.) are automatically flagged as local secrets while template placeholders are stripped.
- **Import from Agents**: Scan all enabled agent config files on disk. Importing splits the structure into `servers.json` and routes real secret values directly into local `mcp_local.json` so imported servers are ready to distribute to other agents immediately, with an option to mark the original entry as SkillFlow-managed.
- **Visual Editor Drawer**: Right-side drawer supporting `Stdio`, `Streamable HTTP`, and `SSE` transports, multi-line arguments, environment variables, and HTTP headers. Every key-value row has a lock toggle switching between **Local Secret** (masked password input with eye toggle) and **Plain Value**.

### Surgical Multi-Agent Distribution & Auto-Sync

- Covers every built-in agent with a first-party MCP config file (**Claude Code** `~/.claude.json`, **Antigravity** `~/.gemini/config/mcp_config.json`, **Codex** `~/.codex/config.toml`, **OpenCode** `~/.config/opencode/opencode.json`, **Copilot** `~/.copilot/mcp-config.json`, **OpenClaw** `~/.openclaw/openclaw.json`, **Pi** `~/.pi/agent/mcp.json`) plus any **Custom Agent** with an **MCP Config File** path (standard `mcpServers` JSON, compatible with Cursor, Windsurf, Claude Desktop, etc.). **DeepSeek Harness** configures MCP through Cordis YAML overlays instead of a dedicated file, so it joins distribution only after an **MCP Config File** path is configured manually. Pi rejects legacy SSE servers; pushing one surfaces a warning.
- **Merge mode (default)**: Uses per-agent `managedServers` tracking to add, update, and prune only SkillFlow-managed keys while preserving unrelated host fields (Claude session state, OpenCode `instructions`, Codex `[[skills.config]]` and TOML comments) and user-authored unmanaged MCP servers. Unmanaged name collisions prompt **Skip Conflicts** or **Overwrite & Adopt**.
- **Takeover mode**: Aligns the target agent's MCP block strictly with the pushed selection.
- **Single-card Distribute & Inline Batch Push**: Toggle target agents per card to install or uninstall in one pass, or enter inline Batch Push mode to push multiple ready servers at once.
- **Auto-Sync**: The top panel matches the My Memory layout (one agent per row) to configure `Off`, `Auto Merge`, or `Auto Takeover` per agent, and supports expand/collapse (collapsed by default, auto-expands on Batch Push, and auto-collapses when exiting Batch Push or scrolling the server list). Every file mutation snapshots the previous config into `runtime/mcp-backups/` and refuses to overwrite malformed host files.

---

*Last updated: 2026-12-12*
