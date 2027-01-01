# Bounded Contexts and Domain Model

## Context Map

| Context | Type | Owns |
|--------|------|------|
| `skillcatalog` | core | installed skill truth |
| `promptcatalog` | core | prompt truth |
| `memorycatalog` | core | main/module memories, per-agent auto-sync config, and managed memory/rules distribution |
| `subagentcatalog` | core | subagent persona library and install/uninstall into agent persona directories |
| `mcpcatalog` | core | MCP server library, local secret readiness gating, and surgical distribution/adoption across agent MCP config files |
| `hookcatalog` | core | canonical lifecycle hook library, Vault-encrypted hook secrets, bundle scripts, surgical per-agent compilation/adoption/drift detection, and sandboxed dry-run |
| `personacatalog` | core | stateful AI personas (Orca bots, OpenClaw workspaces, Hermes profiles, custom), three-way bidirectional sync, conflict resolution, and encrypted sensitive file mirroring via `core/platform/vault` |
| `agentintegration` | core | agent definitions, skill install/uninstall (symlink or copy) and pull semantics, and device-local install records |
| `remotehost` | core | remote SSH/SFTP host topology, Vault-encrypted SSH credentials, TOFU host key verification, remote environment/agent probing, and remote `managed_state.json` single-source-of-truth persistence |
| `skillsource` | supporting | tracked repositories (`skill` / `subagent` / `mcp` / `hook`), logical skill sources, and source discovery |
| `backup` | supporting | backup and restore planning |

`Settings`, `Dashboard`, `My Agents`, and similar screens are not bounded contexts. They are composed read surfaces.

Shell concerns such as tray, window state, launch-at-login, single-instance behavior, and app update are handled by `cmd/skillflow/` and `platform/`, not by a separate bounded context.

## `skillcatalog`

### Responsibilities

- own the installed skill library
- own installed instance identity and logical identity mapping
- own categories, installed metadata, and instance update state

### Aggregate Roots

- `InstalledSkill`
- `SkillCategory`

### Important Value Objects

- `SkillID`
- `SkillName`
- `LogicalSkillKey`
- `SkillSourceRef`
- `SkillStorageRef`
- `SkillVersionState`

### Domain Rules

- one `InstalledSkill` always represents one installed library instance
- `SkillID` is the instance identity and remains local to `skillcatalog`
- `LogicalSkillKey` is the cross-context identity
- name and absolute path are never the primary cross-context identifier
- for repository-backed skills, `LogicalSkillKey` is derived from `SkillSourceRef` and should not be persisted as an independent field
- `ContentHash` is the canonical content fingerprint of the library copy, recorded at import time and refreshed after every overwrite; it lives in shared `meta/` and drives forced-update local-edit protection
- `LastUpdateError` / `LastUpdateErrorAt` are device-local diagnostics for the most recent failed forced update; they live in `meta_local/` and are cleared by the next successful update
- `OverwriteFromDir` is an atomic swap (temporary sibling directory + rename), so the library path stays stable and managed symlinks pointing at it remain valid across updates

### Published Language

- `InstalledSkillSummary`
- `InstalledSkillVersionView`
- `SkillCategorySummary`

## `promptcatalog`

### Responsibilities

- own the prompt library
- own prompt categories, content, and metadata
- own prompt import/export behavior

### Aggregate Roots

- `Prompt`
- `PromptCategory`

### Important Value Objects

- `PromptID`
- `PromptName`
- `PromptContent`
- `PromptStorageRef`
- `PromptLinkSet`
- `PromptMediaSet`

### Domain Rules

- prompts are first-class content, not a sub-type of skill
- category is a domain concept, not just a directory name
- current import conflict semantics are name-based conflicts against existing prompts

### Published Language

- `PromptSummary`
- `PromptCategorySummary`

## `memorycatalog`

### Responsibilities

- own the sync-safe main memory (`memory/main.md`) and topic-based module memories (`memory/rules/<name>.md`)
- own device-local memory distribution state (`memory/memory_local.json`: per-agent auto-sync mode, module enablement, and last pushed content hash)
- push memories to built-in and custom agents in **Merge** (non-destructive `<skillflow-managed>` / `<skillflow-module>` blocks) or **Takeover** mode, writing `sf-*.md` module files to agent rules directories
- prune deselected or disabled `sf-*.md` managed files during sync and open memory files in external editors

