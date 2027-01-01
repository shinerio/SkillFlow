# SkillFlow Configuration File Reference

> 🌐 [中文版](config_zh.md) | **English**

This document explains the on-disk format of SkillFlow's persisted configuration and metadata files.

Examples below use placeholders such as `<AppDataDir>` and `<RepoCacheDir>`:

- `<AppDataDir>`: the app data directory returned by `config.AppDataDir()`
  - Windows: `%USERPROFILE%\.skillflow`
  - macOS: `~/Library/Application Support/SkillFlow`
  - Linux and other systems: `~/.skillflow`
  - setting the `SKILLFLOW_DATA_DIR` environment variable overrides the platform default; the headless server build applies its `--data-dir` flag through this variable
- `<RepoCacheDir>`: the local repo-clone cache root from `config_local.json.repoCacheDir`; it defaults to `<AppDataDir>/cache/repos`

The actual starred-repository file name is `star_repos.json` (plural), not `star_repo.json`.

All synced app content now lives under `<AppDataDir>`. Only the heavyweight starred-repo clone cache may move to a different local-only `<RepoCacheDir>`.

## Quick Summary

| File | Purpose | Synced |
|------|---------|--------|
| `config.json` | Shared, sync-safe settings | Yes |
| `config_local.json` | Machine-specific paths, secrets, web token hash, and local runtime state | No |
| `star_repos.json` | Starred repository identity metadata | Yes |
| `star_repos_local.json` | Local-only starred-repo runtime sync state overlay | No |
| `prompts/<category>/<name>/prompt.json` | Prompt metadata such as description, related images, and web links | Yes |
| `subagents/<category>/<name>/subagent.json` | Imported/synced subagent persona metadata (sibling to `agent.md`) | Yes |
| `meta/<skill-id>.json` | One sidecar metadata file per installed skill | Yes |
| `meta_local/<skill-id>.local.json` | Local-only per-skill volatile metadata overlay | No |
| `agent_installs_local.json` | Managed skill x agent install records (mode and time) | No |
| `skill_update_backups/` | Pre-overwrite backups of locally edited skills | No |
| `memory/main.md`, `memory/rules/<name>.md` | Sync-safe main memory and module memory Markdown files | Yes |
| `memory/memory_local.json` | Local-only memory auto-sync, module enablement, and push state | No |
| `mcp/servers.json` | Sync-safe MCP server definitions and secret key declarations (no secret values) | Yes |
| `mcp/mcp_local.json` | Local-only MCP secret values, auto-sync settings, and managed-server tracking | No |
| `hooks/index.json` | Sync-safe hook metadata index (relative IDs/slugs only) | Yes |
| `hooks/<hook-id>/hook.json` | Sync-safe canonical hook definition (`${HOOK_DIR}/scripts/...` script references, no secret values) | Yes |
| `hooks/<hook-id>/secrets.sfenc` | Vault-encrypted hook secret env vars & HTTP headers (AAD = `hooks/<hook-id>/secrets.sfenc`) | Yes |
| `hooks/<hook-id>/scripts/*` | Companion bundle scripts synced alongside the hook | Yes |
| `hooks_local.json` | Local-only per-agent hook selection, `autoPush`, `allowSecretPush`, and `managedSignatures` | No |
| `vault.json` | Sync-safe Master Password Vault metadata (Argon2id salt + KEK-wrapped DEK; never stores the master password) | Yes |
| `personas/<id>/persona.json` | Sync-safe Persona metadata (platform, slug, name, agent, avatar, optional sync rules; no absolute paths) | Yes |
| `personas/<id>/files/**` | Two-way synced Persona mirror files (`AGENTS.md`, `SOUL.md`, `MEMORY.md`, `memory/**`, `skills/**`, and encrypted `*.sfenc` sensitive configs) | Yes |
| `personas/<id>/sync_state_local.json` | Local-only per-persona three-way sync base hashes and pending conflict records | No |
| `personas_local.json` | Local-only platform discovery roots and `personaId -> localPath` bindings | No |
| `cache/viewstate/*.json`, `cache/backup_snapshot.json` | Local derived UI/cache snapshots and backup diff baseline | No |
| `runtime/*.json`, `runtime/helper.lock`, `runtime/mcp-backups/`, `runtime/hooks-backups/`, `runtime/uploads/` | Local daemon/UI coordination state, MCP/Hooks pre-write backups, and server upload staging | No |
| `logs/skillflow.log`, `logs/skillflow.log.1` | Bounded rotating backend log files (max 1 MB each) | No |

The table describes file roles. Synced content trees stay under `<AppDataDir>`, while starred-repo clone data may live under a separate local-only `<RepoCacheDir>`.

## `cache/viewstate/*.json`

Path: `<AppDataDir>/cache/viewstate/*.json`

These files store local-only derived state used to speed up page entry and reduce repeated directory scans. Typical payloads include installed-skill card snapshots and agent-presence indexes.

Rules:

- They are optimization artifacts, not source-of-truth records.
- They must be rebuilt from `skills/`, `meta/`, agent directories, and other existing truth-layer files.
- They must not be uploaded by cloud backup or written back into synced metadata files.
- Cross-device cache differences are expected and harmless.

## `runtime/*.json`, `runtime/helper.lock`

Path: `<AppDataDir>/runtime/`

These files store local-only daemon/UI process coordination state. Typical files include `helper-control.json`, `ui-control.json`, `daemon-service.json`, and `helper.lock`.

Rules:

- They contain loopback endpoint addresses, random tokens, and process IDs that are valid only on the current machine and current run.
- `helper-control.json` and `helper.lock` are historical file names for the background process host. In the current runtime model, that host is the long-lived `daemon`.
- They must be excluded from cloud backup, Git sync, and cross-device restore.
- Older Git backups that once tracked `runtime/` are cleaned up on the next push.
- In the headless server build, `daemon-service.json` holds the configured listen address and a generated random IPC token whenever no environment/file token is passed (`SKILLFLOW_WEB_TOKEN` or `--token-file`). It is removed on a graceful stop. When a token is configured through `SKILLFLOW_WEB_TOKEN` or `--token-file`, the file is not written (if a token is configured only via `config_local.json` `web.accessTokenHash`, `daemon-service.json` is still written with a random IPC token).
- They may be deleted while SkillFlow is fully stopped; the app recreates them on the next launch.

## `config.json`

Path: `<AppDataDir>/config.json`

`config.json` stores settings that are safe to move across devices. It must not contain machine-specific absolute paths or sensitive credentials.

Before config is loaded, SkillFlow runs the one-time terminology cutover in `core/platform/upgrade`. Legacy `tools`-based keys are rewritten in place to the new `agents`-based schema, and the removed legacy `skillStatusVisibility` field is deleted in place. Runtime code only reads the latest schema.

### Example

```json
{
  "defaultCategory": "Default",
  "logLevel": "info",
  "repoScanMaxDepth": 5,
  "skillInstallMode": "symlink",
  "agents": [
    { "name": "claude-code", "enabled": true },
    { "name": "codex", "enabled": true },
    { "name": "copilot", "enabled": true },
    { "name": "antigravity", "enabled": false },
    { "name": "pi", "enabled": true },
    { "name": "deepseek-harness", "enabled": true }
  ],
  "cloud": {
    "provider": "git",
    "enabled": true,
    "syncIntervalMinutes": 30
  },
  "cloudProfiles": {
    "git": {
      "bucketName": "",
      "remotePath": "skillflow/",
      "credentials": {
        "repo_url": "https://github.com/example/skillflow-backup.git",
        "branch": "main",
        "username": "alice"
      }
    }
  },
  "skippedUpdateVersion": "v1.2.3",
  "subagentSourceLang": ""
}
```

### Keys

| Key | Type | Meaning |
|-----|------|---------|
| `defaultCategory` | string | Default category used when importing or creating skills. |
| `logLevel` | string | Backend log level. Valid values are `debug`, `info`, and `error`. Invalid values are normalized to `error`. |
| `repoScanMaxDepth` | number | Maximum recursive depth used when scanning agent directories and repos. Values are normalized to the `1-20` range, with `5` as the default. |
| `skillInstallMode` | string | Default mode for installing skills into agents: `symlink` (default) or `copy`. **Applies to new installs only**; existing installs keep their mode, and unchecking then re-checking an agent reinstalls with the current mode. Invalid values normalize to `symlink`. On Windows, install falls back to copy when link creation is not permitted. |
| `agents` | object[] | Built-in agent enable/disable state only. Path-related agent settings are stored in `config_local.json`. |
| `agents[].name` | string | Built-in agent name such as `claude-code`, `codex`, `copilot`, `antigravity`, `opencode`, `openclaw`, `pi`, or `deepseek-harness`. |
| `agents[].enabled` | boolean | Whether this built-in agent is enabled in the UI and scanning/push flows. |
| `cloud` | object | Active cloud-backup selection and scheduling state. |
| `cloud.provider` | string | Active provider name (`git`). Legacy non-Git object-storage providers are pruned on startup cutover. |
| `cloud.enabled` | boolean | Whether cloud backup is enabled. |
| `cloud.syncIntervalMinutes` | number | Automatic backup interval in minutes. `0` means "only back up on mutations". |
| `cloudProfiles` | object | Provider-specific sync-safe settings keyed by provider name (`git`). |
| `cloudProfiles.<provider>.bucketName` | string | Reserved/empty for `git`. |
| `cloudProfiles.<provider>.remotePath` | string | Normalized backup prefix (`skillflow/`). |
| `cloudProfiles.<provider>.credentials` | object | Sync-safe Git repository settings (`repo_url`, `branch`, `username`). Secrets such as `token` are split into `config_local.json`. |
| `skippedUpdateVersion` | string | App version tag the user chose to skip in the startup update prompt. |
| `subagentSourceLang` | string | Built-in subagent source language for **My Subagents**. `""` (default) means auto-follow the UI language, `"en"` pins the English repo (`msitarzewski/agency-agents`), `"zh"` pins the Chinese repo (`jnMetaCode/agency-agents-zh`). Persisted and covered by cloud backup. |

For built-in agents, `pushDir` and `scanDirs` may differ. Copilot pushes user-installed skills to `~/.copilot/skills`, while its default scan list also includes shared personal-skill directories and the versioned Copilot CLI `builtin-skills` directory when one is detected locally.

### Sync-safe cloud credential keys

Only the following credential keys are persisted in `config.json`:

| Provider | Keys stored in `config.json` | Meaning |
|----------|------------------------------|---------|
| `git` | `repo_url`, `branch`, `username` | Remote Git repo address, branch, and optional HTTPS username. |

On startup, `core/platform/upgrade` prunes any retired object-storage entries (`aliyun`, `aws`, `azure`, `google`, `huawei`, `tencent`) from `cloudProfiles` and `cloudCredentialsByProvider`. If `cloud.provider` pointed to a retired provider, it is disabled and switched to `git` (when a `git` profile exists) or cleared.

## `config_local.json`

Path: `<AppDataDir>/config_local.json`

`config_local.json` stores machine-specific paths, local runtime state, and secrets. It is intentionally excluded from cloud backup and Git sync.

The same startup cutover also rewrites legacy `tools` to `agents` and deletes the retired `autoPushTools` / `autoPushAgents` / `autoUpdateSkills` / `agentSkillManagement` keys before `config_local.json` is read.

### Example

