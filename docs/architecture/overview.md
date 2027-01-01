# Overview

## Architectural Style

SkillFlow's backend architecture is a DDD-oriented modular monolith hosted inside a Wails desktop application.

The design goals are:

1. Make business truth ownership explicit.
2. Separate domain logic from shell and OS integration concerns.
3. Replace technology-oriented package boundaries with bounded contexts.
4. Keep Wails-specific transport and shell code in `cmd/skillflow/` and reusable business code in `core/`.
5. Keep cross-context writes in `core/orchestration/` and cross-context reads in `core/readmodel/`.

## High-Level Shape

```text
cmd/skillflow/          Wails shell, daemon/ui process host, loopback gateway, headless server entrypoint, OS integration
core/
  platform/             pure technical capabilities
  shared/               minimal shared kernel
  orchestration/        cross-context write coordination
  readmodel/            cross-context read composition
  config/               frontend-facing settings facade
  skillcatalog/         core domain
  promptcatalog/        core domain
  memorycatalog/        core domain
  subagentcatalog/      core domain
  mcpcatalog/           core domain
  hookcatalog/          core domain
  agentintegration/     core domain
  skillsource/          supporting domain
  backup/               supporting domain
```

## Source of Truth Rules

- `skillcatalog` owns the truth for installed skills.
- `promptcatalog` owns the truth for prompts.
- `memorycatalog` owns the truth for main/module memories and their sync state across agent memory and rules files.
- `subagentcatalog` owns the truth for subagent persona cards and their install state in agent persona directories.
- `mcpcatalog` owns the truth for the MCP server library, local secret readiness gating, and surgical distribution into agent MCP config files.
- `hookcatalog` owns the truth for canonical lifecycle hooks, Vault-encrypted hook secrets, bundle scripts, per-agent surgical reconciliation/adoption/drift detection, and sandboxed dry-run execution.
- `agentintegration` owns the truth for agent profiles, skill install records (managed symlink/copy installs), install/uninstall and pull semantics, and agent-side presence rules.
- `skillsource` owns tracked repositories, logical skill sources, and source-side discovery state.
- `backup` owns backup and restore planning, not the business truth of skills or prompts.
- `core/config` is a settings facade for transport and shell coordination. It does not own business truth by itself.
- shell concerns such as tray, window state, single-instance behavior, launch-at-login, and app update belong to `cmd/skillflow/` plus `platform/`, not to a bounded context.
- the background `daemon` owns the long-lived backend runtime; the visible `ui` process is a disposable Wails shell that proxies business calls to the daemon.
- the headless server build (`-tags server`) hosts the same backend runtime as the desktop daemon through the shared `daemonHost` and serves the same frontend over the gateway. It has no tray, window, or separate UI process.
- `Settings` is not a bounded context. It is a UI composition surface over multiple contexts.

In the current product shape, `skillsource` tracks Git repositories across four built-in kinds (`StarRepoKind`: `skill`, `subagent`, `mcp`, `hook`) and distinguishes repository-level tracking from item-level source identity:

- `StarRepo`: a user-tracked Git repository (carrying a `Kind` of `skill`, `subagent`, `mcp`, or `hook`)
- `SkillSource` (conceptual): the logical source of one skill, identified by `repo + subpath`

One `StarRepo` may expose many skills, subagents, MCP server definitions, or hook bundles depending on its panel kind.

Skill installation into agents is record-backed: device-local install records (symlink by default, copy fallback) are the source of truth for "installed to agent" state, while filesystem presence only drives unmanaged-content warnings and pull candidates. Updates from tracked sources are force-applied automatically (startup, starred-repo refresh, and a daemon-only 24h ticker) and propagate to managed installs; there is no auto-push pipeline.

## Core Architectural Principles

### Truth ownership over page ownership

Pages such as Dashboard, Settings, My Agents, and Starred Repos are not domain boundaries. Backend ownership follows business truth, not frontend navigation.

### Transport adapters stay at the module edge

Because Wails requires bound methods to live in `cmd/skillflow/package main`, transport adapters stay in `cmd/skillflow/`. They translate Wails requests into application use cases and read models.

If CLI or API entrypoints are added later, they should follow the same transport-adapter role at the module edge rather than introducing Wails-specific code into `core/`.

### Vertical contexts over horizontal mega-layers

The preferred organization is by bounded context first, then by layer inside each context. This prevents the codebase from collapsing into giant shared `service`, `repository`, or `domain` packages.

### Orchestration and read model split

- Use `orchestration/` when a write operation spans multiple contexts.
- Use `readmodel/` when a query view combines data from multiple contexts.
- Do not hide cross-context coordination inside one context's domain model.

### Shared kernel must stay small

Only stable concepts shared by multiple contexts belong in `shared/`, such as logical keys, common domain errors, and base event contracts. Context-local instance IDs should stay in their owning bounded contexts unless proven otherwise.

## Core Business Concepts

`Skill`, `Prompt`, `Memory`, `Subagent`, `MCPServer`, `Persona`, and `Hook` are parallel first-class business concepts. They should not be collapsed into a generic `Asset` domain model at the domain layer.

If a unified content view is needed, build it in `readmodel/` or application queries rather than by forcing a common domain parent type.

*Last updated: 2026-12-31*
