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
- `StartServiceWithOptions` adds an explicit listener, a fixed token, an origin policy, static file serving with SPA fallback, an unauthenticated `GET /healthz`, a request body limit, and a graceful `Shutdown`

Server policy:

- the default listen address is `127.0.0.1:7390`
- a listen address reachable from other hosts is refused unless an access token is configured through `SKILLFLOW_WEB_TOKEN` or `--token-file`
- the gateway answers same-origin requests only; cross-origin access is left to a reverse proxy
- without a configured token the gateway generates a random one and publishes it through `runtime/daemon-service.json` so the operator can read it
- `SIGINT` and `SIGTERM` trigger a graceful shutdown that ends event streams and stops the timers

The server build does not add a per-resource REST API. Browser clients use the same `/invoke` and `/events` protocol as the desktop UI process.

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
    config.md
    config_zh.md
    features.md
    features_zh.md
    plans/
    superpowers/
  core/
    platform/
    shared/
    orchestration/
    readmodel/
    skillcatalog/
    promptcatalog/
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
      app_startup.go
      adapters.go
      providers.go
      events.go
      process_*.go
      tray_*.go
      window_*.go
      single_instance_*.go
      tools/
        build-plan.mjs
        build-server.mjs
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
  config.json          # shared sync-safe settings payload
  config_local.json    # local-only settings, paths, secrets, and runtime state
  star_repos.json      # tracked repository state for skillsource
  star_repos_local.json
  skills/
    <category>/<skill>/
  meta/
  meta_local/
  prompts/
    <category>/<name>/
  subagents/
    <category>/<slug>/
      agent.md          # agent persona markdown (frontmatter + body)
      subagent.json     # card metadata sidecar
  cache/
    viewstate/
  runtime/
  logs/

<RepoCacheDir>/        # local-only repo clone cache root; defaults to <AppDataDir>/cache/repos
  <git-cache-hosts...>
```

`config.json` and `config_local.json` are flat shared/local payloads managed through `core/config`. Ownership is logical rather than literal top-level namespacing, so the physical files do not mirror bounded contexts 1:1.

## Configuration Ownership

`config.json` and `config_local.json` are shared storage files. Ownership of the fields inside them is still split by context and platform concern.

Logical ownership:

- `skillcatalog`
  - default skill category
- `skillsource`
  - local repo cache root for starred-repo clones
- `agentintegration`
  - agent profiles
  - auto-push policy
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
- `skillsource`
  - tracked repo state in `star_repos.json` / `star_repos_local.json`
  - repo cache directories under the current `repoCacheDir` (default `<AppDataDir>/cache/repos`)

Implementation ownership:

- app-data path ownership lives in `core/platform/appdata`
- the HTTP gateway and its options live in `core/platform/daemon`; the shared backend host that wires the runtime to the gateway lives in `cmd/skillflow/process_host.go`
- shell proxy, window, log-level, and skipped-update preferences live in `core/platform/shellsettings` plus `core/platform/settingsstore`
- cross-context write flows for import, push/pull, update, and restore compensation live in `core/orchestration`
- installed-skill, starred-skill, and agent-presence composition lives in `core/readmodel/skills` plus `core/readmodel/viewstate`
- `core/config` is the frontend-facing settings facade and split/merge persistence adapter around these context- and platform-owned settings components

## Repository vs Gateway Examples

Repositories:

- installed skill metadata store
- prompt library store
- agent profile store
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

Derived snapshots such as installed-skill cards or aggregated agent presence should live under `readmodel/` or context-local `infra/projection/`, not inside domain models.

## Logging and Path Portability

Existing constraints remain in force:

- logs stay bounded to `skillflow.log` and `skillflow.log.1`
- synced paths should be stored as forward-slash relative paths when under the synchronized root
- local-only machine-specific paths stay in local settings namespaces
- secrets must never be written to logs

*Last updated: 2026-11-29*