```json
{
  "repoCacheDir": "/Users/demo/Library/Application Support/SkillFlow/cache/repos",
  "launchAtLogin": true,
  "agents": [
    {
      "name": "claude-code",
      "scanDirs": [
        "/Users/demo/.claude/skills",
        "/Users/demo/.claude/plugins/marketplaces"
      ],
      "pushDir": "/Users/demo/.claude/skills",
      "memoryPath": "/Users/demo/.claude/CLAUDE.md",
      "rulesDir": "/Users/demo/.claude/rules",
      "agentsDir": "/Users/demo/.claude/agents",
      "mcpConfigPath": "/Users/demo/.claude.json",
      "custom": false,
      "enabled": true
    },
    {
      "name": "copilot",
      "scanDirs": [
        "/Users/demo/.claude/skills",
        "/Users/demo/.agents/skills",
        "/Users/demo/.copilot/pkg/universal/1.0.31/builtin-skills"
      ],
      "pushDir": "/Users/demo/.copilot/skills",
      "memoryPath": "/Users/demo/.copilot/copilot-instructions.md",
      "rulesDir": "",
      "agentsDir": "/Users/demo/.copilot/agents",
      "mcpConfigPath": "/Users/demo/.copilot/mcp-config.json",
      "custom": false,
      "enabled": true
    },
    {
      "name": "deepseek-harness",
      "scanDirs": [
        "/Users/demo/.dsh/skills",
        "/Users/demo/.agents/skills"
      ],
      "pushDir": "/Users/demo/.dsh/skills",
      "memoryPath": "/Users/demo/.dsh/AGENTS.md",
      "rulesDir": "",
      "agentsDir": "",
      "mcpConfigPath": "",
      "custom": false,
      "enabled": true
    },
    {
      "name": "my-custom-agent",
      "scanDirs": ["/Users/demo/work/my-agent/skills"],
      "pushDir": "/Users/demo/work/my-agent/skills",
      "memoryPath": "/Users/demo/work/my-agent/AGENTS.md",
      "rulesDir": "/Users/demo/work/my-agent/rules",
      "agentsDir": "/Users/demo/work/my-agent/agents",
      "mcpConfigPath": "/Users/demo/work/my-agent/mcp.json",
      "custom": true,
      "enabled": true
    }
  ],
  "cloudCredentialsByProvider": {
    "git": {
      "token": "ghp_xxx"
    }
  },
  "proxy": {
    "mode": "manual",
    "url": "http://127.0.0.1:7890"
  },
  "window": {
    "width": 1440,
    "height": 920
  },
  "web": {
    "accessTokenHash": "pbkdf2-sha256$210000$<salt-b64>$<derived-key-b64>"
  }
}
```

### Keys

| Key | Type | Meaning |
|-----|------|---------|
| `repoCacheDir` | string | Absolute local root used for cloned starred-repository caches. Defaults to `<AppDataDir>/cache/repos` when empty. |
| `launchAtLogin` | boolean | Whether the desktop client should register itself as a login/startup item on the current machine. Local-only (never synced via cloud/git backup) and ignored/preserved by headless `-tags server` builds. |
| `agents` | object[] | Agent path configuration. This includes built-in agents and all custom agents. |
| `agents[].name` | string | Agent identifier. |
| `agents[].scanDirs` | string[] | Local directories scanned for external skills from this agent. |
| `agents[].pushDir` | string | Local target directory used when installing skills (symlink or copy) into this agent. |
| `agents[].memoryPath` | string | Local path to the agent's main memory file used by **Memory** push and **Agents** memory preview. |
| `agents[].rulesDir` | string | Local path to the agent's rules directory used by memory module push and preview. This may be empty for built-in agents that do not expose a first-party rules directory, such as Copilot, Pi, and DeepSeek Harness. |
| `agents[].agentsDir` | string | Local path to the agent's subagent/persona directory used by **Subagents** install and **Agents → Subagents** inspection. Empty falls back to the built-in default (`~/.claude/agents`, `~/.gemini/config/agents` for Antigravity, `~/.config/opencode/agents`, `~/.copilot/agents`); custom agents with an empty value are not offered as subagent install targets. |
| `agents[].mcpConfigPath` | string | Local path to the agent's global MCP config file used by **MCP** distribution/scanning and **Agents → MCP** preview. Built-in agents fall back to their default file (`~/.claude.json`, `~/.gemini/config/mcp_config.json`, `~/.codex/config.toml`, `~/.config/opencode/opencode.json`, `~/.copilot/mcp-config.json`, `~/.openclaw/openclaw.json`, `~/.pi/agent/mcp.json`) when empty; custom agents with an empty path are excluded from MCP distribution. DeepSeek Harness has no first-party MCP config file (it uses Cordis YAML overlays), so its default is empty and it is excluded from MCP distribution unless a path is configured. |
| `agents[].hooksConfigPath` | string | Local path to the agent's global hooks config file used by **Hooks** distribution, scanning, and preview. Built-in agents fall back to their defaults (`~/.claude/settings.json`, `~/.gemini/config/hooks.json`, `~/.codex/hooks.json`, `~/.config/opencode/opencode.json`, `~/.copilot/hooks/sf-managed.json`, `~/.openclaw/openclaw.json`) when empty; Pi and DeepSeek Harness default to empty (unsupported). Custom agents with a non-empty path use the Claude-compatible Standard JSON adapter. |
| `agents[].custom` | boolean | `true` for user-created custom agents, `false` for built-in agents. |
| `agents[].enabled` | boolean | Stored for every agent, but only meaningful for custom agents in `config_local.json`; built-in enable state comes from `config.json`. |
| `cloudCredentialsByProvider` | object | Sensitive provider credentials keyed by provider name. |
| `cloudCredentialsByProvider.<provider>` | object | Local-only credential map for one provider. |
| `proxy` | object | Local proxy settings used for outbound HTTP requests. |
| `proxy.mode` | string | Proxy mode: `none`, `system`, or `manual`. |
| `proxy.url` | string | Manual proxy URL. Used only when `mode` is `manual`. |
| `window` | object | Last persisted window size. This key is omitted until a valid size has been saved. |
| `window.width` | number | Window width in pixels. |
| `window.height` | number | Window height in pixels. |
| `web` | object | Headless Linux server web-access configuration (omitted until configured). |
| `web.accessTokenHash` | string | PBKDF2-HMAC-SHA256 hash of the web access token (`pbkdf2-sha256$<iterations>$<salt-b64>$<derived-key-b64>`). Written when the token is changed in **Settings → General → Web access**; the raw token is never persisted. |

