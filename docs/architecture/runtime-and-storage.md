# Runtime, Repository Layout, and Storage

## Wails Shell Constraints

The desktop product is a Wails application. An optional headless server build shares the same `cmd/skillflow/` package and the same backend runtime.

The backend architecture preserves these constraints:

- repository root contains no Go source files
- `cmd/skillflow/*.go` stays flat because Wails bindings require a single `package main` directory
- Wails-bound transport adapters remain in `cmd/skillflow/`
- the desktop shell binds backend use cases directly to the frontend instead of exposing a REST API
- the headless server build must not depend on Wails, cgo, webkit, or a display server, so it cross-compiles with `CGO_ENABLED=0`

## `cmd/skillflow/` Responsibilities

`cmd/skillflow/` is the shell-oriented composition layer.

It contains:

- Wails startup and binding registration
- the headless HTTP server entrypoint
- Wails-facing transport adapters
- daemon/UI process bootstrapping
- the shared backend host used by the daemon process and the server build
- tray and window integration
- single-instance coordination
- shell-level startup sequencing
- settings-save fan-out coordination where multiple contexts must be updated together
- dependency assembly for backend contexts, orchestration services, and read models

It is not the home for reusable business use cases such as skill import rules, prompt CRUD rules, source synchronization rules, or agent push/pull semantics.

## Daemon and UI Runtime Split

SkillFlow uses a daemon/UI split:

- the `daemon` process owns the long-lived backend runtime, tray or menu-bar presence, local control endpoints, the loopback service gateway, background timers, and UI relaunch/focus
- the `ui` process hosts Wails, React, and shell-only adapters such as dialogs or OS open actions
- frontend business calls are proxied from the `ui` process to the `daemon` over the local authenticated loopback gateway instead of directly binding the full backend runtime into the UI process
- closing or hiding the main window exits the `ui` process without killing the `daemon`; showing the app again cold-starts a fresh UI process

## Background Timers and Startup Tasks

Shell startup tasks (`cmd/skillflow/app_startup.go`, daemon/server host only):

| Task | Delay | Purpose |
|------|-------|---------|
| `git.pull` | 750ms | startup pull when the git backup provider is enabled |
| `starred.refresh` | 3s | refresh all starred repo caches, then force-apply pending skill updates |
| `skills.reconcile_installs` | 4s | reconcile install records against the filesystem |
| `app.check_update` | 8s | app self-update check (unchanged) |

The former `skills.check_updates` task was removed: update detection and application are one forced step.

Background timers live in the daemon runtime (`core/platform/daemon`) and are started by the shared `daemonHost`, never by the UI process:

- cloud auto-backup ticker driven by `cloud.syncIntervalMinutes` (unchanged)
- a fixed 24h forced skill update ticker (`StartSkillUpdateTimer`): refresh all starred repo caches, then force-apply pending updates for successfully refreshed repos; it is restarted when settings are reloaded

## Headless Server Build

The server build turns the same package into a single headless process for machines without a desktop session, such as a Linux server.

Build selection:

- `main.go` only embeds `frontend/dist` and calls `runEntry`; it contains no platform-specific entrypoint code
- `main_wails.go` (`//go:build !server`) owns the Wails UI and the daemon/UI process-role dispatch
- `main_server.go` (`//go:build server`) owns argument parsing, the listen guard, the startup banner, and signal handling
- server-only code is never compiled into the desktop binaries, and the server binary never links Wails

Backend hosting:

- `daemonHost` in `process_host.go` is the single implementation that builds the App transport adapters, the daemon runtime, the gateway, and the background timers
- the desktop daemon process (`initializeDaemonBackend`) and the server both call `startDaemonHost`; neither keeps its own wiring copy
- the server process has no tray, window, UI process, or single-instance coordination

Gateway options:

- `StartService` keeps the desktop contract unchanged: a random loopback listener, a random token, wildcard CORS, and the endpoint state file
- `StartServiceWithOptions` adds an explicit listener, web session auth (`GET/POST/DELETE /api/session` with `WebAuth`, `SessionStore`, `LoginLimiter`, and `SKILLFLOW_WEB_TLS=1`), multipart uploads (`POST /api/upload`, 256 MB limit, staged under `runtime/uploads/`), an origin policy and browser security headers, static file serving with SPA fallback, an unauthenticated `GET /healthz`, an 8 MB `/invoke` body limit, and a graceful `Shutdown`
- `cmd/skillflow/app_web.go` registers server-only web bridge methods (`GetWebAccessSettings`, `SetWebAccessToken`, `ListServerDirectory`, `PrepareImportPromptsFromUpload`, `ExportPromptsToBytes`, `CleanupUploadDir`, `GetAppVersion`, `GetAppDataDir`, `GetLogDir`)

Server policy:

- the default listen address is `127.0.0.1:7390`
- a listen address reachable from other hosts is refused unless `<AppDataDir>/vault.json` (Master Password, optionally bootstrapped via `SKILLFLOW_MASTER_PASSWORD`), `SKILLFLOW_WEB_TOKEN`, `--token-file`, or a legacy stored `web.accessTokenHash` is configured
- the headless server never generates a random IPC token and never writes `runtime/daemon-service.json`; signing in with the Master Password unlocks the in-memory vault automatically
- the gateway answers same-origin requests only; cross-origin access is left to a reverse proxy
- `SIGINT` and `SIGTERM` trigger a graceful shutdown that ends event streams and stops the timers

The server build does not add a per-resource REST API. Browser clients use the same `/invoke` and `/events` protocol as the desktop UI process (plus `/api/session` for cookie login and `/api/upload` for browser file uploads).

## Repository Shape

```text
/
  go.mod
  go.sum
  Makefile
  README.md
  README_zh.md
  contributing.md
  contributing_zh.md
  docs/
    agents/
    architecture/
    server/
    screenshots/
    config.md
    config_zh.md
    features.md
    features_zh.md
  core/
    platform/
    shared/
    orchestration/
    readmodel/
    skillcatalog/
    promptcatalog/
    memorycatalog/
    subagentcatalog/
    mcpcatalog/
    hookcatalog/
    personacatalog/
    agentintegration/
    skillsource/
    backup/
    config/
  cmd/
    skillflow/
      main.go
      main_wails.go
      main_server.go
      process_host.go
      app.go
      app_*.go
      app_web.go
      app_startup.go
      adapters.go
      providers.go
      events.go
      version.go
      skill_state.go
      process_*.go
      tray_*.go
      window_*.go
      single_instance_*.go
      web_parity_test.go
      wails.json
      build/
      tools/
        build-plan.mjs
        build-server.mjs
        build-release-server.mjs
        capture-screenshots.mjs
        *.test.mjs
      frontend/
```

## Storage Layout

Logical ownership is split by bounded context, while physical storage remains operationally simple.

`<AppDataDir>` is resolved by `core/platform/appdata`:

- Windows: `%USERPROFILE%\.skillflow`
- macOS: `~/Library/Application Support/SkillFlow`
- Linux and other systems: `~/.skillflow`
- setting `SKILLFLOW_DATA_DIR` overrides the platform default for every build form; the server build applies `--data-dir` through this variable

Current persisted layout is split between the fixed app-data root and the optional local repo-cache root:

