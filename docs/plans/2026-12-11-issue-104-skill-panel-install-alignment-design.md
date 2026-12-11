# Issue #104 重构方案：我的技能面板安装/更新逻辑对齐我的子代理

- 日期：2026-12-11（v2，已吸收方案评审核对结论与 owner 决策）
- 分支：`shinerio/issue-104`
- 状态：实施基本完成（P0–P4 完成，P5 文档收尾中；待 Windows 运行时实测与三平台手工闭环）
- 关联 issue：https://github.com/shinerio/SkillFlow/issues/104

### 实施进度（2026-12-12）

- P0：兼容矩阵落盘 `docs/agents/skill_install_link_compatibility.md`。claude-code 与 antigravity macOS 实测跟随；opencode/codex/openclaw 源码核验跟随；copilot 间接证据倾向跟随（unknown，尝试链接+降级兜底）。Windows junction 代码完成并经 GOOS=windows 编译/vet 验证，运行时实测待 Windows 环境。
- P1–P3：安装记录/链接基础设施/对账/cutover/强制更新管线/自动同步拆除/App 方法面/事件 payload/24h ticker/备份排除/ContentHash 与 lastUpdateError 持久化全部完成；`go test`（桌面+server）与 `go vet -tags server` 全绿；Wails 绑定已重新生成。
- P4：前端完成——SkillDetailDialog/SkillInstallDialog 新组件、skillInstall/skillUpdateNotice/skillDetail 逻辑库、Dashboard 净删 293 行、StarredRepos 直推全删、Settings 安装方式开关、SyncPush/SyncPull/dashboardManualPushState 死代码删除、i18n 双语同步；132 个前端单测 + tsc + vite build 全绿。补齐 readmodel SourceURL/SourceSubPath 字段并重生成绑定。
- 端到端冒烟（server 构建，真实进程 + /invoke 网关）：导入 → 软链接安装（磁盘验证链接指向库目录）→ 状态/卡片 installedAgents → 卸载（链接删除、库内容完好）全链路通过。
- 实现与设计的偏差：`skills.update_failed` 事件承载失败提示（设计中的状态条去重由前端实现）；`agentintegration.PushSkills/CheckMissingPushDirs` 服务方法暂保留（无生产调用方，端口能力），App 面已删除；同名冲突字段位于 orchestration 的 SkillInstallStatusEntry 层而非 domain AgentInstallState；并发互斥实现为按 skillID 阻塞串行（而非 ticker 跳过），语义等价更安全；删除确认对话框已补齐（readmodel 增加 installedModes 字段支撑链接/拷贝计数）。
- 待办（环境依赖）：Windows junction 运行时实测（代码已编译/vet 验证 + windows 标签单测就绪）；copilot CLI 探针实测；三平台手工闭环（安装→上游更新→自动传播→本地修改备份→卸载→删库→force 拉取防护）。

---

## 1. 背景与目标

Issue #104 要求把"我的技能"面板的安装/更新逻辑重构为与"我的子代理"一致：

1. 删除手动推送按钮，改为点击单个 skill 后选择安装/取消安装的智能体
2. skill 安装到智能体后，显示方式与我的子代理保持一致
3. 删除更新和自动更新按钮，检测到 skill 更新时直接强制触发本地 skill 更新
4. 已安装到智能体的 skill 检测到更新时，直接触发对应智能体的对应 skill 更新
5. 安装方式支持软链接和拷贝两种，默认软链接
6. 删除自动同步功能

用户补充需求（2026-12-11）：

7. 删除仓库收藏页"直接推送到智能体"功能，仅保留"导入到我的技能"

### 1.1 已确认的产品决策（owner 拍板）

| 决策点 | 结论 |
|--------|------|
| 软链接/拷贝在哪里选择 | **全局设置项**（设置页统一开关，默认软链接） |
| 安装方式控制粒度 | **严格全局**：对话框每行只显示方式徽章（只读），不可单独切换；存量拷贝转链接 = 取消勾选后重新勾选（按当前全局方式重装） |
| 更新检测触发时机 | **现有触发点（启动 + 收藏仓库刷新）+ 定时轮询（固定 24h）** |
| 存量已推送副本迁移 | **保留为拷贝模式**，一次性收编为托管拷贝安装，行为不变 |
| 点击技能卡片 | **先打开详情对话框**（与子代理一致：元信息 + SKILL.md 预览 + "管理安装"入口） |
| 强制更新遇到本地修改 | **检测内容指纹 → 先备份旧内容到本地备份目录 → 强制覆盖 → 状态条通知**（保持"强制"语义且不丢数据） |

### 1.2 本方案采用的默认设计（评审已接受）

| 事项 | 默认设计 |
|------|----------|
| 定时轮询间隔 | 固定 24 小时，不新增配置项；应用关闭时不运行，启动刷新覆盖主要场景 |
| 安装时目标目录已有**非托管**同名内容 | 对话框内联警告"该目录内现有内容将被替换（拷贝模式下无备份）"，随一次确认生效，不走逐对 ConflictDialog |
| `skillInstallMode` 持久化位置 | `config.json`（共享，随云备份同步）；纯偏好、无机器路径，Windows 设备有降级兜底 |
| 删除库内技能时的智能体副本 | 软链接安装一律清理（避免悬空链接）；拷贝安装保留；确认对话框**按智能体列明"X 个移除链接 / Y 个保留副本"** |
| 云备份自动同步定时器 | **保留不动**（issue 的"自动同步"指 `autoPushAgents` 链路，与云备份 ticker 无关） |
| 同名技能跨分类冲突 | **禁止两个同名技能安装到同一智能体**：对话框内联警告 + 后端校验拒绝（不采用分类前缀改名，避免破坏 `PushDir/<name>` 约定） |

