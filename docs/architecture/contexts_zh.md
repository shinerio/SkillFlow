# 限界上下文与领域模型

## Context Map

| 上下文 | 类型 | 拥有的真相 |
|------|------|-----------|
| `skillcatalog` | 核心域 | 已安装技能 |
| `promptcatalog` | 核心域 | Prompt 库 |
| `memorycatalog` | 核心域 | 主记忆与模块记忆、各智能体自动同步配置，以及受管记忆与规则文件分发 |
| `subagentcatalog` | 核心域 | 子代理角色库，及其向各智能体 persona 目录的安装/卸载 |
| `mcpcatalog` | 核心域 | MCP 服务定义库、本地敏感密钥门禁，以及向各智能体全局配置文件的无损合并与反向纳管 |
| `hookcatalog` | 核心域 | 统一生命周期 Hook 库、基于 Vault 的密文变量与配套脚本、多智能体无损编译/收编/漂移检测，以及沙箱试运行 |
| `personacatalog` | 核心域 | 独立数字分身（Orca bots、OpenClaw workspace、Hermes profile 与自定义目录）、三方双向同步、冲突解决，以及借助 `core/platform/vault` 实现的敏感配置加密镜像 |
| `agentintegration` | 核心域 | Agent 定义、技能安装/卸载（软链接或拷贝）与拉取语义，以及本机安装记录 |
| `remotehost` | 核心域 | 远程 SSH/SFTP 主机拓扑、经 Vault 加密的 SSH 凭据、TOFU 公钥指纹校验、远端环境/智能体探测，以及远端 `managed_state.json` 单一状态真相源读写 |
| `skillsource` | 支撑域 | 被跟踪的仓库（`skill` / `subagent` / `mcp` / `hook`）、逻辑 SkillSource 与来源发现状态 |
| `backup` | 支撑域 | 备份与恢复规划 |

`Settings`、`Dashboard`、`My Agents` 等页面都不是 bounded context，它们只是组合后的读视图。

tray、窗口状态、开机自启、单实例、应用更新等壳层关注点应由 `cmd/skillflow/` 与 `platform/` 处理，而不是单独抽成一个 bounded context。

## `skillcatalog`

### 职责

- 拥有已安装技能库的真相
- 拥有实例身份与逻辑身份的映射
- 拥有分类、安装元数据和实例更新状态

### 聚合根

- `InstalledSkill`
- `SkillCategory`

### 关键值对象

- `SkillID`
- `SkillName`
- `LogicalSkillKey`
- `SkillSourceRef`
- `SkillStorageRef`
- `SkillVersionState`

### 领域规则

- 一个 `InstalledSkill` 永远表示一个已安装的技能实例
- `SkillID` 是实例身份，并保留在 `skillcatalog` 内部
- `LogicalSkillKey` 是跨上下文身份
- 名称和绝对路径都不能作为跨域主标识
- 对于 repo-backed skill，`LogicalSkillKey` 由 `SkillSourceRef` 派生，不应再作为独立持久化字段保存
- `ContentHash` 是库内副本的规范化内容指纹，在导入时记录、每次覆盖后刷新；它保存在共享 `meta/` 中，用于强制更新前的本地修改保护
- `LastUpdateError` / `LastUpdateErrorAt` 是最近一次强制更新失败的本机诊断信息，保存在 `meta_local/`，下次更新成功即清除
- `OverwriteFromDir` 采用原子交换（临时兄弟目录 + rename），库路径保持不变，指向它的托管软链接在更新后依然有效

### 对外发布语言

- `InstalledSkillSummary`
- `InstalledSkillVersionView`
- `SkillCategorySummary`

## `promptcatalog`

### 职责

- 拥有 Prompt 库的真相
- 拥有 Prompt 分类、内容和元数据
- 拥有 Prompt 导入导出行为

### 聚合根

- `Prompt`
- `PromptCategory`

### 关键值对象