```text
<AppDataDir>/
  config.json          # shared sync-safe settings payload (includes skillInstallMode)
  config_local.json    # local-only settings, paths, secrets, and runtime state
  star_repos.json      # tracked repository state for skillsource
  star_repos_local.json
  agent_installs_local.json  # agentintegration install registry (skillID x agentName -> mode/installedAt); local-only
  skills/
    <category>/<skill>/
  meta/                # shared skill metadata (includes ContentHash fingerprint)
  meta_local/          # local-only skill metadata (includes lastUpdateError/lastUpdateErrorAt)
  skill_update_backups/      # pre-overwrite backups of locally edited skills (<name>-<timestamp>, 3 kept per skill); excluded from backup
  prompts/
    <category>/<name>/
  memory/
    main.md             # shared main memory markdown
    rules/<name>.md     # shared module memory markdown files
    memory_local.json   # local-only memory auto-sync and push state
  subagents/
    <category>/<slug>/
      agent.md          # agent persona markdown (frontmatter + body)
      subagent.json     # card metadata sidecar
  mcp/
    servers.json        # sync-safe MCP server definitions (no secret values)
    mcp_local.json      # local-only MCP secrets, push configs, and managed keys
  hooks/
    index.json          # sync-safe hook metadata index (relative IDs only)
    <hook-id>/
      hook.json         # sync-safe canonical hook definition (uses ${HOOK_DIR}/scripts/...)
      secrets.sfenc     # Vault-encrypted SecretEnv/SecretHeaders (AAD = hooks/<id>/secrets.sfenc)
      scripts/*         # companion bundle scripts
  hooks_local.json      # local-only per-agent hook selection, autoPush, allowSecretPush, and managedSignatures
  vault.json            # sync-safe Master Password Vault metadata (Argon2id salt + KEK-wrapped DEK; no password on disk)
  personas_local.json   # local-only platform discovery roots and personaId -> localPath bindings
  personas/
    <persona-id>/
      persona.json      # sync-safe persona metadata (no absolute paths)
      files/**          # mirrored persona files (sensitive files stored as *.sfenc envelopes)
      sync_state_local.json # local-only three-way sync base hashes and pending conflicts
  hosts/
    hosts.json          # sync-safe remote SSH host topology, remote agents, and remote persona bindings
    hosts_secrets.sfenc # Vault-encrypted SSH credentials (password / privateKeyPem / passphrase)
    hosts_local.json    # local-only private key path overrides and TOFU trusted fingerprints
  cache/
    remote_hosts/       # local read-only cache of remote managed_state.json snapshots
    viewstate/
    backup_snapshot.json
  runtime/
    mcp-backups/        # pre-write backups of modified agent MCP configs
    hooks-backups/      # pre-write backups of modified agent hooks configs
    persona-backups/    # pre-overwrite backups of local persona files during Mirror -> Local sync
    uploads/            # temporary browser upload staging in server mode
  logs/

<RepoCacheDir>/        # local-only repo clone cache root; defaults to <AppDataDir>/cache/repos
  <git-cache-hosts...>
```

`config.json` and `config_local.json` are flat shared/local payloads managed through `core/config`. Ownership is logical rather than literal top-level namespacing, so the physical files do not mirror bounded contexts 1:1.

Backup scope is filtered by `core/backup/infra/snapshot/path_filter.go`: excluded directories are `cache`, `runtime`, `logs`, `meta_local`, `skill_update_backups`, and `.git`; files matching `*local.json` (including `agent_installs_local.json`) are never backed up or git-synced. Install records therefore stay device-local: a cloud restore onto a new device shows skills as not installed until the user installs again.

## Configuration Ownership

`config.json` and `config_local.json` are shared storage files. Ownership of the fields inside them is still split by context and platform concern.

Logical ownership:

- `skillcatalog`
  - default skill category
- `skillsource`
  - local repo cache root for starred-repo clones
- `agentintegration`
  - agent profiles
  - skill install mode (`skillInstallMode`, shared; symlink by default, applies to new installs only)
  - recursive repo/agent scan depth
- `backup`
  - active backup profile
  - provider selection and interval
  - cloud profile / credential split across shared and local config
- shell/platform
  - launch-at-login
  - window state
  - skipped update version
  - proxy and log-level preferences

Additional persisted ownership outside `config*.json`:

- `promptcatalog`
  - prompt content and metadata under `prompts/`