### Aggregate Roots

- `MainMemory`
- `ModuleMemory`

### Important Value Objects

- `MemoryPushConfig` (`mode`: `merge` | `takeover`, `autoPush`)
- `MemoryPushState` (`lastPushedAt`, `lastPushedHash`)
- `PushStatus` (`synced` | `pendingPush` | `neverPushed`)

### Domain Rules

- module names follow lowercase `a-z`, `0-9`, `-` slugs and map to `sf-<name>.md` in agent rules directories
- Merge mode preserves user-authored content outside `<skillflow-managed>` and `<skillflow-module>` blocks
- Antigravity modules are written with `trigger: always_on` frontmatter and auto-discovered without an explicit `<skillflow-module>` block in `GEMINI.md`
- `memory/main.md` and `memory/rules/*.md` are sync-safe; `memory/memory_local.json` stays device-local

### Published Language

- `MainMemoryView`
- `ModuleMemorySummary`
- `AgentMemoryPushStatus`

## `subagentcatalog`

### Responsibilities

- own the subagent persona library (agent markdown cards)
- own subagent categories, frontmatter metadata, and source references
- own import scanning of agent markdown collections (for example agency-agents)
- own clone/fetch of the built-in agent collection repositories and overwrite-on-sync semantics
- own the built-in source language selection (English `msitarzewski/agency-agents`, Chinese `jnMetaCode/agency-agents-zh`), including auto-follow-UI-language resolution, explicit pinning, and removal of the other language's cards on switch
- own install/uninstall of agent markdown files into the persona directories of supported agents (Claude Code, Antigravity, OpenCode, Copilot)

### Aggregate Roots

- `Subagent`
- `SubagentCategory`

### Important Value Objects

- `SubagentName` (slug, globally unique in the library)
- `AgentFileCandidate`
- `InstallTarget`
- `AgentFrontmatter`

### Domain Rules

- a valid agent markdown file requires YAML frontmatter with both `name` and `description`
- the slug is the imported file base name and is the library identity
- install/uninstall operate on `<agentsDir>/<slug>.md` files only; they never touch skill directories owned by `agentintegration`
- Codex, OpenClaw, Pi, and DeepSeek Harness are out of scope for install targets because their agent formats require conversion from markdown or they have no markdown persona directory
- subagent files live under the backup root and are backup-safe, like prompts

### Published Language

- `SubagentSummary`
- `SubagentInstallStatus`
- `InstallTargetSummary`

## `mcpcatalog`

### Responsibilities

- own the sync-safe MCP server library (`mcp/servers.json`) and local-only secrets/distribution state (`mcp/mcp_local.json`)
- enforce the local secret readiness gate (`secretEnvKeys` / `secretHeaderKeys` must have non-empty local values before pushing to any agent is permitted)
- parse pasted JSON/JSON5 MCP snippets and heuristically classify sensitive keys
- perform surgical non-destructive merge, takeover, removal, and reverse adoption across all built-in agents with a first-party MCP config file (Claude Code, Antigravity, Codex TOML, OpenCode, Copilot, OpenClaw JSON5, Pi) and custom agents (standard `mcpServers` JSON); DeepSeek Harness has no first-party MCP config file (Cordis YAML overlays) and only participates once a path is configured

### Aggregate Roots

- `MCPServer`

### Important Value Objects

- `TransportType` (`stdio` | `http` | `sse`)
- `ServerSecrets`
- `ResolvedMCPServer`
- `AgentPushConfig`
- `AgentPushState`
- `ObservedAgentServer`

### Domain Rules

- keys declared in `secretEnvKeys` or `secretHeaderKeys` are stripped from plain maps before persisting `mcp/servers.json`
- when any declared secret is missing locally, `IsReadyToPush` is `false`; manual pushes fail fast with `MissingSecretsError` and auto-sync skips the unready entry safely
- merge mode mutates only `managedServers` plus newly pushed keys, preserving unrelated host fields and unmanaged user MCP servers; malformed target files are never overwritten

### Published Language