The headless server resolves its access token in this order: `SKILLFLOW_WEB_TOKEN` → `--token-file` → `web.accessTokenHash` → none. When an environment variable or token file is present, the in-page token form is disabled. A non-loopback listener refuses to start without any token. `SKILLFLOW_WEB_LISTEN` changes the listen address, `SKILLFLOW_WEB_TLS=1` marks cookies as Secure, and `SKILLFLOW_DATA_DIR` overrides the data directory.

### Local-only cloud credential keys

These keys are intentionally kept out of `config.json`:

| Provider | Keys stored in `config_local.json` | Meaning |
|----------|------------------------------------|---------|
| `git` | `token` | HTTPS access token. |

## `star_repos.json`

Path: `<AppDataDir>/star_repos.json`

`star_repos.json` stores the synced catalog of starred repository groups (built-in and user-created custom groups), level-2 subgroups for every group, and tracked starred repositories with optional Markdown notes.

Legacy top-level JSON array payloads (`[...]`) are automatically upgraded in place to the canonical `{ "groups": [...], "repos": [...] }` object schema during startup upgrade cutover (`core/platform/upgrade`).

### Example

```json
{
  "groups": [
    {
      "id": "skill",
      "builtin": true,
      "subGroups": ["Official", "Tooling"]
    },
    {
      "id": "subagent",
      "builtin": true
    },
    {
      "id": "mcp",
      "builtin": true
    },
    {
      "id": "hook",
      "builtin": true
    },
    {
      "id": "custom-a1b2c3d4",
      "name": "OSS Projects",
      "builtin": false,
      "subGroups": ["Frontend", "AI"]
    }
  ],
  "repos": [
    {
      "kind": "skill",
      "subGroup": "Official",
      "note": "## Official Skills\nCurated skills maintained by Anthropic.",
      "url": "https://github.com/example/awesome-skills.git",
      "name": "example/awesome-skills",
      "source": "github.com/example/awesome-skills"
    },
    {
      "kind": "subagent",
      "url": "https://github.com/msitarzewski/agency-agents.git",
      "name": "msitarzewski/agency-agents",
      "source": "github.com/msitarzewski/agency-agents"
    },
    {
      "kind": "mcp",
      "url": "https://github.com/modelcontextprotocol/servers.git",
      "name": "modelcontextprotocol/servers",
      "source": "github.com/modelcontextprotocol/servers"
    },
    {
      "kind": "custom-a1b2c3d4",
      "subGroup": "AI",
      "note": "# Useful Reference\nBookmarked for architecture patterns.",
      "url": "https://github.com/example/ai-toolkit",
      "name": "example/ai-toolkit",
      "source": "github.com/example/ai-toolkit"
    }
  ]
}
```

### Keys

| Key | Type | Meaning |
|-----|------|---------|
| `groups` | array | Ordered list of top-level starred repository groups. Built-in groups (`"skill"`, `"subagent"`, `"mcp"`, `"hook"`) always appear first, followed by user custom groups. |
| `groups[].id` | string | Stable group identifier: `"skill"`, `"subagent"`, `"mcp"`, `"hook"`, or a generated custom group ID (e.g. `"custom-a1b2c3d4"`). |
| `groups[].name` | string | User-defined display name for custom groups. Omitted for built-in groups (localized by the UI). |
| `groups[].builtin` | boolean | Whether the group is built-in (`true`) or user-created (`false`). Built-in groups cannot be renamed or deleted. |
| `groups[].subGroups` | string[] | Optional ordered list of level-2 subgroup names belonging to this top-level group. |
| `repos` | array | Synced starred repository entries across all groups. |
| `repos[].kind` | string | Top-level group ID (`"skill"`, `"subagent"`, `"mcp"`, `"hook"`, or a custom group ID). |
| `repos[].subGroup` | string | Optional level-2 subgroup name within `kind`. Empty/omitted means uncategorized. |
| `repos[].note` | string | Optional Markdown introduction / note attached to the repository. Omitted when empty. |
| `repos[].url` | string | Original repository URL entered or seeded for the repository. |
| `repos[].name` | string | Human-friendly repo name, usually `<owner>/<repo>` or `<group>/<subgroup>/<repo>`. |
| `repos[].source` | string | Canonical repo source key used for matching across modules, usually `<host>/<repo-path>`. |

Runtime `StarRepo.LocalDir` is re-derived from `config_local.json.repoCacheDir` plus the repo URL for built-in groups (`skill`, `subagent`, `mcp`, `hook`). Custom-group repositories are lightweight bookmarks with Markdown notes and do not clone locally (`localDir` stays empty). `localDir` is never persisted in synced `star_repos.json`.

## `star_repos_local.json`

Path: `<AppDataDir>/star_repos_local.json`

This local-only overlay stores per-repo volatile sync state that should not be synced across devices.

### Example

```json
{
  "repos": {
    "github.com/example/awesome-skills": {
      "lastSync": "2026-03-11T08:15:00Z",
      "syncError": "authentication failed"
    }
  }
}
```

### Keys

