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
13. [Agents](#13-agents)
14. [My Prompts](#14-my-prompts)
15. [My Memory](#15-my-memory)
16. [My Subagents](#16-my-subagents)
17. [Headless Linux Web (Server Build)](#17-headless-linux-web-server-build)
18. [My MCP](#18-my-mcp)
19. [Personas & Master Password Vault](#19-personas--master-password-vault)
20. [Remote Hosts & Remote Agents (SSH / SFTP)](#20-remote-hosts--remote-agents-ssh--sftp)
21. [Hooks Management](#21-hooks-management)

---

## 1. Navigation & Shell

A fixed left sidebar (w-56) provides navigation throughout the app.

| Route | Icon | Label |
|-------|------|-------|
| `/tools` | Cpu | Agents |
| `/` | Layers | Skills |
| `/memory` | BrainCircuit | Memory |
| `/mcp` | PlugZap | MCP |
| `/hooks` | Webhook | Hooks |
| `/subagents` | Bot | Subagents |
| `/personas` | UserRoundCog | Personas |
| `/prompts` | TerminalSquare | Prompts |
| `/starred` | Star | Starred Repos |
| `/backup` | Cloud | Cloud Backup |
| `/settings` | Settings | Settings |

- Active route: highlighted with a spring-animated theme-tinted surface (`layoutId`), left accent indicator bar, top specular edge, and restrained glow.
- Inactive routes: muted text with crisp hover highlight and subtle icon nudge.
- Top-left of sidebar: the `SkillFlow` wordmark frames the app icon inside a precision-bordered accent badge alongside the brand title.
- Top-right of sidebar: **Languages** shortcut button; toggles immediately between **Chinese** and **English**, and persists the preference to `localStorage`.
- Next to it: **Palette** theme selector menu; opens a glass dropdown listing all four Precision Craft themes (**Titanium**, **Forge**, **Telemetry**, and **Blueprint**) with live color swatches and an active check indicator.
- Primary sidebar section lists the core navigation items in order: **Agents**, **Skills**, **Memory**, **MCP**, **Hooks**, **Subagents**, **Personas**, **Prompts**, and **Starred Repos**.
- The lower utility section keeps **Cloud Backup**, **Settings**, and **Feedback**.
- Legacy routes remain valid for compatibility:
  - `/sync/push` redirects to `/`
  - `/sync/pull` redirects to `/tools`
- Bottom-left **Feedback** button: opens the GitHub "new issue" page in the default browser.
- Window close button behavior: clicking the top-left close button closes the current UI process instead of only hiding it. The background `daemon` remains in the tray/menu bar, so `Show SkillFlow` or launching the app again opens a fresh window.
- Primary-page refresh behavior: route transitions still remount the page subtree keyed by `location.pathname`, but list pages (**My Skills**, **My Agents**, **My Memory**, **My MCP**, **My Subagents**, **My Prompts**, **Starred Repos**) keep their last successful payload in an in-memory session cache. Re-entering a page renders the cached list instantly and silently revalidates against the backend in the background, so tab switches no longer flash a **Loading...** placeholder; the placeholder only appears on the first visit before any data has loaded. The cache lives in the UI process, so it resets when the window is closed and reopened.
- Page prefetch behavior: after the shell is ready, the remaining page bundles are prefetched while the browser is idle, and hovering a sidebar entry prefetches that page immediately, so the first navigation to a tab does not wait on a cold page import.
- List load failure behavior: if a list page cannot load any data (for example the backend is still starting), it shows **Failed to load** with a **Retry** button instead of a misleading empty state; when cached data exists, a failed background refresh keeps the cached list visible.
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
- Card rendering: skill cards mount straight into their final visible state on every page entry (no opacity-0 entry stagger), so a background refresh, route transition, or startup remount can never leave the grid blank; only the page-level fade animates.
- Card bottom status row: source badge (GitHub / manual) + **installed-agent icon row** (up to 4 icons, overflow collapsed into `+N`) + a green status dot (installed) or "Not installed" text; the data source is the **install records** (`installedAgents`), not directory presence.
- **Click a card** — opens the skill detail dialog with a shared-element morph transition from the clicked card (and back on close); **hover actions** — Manage install (gear) and Delete.
- **Empty state** — "No Skills found" message with usage hint.
- **Load failure state** — when the skill list fails to load and no cached data exists, the grid shows "Failed to load" with a **Retry** button instead of the empty state.
- **Right-click skill menu** — includes move-to-category actions for every category other than the current one, plus delete; there is no update item anymore.
- **Drag-and-drop** — drag a skill card to a category in the sidebar to move it; when drag starts, a smaller floating card follows the cursor; once a sidebar category is targeted, the original card collapses into a thin line until drag ends. Dragging a folder from the OS file manager onto the window imports it directly.
- **Window-level drag overlay** — blurred theme surface overlay with "Drop to Import Skill" message activates when a file is dragged over the window.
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

Organize starred Git repositories across four built-in functional groups — **Skills**, **Subagents**, **MCP**, and **Hooks** — plus any number of **user-created custom groups** for other repository collections. Every top-level group (both built-in and custom) supports **level-2 subgroups** for fine-grained classification, and every starred repository supports a **Markdown note / introduction** that syncs across devices. Direct push to agents remains intentionally disallowed from Starred Repos.

### Top-Level Groups (Built-in + Custom)

| Group | Discovery Rule | Import / Detail Behavior |
|-------|----------------|--------------------------|
| **Skills** (`/starred`) | Recursively scans directories containing `SKILL.md` / `skill.md` (case-insensitive, including repo root and nested `plugins/<plugin>/skills/<name>` paths) | Imports to **My Skills** (`ImportStarSkills`) |
| **Subagents** (`/starred/subagent`) | Recursively scans `.md` files with valid YAML frontmatter (`name` + `description`), skipping `SKILL.md` | Imports to **My Subagents** (`ImportStarSubagents`) |
| **MCP** (`/starred/mcp`) | Discovers MCP server definitions from `.mcp.json` / `mcp.json` / dedicated MCP JSON files and fenced JSON code blocks containing `mcpServers` / `servers` / `mcp` inside Markdown files (e.g. `README.md`), stripping placeholder secret values automatically | Imports to **My MCP** (`ImportStarMCPServers`) |
| **Hooks** (`/starred/hook`) | Scans `hook.json` bundles (with sibling `scripts/`) and `hooks.json` / `.claude/settings.json` hook collections, deduplicated via `git:<repo-source>#<subpath>` | Opens detail preview dialog before importing to **Hooks** (`ImportStarHooks`) |
| **Custom Groups** (`/starred/<groupId>`) | Bookmark-only collection (no local `git clone` or scanner required) | Click any repo card to open its **Markdown Note** preview/editor drawer |

- Click the **+** button next to the group tabs to create a new custom top-level group (`CreateStarRepoGroup`). When a custom group is active, open the **Manage current group** (`...`) menu next to the tabs to **Rename Group** (`RenameStarRepoGroup`) or **Delete Group** (`DeleteStarRepoGroup`, removing the group and its starred entries after confirmation). Built-in groups cannot be renamed or deleted.
- The same repository URL can be starred independently in multiple groups (each with its own subgroup and Markdown note); built-in groups share one local clone cache under `repoCacheDir` and deduplicate Git updates.
- Recursive repo scanning for built-in groups is bounded by the configurable **Remote Repo Recursive Scan Depth** setting in **Settings → General** (default `5`, saved range `1-20`).

### Level-2 Subgroups (Available in Every Group)

- Every top-level group — **Skills**, **Subagents**, **MCP**, and every **custom group** — displays a left **Subgroup Sidebar** in the top-level view:
  - **All** shows all repositories in the active top-level group with total count.
  - **Uncategorized** appears once subgroups exist and filters repositories without a subgroup.
  - Click **+ New Subgroup** (`CreateStarRepoSubGroup`) to add a level-2 subgroup inside the active group.
  - Use the row hover menu (`...`) or right-click context menu on any subgroup to **Rename** (`RenameStarRepoSubGroup`, updating member repos atomically) or **Delete** (`DeleteStarRepoSubGroup`, moving member repos back to **Uncategorized** without deleting the repositories themselves).
- Assign or move repositories between subgroups (`MoveStarRepoSubGroup`) in three ways:
  - Choose a subgroup in the **Add Repository** dialog (defaults to the currently selected subgroup).
  - Drag and drop a repository card onto any subgroup (or **Uncategorized**) in the left sidebar.
  - Use the **Move to subgroup** (`FolderInput`) button on the repo card or the subgroup selector inside the **Repository Note** drawer.
- In built-in groups' **Flat** view, selecting a subgroup filters the flattened skill / subagent / MCP grid to items belonging to repositories in that subgroup.

### Per-Repository Markdown Notes

- Every starred repository across both built-in and custom groups supports an optional Markdown note (`UpdateStarRepoNote`), synced in `star_repos.json`.
- Repo cards display a compact 2-line plain-text summary when a note is present and highlight the **Note** (`FileText`) icon button.
- Click the **Note** button on any repo card, the **Note** button in a built-in repo detail toolbar, or any repo card inside a custom group to open the right-side **Repository Note Drawer** with **Preview** (rendered Markdown) and **Edit** (monospace Markdown editor with `Cmd/Ctrl + S` save and unsaved-changes guard) tabs, plus inline subgroup switching.

### View Modes

| Mode | Icon | Description |
|------|------|-------------|
| **Folder** | Folder | Grid of repo cards for the active group; click a built-in card to drill into discovered items, or a custom-group card to open its Markdown note drawer |
| **Flat** *(built-in groups only)* | LayoutGrid | All discovered items across repos in the active group (and selected subgroup) shown in a single grid |

### Toolbar (Normal Mode)

| Button | Action |
|--------|--------|
| **Group Tabs** (`Skills` / `Subagents` / `MCP` / custom groups) + **+** / **...** | Switch top-level groups, create custom groups, and rename/delete the active custom group |
| **Search input** | In folder / custom-group view, filters repos by name, URL, subgroup, or Markdown note; in flat / repo detail view, filters discovered items by name/description/command |
| **Sort toggle** | Visible in flat view and repo detail view; switches the current item grid between **A-Z** and **Z-A** |
| **Batch Import** (CheckSquare) | Enters select mode when a built-in item grid is visible |
| **Update All** (RefreshCw) | *(Built-in groups only)* `UpdateStarredReposByKind(kind)` — clones/pulls all repos in the active group; icon spins while syncing |
| **Add Repository** (Plus, accent primary) | Opens "Add Repository" dialog for the active group (`AddStarredRepoByKind(kind, url, subGroup, note)`) |

### Toolbar (Select Mode)

| Button | Action |
|--------|--------|
| **Select All / Deselect All** | Toggles all visible items |
| **Import to My Skills / My Subagents / My MCP (n)** | Opens the library import dialog for the active panel |
| **Cancel** | Exits select mode |

Select mode across all three built-in panels keeps only library import (**Import to My Skills**, **Import to My Subagents**, **Import to My MCP**). Direct push to agents is not allowed; install or distribute items to agents afterwards from **My Skills**, **My Subagents**, or **My MCP**.

### Repo Card (Folder View & Custom Groups)

- Built-in groups: click to open the discovered item list for that repo (`/starred/<kind>/<repoEncoded>`). Custom groups: click to open the **Repository Note Drawer**.
- Draggable onto any subgroup in the left sidebar to reorganize.
- Card header highlights the repo host (for example `github.com`), active subgroup badge (when set), and a compact item count (`N skills` / `N subagents` / `N MCP`) for built-in groups, plus a 2-line preview of the Markdown note if present.
- **Note** (FileText icon) — opens the Markdown note preview/editor drawer for this repo.
- **Move to subgroup** (FolderInput icon, shown when subgroups exist) — quick menu to move the repo to any subgroup or **Uncategorized**.
- **Open in Browser** (ExternalLink icon) — opens repo URL in default browser.
- **Update** (RefreshCw icon, built-in groups only) — `UpdateStarredRepo(url)` — pulls latest commits.
- **Delete** (Trash2 icon, red on hover) — `RemoveStarredRepoByKind(kind, url)` — removes from the active group's starred list.
- Built-in group cards also show last sync time and any sync error below the repo source.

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
- Optional **Subgroup** selector (shown when the active group has level-2 subgroups; defaults to the currently selected subgroup).
- Optional **Markdown Note** textarea for recording a repo introduction right away.
- **"Add"** button — `AddStarredRepoByKind(kind, url, subGroup, note)`.
- Built-in groups clone the repo locally and automatically prompt the **HTTP Auth Dialog** or **SSH Auth Error Dialog** if authentication is required. Custom groups save the bookmark, subgroup, and note immediately without running `git clone`.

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

Mirror your skill library, prompts, memories, subagents, MCP configs, and sync-safe settings to a **Git Repository** (GitHub, GitLab, Gitee, or self-hosted Git).

### Status

- **Cloud disabled banner** (yellow) — shown when cloud backup is not configured; links to Settings.

### Actions

| Button | Label |
|--------|-------|
| **Backup Now** (Upload icon) | Backup Now |
| **Pull Remote** (Download icon) | Pull Remote |
| **Refresh** (RefreshCw) | Reloads the latest backup change result |

- Backup Now and Pull Remote are disabled when Git backup is not configured.
- **"Git sync complete"** (green) / **"Git sync failed"** (red) status messages.

### Backup Change List

- After each successful backup or pull, the page shows only the files involved in that operation, not the full remote file set.
- Backup page also shows **Last sync completed at** based on the most recent successful sync event in the current app session.
- Renders a per-run change list with action badges: `Added`, `Modified`, `Deleted`.
- Deleted entries show a deletion label instead of a file size.
- Refresh reloads the latest in-memory backup result for the current app session.
- Scrollable, max-height container.
- **Unified backup scope** — backup always uses `AppDataDir` as the Git working root. Synced content lives there under `skills/`, `meta/`, `prompts/`, `memory/`, `subagents/`, `mcp/`, `hooks/`, `personas/`, and `hosts/`, while the local-only directories `cache/`, `runtime/`, `logs/`, `meta_local/`, `skill_update_backups/`, and `.git/`, plus every `*local.json` file such as `config_local.json`, `star_repos_local.json`, `agent_installs_local.json`, and `hooks_local.json`, are excluded. The starred-repo clone cache at `repoCacheDir` is local-only and never part of backup scope.
- **Portable synced paths** — local paths persisted inside synced metadata (such as `meta/*.json`) are stored as forward-slash relative paths under `AppDataDir`, so restores continue to work across macOS, Windows, and Linux.
- **Local-only volatile skill metadata** — high-churn per-skill check timestamps (`LastCheckedAt`) are stored in local-only `meta_local/*.local.json` overlays, so they do not create cross-device git merge churn.
- **Local-only starred-repo sync runtime state** — per-repo `lastSync` and `syncError` are stored in local-only `star_repos_local.json`, so background sync attempts on one device do not churn synced repo metadata on other devices.
- **Local-only path config** — `config_local.json` stores machine-specific filesystem paths such as `repoCacheDir`, agent `ScanDirs` / `PushDir` / `MemoryPath` / `RulesDir`, and proxy settings; it is excluded from backup and git sync.
- **Other local-only device state** — per-device choices and runtime shell state such as launch-at-login registration and the last saved window size remain in `config_local.json`; skill install records (`agent_installs_local.json`, tracking which agents a skill is installed to and with which mode) are likewise device-local. Restoring on one machine therefore does not overwrite another machine's local behavior; skills restored onto a new device show as not installed and need to be reinstalled via **Manage install**.
- **Local-only cloud secrets** — sensitive credentials (such as Git HTTPS `token`) are stored only in `config_local.json`; synced `config.json` keeps only non-sensitive settings (`repo_url`, `branch`, `username`).
- **Git backup compatibility** — when Git backup uses a parent directory as the working tree, SkillFlow automatically moves any legacy nested `skills/.git` metadata aside so actual skill files remain trackable.
- **Post-restore device compensation** — after a successful pull/restore, newly restored starred repos are cloned locally right away; newly restored library skills are **not** auto-installed to agents (install records are device-local). They show as not installed in **My Skills** and can be reinstalled via **Manage install**.

### Auto-Backup

Triggering mutations (when cloud backup is enabled):

- Delete skill / bulk delete / manual import / pull from agent / automatic skill update / starred skill import
- Create / update / delete / move / import prompts and prompt categories
- Memory edits and module mutations
- Subagent import / sync / delete and starred subagent import
- MCP server create / update / delete / scan-adopt and starred MCP import
- Hook create / update / delete / preset import / adopt / script edits and starred hook import

Progress events surface in the UI via the Wails / daemon event stream (`backup.progress`, `backup.completed`, `backup.failed`).

### Git Sync

- **Repository bootstrap** — if the backup root is not a git repo, SkillFlow auto-initializes it and configures `origin` from the configured repo URL.
- **Remote binding self-heal** — if `origin` is missing or changed, SkillFlow auto-adds/updates it before pull/push.
- **Startup pull** — on every app launch, SkillFlow runs `git pull` on the Git backup root directory to fetch the latest remote changes.
- **Staggered startup background work** — the startup pull is still automatic, but it no longer starts in the same burst as every other startup check; SkillFlow spreads those jobs out after the UI becomes interactive.
- **Default branch detection & missing branch handling** — when the Branch field is left empty, SkillFlow detects the remote repository's default branch (`HEAD`, falling back to `main` for empty repositories). If the remote repository is completely empty (first-time setup), pull is skipped without failing; if the remote has other branches while the configured branch does not exist, pull returns an error listing the available remote branches and surfaces the error details on the Backup page (on both desktop and Web).
- **Auto-push after mutations** — automatically runs `git add -A && git commit && git push` after mutating operations when enabled.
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
- If a conflict is detected during startup (before the UI loads), it is stored as a pending flag and surfaced globally when the app shell (`App.tsx`) mounts (`GetGitConflictPending()`).

---

## 7. Settings

Configuration panel with four tabs in this order: **Agent Paths**, **Cloud Storage**, **Proxy**, **General**.

The Settings page content expands with the window up to a wider desktop-friendly maximum width instead of staying pinned to a narrow fixed column.

### Agent Paths Tab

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
| **Hooks config file** | Path to the agent's hooks config file (`hooksConfigPath`; built-in defaults: `~/.claude/settings.json`, `~/.gemini/config/hooks.json`, `~/.codex/hooks.json`, `~/.config/opencode/opencode.json`, `~/.copilot/hooks/sf-managed.json`; OpenClaw, Pi, and DeepSeek Harness default to empty; custom agents become Hooks distribution targets once filled in) |
| **Delete agent** (custom agents only) | Removes the custom agent entry |

**Add Custom Agent** entry point (dashed border):

- Opens a centered modal dialog instead of using an inline form.
- The dialog collects:
  - agent name
  - initial skill path (`pushDir`) and optional extra scan paths (`scanDirs`)
  - memory file (`memoryPath`) and rules directory (`rulesDir`)
  - optional subagent directory (`agentsDir`)
  - optional MCP config file (`mcpConfigPath`) and hooks config file (`hooksConfigPath`)
- Creating the agent seeds `scanDirs` with the initial skill path (plus any extra scan paths entered in the modal), and additional scan paths can also be edited later on the agent card inside **Skill Paths**.
- The dialog updates the current in-memory Settings draft; final persistence still happens through **Save Settings**.

### Cloud Storage Tab

| Control | Description |
|---------|-------------|
| **Backup provider** | Displays **Git Repo** and selects it automatically on load |
| **Credential fields** | Dynamically rendered from `RequiredCredentials()`: repo URL, branch (optional), username (optional), and access token (optional, secret). Sync-safe fields (`repo_url`, `branch`, `username`) remain in `config.json`, while `token` is stored only in `config_local.json` |
| **Auto-sync interval** | Number input (minutes); 0 = sync only after mutations; positive value starts a background periodic timer |
| **Enable auto backup toggle** | Turns on/off automatic post-mutation backups and the periodic timer |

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
- Each test enforces a **5-second timeout** and shows a toast notification with target URL, elapsed time, and either the received HTTP status or the transport error message.
- Receiving an HTTP response still counts as successful connectivity even when the status code is not `2xx` (for example `301` or `403`).

### General Tab

| Control | Description |
|---------|-------------|
| **Language** | Two buttons, **中文** and **English**, switch the entire frontend language immediately; shares the same state as the sidebar **Languages** button and persists to `localStorage` |
| **Appearance theme** | Four Precision Craft industrial-tech presets shown as preview cards: **Titanium** (default, anodized obsidian titanium with cool electric cyan accents and 1px specular edges), **Forge** (pure carbon industrial chassis with safety orange highlights), **Telemetry** (OLED deep-space console with holographic cyan edge accents), and **Blueprint** (Swiss industrial daylight slate with cobalt engineering blue); persisted to `localStorage` across desktop and Web; changes apply immediately without restart; legacy `dark` migrates to **Titanium** and legacy light presets (`young` / `light` / `sport`) migrate to **Blueprint** |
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
| **Bottom status row** | Source badge (icon + label inside one rectangular badge: GitHub icon + `GitHub` or folder icon + `Manual`) + installed-agent ToolIcon row (up to 4 icons, overflow collapsed into `+N`) + a green status dot (installed) or "Not installed" text; fed by the install records (`installedAgents`) |
| **Skill name** | Two-line clamp without a leading source icon; padded to avoid overlap with action buttons |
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

A floating info panel that appears 300 ms after hovering over a skill card across **Skills**, **Starred Repos**, and **Agents**.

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
| `backup.progress` | Each file processed | `{ currentFile: string }` |
| `backup.completed` | Backup finished | `{ completedAt: string, files: Array<{ path, size, action }> }` |
| `backup.failed` | Backup error | `string` (error message) |
| `skills.updated` | One skill's automatic forced update succeeded | `{ skillId, skillName, trigger, localEditsBackedUp }` |
| `skills.update_failed` | One skill's automatic forced update failed | `{ skillId, skillName, reason, trigger }` |
| `star.sync.progress` | One repo synced | `{ repoURL, repoName, syncError }` |
| `star.sync.done` | All repos synced | — |
| `git.sync.completed` | Git sync succeeded | `{ completedAt: string, files?: Array<{ path, size, action }> }` |
| `git.sync.failed` | Git sync error | `string` (error message) |
| `git.conflict` | Git merge conflict detected | `{ message: string, files?: string[] }` |
| `memory:content:changed` | External editor modified a memory file | `{ type: 'main' \| 'module', name?: string }` |
| `app.update.available` | Newer app version detected | `AppUpdateInfo` |
| `app.update.download.done` | Windows update binary downloaded | — |
| `app.update.download.fail` | Windows update download failed | `string` (error message) |

The Dashboard listens to `skills.updated` and aggregates the events (debounced) into one list reload plus one green status strip ("Auto-updated N skill(s)"); it listens to `skills.update_failed` and shows a dismissible red strip deduplicated per skill + reason. **Agents** also listens to `skills.updated` and refreshes automatically.
`App.tsx` globally listens to `git.conflict` (and checks `GetGitConflictPending()` on shell mount) so the Git conflict resolution dialog surfaces regardless of the active route, while the Backup page listens to `git.sync.completed` / `git.sync.failed` and `backup.*` events.
`App.tsx` also listens to all three `app.update.*` events, parses the emitted `AppUpdateInfo` payload, and drives the update dialog state machine.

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
- If already up-to-date, a toast notification shows "Already up to date (vX.Y.Z)".
- On error: "Check failed: …" is shown as an error toast.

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

## 13. Agents

Browse the skills, memory files, MCP configuration, and subagent files currently present inside each enabled agent.

### Layout

- Left sidebar lists enabled agents only (the global **All** entry and skill-group / enablement management views have been removed).
- Opening **Agents** automatically selects the first enabled agent.
- Main area shows one shared toolbar plus a top segmented control with four tabs: **Skills**, **Memory**, **MCP**, and **Subagents**.
- The segmented control defaults to **Skills** when the page first loads.
- In Chinese mode the segmented labels are localized (`技能`, `记忆`, `MCP`, `子代理`).
- Switching to another agent keeps the current tab selection instead of forcing the page back to **Skills**.

### Toolbar

| Control | Description |
|---------|-------------|
| **Skills / Memory / MCP / Subagents segmented control** | Switches the right-side content surface between on-disk skills, memory preview, MCP inspection, and subagent inspection for the selected agent |
| **Search input** | Filters only the currently active tab in real time |
| **Sort toggle** | Shared A-Z / Z-A sort toggle scoped to the currently active tab |
| **Manual Pull / Batch Delete** | Shown only in the **Skills** tab |

The result counter in the toolbar is tab-scoped:
- **Skills** counts visible push-path and scan-path skills (or scanned candidates while in Manual Pull mode).
- **Memory** counts visible memory preview entries.
- **MCP** counts visible MCP server entries.
- **Subagents** counts visible subagent Markdown entries.

### Memory Panel

- Shown only when the top segmented control is switched to **Memory**.
- Shows the selected agent's currently configured main memory file and rules directory content directly from that agent's filesystem paths.
- Header includes a **Refresh** action so users can re-read the agent's current on-disk memory state without leaving **Agents**.
- **Memory File** card shows the configured file path, an **Open File** action, and a read-only rendered Markdown preview of the current file content (headings, lists, blockquotes, code blocks, horizontal rules, and external `http`/`https`/`mailto` links opened via the platform shell on both desktop and headless Web; unsafe schemes and `/` relative links degrade to plain text, and standalone `<skillflow-managed>` / `<skillflow-module>` markers stay separated from adjacent blocks). If the path is missing or the file does not exist yet, the card keeps the configured path area visible and shows the corresponding empty state instead of failing the whole page.
- **Rules Directory** area shows the configured directory path, an **Open Directory** action, and one compact rendered Markdown preview card per flat `.md` file found inside that directory.
- Rule cards mark `sf-*.md` files as **Managed** so users can distinguish SkillFlow-managed module memories from other agent-local rule files.
- The shared search input filters memory preview items only while **Memory** is active, and when nothing matches the panel shows a dedicated empty-search message instead of falling back to the skill empty states.

### MCP Panel

- Shown only when the top segmented control is switched to **MCP**.
- Reads the selected agent's configured **MCP Config File** directly from disk (supporting standard JSON, OpenClaw JSON5, and Codex TOML).
- **MCP Config File** card shows the configured path and an **Open File** action (copies the server path with a visible toast in headless Web mode).
- Each discovered MCP server card displays its transport badge (`STDIO` / `HTTP` / `SSE`), name, command/URL preview, and environment/header key chips (secret keys show a lock icon without exposing raw secret values), along with **Managed** vs **Local** and **In Library** badges.
- Unmanaged entries not yet in the library offer a one-click **Import to My MCP** button (saving structure to the syncable library, routing real secrets into local-only storage, and adopting the entry as managed); every card also supports **Remove** from that agent.

### Subagents Panel

- Shown only when the top segmented control is switched to **Subagents**.
- Reads the selected agent's configured **Subagents Directory** (`agentsDir`) directly from disk via `GetAgentSubagentsPreview(agentName)`.
- Header includes a **Refresh** action; the **Subagents Directory** card shows the configured path and an **Open Directory** action (copies the server path with a visible toast in headless Web mode).
- If `agentsDir` is unconfigured or does not exist yet on disk, the panel displays the corresponding non-blocking empty state.
- Each discovered Markdown subagent card shows its **In Library** or **Local** badge, optional emoji + display name, description excerpt, file path, and hover **Open File** action.
- Clicking a card opens an in-page detail dialog previewing the full Markdown content, with **Open File** and **Close** actions.
- Local entries that carry valid `name`/`description` frontmatter and are not yet in the library offer a one-click **Import to Subagents** action (`ImportAgentSubagent`); every card also supports **Remove** (`RemoveAgentSubagent`) with confirmation, removing the file only from that agent's directory without deleting it from the Subagents library.

### Skills Panel

- Shown only when the top segmented control is switched to **Skills**.
- Displays the selected agent's `pushDir` skills (deletable, supporting single delete and batch delete) and scan-only skills discovered in `scanDirs` (read-only).
- Supports inline **Manual Pull** mode to scan the agent's skill directories and import selected skills into a chosen library category.
- Pull candidates exclude SkillFlow's **managed installs** (recorded copies or links pointing into the library), so a force pull can never destroy a library skill; the "updatable" pill is no longer shown because updates are force-applied automatically.

---

## 14. My Prompts

Store reusable system prompts inside the synced `prompts/` directory.

### Navigation & Storage

- Sidebar lists **Prompts** directly below **Subagents**; the route is `/prompts`.
- Each prompt is stored as `prompts/<category>/<name>/system.md` plus a sidecar `prompts/<category>/<name>/prompt.json` under the backup root, so Git cloud backup syncs prompt files automatically.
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

In **Settings → Agent Paths**, each agent exposes:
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

- Sidebar lists **Subagents** (Bot icon) directly below **MCP**; the route is `/subagents`.
- Each subagent is stored as `subagents/<category>/<slug>/agent.md` plus a sidecar `subagents/<category>/<slug>/subagent.json` under the backup root, so Git cloud backup syncs subagent files automatically, the same as prompts.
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

- **Manage install** opens a dialog listing the configured markdown-agent targets. Each target shows a checkbox, the agent icon, and the target directory. Built-in agents default to `~/.claude/agents` (Claude Code), `~/.gemini/config/agents` (Antigravity), `~/.config/opencode/agents` (OpenCode), and `~/.copilot/agents` (Copilot); every directory is editable in **Settings → Agent Paths → Subagent Directory**.
- Antigravity is one built-in target for both the desktop App and the `agy` CLI: they read the same `~/.gemini/config` customizations, so installing a persona once makes it available in both surfaces. Gemini CLI's legacy `~/.gemini/agents` directory is no longer used as the default.
- Checking an agent installs (or refreshes) `<slug>.md` into that agent's agents directory; unchecking removes the file. Confirm applies both directions in one pass.
- The target list is resolved from the agent profiles in Settings: every enabled agent with a subagent directory (configured or default) is offered. Custom agents appear as install targets once their **Subagent Directory** field is filled in, so users can install personas into any AI tool that reads markdown agent files.
- Built-in agents whose subagent directory is left empty fall back to their default directory. Codex, OpenClaw, Pi, and DeepSeek Harness default to empty (their native formats require conversion from markdown, or they have no markdown persona concept), but users can still configure a directory manually if they accept raw markdown install.

### Delete

- Deleting a card removes it from the library only; files already installed into agent directories are not affected, as stated in the confirmation dialog.

---

## 17. Headless Linux Web (Server Build)

- The `server` build (`go build -tags server`) runs the same backend as a headless HTTP daemon on port `7390` by default and serves the same React UI to a remote browser. No random IPC token or `daemon-service.json` is generated. Remote listeners authenticate directly with the **Master Password** (`<AppDataDir>/vault.json`, which can be restored via sync or initialized on first boot via `SKILLFLOW_MASTER_PASSWORD`, with optional `SKILLFLOW_WEB_TOKEN` / `--token-file` override); without one, a non-loopback listener refuses to start.
- Sign in with your Master Password on the login page. The server issues an HttpOnly `SameSite=Strict` session cookie valid for 12 hours and automatically unlocks the in-memory Master Password Vault for the session; browser JavaScript never sees the password. Failed logins are rate-limited to 10 per minute per client IP.
- Settings → General → **Web access** shows the authentication source (`Master Password (vault.json)`, environment/file override, or loopback-only) and connection security. When using Master Password authentication, changing the Master Password under **Settings → Cloud Storage** automatically invalidates all other browser sessions while keeping the current session signed in.
- Business features call the same `/invoke` gateway as the desktop daemon. Real-time events arrive through `/events` and drive backup progress, Git conflict dialogs, skill updates, and memory notifications exactly as in the desktop app.
- File-related features keep the same end result:
  - **Import local skills / subagents**: on **Skills**, pick a server directory with the directory picker or upload a local folder from the browser via **Upload folder** (uploads are staged under `<DataDir>/runtime/uploads/` and cleaned up after import); on **Subagents**, pick a server directory with the built-in server directory picker.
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
- **Single-card Distribute & Manual Distribute**: Toggle target agents per card to install or uninstall in one pass, or enter **Manual Distribute** mode to push selected ready servers to target agents (auto-managed agents are badged for clarity).
- **Agent Sync Policies & Statuses**: The top panel configures `Manual`, `Auto Merge`, or `Auto Takeover` per agent (collapsed by default, auto-expands on Manual Distribute, and auto-collapses when exiting or scrolling). Auto-sync agents immediately reconcile active MCP changes (including pausing/enabling servers) and show **Synced · N** or **Idle · 0 managed**; Manual agents only track their own distributed servers (**Manual · N distributed** or **Not Distributed**), surfacing **Changes Pending** with a one-click **Sync Changes** action if any of their distributed MCPs are edited or paused. Every file mutation snapshots the previous config into `runtime/mcp-backups/` and refuses to overwrite malformed host files.

---

## 19. Personas & Master Password Vault

Manage and two-way sync stateful AI agent personas (such as **Orca** bots under `~/.orca/bots`, **OpenClaw** workspaces, **Hermes Agent** profiles, and custom directories) along with their `AGENTS.md`, `SOUL.md`, independent `MEMORY.md` / `memory/**`, self-contained `skills/**`, and encrypted sensitive configurations across Windows desktop, macOS desktop, and Linux headless Web.

### Master Password Vault (In-Memory Only)

- Configured under **Settings → Cloud Storage** (**Master Password Encryption**), supporting **Set Password**, **Unlock**, **Lock**, and **Change Password**.
- **Cloud Sync Gate**: Enabling cloud sync (`Enable auto-sync`) requires a master password (`SaveConfig` enforces this on the backend); if no master password is set yet, toggling it on opens the **Set Master Password** dialog in place and enables cloud sync automatically once initialized.
- When locked or uninitialized on the **Personas** page (or when connecting/configuring a Remote Host with Vault credentials), the UI prompts in place with the Master Password **Set** or **Unlock** dialog instead of failing with an error or redirecting away.
- Uses **Argon2id + AES-256-GCM envelope encryption**: `<AppDataDir>/vault.json` stores only the KDF parameters/salt and the KEK-wrapped DEK so it syncs safely via Git or cloud backup; the master password and plaintext DEK are kept strictly in daemon/server memory and are **never written to disk**.
- Starts locked after daemon/server restart. Sensitive files (such as Orca `.orca/bot-tools.json` and Hermes `config.yaml`) are encrypted as `*.sfenc` in the mirror when unlocked and safely skipped (never written in plaintext) when locked.

### Discovery, Adoption & Cross-Host Restore

- **Discover**: On the **Personas** page, click **Discover** to scan configured platform roots for unmanaged Orca, OpenClaw, and Hermes personas and adopt them in one click.
- **Platform Roots & Add Folder**: Configured centrally under **Settings → Personas** (local-only `personas_local.json`), supporting both editing default Orca / OpenClaw / Hermes roots and manually adding any local persona directory (uses the OS folder picker on desktop and `ServerDirectoryPicker` on Linux Web).
- **Restore Locally**: Personas restored via Git/cloud backup appear as **Backed Up · Not Bound Locally** on a new host. Click **Restore Locally** to write files to the default or custom target directory, decrypt `*.sfenc` sensitive configs (when unlocked, preserving `0600` mode), and reconstruct Orca's `.agents/skills/*` and `.claude/skills/*` projection links automatically (with Windows junction/copy fallback).
- **Orca Guided Cross-Host Restore**: Because Orca registers bots in its host-local `profile-state.db` rather than scanning `~/.orca/bots/` (and auto-generates host-local `bot.json`, `AGENTS.md`, and `CLAUDE.md`), SkillFlow excludes those three Orca-generated files from cross-host sync while preserving `name`, `agent`, `avatar`, and `slug` in `persona.json`. After cloud restore, the Backup page alerts when unbound personas exist; on the Personas page, the Restore dialog displays a 2-step guide with the reference Name/Agent/Slug, strictly requires an Orca-created `bot.json` at the target path (never creating an empty unregistered folder or wiping mirrors when a local directory is deleted), lets you pick from unmanaged local Orca bots, and automatically replaces Orca's untouched starter `SOUL.md` / `MEMORY.md` templates without raising false conflicts.

### Three-Way Bidirectional Sync & Conflict Resolution

- Uses plaintext SHA-256 three-way comparison (`Local` vs `Mirror` vs `Base`) so deletions, bot-written memory updates, and cross-host cloud updates propagate accurately without relying on timestamps.
- **Per-Persona Local Auto-Sync**: Each bound persona has an independent **Auto-Sync** toggle stored locally in `personas_local.json` (so different hosts can choose different auto-sync policies). Pre-backup collection, post-restore / startup Git pull application, and the top-right **Auto-Sync Now** button only operate on personas with Auto-Sync enabled on this device; clicking **Sync Now** on any individual persona performs a manual sync regardless of its Auto-Sync toggle.
- **Conflict Resolution**: When both local and mirror modify the same file differently (or modify vs delete), neither side is overwritten. The **Conflicts** tab shows Local vs Cloud Mirror side by side with three explicit actions: **Keep Local**, **Use Cloud Mirror**, or **Save Manual Merge**.

### Built-In Editor & Scoped Skills

- **Core Docs / Memory / Encrypted Config**: Inspect and edit `AGENTS.md`, `SOUL.md`, `MEMORY.md`, create/delete memory notes under `memory/`, and edit unlocked encrypted configs directly (with external drift protection on save).
- **Scoped Skills**: Self-contained under each persona's `skills/` directory and mirrored in full for cross-host replay. Click **Add from Library** to copy skills from SkillFlow's global skill library into the persona (automatically updating Orca projection links), or remove a scoped skill.

---

## 20. Remote Hosts & Remote Agents (SSH / SFTP)

Manage AI coding agents and personas hosted on remote Linux, macOS, and Windows machines directly over **SSH / SFTP** with zero remote daemon installation, across Windows desktop, macOS desktop, and Linux headless Web.

### Host Configuration, Vault Credentials & TOFU Verification

- **Add / Edit / Hide Remote Host**: Accessible from the bottom of the **Agents** sidebar (`+ Add Remote Host`) or **Settings → Agents → Remote Hosts**. In Settings, each remote host can also be toggled **Hide / Show** (`hosts/hosts_local.json`, local-only and never synced to other devices) to hide it from the sidebar and target lists on the current device.
- **Two-step Wizard**:
  1. **SSH Connection & Auth**: Configure Host/Port/User, optional `ProxyJump` bastion, and authentication mode: System SSH Agent (`ssh_agent`), `~/.ssh/config` alias (`ssh_config`), controller-local private key file (`local_key_file`), or Master Password Vault-encrypted private key PEM (`vault_key`) / password (`vault_password`). Sensitive credentials are stored encrypted in `<AppDataDir>/hosts/hosts_secrets.sfenc` using `core/platform/vault` and never touch disk in plaintext.
  2. **Probe & Configure Agents**: Automatically detects the remote OS, `$HOME`, and installed built-in agents (Claude Code, OpenCode, Codex, Antigravity, OpenClaw, Copilot, Pi, DeepSeek Harness), supports adding/removing custom remote agents, and lets you configure all remote paths (`PushDir`, `ScanDirs`, `MemoryPath`, `RulesDir`, `AgentsDir`, `MCPConfigPath`, `HooksConfigPath`).
- **TOFU Host Key Verification**: First connections require explicit confirmation of the remote SSH public key fingerprint (`HostKeyUntrustedError`); unexpected fingerprint changes are blocked with a security warning (`HostKeyMismatchError`). Trusted fingerprints are saved locally in `hosts/hosts_local.json`.

### Unified Multi-Host Management Across All Five Resource Domains

- **Remote State Single Source of Truth**: Each managed remote host stores its non-secret management state (installed skills & content hashes, memory push mode/hashes, managed subagents, managed MCP keys, managed Hook targets/signatures in `hookStates`, and remote Persona three-way sync baselines) at `<remoteHome>/.skillflow/managed_state.json` (`0600`) using atomic rename + revision checks, so multiple controller machines share consistent state automatically. A read-only cache snapshot is kept locally in `cache/remote_hosts/<hostId>.json` so disconnected hosts never block UI startup.
- **Skills**: Remote skill installs always use `copy` mode (atomic staged directory swap over SFTP). Library updates mark remote copies as **Outdated** when `ContentHash` diverges and provide a one-click **Sync N outdated skill(s)** action per host. Supports remote scanning, previewing `SKILL.md`, deleting, and pulling skills back to the local library.
- **Memory**: Remote agents appear in **My Memory** alongside local agents and support lossless **Merge** (`<skillflow-managed>` / `<skillflow-module>` blocks, including Antigravity `trigger: always_on` frontmatter), **Takeover**, and live inspection in **Agents → Memory**.
- **Subagents**: Install, uninstall, preview, and import Markdown subagents directly on remote hosts via grouped target dialogs.
- **MCP**: Pushes unified ready MCP definitions to remote agent config files (JSON, JSON5, Codex TOML) with lossless subtree merging and controller-local pre-write backups under `runtime/mcp-backups/<hostId>/`.
- **Hooks**: Syncs hook bundle scripts to `<remoteHome>/.skillflow/hooks/<hookID>/scripts/` (with stale-script pruning and POSIX `0755` permissions), compiles & merges target agent hook configs (including OpenCode bridge sidecar upload/cleanup), and tracks `hookStates` in remote `managed_state.json`.
- **Personas (Multi-Host Bindings)**: Discover and adopt remote Orca, OpenClaw, and Hermes personas from the **Personas → Discover** host selector, or bind any existing persona to one or more remote hosts in the persona detail dialog. Remote three-way bidirectional sync runs with Vault encryption/decryption strictly in controller memory (`*.sfenc` in Mirror, plaintext on remote) and stores shared sync baselines in remote `managed_state.json`.
- **Real-time Events**: Emits `remote.host.status_changed`, `remote.op.progress`, and `remote.op.completed` identically on desktop and headless Web (`/events`).

---

## 21. Hooks Management

Manage deterministic AI coding agent lifecycle hooks across **Windows desktop**, **macOS desktop**, and **Linux headless Web (`-tags server`)**, covering local agents and SSH/SFTP remote hosts.

### Unified Hook Library & Built-in Presets

- **Canonical Hook Definition**: Define hooks once using canonical lifecycle events (`session_start`, `session_end`, `user_prompt_submit`, `pre_tool_use`, `post_tool_use`, `permission_request`, `stop`, `error`), semantic tool capabilities (`shell`, `file_write`, `file_read`, `mcp`, auto-expanded at compile time into native agent tool regexes) plus optional native matcher regex, handlers (`command`, `http`, `prompt`), dynamic adaptive per-row key/value editors for environment variables and HTTP headers (existing keys are fixed read-only beside editable value inputs, while newly added rows accept custom keys), and optional per-agent `AgentOverrides` (in-page collapsible editor).
- **Bundle Scripts (`${HOOK_DIR}/scripts/`)**: Each hook bundle lives under `<AppDataDir>/hooks/<id>/` with an optional `scripts/` folder synced across devices (built-in presets ship both `.sh` and `.ps1` companion scripts for POSIX + Windows parity). Create, edit, upload (up to 512 KB text), or delete scripts directly from the UI. Desktop offers **Open Folder** (`shell.OpenPath`), while Linux Web offers **Copy Server Path** alongside full in-browser script editing and file upload.
- **Built-in Presets**: One-click import for **Secret Guard** (`pre_tool_use`, blocks leaked keys/tokens with `exit 2`), **Dangerous Shell Guard** (`pre_tool_use`, blocks destructive shell commands with `exit 2`), **Auto-Format on Write** (`post_tool_use`), **Session Completion Log** (`stop`), and **Auto Cross-Model Review Loop** (`stop`, runs an independent read-only cross-model reviewer such as Claude ↔ Codex / OpenCode on the current `git diff` with optional `SF_REVIEW_SKILL` injection, diff hash caching, max-round guard, fail-open CLI error handling, and `exit 2` feedback loop until `LGTM`).
- **Starred Hook Repositories**: Starred Repos includes a built-in **Hooks** group (`kind: "hook"`) that scans cloned repositories for `hook.json` bundles (with sibling `scripts/`) and `hooks.json` / `.claude/settings.json` hook collections, deduplicated via canonical `git:<repo-source>#<subpath>` keys, with a detail preview dialog before importing.

### Vault Secrets & Security Disclosure

- **Encrypted Sync Storage**: Secret environment variables and HTTP headers are encrypted with the shared Master Password Vault (`core/platform/vault`) into `<AppDataDir>/hooks/<id>/secrets.sfenc` using relative-path AAD (`hooks/<id>/secrets.sfenc`) for seamless cross-host restoration. Users can unlock or initialize the Vault directly inline via **VaultDialog**, and secret inputs are masked by default with a **Show / Hide secrets** toggle.
- **Explicit Push Disclosure & Controls**: Pushing a hook with secrets writes decrypted values to the target agent's native configuration file (outside `AppDataDir`, same boundary as MCP/Personas). The UI displays an explicit notice (plus an additional remote-host disk notice), provides a per-target **Allow Secrets** toggle (emitting `secret_push_blocked` when off), and automatically preserves previously pushed secret hooks untouched when the Vault is locked (emitting `vault_locked` without blocking non-secret hooks).

### Surgical Reconcile, Closed-Loop Adopt & Drift Detection

- **Entry-Level Lossless Merge**: SkillFlow tracks managed hook signatures per agent inside device-local `hooks_local.json` (or `<remoteHome>/.skillflow/managed_state.json` on remote hosts) without injecting non-standard keys into agent configs. Unmanaged user hooks and unrelated top-level config keys (such as `theme` in Claude `settings.json`, custom named hooks in Antigravity `hooks.json`, or `mcp` in `opencode.json`) are preserved, protected by shared `configfile.WithPathLock` and atomic backups.
- **Closed-Loop Adopt**: Scan local agents for unmanaged native hooks and import them in one click (automatically bundling local home-directory script files into `${HOOK_DIR}/scripts/`). Adoption immediately registers the original native signature as managed and selects the hook on that target so the next reconcile replaces it cleanly in place with zero duplicate execution.
- **Drift Detection**: If a previously managed hook is manually modified in the target agent's config file, SkillFlow detects the drift, preserves the user's edit without duplicating the hook, and surfaces a **Force Overwrite Drift** confirmation action.
- **Multi-Agent Adapters & Maturity Badges**: Verified adapters for **Claude Code** (`~/.claude/settings.json`), **Antigravity** (`~/.gemini/config/hooks.json` top-level named hook map), **Codex** (`~/.codex/hooks.json`), **OpenCode** (auto-discovered `plugins/skillflow-hooks.ts` + `sf-hooks-manifest.json` SDK bridge with `event` hook & `session.idle` continuation), **Copilot** (`~/.copilot/hooks/sf-managed.json` `version: 1` flat arrays with dual `bash`/`powershell` + `timeoutSec`), and **Custom** agents (Standard JSON); marks **OpenClaw / Pi / DeepSeek Harness** as **Unsupported** with an explicit **No blocking protection** indicator in the UI.
- **Direct Per-Agent Push, Specific Hook Removal & Remote Hosts**: In the **Agent Distribution** tab, each local and remote target exposes a direct **Push** / **Update Push** / **Re-push** action (`PushHookToTarget`) for the currently selected hook without requiring a separate pre-selection checkbox, plus a **Remove** action (`RemoveHookFromTarget`) whenever that hook is pushed to the agent. Each agent card also lists its pushed hooks as removable pills and offers live native config inspection (**Inspect Config**) where any SkillFlow-managed hook entry can be removed individually from that agent. Targets also support **Auto Push** and per-target **Allow Secrets**. Newly synced devices default to opt-in (unpushed, `autoPush: false`). Remote pushes mirror bundle `scripts/` over SFTP with stale-script pruning (setting executable bits on POSIX and skipping exec bits on remote Windows), remove unused remote hook bundles when no agent on the host references them, and update `managed_state.json` (`0600`) with revision optimistic locking.

### Dry-Run Testing (Trusted-Code Execution)

- Executes `command` hooks directly on the SkillFlow daemon/server host in a temporary working directory (`os.MkdirTemp`) with minimal OS-aware environment variables (preserving Windows system variables), hard timeout cap (`min(timeoutSec, 30)s`), concurrency & rate limiting, process-tree cleanup, and automatic `[REDACTED]` masking of unlocked secret values. **This is not a security isolation boundary**: commands can access host files and network (and on Linux Web, execute on the server host); only dry-run trusted hooks.
- `http` hooks default to static validation (`executeHttp: false`) with an opt-in checkbox for live HTTP POST testing; `prompt` hooks run static validation and render a simulated preview.

---

*Last updated: 2027-01-01*
