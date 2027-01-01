# 应用层用例

## 目标

本文档定义各 bounded context 分别拥有哪些 command 和 query，哪些流程应通过共享 orchestration 处理，以及哪些面向 UI 的组合视图应通过 read model 提供，而不是塞进领域服务。

核心规则是：

- 如果某个操作只改变一个上下文拥有的业务真相，它属于该上下文的应用层
- 如果某个操作会同时改变多个上下文的真相，它应通过显式 orchestration 处理
- 如果某个操作只是为 UI 组装数据，它属于 `readmodel/`

## 各上下文的用例归属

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

### 说明

- 对于仓库来源的 Skill，`CreateInstalledSkillFromSource` 必须强制执行 `repo + subpath -> 一个已安装 Skill` 的约束
- `ImportLocalSkill` 需要在手动导入时基于规范化内容快照生成 `LogicalSkillKey`，并将其持久化保存，因为这类 skill 后续没有 `SkillSourceRef` 可供派生
- 导入时在共享 meta 中记录 `ContentHash` 内容指纹；`OverwriteFromDir` 采用临时目录 + rename 的原子交换并刷新指纹，保持库路径稳定，托管软链接不失效
- 强制更新失败诊断（`LastUpdateError` / `LastUpdateErrorAt`）持久化在 `meta_local/`，下次更新成功即清除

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

### 说明

- 导入 session 是应用层流程对象，不是聚合根
- 当前 Prompt 导入冲突行为是基于名称已存在的覆盖检测
- 导出格式属于应用层或基础设施层，不属于 Prompt 领域模型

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

### 说明

- `memory/main.md` 与 `memory/rules/*.md` 参与云备份；`memory/memory_local.json` 仅本机保存
- `MemoryService` 负责本地记忆编写，`PushService` 负责通过各智能体适配器执行合并/覆盖推送
- 外部编辑器文件变更由 `cmd/skillflow/app_memory_external_watch.go` 监听并通过 `memory:content:changed` 广播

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

### 说明

- 安装目标是内置的 Markdown 智能体 persona 目录（`~/.claude/agents`、Antigravity 的 `~/.gemini/config/agents`、`~/.config/opencode/agents`、`~/.copilot/agents`）以及配置了 `agentsDir` 的自定义智能体
- 导入扫描属于基础设施层（`infra/discovery`）；应用层只负责把候选编排成卡片
- Codex 与 OpenClaw 需要格式转换，Pi 与 DeepSeek Harness 没有 Markdown persona 目录，四者默认 `agentsDir` 为空，除非用户手动配置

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

### 说明

- `mcp/servers.json` 保存可同步的服务定义；`mcp/mcp_local.json` 保存本机密钥、各智能体推送模式（`merge` | `takeover`）与 `managedServers` 托管清单
- 必填本机密钥未补齐的服务会被门禁拦截（`IsReadyToPush == false`），不会写入任何智能体配置文件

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

### 说明

- `hooks/` 保存可同步规则定义、配套脚本与 Vault 密文 `secrets.sfenc`；`hooks_local.json` 保存本机每 Agent 勾选、`autoPush`、`allowSecretPush` 与 `managedSignatures`
- 远程 SSH/SFTP Hook 下发、带过期清理的脚本镜像与远端 `managed_state.json` 协调位于 `core/orchestration/remote_hooks.go`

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

### 说明

- 安装记录（`agent_installs_local.json`，仅本机保存）是对账后"已安装到智能体"状态的真相源；presence index 仅用于非托管同名内容警告与拉取候选
- 安装方式严格全局（`skillInstallMode`，默认软链接，仅对新安装生效）；已核验不跟随链接的智能体降级为拷贝，链接创建失败也兜底为拷贝并在结果中报告
- 拉取冲突判定与安装覆盖警告属于这个上下文，不应散落在壳层适配器或来源管理代码里
- 该上下文应消费 `skillcatalog` 发布的 summary，而不是直接持有其聚合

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

### 说明

- `StarRepo` 是仓库级模型（按 `Kind` 区分：`skill` | `subagent` | `mcp` | `hook`）
- `SkillSource` 是由 `repo + subpath` 标识的概念级技能来源模型
- 仓库收藏导入（`ImportStarSkills`、`ImportStarSubagents`、`ImportStarMCPServers`、`ImportStarHooks`）仅导入对应收藏库上下文，绝不直接推送到智能体
- 来源候选条目的已安装/已导入状态，应通过 `skillsource` 与 `skillcatalog`、`agentintegration` 的 published language 组合得出，通常由 read model 负责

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

### 说明

- `backup` 拥有备份执行语义，但不拥有恢复后各上下文的业务重建逻辑
- 跨上下文的 restore compensation 应通过 orchestration 处理

## 壳层与 Platform 操作

下面这些操作是壳层或 platform 关注点，不属于 bounded context 用例：

- `SetLaunchAtLogin`
- `PersistWindowState`
- `ShowMainWindow`
- `HideMainWindow`
- `CheckAppUpdate`
- `DownloadAppUpdate`
- `ApplyAppUpdate`
- `SetSkippedUpdateVersion`

