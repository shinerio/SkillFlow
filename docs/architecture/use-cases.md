# Application Use Cases

## Purpose

This document defines which commands and queries belong to each bounded context, which flows should be handled through shared orchestration, and which UI-oriented views should be served through read models instead of domain services.

The main rule is:

- if an operation changes business truth owned by one context, it belongs to that context's application layer
- if an operation changes truth across multiple contexts, it should use explicit orchestration
- if an operation only assembles data for UI consumption, it belongs to `readmodel/`

## Use-Case Ownership by Context

## `skillcatalog`

### Commands

- `ImportLocalSkill`
- `CreateInstalledSkillFromSource`
- `DeleteInstalledSkill`
- `MoveInstalledSkillToCategory`
- `CreateSkillCategory`
- `RenameSkillCategory`
- `DeleteSkillCategory`
- `UpdateInstalledSkillFromSource`
- `ReconcileInstalledSkillVersionState`

### Queries

- `GetInstalledSkill`
- `ListInstalledSkills`
- `ListSkillCategories`
- `GetInstalledSkillVersionState`
- `FindInstalledSkillByLogicalKey`

### Notes

- `CreateInstalledSkillFromSource` should enforce the `repo + subpath -> one installed skill` constraint for repository-backed skills.
- `ImportLocalSkill` should generate `LogicalSkillKey` from a canonicalized content snapshot for manually imported skills and persist that key because there is no `SkillSourceRef` to derive from later.
- import records the `ContentHash` content fingerprint in shared meta; `OverwriteFromDir` performs an atomic temp-directory + rename swap and refreshes the fingerprint, keeping the library path stable for managed symlinks.
- forced-update failure diagnostics (`LastUpdateError` / `LastUpdateErrorAt`) persist in `meta_local/` and are cleared by the next successful update.

## `promptcatalog`

### Commands

- `CreatePrompt`
- `UpdatePrompt`
- `DeletePrompt`
- `CreatePromptCategory`
- `RenamePromptCategory`
- `DeletePromptCategory`
- `MovePromptToCategory`
- `PreparePromptImport`
- `ApplyPromptImport`
- `ExportPromptBundle`

### Queries

- `GetPrompt`
- `ListPrompts`
- `ListPromptCategories`
- `PreviewPromptImportConflicts`

### Notes

- import sessions are application-flow objects, not aggregate roots
- current prompt import conflict behavior is name-based overwrite detection
- export formatting belongs to the application layer or infrastructure, not the prompt domain model

## `memorycatalog`

### Commands

- `SaveMainMemory`
- `CreateModuleMemory` / `SaveModuleMemory` / `DeleteModuleMemory`
- `SetModuleEnabled`
- `SetAgentPushConfig`
- `PushAllToAgent` / `BatchPushMemories`
- `OpenMemoryInEditor`

### Queries

- `GetMainMemory`
- `ListModuleMemories` / `GetModuleMemory`
- `GetMemoryPushConfigs`
- `GetMemoryPushStatuses`

### Notes

- `memory/main.md` and `memory/rules/*.md` are sync-safe; `memory/memory_local.json` stays device-local
- `MemoryService` manages local memory authoring and `PushService` handles Merge/Takeover distribution across agent adapters
- external editor modifications are watched in `cmd/skillflow/app_memory_external_watch.go` and broadcast via `memory:content:changed`

## `subagentcatalog`

### Commands

- `ImportSubagentsFromDir`
- `ImportSubagentsFromFiles`
- `SyncBuiltinRepo`
- `SwitchBuiltinSource`
- `DeleteSubagent`
- `InstallSubagentsToAgents`
- `UninstallSubagentsFromAgents`
- `RemoveAgentSubagent`
- `ImportAgentSubagent`

### Queries

- `GetSubagent`
- `ListSubagents`
- `ListSubagentCategories`
- `ReadSubagentFile`
- `GetBuiltinRepoStatus`
- `ListSubagentInstallTargets`
- `GetSubagentInstallStatus`
- `PreviewAgentSubagents`

### Notes

- install targets are the built-in markdown-agent persona directories (`~/.claude/agents`, `~/.gemini/config/agents` for Antigravity, `~/.config/opencode/agents`, `~/.copilot/agents`) plus any custom agent with `agentsDir` configured
- import scanning is an infrastructure concern (`infra/discovery`); the application layer only orchestrates candidate-to-card creation
- Codex and OpenClaw require format conversion, and Pi and DeepSeek Harness have no markdown persona directory; all four default to empty `agentsDir` unless manually configured

## `mcpcatalog`

### Commands

- `CreateServer` / `UpdateServer` / `DeleteServer`
- `ToggleServerEnabled`
- `SetServerSecrets`
- `SetAgentPushConfig`
- `PushToAgent` / `PushAllAutoSync`
- `ScanAndAdoptFromAgents` / `AdoptObservedServer`

