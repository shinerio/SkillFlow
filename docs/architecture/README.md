# SkillFlow Architecture Set

This directory contains the current backend architecture reference for SkillFlow.

SkillFlow's backend is a DDD-oriented modular monolith:

- `cmd/skillflow/` is the Wails desktop shell, transport adapter layer, process host, and composition root; the headless server build adds its HTTP entrypoint to the same flat package
- backend business code lives under bounded contexts in `core/`
- each bounded context is organized as `app`, `domain`, and `infra`
- cross-context write coordination goes through `core/orchestration/`
- cross-context read composition goes through `core/readmodel/`
- `core/config/` is a frontend-facing settings facade over context- and platform-owned settings
- pure technical capabilities live in `core/platform/`
- only highly stable shared kernel concepts live in `core/shared/`

## Documents

- [Overview](./overview.md)
  - high-level architectural style, repository shape, and source-of-truth rules
- [Layers and Dependencies](./layers.md)
  - definitions for transport adapters, `app`, `domain`, `infra`, `orchestration`, `readmodel`, `platform`, and `shared`
- [Bounded Contexts and Domain Model](./contexts.md)
  - bounded context map, aggregate roots, value objects, published language, and cross-context identity rules
- [Application Use Cases](./use-cases.md)
  - command/query ownership by context, shared orchestration, and read-model composition rules
- [Runtime, Repository Layout, and Storage](./runtime-and-storage.md)
  - Wails shell constraints, daemon/UI runtime split, loopback gateway responsibilities, the headless server build, storage layout, and repository vs gateway rules

## Invariants

- The repository root must contain no Go source files.
- `cmd/skillflow/*.go` must stay flat because Wails bindings require a single `package main` directory.
- The desktop build remains a Wails app with direct bindings, not a REST service.
- The headless server build (`-tags server`) serves the same daemon gateway (`/invoke`, `/events`) and the same embedded frontend over HTTP. It adds no per-resource REST API.
- Server-only code must carry `//go:build server` so the desktop binaries never include it, and desktop-only entrypoint code must carry `//go:build !server` so the server binary never needs Wails.
- The backend runtime is hosted once: `daemonHost` is shared by the desktop daemon process and the server build, and neither keeps its own wiring copy.
- Current transport entrypoints live in `cmd/skillflow/` because of Wails binding constraints.
- `Skill`, `Prompt`, `Memory`, `Subagent`, `MCPServer`, `Persona`, and `Hook` are parallel core business concepts.
- `Settings` is a UI composition surface, not a bounded context.
- `core/config/` is a settings facade, not a source-of-truth bounded context.

## Scope

These documents cover backend architecture only. User-facing behavior remains documented in [`docs/features.md`](../features.md), and persisted file schemas remain documented in [`docs/config.md`](../config.md).

*Last updated: 2026-12-31*