| Key | Type | Meaning |
|-----|------|---------|
| `repos` | object | Map keyed by repo source key (or URL fallback) to local sync state entries. |
| `repos.<key>.lastSync` | string | Last successful sync timestamp on the current device (RFC3339). |
| `repos.<key>.syncError` | string | Last sync error message on the current device. Omitted when empty. |

## `prompts/<category>/<name>/prompt.json`

Path: `<AppDataDir>/prompts/<category>/<name>/prompt.json`

Each prompt keeps its body in the sibling `system.md` file and stores prompt-card metadata in `prompt.json`.

### Example

```json
{
  "name": "Review API",
  "description": "Review backend changes",
  "imageURLs": [
    "https://cdn.example.com/review-1.png",
    "https://cdn.example.com/review-2.png"
  ],
  "webLinks": [
    {
      "label": "PRD",
      "url": "https://docs.example.com/prd"
    },
    {
      "label": "Preview",
      "url": "https://preview.example.com/review"
    }
  ],
  "createdAt": "2026-03-15T13:00:00Z",
  "updatedAt": "2026-03-15T13:05:00Z"
}
```

### Keys

| Key | Type | Meaning |
|-----|------|---------|
| `name` | string | Prompt name. It normally matches the prompt directory name and stays globally unique in the prompt library. |
| `description` | string | Optional short prompt description shown on the card. |
| `imageURLs` | string[] | Optional related image URLs. SkillFlow currently accepts up to 3 entries and requires `http` or `https` URLs. |
| `webLinks` | object[] | Optional structured web links rendered as clickable chips on the prompt card. |
| `webLinks[].label` | string | Visible link text. |
| `webLinks[].url` | string | External URL opened by the card chip. Only `http` and `https` URLs are persisted. |
| `createdAt` | string | Prompt creation timestamp (RFC3339). |
| `updatedAt` | string | Last metadata update timestamp (RFC3339). |

## `meta/<skill-id>.json`

Path: `<AppDataDir>/meta/<skill-id>.json`

Each installed skill gets one JSON sidecar file named after `Skill.ID` rather than the skill name.

### Example

```json
{
  "ID": "0f4b6f23-4f1e-4c56-a1fa-7fa0f7ce1234",
  "Name": "code-review",
  "Path": "skills/Engineering/code-review",
  "Category": "Engineering",
  "Source": "github",
  "SourceURL": "https://github.com/example/skill-collection.git",
  "SourceSubPath": "engineering/code-review",
  "SourceSHA": "8f3d4c2",
  "LatestSHA": "",
  "ContentHash": "content:9a1f…",
  "InstalledAt": "2026-03-10T09:30:00Z",
  "UpdatedAt": "2026-03-11T07:45:00Z"
}
```

### Keys

| Key | Type | Meaning |
|-----|------|---------|
| `ID` | string | Stable instance UUID for the installed skill. This value also becomes the metadata file name. |
| `Name` | string | Skill directory name. |
| `Path` | string | Local skill directory path. When the directory is under the synchronized root, it is stored as a forward-slash relative path such as `skills/Engineering/code-review`. |
| `Category` | string | SkillFlow category folder that currently contains the skill. |
| `Source` | string | Install source type. Current values are `github` and `manual`. |
| `SourceURL` | string | Original source repository or source location URL for git-backed installs. Usually empty for manual imports. |
| `SourceSubPath` | string | Relative path inside the source repo when the skill was imported from a subdirectory. |
| `SourceSHA` | string | Commit SHA recorded when the installed skill was last imported or updated. |
| `LatestSHA` | string | Latest SHA discovered by update detection. Since issue #104 updates are forced and applied immediately, this is cleared on success and usually empty. |
| `ContentHash` | string | Canonical content fingerprint of the library copy, recorded at import/update time. Forced updates compare it against the live directory to detect user edits: on mismatch the old content is backed up to `skill_update_backups/` before overwriting. Backfilled by the startup cutover for pre-existing skills. |
| `InstalledAt` | string | Timestamp when the skill was first imported into SkillFlow. |
| `UpdatedAt` | string | Timestamp when the skill metadata was last changed, such as category moves or updates. |

### Important note

`meta/<skill-id>.json` stores installation state, not the YAML frontmatter parsed from `SKILL.md`. Frontmatter fields such as `name`, `description`, and `allowed-tools` stay in the skill content itself.

## `meta_local/<skill-id>.local.json`

Path: `<AppDataDir>/meta_local/<skill-id>.local.json`

This file stores local-only, high-churn per-skill fields that should not be synced across devices.

### Example

```json
{
  "lastCheckedAt": "2026-03-11T08:00:00Z",
  "lastUpdateError": "local cache missing for repo: https://github.com/example/skill-collection.git",
  "lastUpdateErrorAt": "2026-03-11T08:00:05Z"
}
```

### Keys

| Key | Type | Meaning |
|-----|------|---------|
| `lastCheckedAt` | string | Timestamp of the most recent update-check attempt on the current device. |
| `lastUpdateError` | string | Reason of the most recent failed forced update; cleared on the next success. Shown in the skill detail dialog. |
| `lastUpdateErrorAt` | string | Timestamp of the most recent failed forced update. |

## `agent_installs_local.json`

Path: `<AppDataDir>/agent_installs_local.json`