### Queries

- `ListServers` / `GetServerDetail`
- `ParseSnippet`
- `ListTargetStatuses`
- `PreviewAgentMCP`

### Notes

- `mcp/servers.json` stores sync-safe server definitions; `mcp/mcp_local.json` stores local secrets, per-agent push modes (`merge` | `takeover`), and `managedServers` tracking
- servers with missing required local secrets are gated (`IsReadyToPush == false`) before pushing to any agent config file

## `hookcatalog`

### Commands

- `SaveHook` / `DeleteHook` / `SetHookEnabled`
- `ImportPreset` / `ImportHookBundle`
- `SaveScript` / `DeleteScript`
- `SaveTargetConfig` / `SetHookTargets`
- `PushTarget` / `SyncAutoPushTargets`
- `AdoptAgentHooks`
- `DryRunHook`

### Queries

- `ListHooks` / `GetHookDetail` / `ListPresets` / `ListCapabilities`
- `ListScripts` / `ReadScript` / `GetHookDir`
- `ListTargetStatuses` / `PreviewPushTarget`
- `ScanAllAgents` / `GetAgentPreview`

### Notes

- `hooks/` stores sync-safe definitions, bundle scripts, and Vault-encrypted `secrets.sfenc` payloads; `hooks_local.json` stores local per-agent inclusion, `autoPush`, `allowSecretPush`, and `managedSignatures`
- remote SSH/SFTP hook distribution, script mirroring with stale pruning, and `managed_state.json` coordination go through `core/orchestration/remote_hooks.go`

## `agentintegration`

### Commands

- `RegisterAgentProfile`
- `UpdateAgentProfile`
- `RemoveAgentProfile`
- `EnableAgentProfile`
- `DisableAgentProfile`
- `InstallSkillToAgents`
- `UninstallSkillFromAgents`
- `RefreshManagedInstalls`
- `RepairSkillLinks`
- `CleanupSkillInstalls`
- `ReconcileInstalls`
- `PullSkillsFromAgent`
- `PullSkillsFromAgentForce`
- `DeleteAgentSkill`

### Queries

- `GetAgentProfile`
- `ListAgentProfiles`
- `ScanAgentSkills`
- `ListAgentSkills`
- `BuildPresenceIndex`
- `SkillInstallStatus`
- `InstallRecords`
- `ManagedInstallPaths`

### Notes

- install records (`agent_installs_local.json`, device-local) are the source of truth for "installed to agent" state after reconciliation; the presence index only drives unmanaged same-name warnings and pull candidates
- install mode is strictly global (`skillInstallMode`, symlink by default, applies to new installs only); agents verified not to follow links are downgraded to copy, and link-creation failures fall back to copy with a reported result
- pull conflict detection and install overwrite warnings belong here, not in shell adapters or source-management code
- this context should consume installed-skill summaries rather than holding `skillcatalog` aggregates directly

## `skillsource`

### Commands

- `TrackStarRepoByKind`
- `TrackStarRepoWithCredentialsByKind`
- `UntrackStarRepoByKind`
- `RefreshStarRepo`
- `RefreshAllStarRepos`
- `UpdateStarredReposByKind`
- `MarkStarRepoSyncFailure`
- `ClearStarRepoSyncFailure`

### Queries

- `GetStarRepo`
- `ListStarRepos`
- `ListSourceSkillCandidates`
- `ListSourceSubagentCandidates`
- `ListSourceMCPServerCandidates`
- `ListSourceHookCandidates`

### Notes

- `StarRepo` is the repository-level model (parameterized by `Kind`: `skill` | `subagent` | `mcp` | `hook`)
- `SkillSource` is the conceptual per-skill source model identified by `repo + subpath`
- starred-repo imports (`ImportStarSkills`, `ImportStarSubagents`, `ImportStarMCPServers`, `ImportStarHooks`) import only into their corresponding library contexts, never directly to agents
- installed/imported flags for source candidates should be derived by combining `skillsource` data with `skillcatalog` and `agentintegration` published language, usually in read models

## `backup`

### Commands

- `SaveBackupProfile`
- `RunBackup`
- `RunAutoBackup`
- `RestoreBackup`
- `ResolveGitBackupConflict`
- `RecordBackupSnapshot`

### Queries

- `GetBackupProfile`
- `GetLastBackupResult`
- `GetLastBackupCompletedAt`
- `PreviewBackupChanges`

### Notes

- backup owns backup execution semantics but not the post-restore business rebuild of every context
- restore compensation that spans contexts should use orchestration

## Shell and Platform Operations

The following operations are shell or platform concerns, not bounded-context use cases:

- `SetLaunchAtLogin`
- `PersistWindowState`
- `ShowMainWindow`
- `HideMainWindow`
- `CheckAppUpdate`
- `DownloadAppUpdate`
- `ApplyAppUpdate`
- `SetSkippedUpdateVersion`

They should remain in `cmd/skillflow/` and `platform/` rather than being modeled as a separate bounded context.

## Shared Orchestration

The following flows should not be owned by a single bounded context.

### `ImportSkillFromSourceOrchestrator`

Typical sequence:

1. read candidate source data from `skillsource`
2. create or reconcile installed skill in `skillcatalog` (records `SourceSHA` and `ContentHash`)
3. optionally trigger backup through `backup`

Import only enters the library; there is no auto-push step. Installing into agents is an explicit per-skill action.

### `ImportLocalSkillOrchestrator`

Typical sequence:

1. validate local source directory
2. create installed skill in `skillcatalog` (records the content fingerprint)
3. optionally trigger backup

### `UpdateInstalledSkillOrchestrator` (forced update)

Typical sequence:

1. resolve the cached source directory and latest SHA from `skillsource`
2. local-edit protection: compare the live library directory hash against the stored `ContentHash`; on mismatch, back up the edited tree to `skill_update_backups/<name>-<timestamp>/` (keep the 3 most recent per skill)
3. atomically overwrite the library copy in `skillcatalog` (temp directory + rename swap, path unchanged)
4. set `SourceSHA = latestSHA`, clear `LatestSHA` and `lastUpdateError`
5. `RefreshManagedInstalls` through `agentintegration`: recorded copy installs are recopied; symlink installs only need a health check because library content propagates through the link
6. trigger auto backup

Updates are forced: no opt-out switch and no confirmation. Operations are serialized per `skillID`.

### `AutoUpdateInstalledSkills` flow

Detection and application are one step, scoped to GitHub-backed library skills (manual imports without a source SHA are excluded):

1. group skills by logical key and compare the cached source SHA against `SourceSHA` (optionally limited to refreshed repo URLs)
2. for every skill that is behind, run the forced update above immediately
3. failures are isolated per skill: error log + `lastUpdateError` / `lastUpdateErrorAt` in `meta_local`, without blocking other skills
4. publish `skills.updated` (payload `skillId`, `skillName`, `trigger`, `localEditsBackedUp`) per success and `skills.update_failed` (payload `skillId`, `skillName`, `reason`, `trigger`) per failure

Triggers: startup `starred.refresh` completion, successful `UpdateStarredRepo` / `UpdateAllStarredRepos`, and the daemon-only 24h ticker (refresh all starred repo caches, then force-apply).

### Install / uninstall coordination

- `InstallSkillToAgents`: load the skill from `skillcatalog`, reject agents where another same-name library skill is already installed (structured conflict from install records), then install through `agentintegration` using the global mode; per-agent downgrade and copy fallback are reported in `InstallResult`
- `UninstallSkillFromAgents`: links are removed without touching library content; managed copy directories are removed; unmanaged content is never deleted
- `DeleteSkillWithInstalls`: clean managed links and records first (`CleanupSkillInstalls`), then delete the library skill; copy installs stay on disk but become unmanaged
- `MoveSkillCategory` / `RenameSkillCategory`: after the library path change, repair managed symlinks immediately (`RepairSkillLinks`); startup reconciliation is the fallback for storage relocation

### Pull protection

`PullFromAgent` excludes managed install paths (recorded installs and links pointing into the library) from pull candidates, so a force pull can never delete the library copy and reimport from a dangling link. Force-pull conflict deletion routes through the same cleanup as an explicit library delete (`CleanupSkillInstalls` + delete).

### `RestoreSystemOrchestrator`

Typical sequence:

1. restore backup payload through `backup`
2. rebuild context-local settings, caches, and projections
3. clone newly restored starred repositories
4. refresh derived read models and emit post-restore events

Restored skills are not auto-installed: install records are device-local and do not travel with cloud backup, so a restored device shows "not installed" until the user installs again.

These orchestrators belong in `core/orchestration` and are the required path for the corresponding Wails-facing transport methods.

## Shell Coordination

These flows are coordination concerns, but they are better owned by the shell composition layer than by `core/orchestration/`.

### `SettingsSaveCoordinator`

`Settings` is a composition surface. In the current implementation, saving it goes through shell coordination plus `core/config`, then dispatches to the owning components:

- skill-library settings such as `defaultCategory` -> `skillcatalog`
- source-cache settings such as `repoCacheDir` -> `skillsource`, plus shell rebuild of repo-cache-dependent runtime adapters
- agent profiles, skill install mode (`skillInstallMode`, shared, new installs only), and recursive scan depth -> `agentintegration`; install records themselves are runtime state in `agent_installs_local.json`, not settings
- backup provider selection, sync interval, and cloud profile split -> `backup`
- built-in subagent source language preference (`subagentSourceLang`) -> `subagentcatalog`
- shell & web preferences such as launch-at-login, proxy, log level, skipped update version, window state, and server `web.accessTokenHash` -> `cmd/skillflow` and `platform/`

Prompt (`prompts/`), memory (`memory/`), subagent (`subagents/`), and MCP (`mcp/`) persistence live in their own directories and are managed by their dedicated pages rather than `SaveConfig`. Starred-repo identity tracking still lives under `star_repos*.json`, while the local repo-cache root is edited through Settings and must rewire cache-dependent shell services after save.

### `StartupBootstrapSequence`

Startup sequencing should live in shell startup files such as `cmd/skillflow/app_startup.go`, `cmd/skillflow/main.go`, and `cmd/skillflow/process_bootstrap_mode*.go`:

- load settings (after the startup upgrade cutover, including the one-time install-record adoption and `ContentHash` backfill)
- initialize shell adapters
- refresh or repair runtime state (including install-record reconciliation)
- schedule background source refresh, forced skill updates, and backup tasks

## Read Models

The following views should live in `readmodel/` rather than inside one bounded context.

### `DashboardReadModel`

Combines:

- installed skills from `skillcatalog`
- version hints from `skillsource`
- managed install records from `agentintegration` (`installedAgents`, the card display source of truth)

### `MyAgentsReadModel`

Combines:

- agent profiles from `agentintegration`
- agent-side scan results from `agentintegration`
- installed-state overlays from `skillcatalog`

### `StarRepoReadModel`

Combines:

- tracked repositories and skill sources from `skillsource`
- installed-state overlays from `skillcatalog`
- installed-agents overlays from `agentintegration` install records ("imported / installed to N agents" badges)

### `AgentMemoryPreview` (`core/readmodel/agentmemory`) & `viewstate` (`core/readmodel/viewstate`)

- `core/readmodel/agentmemory` combines agent memory/rules paths from `agentintegration` with on-disk file inspection for **Agents → Memory**
- `core/readmodel/viewstate` maintains local derived view-state snapshots under `cache/viewstate/` for fast page entry

## Settings Facade

`Settings` is the main exception to the "UI composition belongs in `readmodel/`" rule.

Current implementation uses `core/config` as a settings facade for `GetConfig` / `SaveConfig`. It merges:

- skill-library settings from `skillcatalog`
- agent profiles and skill install mode from `agentintegration`
- backup settings from `backup`
- shell/platform settings (including server `web.accessTokenHash` via `core/platform/websettings`)

Prompt, memory, subagent, MCP, and starred-repo stores remain outside `GetConfig` / `SaveConfig` unless they expose dedicated shared settings keys.

## Transport Adapter Mapping

The Wails-facing `App` methods in `cmd/skillflow/` stay thin transport adapters that delegate to context application services, orchestration services, or read models.

Examples:

- `ListSkills` -> `readmodel/skills`
- `ListAllStarSkills` / `ListRepoStarSkills` -> `readmodel/skills`
- `GetAgentMemoryPreview` -> `readmodel/agentmemory`
- `ImportLocal` / `PullFromAgent` / `InstallSkillToAgents` / `UninstallSkillFromAgents` / `DeleteSkills` / `MoveSkillCategory` / `RenameCategory` -> `core/orchestration`
- `ImportStarSkills` -> `orchestration/ImportSkillFromSourceOrchestrator`
- `GetConfig` / `SaveConfig` -> `core/config` facade plus shell `SettingsSaveCoordinator`
- `CreatePrompt` -> `promptcatalog/app`
- `SaveMainMemory` / `BatchPushMemories` -> `memorycatalog/app`
- `InstallSubagentsToAgents` / `SyncBuiltinSubagents` -> `subagentcatalog/app`
- `CreateMCPServer` / `PushMCPToAgent` -> `mcpcatalog/app`
- `SaveHook` / `PushHooksTarget` / `AdoptAgentHooks` / `DryRunHook` -> `hookcatalog/app` (+ `orchestration.RemoteHooksOps` for remote hosts)
- `CheckAppUpdateAndNotify` -> shell/platform update service
- `GetWebAccessSettings` / `SetWebAccessToken` / `ListServerDirectory` (`app_web.go`) -> server-only web bridge methods

## Design Constraints

- no use case should directly depend on another context's infrastructure implementation
- command handlers should return domain-oriented results, then let transport adapters map them to transport DTOs
- cross-context writes must remain explicit
- UI labels such as `imported` may differ from internal semantics such as `installed`, but the mapping belongs outside the domain layer

*Last updated: 2026-12-31*