- `ServerSummary`
- `ServerDetail`
- `TargetStatusView`
- `AgentMCPPreview`

## `hookcatalog`

### Responsibilities

- own the canonical synced hook library (`hooks/index.json`, `hooks/<id>/hook.json`, `hooks/<id>/scripts/*`) and Vault-encrypted hook secrets (`hooks/<id>/secrets.sfenc` with relative-path AAD)
- own local-only per-agent hook distribution state (`hooks_local.json`: `autoPush`, `allowSecretPush`, `selectedHookIds`, per-agent `managedSignatures`, push hashes, and compatibility/vault warnings)
- compile canonical lifecycle events and semantic tool capabilities (`shell`, `file_write`, `file_read`, `mcp`) into native agent configs across Claude Code, OpenCode (shared TypeScript SDK bridge plugin), Antigravity, Codex, Copilot, OpenClaw (JSON5-read / normalized-JSON-write), and custom agents
- perform zero-intrusion surgical reconciliation (preserving unmanaged user hooks and vault-locked managed hooks), closed-loop native adoption, drift conflict detection, and isolated sandbox dry-run execution
- scan repository directories for `hook.json` bundles and `hooks.json` / `.claude/settings.json` hook collections

### Aggregate Roots

- `Hook`

### Important Value Objects

- `HookEvent` (`session_start` | `session_end` | `user_prompt_submit` | `pre_tool_use` | `post_tool_use` | `permission_request` | `stop` | `error`)
- `HookMatcher` (`Capabilities`, `Pattern`)
- `HookHandler` (`command` | `http` | `prompt`)
- `AgentHookOverride`
- `AgentCapability` (`verified` | `experimental` | `unsupported`)
- `ManagedSignature`
- `DriftConflict`
- `CompatibilityWarning`
- `DryRunRequest` / `DryRunResult`

### Domain Rules

- synced `hook.json` must not persist machine-specific user home paths; bundle scripts are referenced via `${HOOK_DIR}/scripts/...`
- secret env/header keys are stripped from plaintext `hook.json` and stored encrypted in `secrets.sfenc` via `core/platform/vault`; when Vault is locked, secret hooks are preserved untouched in target configs and skipped with `vault_locked`
- `app` depends only on `domain` and `app/port/{repository,gateway}` (`AdapterRegistry` interface), never concrete `infra` adapters

### Published Language

- `HookSummary`
- `HookDetail`
- `TargetStatusView`
- `AgentHooksPreview`
- `PushTargetResult`

## `agentintegration`

### Responsibilities

- own agent profiles
- own built-in agent profile defaults
- own the device-local install registry (`agent_installs_local.json`): the source of truth for "installed to agent" state after reconciliation
- own install/uninstall semantics for skills (symlink or copy), including per-agent link-support downgrade and the Windows copy fallback
- own the cross-platform link infrastructure (create / detect / resolve / repair; Windows junction support)
- own scan and pull semantics, including link-aware scanning and managed-install pull protection
- own pull conflict detection and install overwrite warnings
- own agent-side presence meaning (unmanaged same-name hints and pull candidates only)

### Aggregate Roots

- `AgentProfile`
- `InstallRegistry` (persisted install records, `skillID -> agentName -> SkillInstall`)

### Important Value Objects

- `InstallMode` (`symlink` | `copy`)
- `SkillInstall` (`mode`, `installedAt`)
- `AgentInstallState` (reconciled per-agent state: `installed`, `mode`, `unmanagedExists`, `foreignLink`)
- `InstallResult` (`mode`, `downgraded`, `overwroteUnmanaged`)
- `LinkSupport` / `AgentLinkSupport` (per-agent symlink compatibility)
- `AgentSkillCandidate`
- `AgentSkillEntry`
- `AgentPresenceIndex`

### Install Records and Link Infrastructure