### 1.3 范围外

- 子代理面板自身不改造（其安装仍为单文件拷贝）
- 我的智能体（ToolSkills）页的拉取/启用停用/分组管理交互不变（但扫描与徽章数据源按本方案修正）
- 应用自更新（`app.check_update`）不变
- 仓库收藏"导入并安装到…"一步式快捷入口：评审建议的可选优化，本期不做，记录为后续候选
- 调研发现的 `SubagentSourceLang` Save/Load 不持久化缺陷：独立 bug，另行处理

---

## 2. 现状关键事实（已对照代码与 Go 1.27.4 源码核验）

页面归属：**我的技能 = `pages/Dashboard.tsx`（路由 `/`）**；我的智能体 = `pages/ToolSkills.tsx`（`/tools`）；我的子代理 = `pages/Subagents.tsx`（`/subagents`）。

### 2.1 子代理侧（对齐目标）

- 卡片点击 → 详情对话框（markdown 全文）→ 底部"管理安装"
- 管理安装对话框：目标智能体 Checkbox 列表，保存时差量 Install/Uninstall，一次确认双向生效
- 卡片：分类徽章 + 已安装智能体 ToolIcon 行（≤4）+ 绿色状态点 / "未安装"；hover 齿轮 + 删除
- 安装 = `MkdirAll` + 覆盖写（`subagentcatalog/app/service.go:126`）；状态 = 运行时 `os.Stat`，无持久化记录；无软链接、无冲突概念

### 2.2 技能侧（被重构对象）

- 工具栏：更新（`CheckUpdates`）、手动推送（内联模式）、批量删除、导入、自动更新 Switch（`autoUpdateSkills`）；第二横带"自动同步"芯片（`autoPushAgents`），两键均在 config_local.json
- 推送 = 纯目录拷贝（`filesystem_adapter.go:41-52` → `copyDir`）；冲突按目标目录存在性，走 ConflictDialog
- 强制更新雏形：`orchestration/update_restore.go:28` `UpdateInstalledSkill` = `OverwriteFromDir` → 写 SHA → `RefreshPushedCopies`（对**任意**同名副本强制覆盖，`agentintegration/app/service.go:237-264`）→ autoPush → autoBackup
- 更新检测：`CheckUpdates`（app.go:1164）只读本地缓存 clone 的 subpath SHA，不做网络 fetch；远端刷新由 `UpdateStarredRepo/UpdateAllStarredRepos` 完成；自动应用受 `autoUpdateSkills` 门控（`autoUpdateInstalledSkillsForRepos`，app.go:1255）
- 安装状态（`pushedAgents`）= 运行时扫 PushDir 建 presence index，无持久化记录
- 仓库直推：`PushStarSkillsToAgents/Force`（app.go:772/793）构造临时 InstalledSkill 直接拷贝，绕过库/orchestration，无 meta/SHA/事件
- `skills.updated` 目前是**裸事件无 payload**（app.go:1251）；`update.available` 仅 `CheckUpdates` 发布

### 2.3 关键技术事实（核验修正版）

1. **软链接扫描陷阱**：`PullWithMaxDepth` 用 `entry.IsDir()` 递归（`filesystem_adapter.go:86,96`），对指向目录的链接返回 false → presence index 与智能体扫描都会跳过链接安装的技能目录。**必改**。
2. **Windows junction 的 Go 表示（v1 方案此处有误，已修正）**：Go 1.23+ 默认（`GODEBUG=winsymlink=1`）下，`os/types_windows.go` 的 `mode()` 只对 `IO_REPARSE_TAG_SYMLINK` 设 `ModeSymlink`；**junction（mount point）落入 `default` 分支 → `ModeIrregular`**，且 surrogate reparse point 不带 `ModeDir`（`IsDir()==false`）。仅 `winsymlink=0` 的旧逻辑才把 junction 当 symlink。因此识别与扫描必须同时覆盖 `ModeSymlink|ModeIrregular`，用 `os.Readlink`（Go 支持 junction）解析目标。
3. **`copyDir` 不能以链接为源**：基于 `filepath.Walk`（根用 Lstat、不跟随），源为链接时根 `IsDir()==false` → 走 `copyFile(目录)` 失败。所有"以候选路径为源复制"的链路（拉取导入、保留的 `PushSkills`、刷新）必须先 `os.Stat`/`EvalSymlinks` 解析源根。
4. **库内允许跨分类同名技能**：`Import` 只在 `root/<category>/<name>` 查重（`filesystem_storage.go:59-64`），`InstalledIndex.byName` 为复数分组 → 安装目标 `PushDir/<name>` 存在同名冲突可能，需规则（§1.2）。
5. **强制拉取会删库内技能**：`PullFromAgent(Force)` 先 `deleteConflictingInstalledSkills`（`skill_sync.go:228,256`，直接 `skillCatalog.Delete` → RemoveAll 库路径）再从 `candidate.Path` 导入。扫描适配后托管链接会进入候选 → force 拉取将先删库、再从悬空链接导入失败，且绕过删除联动。**必须排除托管安装候选**（§5.3）。
6. **库路径变更入口有两个**：storage 层 `MoveCategory`（单技能，App 面 `MoveSkillCategory`）与 `RenameCategory`（整类目录改名，**所有**技能路径同变，storage:171）。两者都需链接修复联动。
7. **备份过滤**：`backup/infra/snapshot/path_filter.go` 按 `*local.json` 后缀与排除目录列表过滤 → 新安装记录文件命名必须保持 `*local.json` 后缀；新备份目录需加入排除列表。
8. **死代码**：`SyncPush.tsx`/`SyncPull.tsx` 无引用（路由纯重定向）；`core/platform/update/checker.go`（GitHub API）无调用方。
9. **升级迁移模式**：`core/platform/upgrade/upgrade.go` 已有 `migrateJSONFile`/原子写模式，启动加载业务数据前执行。
10. Web 桥接：业务方法走 `/invoke` + `daemonAppMethodAllowlist`；shell 能力走 `lib/shell.ts`；方法增删必须同步允许列表 + `make generate`。