它们应保留在 `cmd/skillflow/` 与 `platform/`，而不是被建模成单独的 bounded context。

## 共享 Orchestration

下面这些流程不应归属于单一 bounded context。

### `ImportSkillFromSourceOrchestrator`

典型顺序：

1. 从 `skillsource` 读取候选来源数据
2. 在 `skillcatalog` 中创建或对齐已安装 Skill（记录 `SourceSHA` 与 `ContentHash`）
3. 如有配置，通过 `backup` 触发自动备份

导入只进库，不再自动推送；安装到智能体是显式的按技能操作。

### `ImportLocalSkillOrchestrator`

典型顺序：

1. 校验本地来源目录
2. 在 `skillcatalog` 中创建已安装 Skill（记录内容指纹）
3. 如有配置，触发自动备份

### `UpdateInstalledSkillOrchestrator`（强制更新）

典型顺序：

1. 从 `skillsource` 解析缓存来源目录与最新 SHA
2. 本地修改保护：比对当前库目录哈希与存储的 `ContentHash`；不一致时先把被修改的目录备份到 `skill_update_backups/<name>-<时间戳>/`（每技能保留最近 3 份）
3. 在 `skillcatalog` 中原子覆盖库内副本（临时目录 + rename 交换，路径不变）
4. 置 `SourceSHA = latestSHA`，清空 `LatestSHA` 与 `lastUpdateError`
5. 通过 `agentintegration` 执行 `RefreshManagedInstalls`：有记录的拷贝安装重新拷贝；软链接安装只做健康检查，因为库内容会沿链接自动传播
6. 触发自动备份

更新是强制的：没有开关、没有确认。操作按 `skillID` 串行化。

### `AutoUpdateInstalledSkills` 流程

检测与应用是一步完成，作用范围是库内所有 GitHub 来源技能（无来源 SHA 的手动导入不参与）：

1. 按逻辑键分组，比对缓存来源 SHA 与 `SourceSHA`（可限定为本次刷新成功的仓库 URL）
2. 对每个落后的技能立即执行上述强制更新
3. 失败按技能隔离：error 日志 + `meta_local` 中的 `lastUpdateError` / `lastUpdateErrorAt`，不阻塞其他技能
4. 每个成功发布 `skills.updated`（payload `skillId`、`skillName`、`trigger`、`localEditsBackedUp`），每个失败发布 `skills.update_failed`（payload `skillId`、`skillName`、`reason`、`trigger`）

触发点：启动 `starred.refresh` 完成、`UpdateStarredRepo` / `UpdateAllStarredRepos` 成功、仅 daemon 角色的 24h 定时器（先刷新全部收藏仓库缓存，再强制应用）。

### 安装 / 卸载协调

- `InstallSkillToAgents`：从 `skillcatalog` 读取技能，对照安装记录拒绝"另一同名库内技能已安装"的智能体（返回结构化冲突），再按全局方式通过 `agentintegration` 安装；按智能体降级与拷贝兜底在 `InstallResult` 中报告
- `UninstallSkillFromAgents`：链接只删链接、不触碰库内容；托管拷贝目录删除；非托管内容绝不删除
- `DeleteSkillWithInstalls`：先清理托管链接与记录（`CleanupSkillInstalls`），再删除库内技能；拷贝副本保留在磁盘上但转为非托管
- `MoveSkillCategory` / `RenameSkillCategory`：库路径变化后立即修复托管软链接（`RepairSkillLinks`）；启动对账作为存储迁移等场景的兜底

### 拉取防护

`PullFromAgent` 把托管安装路径（有记录的安装与指向本库的链接）排除出拉取候选，杜绝 force 拉取先删库内副本、再从悬空链接导入。force 拉取的冲突删除与显式删库走同一联动（`CleanupSkillInstalls` + 删除）。

### `RestoreSystemOrchestrator`

典型顺序：

1. 通过 `backup` 恢复备份内容
2. 重建各上下文的本地设置、缓存和 projection
3. 为新恢复的收藏仓库执行 clone
4. 刷新派生 read model 并发布恢复后的事件

恢复的技能不会自动安装：安装记录仅本机保存、不随云备份迁移，因此恢复到新设备后显示"未安装"，由用户重新安装。

这些 orchestrator 属于 `core/orchestration`，对应的 Wails transport method 必须走这条路径。

## 壳层协调

下面这些流程属于协调逻辑，但更适合由壳层组合层负责，而不是落进 `core/orchestration/`。

### `SettingsSaveCoordinator`

`Settings` 是组合界面。当前实现里，它会先经过壳层协调与 `core/config`，再拆发到各自的归属组件：

- 技能库设置，例如 `defaultCategory` -> `skillcatalog`
- 源仓库缓存设置，例如 `repoCacheDir` -> `skillsource`，同时由壳层重建依赖 repo cache 的运行时适配器
- Agent 配置、技能安装方式（`skillInstallMode`，共享，仅对新安装生效）和递归扫描深度 -> `agentintegration`；安装记录本身是 `agent_installs_local.json` 中的运行时状态，不是设置项
- 备份 provider 选择、同步间隔与云配置拆分 -> `backup`
- 内置子代理源语言偏好（`subagentSourceLang`）-> `subagentcatalog`
- 开机自启、代理、日志级别、跳过更新版本、窗口状态与服务端 `web.accessTokenHash` 等壳层/Web 偏好 -> `cmd/skillflow` 与 `platform/`