- `PromptID`
- `PromptName`
- `PromptContent`
- `PromptStorageRef`
- `PromptLinkSet`
- `PromptMediaSet`

### 领域规则

- Prompt 是一等内容概念，不是 Skill 的子类型
- 分类是领域概念，不只是目录名
- 当前导入冲突语义是“名称已存在”的 name-based conflict

### 对外发布语言

- `PromptSummary`
- `PromptCategorySummary`

## `memorycatalog`

### 职责

- 拥有可同步的主记忆（`memory/main.md`）与按主题拆分的模块记忆（`memory/rules/<name>.md`）
- 拥有仅本机保存的记忆分发状态（`memory/memory_local.json`：按智能体的自动同步模式、模块启停状态与上次推送内容哈希）
- 支持以 **合并（Merge）**（无损 `<skillflow-managed>` / `<skillflow-module>` 区块）或 **覆盖（Takeover）** 模式向内置与自定义智能体推送，并向规则目录写入 `sf-*.md` 模块文件
- 同步时清理取消勾选或停用的 `sf-*.md` 托管文件，并支持在外部编辑器中打开记忆文件

### 聚合根

- `MainMemory`
- `ModuleMemory`

### 关键值对象

- `MemoryPushConfig`（`mode`：`merge` | `takeover`，`autoPush`）
- `MemoryPushState`（`lastPushedAt`、`lastPushedHash`）
- `PushStatus`（`synced` | `pendingPush` | `neverPushed`）

### 领域规则

- 模块名遵循小写 `a-z`、`0-9`、`-` 规则，落盘到智能体规则目录时映射为 `sf-<name>.md`
- 合并模式保留 `<skillflow-managed>` 与 `<skillflow-module>` 区块外的用户手写内容
- Antigravity 模块文件写入 `trigger: always_on` frontmatter 并自动发现，不在 `GEMINI.md` 中添加显式 `<skillflow-module>` 区块
- `memory/main.md` 与 `memory/rules/*.md` 参与云备份；`memory/memory_local.json` 仅本机保存

### 对外发布语言

- `MainMemoryView`
- `ModuleMemorySummary`
- `AgentMemoryPushStatus`

## `subagentcatalog`

### 职责

- 拥有子代理角色库（agent markdown 卡片）的真相
- 拥有子代理分类、frontmatter 元数据与来源信息
- 拥有 agent markdown 合集（如 agency-agents）的导入扫描行为
- 拥有内置 agent 合集仓库的 clone/fetch 与同步覆盖语义
- 拥有内置源语言选择（英文 `msitarzewski/agency-agents`、中文 `jnMetaCode/agency-agents-zh`），包括自动跟随界面语言解析、显式固定、切换时移除另一语言卡片
- 拥有向支持 Markdown 智能体文件的智能体（Claude Code、Antigravity、OpenCode、Copilot）persona 目录的安装/卸载行为

### 聚合根

- `Subagent`
- `SubagentCategory`

### 关键值对象

- `SubagentName`（slug，库内全局唯一）
- `AgentFileCandidate`
- `InstallTarget`
- `AgentFrontmatter`

### 领域规则

- 有效的 agent markdown 文件要求 YAML frontmatter 同时包含 `name` 和 `description`
- slug 取自导入文件基名，作为库内身份
- 安装/卸载只操作 `<agentsDir>/<slug>.md` 文件，绝不触碰 `agentintegration` 拥有的技能目录
- Codex、OpenClaw、Pi 与 DeepSeek Harness 的智能体格式需要从 Markdown 转换，或没有 Markdown persona 目录，不在安装目标范围内
- 子代理文件位于备份根目录之下，与 Prompt 一样是 backup-safe 的

### 对外发布语言

- `SubagentSummary`
- `SubagentInstallStatus`
- `InstallTargetSummary`

## `mcpcatalog`

### 职责