---

## 3. 目标交互模型（UX 规格）

### 3.1 我的技能面板

**工具栏**：保留 搜索/排序/批量删除/导入；**删除** 更新按钮、手动推送（含内联模式全套）、自动更新 Switch、"自动同步/手动推送目标智能体"芯片横带。

**卡片**（对齐子代理）：

- 点击 → **技能详情对话框**：名称、分类、来源（github/manual + 仓库 URL + subpath）、**导入时间**（`InstalledAt`，区别于安装到智能体的时间）、SKILL.md 预览（`ReadSkillFileContent`）、上次自动更新失败信息（如有，见 §3.3）、底部"管理安装"
- 卡片底部：来源/分类徽章 + **已安装智能体 ToolIcon 行（≤4，+N）** + 绿色状态点 / "未安装"
- **"已安装"的真相源 = 安装记录（对账后）**，不再用 presence index 判定；presence 仅用于识别"存在同名非托管内容"的提示态与拉取候选
- hover：管理安装（齿轮）+ 删除；右键保留移动分类/删除，**删除更新项**；删除"可更新"徽章与单卡更新按钮
- 保留：拖拽改分类、hover tooltip、批量删除

**管理安装对话框**（仿 Subagents）：

- 列出已启用且配置 PushDir 的智能体（内置 6 + 自定义）：ToolIcon + Checkbox + 目录路径 + **方式徽章（链接/拷贝，只读）**
- 勾选预填 = 安装记录状态；非托管同名内容（含指向外部的链接）行显示琥珀色警告"该目录内现有内容将被替换"
- 同名冲突：另一分类的同名技能已安装到该智能体时，该行禁用并内联说明
- **方式切换语义（严格全局）**：对话框不提供方式开关；顶部提示当前全局方式（来自设置）。存量拷贝转链接 = 取消勾选保存（卸载）→ 重新勾选保存（按全局方式重装）。Windows 降级产生的混合态如实逐行展示
- 保存 = 一次确认差量执行：新勾选 → 安装；取消勾选 → **卸载**（链接只删链接；拷贝删除整个目录，确认文案明确"目录内所有内容将被删除，含你追加的文件"）
- PushDir 不存在直接 `MkdirAll`（与子代理一致），删除 mkdir 确认流程

### 3.2 仓库收藏页

- 选择模式只保留"导入到我的技能"；删除直推按钮、推送/冲突/mkdir 三个对话框
- 卡片徽章改为 **"已导入 / 已安装到 N 个智能体"**（数据取安装记录）；不再对系统不再维护的非托管副本显示"已推送"

### 3.3 更新流转（全自动，无按钮）

**范围明确**：强制更新作用于**库内所有 GitHub 来源技能**（无论是否安装到智能体）；智能体侧只刷新**有安装记录的托管副本**（issue 第 3 条 = 库内全量，第 4 条 = 已安装副本）。手动导入技能（无 SourceSHA）不参与。

```text
触发点：启动 starred.refresh 完成 / 收藏仓库刷新（单个·全部）/ 24h 定时轮询
         |
         v
（轮询时）刷新仓库缓存 clone → 按 logicalKey 比较缓存 subpath SHA 与 SourceSHA
         |
         +--> 无更新 → 无动作
         +--> 有更新 → 立即强制更新（无开关、无确认）：
                1. 内容指纹比对：当前库目录哈希 ≠ 存储的 ContentHash？
                   → 有本地修改：先备份旧内容到 skill_update_backups/（每技能保留最近 3 份）
                2. 原子覆盖库内副本（临时目录写入 + rename 交换，路径不变）
                3. SourceSHA = latestSHA，更新 ContentHash，清除更新标记
                4. 软链接安装：内容自动生效（校验链接健康，必要时修复）
                   拷贝安装：按安装记录强制刷新托管副本
                5. 发 skills.updated（带 payload）→ 前端去抖聚合 + 状态条
                6. 触发自动备份（保留）
```