- `memorycatalog`
  - sync-safe memories in `memory/main.md` and `memory/rules/<name>.md`; local distribution state in `memory/memory_local.json`
- `subagentcatalog`
  - subagent persona markdown and metadata under `subagents/<category>/<slug>/`
- `mcpcatalog`
  - sync-safe server definitions in `mcp/servers.json`; local secrets and distribution state in `mcp/mcp_local.json`
- `hookcatalog`
  - sync-safe hook bundles and Vault-encrypted secrets under `hooks/`; local per-agent distribution state and signatures in `hooks_local.json`
- `skillsource`
  - tracked repo state in `star_repos.json` / `star_repos_local.json`
  - repo cache directories under the current `repoCacheDir` (default `<AppDataDir>/cache/repos`)
- `agentintegration`
  - install registry in `agent_installs_local.json` (device-local, atomic read/write via `infra/installrepo`)
- `orchestration`
  - pre-overwrite local-edit backups under `skill_update_backups/` (device-local, excluded from backup)

Implementation ownership:

- app-data path ownership lives in `core/platform/appdata`
- the HTTP gateway and its options live in `core/platform/daemon`; the shared backend host that wires the runtime to the gateway lives in `cmd/skillflow/process_host.go`
- shell proxy, window, log-level, skipped-update, and web-access preferences live in `core/platform/shellsettings`, `core/platform/websettings`, and `core/platform/settingsstore`
- cross-context write flows for import, install/uninstall, pull, forced update, and restore compensation live in `core/orchestration`, serialized per `skillID`
- symlink-tolerant directory copying lives in `core/platform/fscopy` (resolves the source root via `EvalSymlinks`); cross-platform link creation/detection lives in `core/agentintegration/infra/link` (Windows junctions report `ModeIrregular` in Go 1.23+, so detection covers `ModeSymlink | ModeIrregular`)
- the one-time install-model cutover (legacy copy adoption, `ContentHash` backfill, removal of the old `autoUpdateSkills` / `autoPushAgents` config keys) lives in `core/platform/upgrade` and runs before config load
- installed-skill, starred-skill, agent-presence, and agent-memory composition live in `core/readmodel/skills`, `core/readmodel/viewstate`, and `core/readmodel/agentmemory`
- `core/config` is the frontend-facing settings facade and split/merge persistence adapter around these context- and platform-owned settings components

## Repository vs Gateway Examples

Repositories:

- installed skill metadata store
- prompt library store
- agent profile store
- skill install registry store (`agent_installs_local.json`)
- source-tracking store
- settings facade persistence views

Gateways:

- agent workspace adapter
- Git client wrapper used to sync external sources
- cloud backup provider adapter
- GitHub release API client
- Wails runtime adapters such as file dialogs or shell open operations

## Events and Derived State

Event forwarding to the frontend remains a shell integration concern. Event publication belongs close to application services and orchestration services.

Forced skill updates publish `skills.updated` per success with payload `{skillId, skillName, trigger, localEditsBackedUp}` and `skills.update_failed` per failure with payload `{skillId, skillName, reason, trigger}`; the frontend aggregates them into status strips. Other active event families in `core/platform/eventbus` include `backup.*`, `star.sync.*`, `git.sync.*`, `git.conflict`, `memory:content:changed` (driven by `cmd/skillflow/app_memory_external_watch.go`), and `app.update.*`. The former `update.available`, `skill.conflict`, and `sync.completed` skill event types were removed. On Web, the same payloads are delivered through the daemon event stream (`GET /events`, ndjson).

Derived snapshots such as installed-skill cards or aggregated agent presence should live under `readmodel/` or context-local `infra/projection/`, not inside domain models.

## Logging and Path Portability

Existing constraints remain in force:

- logs stay bounded to `skillflow.log` and `skillflow.log.1`
- synced paths should be stored as forward-slash relative paths when under the synchronized root
- local-only machine-specific paths stay in local settings namespaces
- secrets must never be written to logs

*Last updated: 2026-12-31*