The **managed install registry** for skill x agent pairs and the single source of truth for "installed to agent" state (issue #104). Device-local: the file name keeps the `*local.json` suffix so the backup path filter excludes it from cloud backup and Git sync. Installation is device-local state — after a cloud restore on a new device skills show as not installed and the user installs them explicitly.

### Example

```json
{
  "cutoverDone": true,
  "installs": {
    "0f4b6f23-4f1e-4c56-a1fa-7fa0f7ce1234": {
      "claude-code": { "mode": "symlink", "installedAt": "2026-12-11T10:00:00Z" },
      "codex": { "mode": "copy", "installedAt": "2026-12-11T10:00:00Z" }
    }
  }
}
```

### Keys

| Key | Type | Meaning |
|-----|------|---------|
| `cutoverDone` | boolean | One-time legacy adoption marker. The first startup cutover records existing pushed copies as `copy` installs and sets this to `true`; afterwards runtime reconciliation **never** adopts real directories, so content the user manually places into a push dir stays unmanaged and is never force-updated. |
| `installs` | object | Two-level map `skillID -> agentName -> install record`. |
| `installs.<skillID>.<agentName>.mode` | string | Actual install mode: `symlink` (symlink/junction) or `copy`. Records the actual mode after Windows or per-agent compatibility fallbacks. |
| `installs.<skillID>.<agentName>.installedAt` | string | When the skill was installed into that agent (distinct from the library `InstalledAt`). |

### Reconciliation rules

On status reads and at startup, records and the filesystem validate each other: missing targets drop the record (skipped while the push dir root itself is missing, guarding unmounted drives); managed symlinks pointing at stale library paths (category move/rename, storage relocation) are recreated; unrecorded links pointing into the library for that skill are adopted; same-name real directories and links pointing outside the library are always unmanaged.

## `skill_update_backups/`

Path: `<AppDataDir>/skill_update_backups/<skill-name>-<timestamp>/`

Pre-overwrite backups of locally edited library copies, taken when a forced update detects user edits (live content fingerprint differs from `ContentHash`). The 3 most recent backups per skill are kept and older ones pruned. Device-local directory on the backup exclusion list; never synced via cloud backup or Git.

## `subagents/<category>/<name>/subagent.json`

Path: `<AppDataDir>/subagents/<category>/<name>/subagent.json` (sibling to `agent.md`)

Stores sync-safe metadata for each imported or synced subagent persona. The Markdown body and YAML frontmatter live in the sibling `agent.md` file. Both files are covered by cloud backup and Git sync.

### Example

```json
{
  "name": "frontend-architect",
  "displayName": "Frontend Architect",
  "description": "Designs scalable React and TypeScript architectures.",
  "color": "blue",
  "emoji": "🎨",
  "vibe": "Pragmatic, design-system minded",
  "source": "builtin",
  "sourceURL": "https://github.com/msitarzewski/agency-agents.git",
  "createdAt": "2026-12-11T10:00:00Z",
  "updatedAt": "2026-12-11T10:00:00Z"
}
```

### Keys

| Key | Type | Meaning |
|-----|------|---------|
| `name` | string | Slug/filename identifier used when installing `<name>.md` into agent directories. |
| `displayName` | string | Human-readable persona title parsed from frontmatter or heading. |
| `description` | string | Short persona summary displayed on cards and tooltips. |
| `color` | string | Optional accent color hint from frontmatter. |
| `emoji` | string | Optional emoji icon from frontmatter. |
| `vibe` | string | Optional persona tone/style note from frontmatter. |
| `source` | string | Origin of the persona (`builtin`, `manual`, or `starred`). |
| `sourceURL` | string | Source repository URL when imported from a built-in or starred repo; empty for manual imports. |
| `createdAt` | string | RFC3339 timestamp when the persona was first added to the library. |
| `updatedAt` | string | RFC3339 timestamp when the persona metadata or content was last updated. |

## `memory/memory_local.json`

Local-only memory configuration. Excluded from cloud backup and git sync.

**Location:** `<AppDataDir>/memory/memory_local.json`

**Schema:**

```json
{
  "pushConfigs": {
    "<agentType>": {
      "mode": "merge" | "takeover",
      "autoPush": true | false
    }
  },
  "moduleStates": {
    "<moduleName>": {
      "enabled": true | false
    }
  },
  "pushState": {
    "<agentType>": {
      "lastPushedAt": "2026-03-21T10:00:00Z",
      "lastPushedHash": "<sha256-hex>"
    }
  }
}
```

**Fields:**

| Section | Key | Type | Description |
|---------|-----|------|-------------|
| `pushConfigs` | `<agentType>` | object | Per-agent push configuration |
| `pushConfigs.<agent>.mode` | — | string | `"merge"` or `"takeover"` |
| `pushConfigs.<agent>.autoPush` | — | bool | Whether this agent auto-syncs all memories after local edits |
| `moduleStates` | `<moduleName>` | object | Local global state for one module memory |
| `moduleStates.<module>.enabled` | — | bool | Whether the module participates in auto sync and default full-agent push |
| `pushState` | `<agentType>` | object | Per-agent last push tracking |
| `pushState.<agent>.lastPushedAt` | — | RFC3339 string | Timestamp of last successful push |
| `pushState.<agent>.lastPushedHash` | — | string | SHA-256 of the actual content most recently pushed to this agent |

**Notes:**

- There is no persisted per-module push-target list anymore. Manual batch push selections are temporary UI state only.
- `moduleStates` is local-only UI/distribution state. When a module has no stored entry yet, SkillFlow treats it as enabled by default for backward compatibility.
- Disabling a module removes it from auto-sync pushes and from the default full-agent push set, but manual batch push can still select it explicitly.
- A partial batch push stores the pushed snapshot hash, so the same agent can still show `pendingPush` when the current local library contains more modules than the last pushed selection.

## `mcp/servers.json`

Location: `<AppDataDir>/mcp/servers.json`

Stores sync-safe MCP server definitions. Keys declared in `secretEnvKeys` or `secretHeaderKeys` are automatically stripped from plain `env` / `headers` maps before persistence so cloud backup and git sync never leak credentials.

```json
{
  "servers": [
    {
      "name": "github",
      "description": "GitHub MCP",
      "enabled": true,
      "transport": "stdio",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {
        "GITHUB_API_URL": "https://api.github.com"
      },
      "secretEnvKeys": ["GITHUB_PERSONAL_ACCESS_TOKEN"],
      "createdAt": "2026-12-11T12:00:00Z",
      "updatedAt": "2026-12-11T12:00:00Z"
    }
  ]
}
```

| Key | Type | Meaning |
|-----|------|---------|
| `servers[].name` | string | Unique MCP server identifier and target server key in agent configs. |
| `servers[].description` | string | Optional short description. |
| `servers[].enabled` | boolean | Whether the server participates in auto-sync pushes. |
| `servers[].transport` | string | Transport protocol: `stdio`, `http`, or `sse`. |
| `servers[].command` / `args` | string / string[] | Executable and arguments for `stdio` servers. |
| `servers[].env` | object | Non-secret environment variables safe for cross-device sync. |
| `servers[].secretEnvKeys` | string[] | Required secret environment variable keys that must be configured in local `mcp_local.json` before push is allowed. |
| `servers[].url` | string | Remote endpoint URL for `http` / `sse` servers. |
| `servers[].headers` | object | Non-secret HTTP headers safe for cross-device sync. |
| `servers[].secretHeaderKeys` | string[] | Required secret HTTP header keys that must be configured in local `mcp_local.json` before push is allowed. |
| `servers[].createdAt` | string | RFC3339 timestamp when the MCP server entry was created. |
| `servers[].updatedAt` | string | RFC3339 timestamp when the MCP server entry was last modified. |

## `mcp/mcp_local.json`

Location: `<AppDataDir>/mcp/mcp_local.json`

Local-only MCP secrets and distribution state (excluded from cloud backup and git sync via `*local.json`).

```json
{
  "secrets": {
    "github": {
      "env": {
        "GITHUB_PERSONAL_ACCESS_TOKEN": "ghp_xxx"
      }
    }
  },
  "pushConfigs": {
    "claude-code": {
      "mode": "merge",
      "autoPush": true
    }
  },
  "pushState": {
    "claude-code": {
      "managedServers": ["github"],
      "lastPushedAt": "2026-12-11T12:05:00Z",
      "lastPushedHash": "<sha256-hex>"
    }
  }
}
```

| Section | Key | Type | Description |
|---------|-----|------|-------------|
| `secrets` | `<serverName>.env` / `headers` | object | Local secret values for declared `secretEnvKeys` and `secretHeaderKeys`. |
| `pushConfigs` | `<agentName>.mode` / `autoPush` | object | Per-agent push mode (`merge` or `takeover`) and auto-sync toggle. |
| `pushState` | `<agentName>.managedServers` | string[] | MCP keys managed by SkillFlow in that agent's config file, enabling surgical add/update/prune without touching unmanaged user entries. |
| `pushState` | `<agentName>.lastPushedAt` / `lastPushedHash` | string | Timestamp and SHA-256 snapshot digest of the last push. |

## `vault.json`

Location: `<AppDataDir>/vault.json`

Sync-safe metadata for the **Master Password Vault** (`core/platform/vault`). Travels with Git and cloud backup so any host can unlock and decrypt `*.sfenc` payloads using the same master password. The master password and plaintext DEK are **never written to disk** — they live only in daemon/server memory while unlocked.

```json
{
  "version": 1,
  "kdf": {
    "name": "argon2id",
    "time": 3,
    "memory": 65536,
    "threads": 4,
    "keyLen": 32,
    "salt": "<base64-16-bytes>"
  },
  "wrappedDek": "<base64-aes-256-gcm-ciphertext>",
  "nonce": "<base64-12-bytes>",
  "createdAt": "2026-12-13T12:00:00Z",
  "updatedAt": "2026-12-13T12:00:00Z"
}
```

## `personas/<id>/persona.json` and `personas/<id>/files/**`

Location: `<AppDataDir>/personas/<id>/`

Sync-safe mirror for managed **Personas** (Orca bots, OpenClaw workspaces, Hermes Agent profiles, or custom persona folders).

- `persona.json` stores `id`, `platform` (`orca` | `openclaw` | `hermes` | `custom`), `slug`, `name`, `description`, `avatar`, `agent`, optional `syncRules`, `createdAt`, and `updatedAt`. It never stores machine-specific absolute paths.
- `files/**` mirrors included relative files per platform policy (for **Orca**: `SOUL.md`, `MEMORY.md`, `memory/**`, `skills/**`, `import/**`, and encrypted `.orca/bot-tools.json`, intentionally excluding Orca-generated host files `bot.json`, `AGENTS.md`, and `CLAUDE.md`; for **OpenClaw** / **Hermes** / **Custom**: `AGENTS.md`, `SOUL.md`, `MEMORY.md`, `memory/**` / `memories/**`, `skills/**`, etc.).
- Sensitive files declared by platform policy (such as Orca `.orca/bot-tools.json` or Hermes `config.yaml`) are stored as `*.sfenc` JSON envelopes encrypted with `AES-256-GCM` under the Master Password Vault and authenticated with AAD `persona:<id>:<relPath>`.
- Runtime projection symlinks (such as Orca `.agents/skills/*` and `.claude/skills/*`) are excluded from the mirror and reconstructed locally on sync/restore.

## `personas_local.json` and `personas/<id>/sync_state_local.json`

Locations: `<AppDataDir>/personas_local.json` and `<AppDataDir>/personas/<id>/sync_state_local.json`

Local-only persona state (both match `*local.json` and are excluded from cloud backup and Git sync):

- `personas_local.json` stores local `platformRoots` (`orca`, `openclaw`, `hermes`) and per-persona `bindings` (`localPath`, `hostBotId`, `autoSync`, `lastSyncedAt`, `lastSyncError`). `hostBotId` records the host-local Orca `bot.json` ID so deleting and recreating an Orca bot at the same folder path cleanly triggers fresh restore instead of treating starter templates as local edits. `autoSync` controls whether a bound persona participates in automatic sync (pre-backup collect, post-restore apply, and **Auto-Sync Now**) on this device only (defaults to `true`; manual **Sync Now** always works). Default roots adapt per OS and honor official env overrides:
  - **Orca**: `~/.orca/bots` (macOS/Linux) / `%USERPROFILE%\.orca\bots` (Windows)
  - **OpenClaw**: `$OPENCLAW_WORKSPACE_DIR` if set, else `~/.openclaw/workspace` (macOS/Linux) / `%USERPROFILE%\.openclaw\workspace` (Windows)
  - **Hermes Agent**: `$HERMES_HOME` if set, else `~/.hermes` (macOS/Linux) / `%LOCALAPPDATA%\hermes` (Windows)
- `sync_state_local.json` stores plaintext SHA-256 `baseHash` records (`files`) and pending `conflicts` used by the three-way sync engine.
- Overwritten local files are snapshotted to `<AppDataDir>/runtime/persona-backups/<id>/<timestamp>/` (local-only, capped at 5 snapshots per persona).

## `hosts/hosts.json`, `hosts/hosts_secrets.sfenc`, and `hosts/hosts_local.json`

Locations:
- `<AppDataDir>/hosts/hosts.json` (synced)
- `<AppDataDir>/hosts/hosts_secrets.sfenc` (synced, encrypted via `core/platform/vault` AES-256-GCM with AAD `hosts/hosts_secrets.sfenc`)
- `<AppDataDir>/hosts/hosts_local.json` (local-only; matches `*local.json` and is excluded from cloud backup / Git sync)

Remote SSH host configuration is split into three scopes:
- `hosts/hosts.json` stores portable remote host topology (`id`, `name`, `tags`, `enabled`, `ssh.{host,port,user,authMethod,sshConfigAlias,proxyJump,connectTimeoutSec}`, detected `remoteOs`, `remoteHome`, `autoSyncOnline`, `agents[]`, `personaRoots`, and `personaBindings[]`). It never stores plaintext passwords, private keys, or controller-local file paths.
- `hosts/hosts_secrets.sfenc` stores Vault-encrypted SSH credentials (`password`, `privateKeyPem`, `passphrase`) keyed by `hostId`. When the vault is locked, hosts using Vault credentials surface as `vault_locked` until unlocked.
- `hosts/hosts_local.json` stores controller-local private key paths (`localKeyPath`), TOFU-trusted SSH host key fingerprints (`hostKeyFingerprint`), local visibility (`hidden`), and last connection metadata (`lastConnectedAt`, `lastLatencyMs`).
- Read-only snapshots of remote managed state are cached locally under `<AppDataDir>/cache/remote_hosts/<hostId>.json` (excluded from backup under `cache/`).

## Remote `<remoteHome>/.skillflow/managed_state.json`

Location (on each managed remote host): `<remoteHome>/.skillflow/managed_state.json`

Single source of truth for SkillFlow's managed state on a remote host, written atomically with an incrementing `revision` counter so multiple controller devices stay consistent:
- `skillInstalls`: `skillID -> agentName -> { mode: "copy", skillName, contentHash, installedAt }`
- `memoryStates`: `agentName -> { mode, autoPush, lastPushedAt, lastPushedHash }`
- `subagentInstalls`: `agentName -> string[]` (managed subagent slugs)
- `mcpStates`: `agentName -> { mode, autoPush, managedServers, lastPushedAt, lastPushedHash }` (server names and hashes only — never stores MCP secrets)
- `hookStates`: `agentName -> { autoPush, allowSecretPush, selectedHookIds, managedSignatures, lastPushedAt, lastPushedHash, lastError, warnings }` (managed hook signatures and non-sensitive diagnostics only — never stores plaintext secrets; file written with mode `0600`)
- `personaStates`: `<personaId>@<remotePath> -> { personaId, remotePath, lastSyncedAt, lastSyncError, files, conflicts }` (shared three-way sync base hashes across all controllers)

## `hooks/` and `hooks_local.json`

Locations:
- `<AppDataDir>/hooks/index.json` (synced — relative hook IDs/metadata only, no absolute paths)
- `<AppDataDir>/hooks/<hook-id>/hook.json` (synced — canonical hook definition; bundle script references must use `${HOOK_DIR}/scripts/...`, never machine-specific user home paths)
- `<AppDataDir>/hooks/<hook-id>/secrets.sfenc` (synced — Vault AES-256-GCM encrypted `SecretEnv`/`SecretHeaders` payload with relative-path AAD `hooks/<hook-id>/secrets.sfenc`)
- `<AppDataDir>/hooks/<hook-id>/scripts/*` (synced — companion scripts bundled with the hook)
- `<AppDataDir>/hooks_local.json` (local-only — matches `*local.json`, excluded from cloud backup and Git sync)

`hooks_local.json` stores per-agent local distribution state under `targets.<agentName>`:
- `autoPush`: whether mutations automatically reconcile to this local agent (default `false`)
- `allowSecretPush`: whether hooks containing secrets may write decrypted values to this agent's native config (default `true`)
- `selectedHookIds`: hook IDs enabled for this local agent (defaults to empty / opt-in on new devices)
- `managedSignatures`: per-agent fingerprints (`hookId`, `nativeEvent`, `matcher`, `handlerType`, `target`, `signature`) enabling zero-intrusion surgical merge, closed-loop adoption, and drift conflict detection
- `lastPushedAt`, `lastPushedHash`, `lastError`, `warnings`: push status and non-blocking diagnostics (`unsupported_event`, `unsupported_handler`, `vault_locked`, `secret_push_blocked`, `experimental_adapter`)

Additionally:
- `config_local.json` (`agents[].hooksConfigPath`) stores each local agent's global hooks configuration file path (local-only).
- `star_repos.json` supports built-in group/kind `"hook"` alongside `"skill"`, `"subagent"`, and `"mcp"`.