- **失败可见性**：失败记 error 日志 + 状态条提示；**同一技能同一原因只提示一次**（状态变化前不重复）；失败原因与时间写入 `meta_local`（`lastUpdateError`），详情对话框可见；成功即清除。不在卡片上沉淀失败徽章（保持子代理式简洁）
- **本地修改通知**：发生备份时状态条明确"已备份本地修改后更新 <name>"，备份目录路径可在详情对话框查看
- `update.available` 事件与"可更新"中间态在我的技能面板不再使用；**我的智能体页的 `updatable` 药丸一并移除**（`CheckUpdates` 删除后 `LatestSHA` 无人写入，该药丸恒假，属死状态）
- **并发互斥**：同一技能的自动更新与用户安装/卸载/拷贝刷新串行化（orchestration 按 skillID 加锁；ticker 遇到正在被操作的技能跳过本轮）

### 3.4 设置页

- 通用标签页新增"技能安装方式"：软链接（默认）/ 拷贝
- 文案明确：**"仅对新安装生效；已有安装保持原方式。取消勾选后重新勾选可按当前方式重装。"** Windows 下若系统不允许创建链接会自动降级为拷贝并提示

---

## 4. 总体架构设计

四个核心改动块 + 一个前置验证：

0. **智能体链接兼容矩阵（P0 前置）**：实测 6 个内置智能体对"技能目录为软链接/junction"的识别行为，产出矩阵文档；对确认不跟随的智能体，`InstallSkillToAgents` 内**按 agent 自动降级为拷贝**（domain 维护 per-agent 链接支持标记），不把排查成本留给用户。"默认软链接"以矩阵为发布前提
1. **安装记录**：技能×智能体安装方式与托管关系的 local-only 持久化 + 运行时对账；**安装状态真相源**
2. **软链接基础设施**：跨平台创建/识别/修复/卸载 + 扫描与复制链路适配
3. **强制更新管线**：复用 `UpdateInstalledSkill`，去门控去 autoPush，刷新范围 = 托管拷贝记录，新增本地修改保护与定时触发
4. **自动同步/直推拆除**：配置、代码、前端、cutover

### 4.1 安装记录（agentintegration 所有）

**为什么持久化**：拷贝副本"托管 vs 用户自有"无法从文件系统可靠区分，而强制更新只允许覆盖托管副本；存量迁移、卸载、按记录刷新都需要稳定锚点。软链接虽可推导，统一入记录保持单一真相源。

**存储**：`dataDir/agent_installs_local.json`：

```json
{
  "cutoverDone": true,
  "installs": {
    "<skillID>": {
      "<agentName>": { "mode": "symlink", "installedAt": "2026-12-11T10:00:00Z" }
    }
  }
}
```

- **local-only**：文件名必须保持 `*local.json` 后缀（命中现有备份过滤，§2.3-7），排除云备份与 git 同步；只存 agentName + mode，无绝对路径
- 云恢复到新设备不带安装记录 → 显示未安装，用户重新安装（正确语义）
- `cutoverDone` 兼作一次性收编标记（§8）

**运行时对账**（读取状态时 + 启动时）：

| 情形 | 处理 |
|------|------|
| 有记录，目标不存在 | **先确认 PushDir 根目录存在**（外接盘/网络目录未挂载时不清记录），再删记录 |
| 有记录 mode=symlink，链接指向 ≠ 当前库路径 | 重建链接（分类移动/重命名/存储迁移修复） |
| 无记录，目标是指向**本库该技能**的链接 | 收编为托管 symlink 安装 |
| 无记录，目标是同名真实目录 | **非托管**（仅 §8 一次性 cutover 收编，此后永不自动收编） |
| 无记录，目标是指向**外部**的链接 | 非托管，对话框警告 |
| 记录的技能/智能体已不存在 | 清理记录 |

**同名规则**：同一智能体下 `PushDir/<name>` 唯一；安装时后端校验库内其他同名技能是否已装该智能体，冲突拒绝并返回结构化原因，对话框内联展示。

### 4.2 软链接基础设施（agentintegration）

- 形态：`PushDir/<skillName>` → `dataDir/skills/<category>/<name>`（绝对目标；路径稳定性由对账保证）
- 创建：macOS/Linux `os.Symlink`；Windows 优先 junction（`x/sys/windows` `DeviceIoControl` + `FSCTL_SET_REPARSE_POINT`，无特权）→ 失败试 `os.Symlink`（开发者模式）→ 都失败**降级拷贝** + 结果提示 + 记录 mode=copy；矩阵确认不跟随链接的智能体直接按拷贝安装
- **识别（修正版）**：`os.Lstat` 后匹配 `ModeSymlink|ModeIrregular`（Windows junction 为 `ModeIrregular`，§2.3-2），用 `os.Readlink` 解析目标比对库路径；不能只判 `ModeSymlink`
- **扫描适配（必改）**：所有 `DirEntry.IsDir()` 递归点改为——目录 entry 直接递归；`Type()&(ModeSymlink|ModeIrregular)!=0` 的 entry 用 `os.Stat` 解析，是目录则递归（深度上限天然防 junction 环）。影响 presence index、智能体扫描、拉取候选
- **复制适配（必改）**：`copyDir` 及一切以候选路径为源的复制，先 `os.Stat`/`EvalSymlinks` 解析源根再 Walk（§2.3-3）
- 卸载：链接/junction `os.Remove`（只删链接）；拷贝 `RemoveAll`
- 刷新：symlink 安装只校验链接健康（内容自动传播）；copy 安装解析源根后 RemoveAll + copyDir
- 库侧联动：
  - `MoveSkillCategory`（单技能）与 **`RenameCategory`（整类）** → orchestration 即时重建受影响技能的全部托管链接，不留到下次启动
  - `DeleteSkill/DeleteSkills` → 清理托管链接与记录；拷贝保留（确认对话框按智能体列明）
  - 库覆盖更新 = 临时目录 + rename 交换（§4.3），路径不变链接有效
  - 启动对账兜底修复存储目录迁移