- 拥有 MCP 服务结构定义库（`mcp/servers.json`，参与云备份）与本机敏感密钥/托管状态（`mcp/mcp_local.json`，仅本机保存）的真相
- 拥有本地敏感密钥就绪门禁（未在本地配齐 `secretEnvKeys` / `secretHeaderKeys` 的条目严禁推送到任何智能体）
- 拥有多格式 JSON/JSON5 配置片段解析与敏感键启发式识别
- 拥有向全部具备官方 MCP 配置文件的内置智能体（Claude Code、Antigravity、Codex TOML、OpenCode、Copilot、OpenClaw JSON5、Pi）及自定义智能体（标准 `mcpServers` JSON）的无损子树合并、接管、卸载与从存量配置反向纳管能力；DeepSeek Harness 没有官方 MCP 配置文件（使用 Cordis YAML overlay），仅在手动配置路径后参与分发

### 聚合根

- `MCPServer`

### 关键值对象

- `TransportType`（`stdio` | `http` | `sse`）
- `ServerSecrets`
- `ResolvedMCPServer`
- `AgentPushConfig`
- `AgentPushState`
- `ObservedAgentServer`

### 领域规则

- 任何列入 `secretEnvKeys` 或 `secretHeaderKeys` 的键绝不落盘到可同步的 `mcp/servers.json` 明文字典中
- 任一所需敏感密钥在当前设备本地为空时，`IsReadyToPush == false`，手动推送拦截报错，自动同步安全跳过
- 合并模式只操作当前智能体 `managedServers` 已记录的受管键与本次推送键，100% 保留宿主文件中的非 MCP 字段与用户手配的未纳管 MCP；宿主文件语法损坏时拒绝覆盖

### 对外发布语言

- `ServerSummary`
- `ServerDetail`
- `TargetStatusView`
- `AgentMCPPreview`

## `hookcatalog`

### 职责

- 拥有可同步的统一 Hook 定义库（`hooks/index.json`、`hooks/<id>/hook.json`、`hooks/<id>/scripts/*`）以及经 Vault 加密的密文载荷（`hooks/<id>/secrets.sfenc`，相对路径 AAD）
- 拥有仅本机保存的每 Agent 分发状态（`hooks_local.json`：`autoPush`、`allowSecretPush`、`selectedHookIds`、按 Agent 隔离的 `managedSignatures`、推送哈希及兼容性/Vault 告警）
- 将规范生命周期事件与语义工具能力（`shell`、`file_write`、`file_read`、`mcp`）编译下发至 Claude Code、OpenCode（共享 TypeScript SDK 桥接插件）、Antigravity、Codex、Copilot、OpenClaw（JSON5 读/标准 JSON 写）与自定义 Agent
- 执行零侵入条目级无损合并（保留用户手写 Hook 与 Vault 锁定期间的既有托管 Hook）、闭环收编（Adopt）、漂移冲突检测与隔离沙箱 Dry-Run 试运行
- 扫描仓库目录中的 `hook.json` Bundle 与 `hooks.json` / `.claude/settings.json` Hook 集合

### 聚合根

- `Hook`

### 关键值对象

- `HookEvent`（`session_start` | `session_end` | `user_prompt_submit` | `pre_tool_use` | `post_tool_use` | `permission_request` | `stop` | `error`）
- `HookMatcher`（`Capabilities`、`Pattern`）
- `HookHandler`（`command` | `http` | `prompt`）
- `AgentHookOverride`
- `AgentCapability`（`verified` | `experimental` | `unsupported`）
- `ManagedSignature`
- `DriftConflict`
- `CompatibilityWarning`
- `DryRunRequest` / `DryRunResult`

### 领域规则

- 可同步的 `hook.json` 禁止持久化机器特定用户主目录绝对路径，配套脚本统一通过 `${HOOK_DIR}/scripts/...` 引用
- 密文环境变量与请求头键从明文 `hook.json` 剔除，经 `core/platform/vault` 加密存入 `secrets.sfenc`；Vault 锁定时既有托管密文 Hook 保持原样不卸载，并跳过本次更新且标记 `vault_locked`
- `app` 层仅依赖 `domain` 与 `app/port/{repository,gateway}`（`AdapterRegistry` 接口），不直接依赖具体 `infra` 适配器