- install records are device-local: the `*local.json` suffix keeps them out of cloud backup and git sync; they store only `agentName + mode + installedAt`, never absolute paths
- a managed install is either a symlink/junction `PushDir/<skillName> -> library skill dir` or a recorded copy; the record (after reconciliation) decides "installed", not filesystem presence
- runtime reconciliation drops dead records (guarded by push-dir root existence, so unmounted drives do not clear records), repairs stale managed links, and adopts links that point into the library; it never adopts real directories
- only the one-time startup cutover (`core/platform/upgrade`) adopts legacy pushed copies as managed `copy` installs; the registry file's existence is the one-shot marker
- link detection covers `ModeSymlink | ModeIrregular` because Go 1.23+ reports Windows junctions as `ModeIrregular`; targets are resolved with `os.Readlink`
- Windows creation prefers junctions (no privileges), falls back to `os.Symlink`, then degrades to copy; agents verified not to follow links are always installed as copy
- the per-agent compatibility matrix lives in `docs/agents/skill_install_link_compatibility.md` (claude-code/antigravity empirically verified; opencode/codex/openclaw/pi/deepseek-harness source-verified; copilot unknown, attempt link with copy fallback)
- scanning recurses into directories and into links/junctions that resolve to directories (`link.EntryIsDirLike`); copying resolves the source root first (`core/platform/fscopy`)

### Domain Rules

- this context does not own skill content truth
- install records are the truth for managed installs; the presence index only surfaces unmanaged same-name content and pull candidates
- `seenInAgentScan` and `pushed` are presence states, distinct from a managed install
- uninstall removes links without touching library content, and removes copy directories only when a managed record exists; unmanaged user content is never deleted by uninstall
- deleting a library skill cleans managed links and records; copy installs are kept on disk but become unmanaged
- `PushDir/<name>` is unique per agent: two same-name library skills cannot be installed to the same agent (orchestration rejects with a structured conflict)
- conflict detection belongs here, not in UI-facing code

### Published Language

- `AgentInstallState`
- `InstallResult`
- install records (`InstallRecords`, consumed by read models for `installedAgents`)
- `AgentPresenceIndex`
- `AgentSkillEntry` / `AgentSkillCandidate`

## `skillsource`

### Responsibilities

- own starred repository groups (built-in `skill`, `subagent`, `mcp`, `hook`, plus user-created custom groups) and their level-2 subgroups
- own starred repositories (`StarRepo`), including subgroup membership and per-repository Markdown notes
- own logical skill sources derived from tracked skill repositories
- own source synchronization status (for built-in cloned groups)
- own source-side candidate discovery (skills, subagents, MCP servers, and hooks)
- provide version hints for source-backed installed skills

### Aggregate Roots

- `StarRepoCatalog` (`Groups []StarRepoGroup` + `Repos []StarRepo`)
- `StarRepo` (carrying `Kind`: `skill` | `subagent` | `mcp` | `hook` | custom group ID, `SubGroup`, `Note`)

### Important Value Objects

- `StarRepoKind` (`skill` | `subagent` | `mcp` | `hook` | custom group ID)
- `StarRepoGroup` (`ID`, `Name`, `Builtin`, `SubGroups`)
- `RepoSource`
- `SourceSubPath`
- `SourceSyncStatus`
- `SourceCacheRef`
- `SkillSource` (conceptual logical skill source identified by `repo + subpath`)
- `SourceSkillCandidate`

### Domain Rules

- this context does not own installed library truth (skills, subagents, or MCP servers)
- `StarRepo` represents a starred repository inside one top-level group (`Kind`) with optional `SubGroup` and Markdown `Note`; the same repo URL may be starred in multiple groups
- built-in groups (`skill`, `subagent`, `mcp`, `hook`) share one local clone cache under `repoCacheDir`; custom groups are bookmark-only and do not clone locally
- `SkillSource` represents one logical skill source identified by `repo + subpath`
- one built-in `StarRepo` may expose many discovered items
- one installed logical skill should map to exactly one `SkillSource`
- it owns whether a starred repository is tracked and what candidates were discovered from that source
- installed state should be derived by combining source data with `skillcatalog` and `agentintegration` published language

### Domain Interpretation

`StarRepo` is a repository-level domain model. `SkillSource` is the skill-level source model under that repository. They should not be collapsed into one concept.

### Published Language

- `StarRepoSummary`
- `SkillSourceSummary`
- `SourceSkillCandidateView`
- `SourceVersionHint`

## `backup`

### Responsibilities

- own backup configuration
- own backup scope and restore planning
- own backup snapshot comparison

### Aggregate Roots