### 4.3 强制更新管线（orchestration + cmd）

- `UpdateInstalledSkill` 改造：
  - 删 `AutoPushAgentNames` 与 autoPush 步骤
  - **本地修改保护**：`InstalledSkill` 新增 `ContentHash`（导入/更新时用 `logicalkey.ContentFromDir` 计算并持久化到共享 meta）；覆盖前比对当前目录哈希，不一致 → 备份旧目录到 `dataDir/skill_update_backups/<name>-<时间戳>/`（每技能保留最近 3 份，自动清理），再继续强制覆盖
  - **原子覆盖**：`OverwriteFromDir` 改为临时兄弟目录写入 + rename 交换，消除 RemoveAll+copyDir 的半残窗口（软链接模式下智能体直接暴露于该窗口）
  - `RefreshPushedCopies` → `RefreshManagedInstalls`：**只按记录刷新 mode=copy 托管副本**；symlink 记录做健康校验
  - 保留 `triggerAutoBackup`
- 新编排 `AutoUpdateInstalledSkills(ctx, repoURLs)`：内化 CheckUpdates 的 logicalKey 分组 + 缓存 SHA 比较，对有更新的技能直接执行 `UpdateInstalledSkill`；按 skillID 互斥（§3.3）
- 触发点：启动 `starred.refresh` 完成后（去门控）；`UpdateStarredRepo/UpdateAllStarredRepos` 成功后；**24h 定时器**（daemon runtime 仿 `StartAutoSyncTimer`，仅 daemon 角色）：`RefreshAllStarRepos` → `AutoUpdateInstalledSkills`
- 事件：`skills.updated` **增加 payload** `{skillId, skillName, trigger, localEditsBackedUp}`；前端去抖聚合为"已自动更新 N 个技能"，避免 N 事件 N 次 reload
- 失败处理：error 日志（`skill.auto_update failed`，含 skillID/repo/触发源/原因）+ 状态条去重提示 + `meta_local.lastUpdateError`；不阻塞其他技能
- `skill_update_backups/` 加入备份排除目录列表（`path_filter.go`）

### 4.4 自动同步拆除清单

| 对象 | 处置 |
|------|------|
| `autoPushAgents` / `autoUpdateSkills`（config_local + AppConfig 字段） | 删除 + cutover 清键 |
| orchestration `autoPushSkills` / `autoPushAgentTargets` | 删除 |
| `ImportLocalSkill` / `ImportRepoSourceSkills` / `PullFromAgent` / `CompensateRestore` 的 autoPush 副作用 | 删除（导入/拉取/恢复只进库；恢复保留新仓库 clone） |
| `app_settings.go` `syncExistingSkillsForNewAutoPushAgents` | 删除 |
| cmd `autoPushImportedSkillsToAgents` / `autoPushSkillsToConfiguredAgents` / `autoUpdateInstalledSkillsForRepos` | 删除/替换 |
| `NormalizeAutoPushAgentNames` | 删除 |
| `skillStatusVisibility` 中 `mySkills` 与 **`myAgents`** 的 `updatable` 默认项 | 一并移除（后者恒假死状态） |
| 云备份 ticker（`cloud.syncIntervalMinutes`） | **保留** |

---

## 5. 后端改造明细

### 5.1 core/agentintegration

- domain：`SkillInstall{AgentName, Mode, InstalledAt}`、`InstallMode(symlink|copy)`、`AgentInstallState{agentName, mode, managed, unmanagedExists, foreignLink, nameConflict}`、per-agent 链接支持标记（来自 P0 矩阵）
- app 新增：`InstallSkillToAgents`（MkdirAll → 按全局 mode/agent 降级创建；同名校验；非托管覆盖；Windows 降级提示）、`UninstallSkillFromAgents`、`SkillInstallStatus`（记录+对账）、`RefreshManagedInstalls`、`RepairSkillLinks`、`CleanupSkillInstalls`
- infra：`install_repository`（`agent_installs_local.json` 原子读写 + cutoverDone 标记）；跨平台 `link.go`（windows build tag junction 实现 + 通用实现；识别覆盖 ModeIrregular）
- `filesystem_adapter.go`：扫描软链接/junction 适配；`copyDir` 源根解析；`Push/copyDir` 保留供拷贝模式
- `PushSkills` 保留供拉取内部使用；对外推送入口删除后评估内聚简化

### 5.2 core/skillcatalog

- `InstalledSkill` 新增 `ContentHash`（共享 meta snapshot 字段；cutover 为存量回填）
- `OverwriteFromDir` 改原子交换（临时目录 + rename）
- 删除/移动/重命名分类经 orchestration 联动 agentintegration

### 5.3 core/orchestration

- `UpdateInstalledSkill` / `AutoUpdateInstalledSkills`：按 §4.3
- 导入/拉取/恢复去 autoPush
- **拉取候选过滤**：指向本库的托管安装（记录存在或链接解析命中库路径）**不作为拉取候选**，杜绝 force 拉取删库再从悬空链接导入（§2.3-5）；其余 force 冲突删除统一走与 `DeleteSkill` 相同的联动（清记录/链接）
- 新协调：`InstallSkillToAgents` / `UninstallSkillFromAgents` / 删除联动 / `MoveSkillCategory` 与 `RenameCategory` 链接修复
- 按 skillID 的操作互斥锁