### 对外发布语言

- `HookSummary`
- `HookDetail`
- `TargetStatusView`
- `AgentHooksPreview`
- `PushTargetResult`

## `agentintegration`

### 职责

- 拥有 Agent 配置
- 拥有内建 Agent 配置默认值
- 拥有本机安装记录（`agent_installs_local.json`）：对账后"已安装到智能体"状态的真相源
- 拥有技能安装/卸载语义（软链接或拷贝），包括按智能体链接兼容性降级与 Windows 拷贝兜底
- 拥有跨平台链接基础设施（创建 / 识别 / 解析 / 修复；支持 Windows junction）
- 拥有扫描与拉取语义，包括链接感知扫描与托管安装的拉取防护
- 拥有拉取冲突判定与安装覆盖警告
- 拥有 Agent 侧存在状态的语义（仅用于非托管同名内容提示与拉取候选）

### 聚合根

- `AgentProfile`
- `InstallRegistry`（持久化安装记录，`skillID -> agentName -> SkillInstall`）

### 关键值对象

- `InstallMode`（`symlink` | `copy`）
- `SkillInstall`（`mode`、`installedAt`）
- `AgentInstallState`（对账后的单智能体状态：`installed`、`mode`、`unmanagedExists`、`foreignLink`）
- `InstallResult`（`mode`、`downgraded`、`overwroteUnmanaged`）
- `LinkSupport` / `AgentLinkSupport`（按智能体的软链接兼容性）
- `AgentSkillCandidate`
- `AgentSkillEntry`
- `AgentPresenceIndex`

### 安装记录与链接基础设施

- 安装记录仅本机保存：文件名保持 `*local.json` 后缀，从而被云备份与 git 同步排除；只存 `agentName + mode + installedAt`，不存绝对路径
- 托管安装要么是 `PushDir/<skillName> -> 库内技能目录` 的软链接/junction，要么是有记录的拷贝；"已安装"由记录（对账后）判定，而不是文件系统存在性
- 运行时对账会清理失效记录（先确认推送目录根存在，防止未挂载磁盘误清记录）、修复指向过期的托管链接、收编指向本库的链接；运行期绝不收编真实目录
- 只有一次性的启动 cutover（`core/platform/upgrade`）会把存量推送副本收编为托管 `copy` 安装；记录文件的存在即一次性标记
- 链接识别必须覆盖 `ModeSymlink | ModeIrregular`，因为 Go 1.23+ 把 Windows junction 报告为 `ModeIrregular`；目标用 `os.Readlink` 解析
- Windows 创建优先 junction（无需特权），失败再试 `os.Symlink`，都失败降级拷贝；已核验不跟随链接的智能体一律按拷贝安装
- 按智能体的兼容矩阵见 `docs/agents/skill_install_link_compatibility.md`（claude-code/antigravity 实测跟随；opencode/codex/openclaw/pi/deepseek-harness 源码核验跟随；copilot 为 unknown，尝试链接并以拷贝兜底）
- 扫描对真实目录以及解析后指向目录的链接/junction 都递归（`link.EntryIsDirLike`）；复制先解析源根（`core/platform/fscopy`）

### 领域规则

- 该上下文不拥有 Skill 内容真相
- 安装记录是托管安装的真相；presence index 只用于提示非托管同名内容与构建拉取候选
- `seenInAgentScan` 与 `pushed` 是存在性状态，与托管安装是不同概念
- 卸载只删链接而不触碰库内容；拷贝目录仅在存在托管记录时删除；卸载绝不删除非托管的用户内容
- 删除库内技能时清理托管链接与记录；拷贝副本保留在磁盘上，但转为非托管
- 同一智能体下 `PushDir/<name>` 唯一：两个同名库内技能不能安装到同一智能体（orchestration 以结构化冲突拒绝）
- 冲突判定属于该上下文，不应散落到 UI 入口代码中