Prompt（`prompts/`）、Memory（`memory/`）、Subagent（`subagents/`）与 MCP（`mcp/`）的持久化分别位于各自目录并由专属页面管理，不通过 `SaveConfig` 编辑。收藏仓库身份跟踪仍位于 `star_repos*.json`，而本地 repo cache 根目录则通过 Settings 编辑，保存后需要同步重建依赖 cache 的壳层服务。

### `StartupBootstrapSequence`

启动时序应保留在 `cmd/skillflow/app_startup.go`、`cmd/skillflow/main.go`、`cmd/skillflow/process_bootstrap_mode*.go` 这类壳层启动文件中：

- 加载设置（先执行启动升级 cutover，含一次性安装记录收编与 `ContentHash` 回填）
- 初始化壳层适配器
- 刷新或修复运行时状态（含安装记录对账）
- 调度后台来源刷新、强制技能更新和备份任务

## Read Model

下面这些视图应落在 `readmodel/`，而不是塞进某个 bounded context。

### `DashboardReadModel`

组合：

- `skillcatalog` 的已安装技能
- `skillsource` 的版本线索
- `agentintegration` 的托管安装记录（`installedAgents`，卡片展示的真相源）

### `MyAgentsReadModel`

组合：

- `agentintegration` 的 Agent 配置
- `agentintegration` 的 Agent 扫描结果
- `skillcatalog` 的已安装状态覆盖信息

### `StarRepoReadModel`

组合：

- `skillsource` 的 StarRepo 与 SkillSource
- `skillcatalog` 的已安装状态覆盖
- `agentintegration` 安装记录的已安装智能体覆盖（"已导入 / 已安装到 N 个智能体"徽章）

### `AgentMemoryPreview`（`core/readmodel/agentmemory`）与 `viewstate`（`core/readmodel/viewstate`）

- `core/readmodel/agentmemory` 组合 `agentintegration` 的智能体记忆/规则路径与磁盘内容读取，服务于 **智能体 → 记忆** 面板
- `core/readmodel/viewstate` 在 `cache/viewstate/` 下维护本地派生视图快照以加速页面进入

## Settings Facade

`Settings` 是“UI 组合一般走 `readmodel/`”这条规则的一个例外。

当前实现使用 `core/config` 作为 `GetConfig` / `SaveConfig` 的设置门面，统一合并：

- `skillcatalog` 的技能库设置
- `agentintegration` 的 Agent 配置与技能安装方式
- `backup` 的备份设置
- 壳层 / platform 设置（含经由 `core/platform/websettings` 读写的服务端 `web.accessTokenHash`）

Prompt、Memory、Subagent、MCP 与收藏仓库存储保持在该门面之外，除非另行声明专门的共享设置字段。

## Transport Adapter 映射

`cmd/skillflow/` 中对 Wails 暴露的 `App` 方法保持为薄 transport adapter，转调上下文应用服务、orchestration 服务或 read model。

例如：

- `ListSkills` -> `readmodel/skills`
- `ListAllStarSkills` / `ListRepoStarSkills` -> `readmodel/skills`
- `GetAgentMemoryPreview` -> `readmodel/agentmemory`
- `ImportLocal` / `PullFromAgent` / `InstallSkillToAgents` / `UninstallSkillFromAgents` / `DeleteSkills` / `MoveSkillCategory` / `RenameCategory` -> `core/orchestration`
- `ImportStarSkills` -> `orchestration/ImportSkillFromSourceOrchestrator`
- `GetConfig` / `SaveConfig` -> `core/config` 门面 + 壳层 `SettingsSaveCoordinator`
- `CreatePrompt` -> `promptcatalog/app`
- `SaveMainMemory` / `BatchPushMemories` -> `memorycatalog/app`
- `InstallSubagentsToAgents` / `SyncBuiltinSubagents` -> `subagentcatalog/app`
- `CreateMCPServer` / `PushMCPToAgent` -> `mcpcatalog/app`
- `SaveHook` / `PushHooksTarget` / `AdoptAgentHooks` / `DryRunHook` -> `hookcatalog/app`（远程主机走 `orchestration.RemoteHooksOps`）
- `CheckAppUpdateAndNotify` -> 壳层 / platform update service
- `GetWebAccessSettings` / `SetWebAccessToken` / `ListServerDirectory`（`app_web.go`）-> 仅服务端使用的 Web 桥接方法

## 设计约束

- 任何用例都不能直接依赖另一个上下文的基础设施实现
- command handler 应返回领域语义结果，再由 transport adapter 映射成传输 DTO
- 跨上下文写流程必须显式存在
- UI 文案如 `imported` 可以与内部语义 `installed` 不同，但这种映射不属于领域层

*最后更新：2026-12-31*