### 5.4 core/config + core/platform/upgrade

- `AppConfig`：删两旧字段；新增 `SkillInstallMode`（`skillInstallMode`，默认 symlink，归一化非法值，入 shared config.json）
- cutover（加载业务数据前，幂等）：
  1. config_local 删 `autoUpdateSkills`/`autoPushAgents` 键
  2. **一次性收编**：仅当 `agent_installs_local.json` 不存在（或 `cutoverDone!=true`）时执行——遍历 meta × 已配置 PushDir，真实目录同名副本登记 mode=copy；完成后置 `cutoverDone=true`。**此后对账永不收编真实目录**，杜绝"卸载后手动放回→再收编→被强制更新覆盖"的数据丢失路径
  3. 为存量技能回填 `ContentHash`
  4. `skillInstallMode` 缺省由 merge 补默认
- cutover 后业务代码只读新格式，无兼容分支

### 5.5 cmd/skillflow App 方法面

**新增**（进允许列表 + `make generate`）：

| 方法 | 签名要点 |
|------|----------|
| `ListSkillInstallTargets` | `() ([]{agentName, dir, dirExists}, error)` |
| `GetSkillInstallStatus` | `(skillID) ([]AgentInstallState, error)` |
| `InstallSkillToAgents` | `(skillID, agentNames[]) ([]InstallResult, error)`，方式取全局设置（严格全局，无 mode 参数） |
| `UninstallSkillFromAgents` | `(skillID, agentNames[]) error` |

**删除**（方法 + 允许列表 + 绑定 + backend.ts 封装）：`PushToAgents/Force`、`PushStarSkillsToAgents/Force`、`CheckUpdates`、`UpdateSkill`、`CheckMissingAgentPushDirs`（调用方全删后成死方法）。

**保留**：`ReadSkillFileContent`/`GetSkillMeta`、`ImportLocal`/`ImportStarSkills`、`PullFromAgent/Force`、`DeleteSkill(s)`、分类方法、扫描/管理方法、`GetEnabledAgents`。

### 5.6 事件

- `skills.updated`：保留并加 payload（§4.3），自动更新每技能成功发布
- `update.available`：删发布点与订阅，类型废弃/删除
- `skill.conflict`/`sync.completed`（无发布点僵尸类型）：清理
- Web `/events` ndjson 转发同一 payload 形状

### 5.7 启动任务与定时器

- `starred.refresh` 回调接 `AutoUpdateInstalledSkills`；`skills.check_updates` 任务删除
- daemon runtime 新增 24h 技能更新 ticker，仅 daemon 角色；UI 进程角色跳过

---

## 6. 前端改造明细

### 6.1 Dashboard.tsx

- 删：manualPushMode 全套、芯片横带（两态）、自动更新 Switch、工具栏 update/manualPush/autoUpdate key、ConflictDialog/mkdir 引用、`handleSkillUpdate`、`update.available` 订阅
- 增：`SkillDetailDialog`（元信息 + 导入时间 + SKILL.md 预览 + 上次更新失败信息 + 管理安装入口）、`SkillInstallDialog`（目标列表 + 记录预填 + **只读方式徽章** + 非托管/同名冲突警告 + 差量保存）
- 卡片点击 → 详情；hover 齿轮 → 管理安装
- `skills.updated` 订阅：**按 payload 去抖聚合** → reload + 状态条"已自动更新 N 个技能"（含本地修改备份提示）

### 6.2 SkillCard.tsx

- 底部子代理式：ToolIcon 行（≤4，+N）+ 绿点/未安装；**数据源 = 安装记录**（readmodel 组合记录而非 presence）
- 删更新按钮/可更新徽章/更新右键项；hover 齿轮 + 删除
- `SkillStatusStrip` 组件保留（其他页仍用），我的技能卡片不再用推送药丸形态
- `skillStatusVisibility`：`mySkills` 与 `myAgents` 的 `updatable` 一并移除

### 6.3 StarredRepos.tsx

- 按死代码清单删直推链路（状态 54-61、处理函数 224-286、toolBtnStyle、按钮 377-387、三个对话框 569-590/592-640/727-766、相关 import）
- 徽章改"已导入 / 已安装到 N 个智能体"（记录数据源）；保留导入对话框与 `ImportStarSkills`

### 6.4 Settings.tsx

- 通用标签页"技能安装方式"二选一，读写 `cfg.skillInstallMode`；文案含"仅对新安装生效"与 Windows 降级说明

### 6.5 死代码清理

- `SyncPush.tsx`/`SyncPull.tsx`、`dashboardManualPushState.ts`、已删方法的 backend.ts 封装、`dashboardSkillSettings.ts` 工具栏 key 收缩与 update.available 订阅、`platform/update/checker.go`（含测试）
- i18n zh/en 同步：删 manualPush*/autoPush*/autoUpdate*/skillUpdate*、starred 直推段、syncPush.*/syncPull.* 整段、无引用 desc key；新增详情/管理安装/方式设置/自动更新状态条/未安装/警告文案 key（风格对齐 subagents.*，可共享者提 common.*）
- ConflictDialog 组件保留（ToolSkills 拉取、Prompts 导入仍用）

### 6.6 Web 平台

