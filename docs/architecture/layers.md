# Layers and Dependencies

## Layer Definitions

Under Wails, the transport adapter layer stays in `cmd/skillflow/`, while reusable backend code inside each bounded context is organized as:

```text
cmd/skillflow/
  transport adapters
  shell bootstrap
  tray/window/process integration

core/<context>/
  app/
    service / query/ (context-owned use cases)
    port/
      repository/ | gateway/ | installrepo/ | link/
  domain/
  infra/
    repository/ | gateway/ | adapters/ | discovery/ | provider/ | ...

core/config/
  frontend-facing settings facade
  shared/local split-merge persistence adapter
```

## Transport Adapters

Current implementation location:

- `cmd/skillflow/` Wails `App` methods

Responsibilities:

- receive Wails calls
- validate request shape and simple invariants
- map request DTOs to application commands, orchestration calls, or read-model queries
- map results back to transport DTOs

Non-responsibilities:

- domain rule evaluation
- direct filesystem, Git, cloud, or SDK access
- hidden cross-context business coordination

CLI or API entrypoints added later should follow the same role at the module edge.

## `app`

The application layer owns use cases.

Responsibilities:

- coordinate aggregates and domain services
- define transaction boundaries
- invoke repositories and gateways through ports
- publish domain events after successful state changes
- expose commands and context-owned queries

Structure:

- application services (and optional `query/` subpackages such as `skillcatalog/app/query`) for context-owned commands and queries
- `port/` subpackages (`repository/`, `gateway/`, `installrepo/`, `link/`) for persistence and external-system interfaces

## `domain`

The domain layer owns business meaning.

Responsibilities:

- aggregate roots
- entities
- value objects
- domain services
- domain policies
- domain events

Rules:

- no dependency on `infra`, Wails, JSON, SDKs, or filesystem details
- no direct dependency on another context's aggregates

## `infra`

The infrastructure layer implements ports declared by the application layer.

Responsibilities:

- repository implementations
- gateway implementations
- projections or local cache implementations for the owning context
- filesystem, Git, cloud, or runtime adapters

Rules:

- `infra` may depend on `app` ports and `domain`
- one context must not depend on another context's `infra`

## Cross-Context Modules

## `orchestration/`

Use `orchestration/` for explicit write coordination that spans multiple contexts.

Examples:

- import skill from source into the library (no auto-push; installing into agents is an explicit coordinated action)
- force-update installed skill and refresh managed installs (recorded copies recopied, symlink health check)
- delete / move / rename library skills with managed-link and install-record cleanup
- restore backup and then rebuild derived state

Shell startup sequencing is not part of domain orchestration. It stays in shell startup files such as `cmd/skillflow/app_startup.go`, `cmd/skillflow/main.go`, and `cmd/skillflow/process_bootstrap_mode*.go`.

## `readmodel/`

Use `readmodel/` for composed read views spanning multiple contexts.

Examples:

- `core/readmodel/skills`: Dashboard skill cards, Agents views, and source candidate lists enriched with installed state
- `core/readmodel/viewstate`: local derived view-state projection cache
- `core/readmodel/agentmemory`: agent-side memory and rules file preview

Rules:

- `readmodel/` must depend only on explicit published query providers or published language DTOs from contexts
- `readmodel/` must not depend directly on another context's repositories or unpublished query internals
- `readmodel/` may cache projections, but it never owns business truth

## `core/config`

`core/config` is a frontend-facing settings facade rather than a bounded context or read model.

Responsibilities:

- merge/split shared `config.json` and local `config_local.json`
- delegate logical ownership to context-owned settings and platform settings components
- expose one transport-friendly settings DTO for `GetConfig` / `SaveConfig`

Rules:

- keep business ownership in the owning contexts and `platform/`
- do not move unrelated business rules into the facade

## `platform/`

`platform/` contains pure technical capabilities:

- `appdata`: platform app-data directory resolution
- `logging`: bounded rotating logger
- `fscopy` / `pathutil` / `configfile` / `json5util`: filesystem copy, path normalization, locked config writes, and JSON5 helpers
- `git`: Git client primitives
- `eventbus`: in-process event bus
- `daemon` / `ipc`: HTTP loopback/server gateway, session auth, upload staging, background timers, and daemon/UI control IPC
- `shellsettings` / `websettings`: platform-owned shell and web settings helpers
- `upgrade`: startup schema and terminology cutover helpers

`platform/` must stay business-agnostic.

## `shared/`

`shared/` contains the minimal shared kernel:

- `logicalkey`: canonical `LogicalSkillKey` derivation and matching

Do not use `shared/` as a dumping ground for context-local IDs, context-local errors, or business behavior.

## Dependency Rules

Allowed direction:

```text
transport adapters -> app
transport adapters -> orchestration
transport adapters -> readmodel
transport adapters -> core/config
orchestration -> app -> domain
readmodel -> published query providers / published language
infra -> app/port + domain
core/config -> context settings + platform settings
platform -> no business dependencies
shared -> no context-specific dependencies
```

Forbidden direction:

- `domain -> infra`
- `domain -> transport adapters`
- `context A -> context B infra`
- `transport adapters -> infra`
- `readmodel -> context repositories directly`
- `readmodel -> unpublished app internals`

## Repository vs Gateway

Classification rule:

- if it persists or retrieves this context's own truth, it is a `repository`
- if it talks to a system outside the context boundary, it is a `gateway`

Examples:

- installed skill metadata store: `repository`
- prompt library store: `repository`
- tracked source registry: `repository`
- GitHub Releases API client: `gateway`
- Git backup provider adapter: `gateway`
- agent workspace adapter: `gateway`
- Wails file dialog bridge: `gateway`

## Extension Rule

When adding a new capability:

1. decide the owning bounded context first
2. add or update an application command or query
3. keep domain rules in `domain`
4. introduce new ports in `app/port`
5. implement the ports in `infra`
6. expose the use case through a transport adapter, orchestration service, or read model

*Last updated: 2026-12-13*