### 对外发布语言

- `AgentInstallState`
- `InstallResult`
- 安装记录（`InstallRecords`，供 read model 组合 `installedAgents`）
- `AgentPresenceIndex`
- `AgentSkillEntry` / `AgentSkillCandidate`

## `skillsource`

### 职责

- 拥有收藏仓库一级分组（内置 `skill`、`subagent`、`mcp`、`hook` 以及用户自定义分组）及其二级分组（`SubGroups`）
- 拥有收藏仓库（`StarRepo`），包含所属二级分组与 Markdown 笔记介绍
- 拥有从被跟踪技能仓库派生出的逻辑 SkillSource
- 拥有来源同步状态（针对需要本地克隆的内置分组）
- 拥有来源侧候选内容发现结果（技能、子代理、MCP 服务与 Hook）
- 为来源驱动的已安装技能提供版本线索

### 聚合根

- `StarRepoCatalog`（`Groups []StarRepoGroup` + `Repos []StarRepo`）
- `StarRepo`（携带 `Kind`：`skill` | `subagent` | `mcp` | `hook` | 自定义分组 ID、`SubGroup`、`Note`）

### 关键值对象

- `StarRepoKind`（`skill` | `subagent` | `mcp` | `hook` | 自定义分组 ID）
- `StarRepoGroup`（`ID`、`Name`、`Builtin`、`SubGroups`）
- `RepoSource`
- `SourceSubPath`
- `SourceSyncStatus`
- `SourceCacheRef`
- `SkillSource`（概念模型：由 `repo + subpath` 唯一标识的逻辑技能来源）
- `SourceSkillCandidate`

### 领域规则

- 该上下文不拥有收藏库内的已安装真相（技能、子代理或 MCP 服务）
- `StarRepo` 表示某个一级分组（`Kind`）下的收藏仓库，可携带二级分组与 Markdown 笔记；同一个仓库地址可在多个一级分组下独立收藏
- 内置分组（`skill`、`subagent`、`mcp`、`hook`）共享同一份 `repoCacheDir` 本地克隆缓存；自定义分组属于轻量书签与笔记，不执行本地克隆
- `SkillSource` 表示一个由 `repo + subpath` 唯一标识的逻辑技能来源
- 一个内置分组的 `StarRepo` 可以暴露多个发现条目
- 一个已安装逻辑 Skill 应只对应一个 `SkillSource`
- 它拥有“某个 Star Repo 是否被跟踪”以及“该来源发现了哪些候选条目”的真相
- 是否已安装，应通过与 `skillcatalog` 和 `agentintegration` 的 published language 组合得出

### 领域解释

`StarRepo` 是仓库级领域模型，`SkillSource` 是其下的技能级来源模型。两者不应混为一个概念。

### 对外发布语言

- `StarRepoSummary`
- `SkillSourceSummary`
- `SourceSkillCandidateView`
- `SourceVersionHint`

## `backup`

### 职责

- 拥有备份配置
- 拥有备份范围与恢复规划
- 拥有备份快照对比逻辑

### 聚合根

- `BackupProfile`
- `GitBackupProfile`

### 关键值对象

- `BackupTarget`
- `BackupScope`
- `BackupSnapshot`
- `BackupChangeSet`
- `RestorePlan`
- `RestoreConflict`

### 领域规则

- 该上下文不拥有 Skill 或 Prompt 的业务真相
- 它拥有的是如何捕获、恢复和校验这些真相

## 共享内核

只有高度稳定的概念才允许进入 `shared/`：

- `LogicalSkillKey`（`core/shared/logicalkey`）

事件契约位于 `core/platform/eventbus/`，领域错误保留在各上下文的 `domain/` 包中，`SkillID`、`PromptID` 这类上下文内部实例 ID 保留在所属上下文中。

## 统一的 Skill 身份与状态模型

这套规则是强约束。

### 身份层次

- 实例身份：`SkillID`
- 逻辑身份：`LogicalSkillKey`