- 新增 4 方法进允许列表，`/invoke` 自动可用；事件形状不变
- 安装/卸载/链接发生在 server 宿主机，文案与桌面一致；设置开关三平台同形

---

## 7. 平台 parity 要点

| 平台 | 链接实现 | 验证 |
|------|----------|------|
| macOS 桌面 | `os.Symlink` | 单测 + 手工闭环 |
| Windows 桌面 | junction（无特权）→ `os.Symlink` → 降级拷贝+提示 | windows 标签单测：创建/**ModeIrregular 识别**/Readlink 解析/卸载/扫描可见性；无开发者模式环境验证降级 |
| Linux Web | `os.Symlink`（server 宿主机） | `-tags server` 测试 + 浏览器端安装/卸载/事件流 |

- **P0 兼容矩阵**：6 内置智能体 × {symlink, junction} 实测识别行为，产出 `docs/agents/skill_install_link_compatibility.md`；不跟随者按 agent 自动降级拷贝。矩阵是"默认软链接"的发布前提
- 允许列表守卫测试随方法增删更新；`go vet -tags server ./cmd/skillflow`

---

## 8. 数据迁移与 cutover（Upgrade Cutover Rule）

位置 `core/platform/upgrade/`，启动加载 config/业务数据前，幂等：

1. config_local 删两旧键（`migrateJSONFile` 模式）
2. **一次性收编（有机制保证）**：`agent_installs_local.json` 不存在时创建并执行收编（meta × PushDir 真实目录同名副本 → mode=copy），置 `cutoverDone=true`；文件已存在则跳过。运行期对账只收编"指向本库的链接"，**永不收编真实目录** → 卸载后手动放回的内容保持非托管，不会被强制更新覆盖
3. 存量技能回填 `ContentHash`
4. `skillInstallMode` 缺省补 symlink

**存量直推副本（从未导入库）的去向**：不在收编范围（无 meta 可关联），此后为非托管、不自动更新；其维护入口（直推）已删除。迁移路径 = 在"我的智能体"页拉取导入库 → 管理安装覆盖。features 文档明确说明此迁移路径。

风险说明：收编会把用户自有同名目录登记为托管拷贝——与现状一致（现 `RefreshPushedCopies` 本就按名字强制覆盖），不新增破坏面；文档说明。

---

## 9. 边界情况与风险

| 场景 | 处理 |
|------|------|
| 分类移动 / **分类重命名** / 存储迁移致链接失效 | 即时重建（两个入口都联动）+ 启动对账兜底 |
| 删除库内技能 | 清托管链接与记录；拷贝保留；确认对话框按智能体列明 X 链接/Y 拷贝 |
| 用户手动删智能体侧链接/副本 | 对账删记录（先确认 PushDir 根存在，防未挂载误清） |
| 用户手动放同名内容 / 外部链接 | 非托管：安装警告后覆盖；强制更新不触碰；cutover 后不再收编 |
| 跨分类同名技能装同一智能体 | 后端拒绝 + 对话框内联警告 |
| Windows 无链接权限 / 智能体不跟随链接 | 降级拷贝 + 提示 + 记录实际 mode；矩阵驱动 per-agent 降级 |
| 库更新中途失败（磁盘满等） | 原子交换消除半残窗口；失败保留旧内容 + lastUpdateError |
| 用户改过库内 git 技能 | ContentHash 检出 → 备份到 skill_update_backups（留 3 份）→ 强制覆盖 → 通知 |
| 24h 轮询与用户操作并发 | skillID 互斥；ticker 跳过被操作技能 |
| 轮询网络/proxy 失败 | 复用 proxy 配置；error 日志 + 去重状态条 + lastUpdateError |
| force 拉取命中托管链接 | 候选过滤排除；冲突删除走统一联动 |
| 云恢复新设备 | 记录 local-only 不随恢复 → 未安装，重新安装 |
| junction 环 | 扫描深度上限天然约束 |
| codex 启用/停用（config.toml 按名字） | 与链接形态无关 |

---

## 10. 测试与验证计划

**Go 新增/改写**：

- agentintegration：链接/拷贝安装卸载往返、非托管覆盖、**junction ModeIrregular 识别（windows 标签）**、降级路径、同名校验、`RefreshManagedInstalls` 只刷托管拷贝、**扫描软链接/junction 回归（presence+pull）**、**copyDir 链接源回归**、对账各分支（含 PushDir 未挂载守卫、外部链接、cutover 后不收编真实目录）
- orchestration：导入/拉取/恢复不再 autoPush；强制更新 ContentHash 保护（备份→覆盖→通知）与原子交换；`AutoUpdateInstalledSkills` 强制应用/失败隔离/互斥；**force 拉取排除托管候选**；Move/Rename 分类链接修复
- skillcatalog：ContentHash 持久化、原子 OverwriteFromDir
- upgrade：旧键清除、收编一次性（重跑不重复收编、卸载后放回不再收编）、ContentHash 回填、幂等
- cmd：允许列表守卫、启动任务表、24h ticker 角色规则、skills.updated payload、删除方法反射 404
- 删除/改写：`app_autopush_test.go`、`app_skill_update_test.go` 门控用例、orchestration autoPush 断言、`platform/update/checker_test.go`

**前端**：安装对话框差量/只读徽章/警告态、详情对话框、卡片记录数据源、设置开关、事件去抖聚合、StarredRepos 导入保留；删推送模式用例。