- `BackupProfile`
- `GitBackupProfile`

### Important Value Objects

- `BackupTarget`
- `BackupScope`
- `BackupSnapshot`
- `BackupChangeSet`
- `RestorePlan`
- `RestoreConflict`

### Domain Rules

- this context does not own business truth for skills or prompts
- it owns how those truths are captured, restored, and verified

## Shared Kernel

Only highly stable concepts belong in `shared/`:

- `LogicalSkillKey` (`core/shared/logicalkey`)

Event contracts live in `core/platform/eventbus/`, domain errors live in each bounded context's `domain/` package, and context-local instance IDs such as `SkillID` and `PromptID` stay inside their owning bounded contexts.

## Unified Skill Identity and State Model

This rule is normative.

### Identity Layers

- instance identity: `SkillID`
- logical identity: `LogicalSkillKey`

### Logical Key Derivation

- repository-backed skills:
  - `LogicalSkillKey` is derived from `SkillSourceRef`
  - canonical form: `git:<repo-source>#<subpath>`
  - it should not be persisted as a separate field when `SkillSourceRef` already exists
- manually imported or non-repository-backed skills:
  - `LogicalSkillKey` should be generated at import time as a stable content-based key
  - recommended form: `content:<hash>`
  - the hash should be computed from a canonicalized snapshot of the imported skill payload, not from absolute paths or local-only metadata
  - once generated, it should be persisted because there is no `SkillSourceRef` to derive it from later

### Status Semantics

- `installed`: at least one installed skill instance exists for the logical key
- `imported`: wording alias for `installed` in external-source flows
- installed to agent (managed install): an install record exists for `skillID x agentName` (mode `symlink` or `copy`) and reconciliation confirms it; this is the source of truth for the My Skills card and starred-repo "installed to N agents" display, surfaced as `installedAgents` in read models
- `pushed`: presence-based overlay meaning the logical skill was observed in an agent's configured push directory (presence index); retained for My Agents and legacy overlays, no longer the source of truth for install display
- `seenInAgentScan`: the logical skill was detected in scan directories, which does not imply SkillFlow installed or pushed it
- `updatable`: legacy intermediate state; forced updates are applied immediately on detection, `LatestSHA` is cleared on update and no longer populated by any check command, so this state is effectively dead

### Managed Install vs Presence

"Installed to agent" is decided by install records after reconciliation, never by directory presence alone. Presence (presence index / scan) is used only to warn about unmanaged same-name content in the install dialog and to build pull candidates. Managed install paths are excluded from pull candidates so a force pull can never delete the library copy and reimport from a dangling link.

### Cross-Context Rule

Frontend pages and cross-context read models must not infer skill sameness from name or absolute path alone. Logical identity must be resolved in backend code.

### Installed Mapping Constraint

For repository-backed skills, one logical source identified by `repo + subpath` should correspond to exactly one installed skill in the library. Re-importing the same logical source should be treated as an already-installed conflict or an update path, not as a second installed instance.

For manually imported skills, the logical key is generated from the imported content snapshot. If that generated key already exists in the installed library, the import should be treated as an already-installed conflict or an explicit reconciliation path rather than creating another installed skill with the same logical identity.

## Cross-Context Collaboration

### Write Coordination

Cross-context writes should use explicit orchestration, not direct aggregate sharing.

Examples:

- source import -> installed skill creation (with content fingerprint) -> optional backup; no auto-push
- forced skill update -> local-edit backup -> atomic library overwrite -> managed copy refresh / symlink health check -> auto backup
- install / uninstall skill -> same-name conflict check against install records -> agent filesystem + registry update
- delete library skill -> cleanup managed links and records -> library delete
- move skill category / rename category -> library path change -> managed symlink repair
- restore backup -> context-specific rebuild steps; restored skills are not auto-installed because install records are device-local

Orchestration serializes operations per `skillID` so forced updates (including the 24h ticker) never race user install/uninstall actions on the same skill.

### Read Composition

Cross-context UI views should use read models that combine published language from multiple contexts.

Examples:

- Dashboard
- My Agents
- Settings
- source candidate list enriched with installed status and installed-agents (install record) overlays

*Last updated: 2026-12-31*