### 逻辑键生成规则

- 对于 repo-backed skill：
  - `LogicalSkillKey` 由 `SkillSourceRef` 派生
  - 标准形式：`git:<repo-source>#<subpath>`
  - 当已经存在 `SkillSourceRef` 时，不应再把它作为独立字段重复持久化
- 对于手动导入或非仓库来源的 skill：
  - `LogicalSkillKey` 应在导入时生成一个稳定的内容型标识
  - 推荐形式：`content:<hash>`
  - 这个 hash 应基于导入时的规范化 skill 内容快照计算，而不是基于绝对路径或本地专属元数据
  - 由于这类 skill 没有 `SkillSourceRef` 可供后续派生，因此生成后需要持久化保存

### 状态语义

- `installed`：该逻辑键至少存在一个已安装技能实例
- `imported`：外部来源流程中对 `installed` 的文案别名
- 已安装到智能体（托管安装）：存在 `skillID x agentName` 的安装记录（方式 `symlink` 或 `copy`）且对账确认有效；这是"我的技能"卡片与收藏仓库"已安装到 N 个智能体"展示的真相源，在 read model 中以 `installedAgents` 暴露
- `pushed`：基于存在性的覆盖状态，表示该逻辑技能在某个 Agent 的配置推送目录中被观察到（presence index）；保留用于"我的智能体"与遗留覆盖展示，不再是安装状态的真相源
- `seenInAgentScan`：该逻辑技能在扫描目录中被发现，这不代表一定由 SkillFlow 安装或推送
- `updatable`：遗留中间态；强制更新在检测到更新时立即应用，`LatestSHA` 在更新后清空且不再有任何检查命令写入它，因此该状态实际已失效

### 托管安装与存在性的区分

"已安装到智能体"由对账后的安装记录判定，绝不能只凭目录存在性。存在性（presence index / 扫描）仅用于安装对话框中的非托管同名内容警告，以及构建拉取候选。托管安装路径会被排除出拉取候选，杜绝 force 拉取先删库内副本、再从悬空链接导入的路径。

### 跨上下文规则

前端页面和跨域读模型都不能只根据名称或绝对路径判断是不是同一个 Skill。逻辑身份必须由后端统一解析。

### 已安装映射约束

对于仓库来源的 Skill，一个由 `repo + subpath` 标识的逻辑来源，在技能库中只应对应一个已安装 Skill。重复导入同一个逻辑来源时，应视为“已安装冲突”或“更新已有实例”，而不是创建第二个已安装实例。

对于手动导入的 Skill，逻辑键来自导入时的内容快照。如果该逻辑键在技能库中已经存在，则应视为“已安装冲突”或显式对齐流程，而不是继续创建第二个拥有同一逻辑身份的已安装 Skill。

## 跨上下文协作

### 写协调

跨上下文写操作必须通过显式的 orchestration，而不是直接共享聚合。

例如：

- 来源导入 -> 创建已安装技能（记录内容指纹）-> 可选自动备份；不再自动推送
- 强制更新技能 -> 本地修改备份 -> 原子覆盖库内副本 -> 刷新托管拷贝 / 软链接健康检查 -> 自动备份
- 安装 / 卸载技能 -> 对照安装记录做同名校验 -> 更新智能体文件系统与安装记录
- 删除库内技能 -> 清理托管链接与记录 -> 删除库内副本
- 移动技能分类 / 重命名分类 -> 库路径变化 -> 修复托管软链接
- 恢复备份 -> 各上下文执行重建步骤；恢复的技能不会自动安装，因为安装记录仅本机保存

orchestration 按 `skillID` 串行化操作，保证强制更新（含 24h 定时器）不会与同一技能上的用户安装/卸载操作竞争。

### 读组合

跨上下文 UI 视图应通过 read model 组合多个上下文的 published language。

例如：

- Dashboard
- My Agents
- Settings
- 带安装状态与已安装智能体（安装记录）覆盖的来源候选技能列表

*最后更新：2026-12-31*