**完成前验证矩阵（Platform Parity Rule）**：

```bash
go test ./core/... && go test ./cmd/skillflow/...
go test -tags server ./core/... && go test -tags server ./cmd/skillflow/...
go vet -tags server ./cmd/skillflow/...
cd cmd/skillflow/frontend && npm test && npm run build
make generate
```

手工闭环（三平台）：安装（链接/拷贝）→ 上游更新 → 自动传播 → 本地修改备份 → 卸载 → 删库技能 → force 拉取不破坏托管安装。

---

## 11. 文档同步清单（同一提交内）

| 文件 | 更新内容 |
|------|----------|
| `docs/features.md` / `_zh` | §2 工具栏/卡片/详情与管理安装/自动更新流转重写（含本地修改备份、失败提示、严格全局方式语义）；§5 删直推小节 + 存量直推副本迁移路径；§8 卡片变体；§11 事件表（skills.updated payload、update.available 移除）；§7 设置安装方式；更新日期 |
| `docs/config.md` / `_zh` | 新增 `skillInstallMode`（config.json）、`agent_installs_local.json`（含 cutoverDone）、meta `ContentHash`、meta_local `lastUpdateError`、`skill_update_backups/`；删两旧键；同步范围说明 |
| `docs/agents/skill_install_link_compatibility.md`（新） | P0 智能体链接兼容矩阵 + per-agent 降级说明 |
| `docs/architecture/contexts.md` / `_zh` | agentintegration 安装记录聚合；**明确"安装状态真相源 = 安装记录，presence 仅用于非托管提示与拉取候选"**；统一身份模型 pushed/managed 语义细化 |
| `docs/architecture/use-cases.md` / `_zh`、`runtime-and-storage.md` / `_zh` | 安装/卸载/强制更新/本地修改保护用例、链接基础设施、定时器、互斥、local-only 存储布局 |
| `README.md` / `_zh` | Highlights 粗粒度能力改为"按智能体安装 + 自动强制更新 + 软链接"（顶层能力变化） |

---

## 12. 实施阶段

| 阶段 | 内容 | 出口条件 |
|------|------|----------|
| **P0 前置验证** | 智能体链接兼容矩阵（6 agent × symlink/junction）；Windows junction 创建/识别 spike | 矩阵文档落盘；降级名单确定；junction 识别方案验证通过 |
| P1 后端安装模型 | 安装记录 + 链接基础设施 + Install/Uninstall/Status/对账 + 扫描/复制适配 + cutover（含一次性标记、ContentHash 回填） | core 测试绿（含 server/windows 标签） |
| P2 强制更新管线 | UpdateInstalledSkill 改造（ContentHash 保护 + 原子交换 + RefreshManagedInstalls）+ AutoUpdateInstalledSkills + 触发点/定时器/互斥 + autoPush/autoUpdate 拆除 + 拉取候选过滤 | 更新/导入/恢复/拉取测试绿 |
| P3 App 方法面 | 新增 4 方法、删除 7 方法、允许列表、事件 payload/清理、`make generate` | cmd 测试绿 + 绑定一致 |
| P4 前端 | Dashboard 详情/安装对话框 + 卡片记录数据源 + StarredRepos 删直推/改徽章 + Settings + i18n + 死代码 | npm test / tsc / build 绿 |
| P5 收尾 | 文档同步、三平台手工闭环、验证矩阵全绿 | 可提 PR |

P1/P2 可并行开发按序合入；每阶段独立可测。

---

## 13. 决策记录（原遗留项已全部闭环）

| 项 | 结论 | 来源 |
|----|------|------|
| 非托管覆盖交互 | 内联警告"该目录内现有内容将被替换（拷贝模式无备份）"+ 一次确认 | 评审接受 |
| 轮询间隔 | 固定 24h + 失败提示去重 | 评审接受 |
| skillInstallMode 位置 | config.json 共享 | 评审接受 |
| 删库技能语义 | 清链接留拷贝，确认对话框按智能体列明数量 | 评审接受 |
| 方式控制粒度 | **严格全局**，对话框只读徽章，转换=卸载重装 | owner 2026-12-11 |
| 本地修改保护 | **ContentHash 检出 → 备份（留 3 份）→ 强制覆盖 → 通知** | owner 2026-12-11 |
| 卡片真相源 | 安装记录；presence 仅作非托管提示/拉取候选 | 评审 1.1/3.3 采纳 |
| 同名冲突 | 禁止同名装同一智能体 | 评审 2.4 采纳 |
| junction 识别 | ModeSymlink\|ModeIrregular + Readlink | 评审 2.1，已对照 Go 源码核验 |
| cutover 一次性 | cutoverDone 标记 + 对账永不收编真实目录 | 评审 2.3 采纳 |
| force 拉取 | 托管链接排除候选 + 删除走统一联动 | 评审 2.5 采纳 |
| 链接源复制 | 先 Stat/EvalSymlinks 解析源根 | 评审 2.6 采纳 |
| 原子覆盖 | 临时目录 + rename 交换 | 评审 2.7 采纳 |
| myAgents updatable | 一并移除（恒假死状态） | 评审 3.4 采纳 |
| RenameCategory 联动 | 与 MoveCategory 同等链接修复 | 评审 3.5 采纳 |
| skills.updated | 加 payload + 前端去抖聚合 | 评审 3.6 采纳 |