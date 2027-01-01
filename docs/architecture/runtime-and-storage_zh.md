# 运行时、仓库布局与存储

## Wails 壳层约束

桌面产品是一个 Wails 应用。可选的无头 server 构建与它共用同一个 `cmd/skillflow/` 包和同一份后端运行时。

当前后端架构保留这些约束：

- 仓库根目录不能包含 Go 源文件
- `cmd/skillflow/*.go` 必须保持扁平，因为 Wails 绑定要求单一 `package main` 目录
- Wails 绑定的 transport adapter 必须保留在 `cmd/skillflow/`
- 桌面壳层继续通过 Wails 直接绑定后端能力给前端，而不是引入 REST API
- 无头 server 构建不得依赖 Wails、cgo、webkit 或显示服务，因此可以用 `CGO_ENABLED=0` 交叉编译

## `cmd/skillflow/` 的职责

`cmd/skillflow/` 是面向壳层的组合层。

它负责：

- Wails 启动和绑定注册
- 无头 HTTP server 入口
- 面向 Wails 的 transport adapter
- daemon/UI 进程启动
- daemon 进程与 server 构建共用的后端宿主
- tray 与 window 集成
- 单实例协调
- 壳层启动时序
- 保存 Settings 时对多个上下文的 fan-out 协调
- 各上下文、orchestration 服务和 read model 的依赖装配

它不承载可复用的业务用例逻辑，例如技能导入规则、Prompt CRUD 规则、来源同步规则或 Agent 推拉语义。

## Daemon / UI 双进程

SkillFlow 采用 daemon/UI 双进程模型：

- `daemon` 进程负责长期驻留的后端运行时、托盘或菜单栏、本地控制端点、loopback 服务网关、后台定时任务，以及 UI 的拉起/聚焦
- `ui` 进程负责承载 Wails、React 和仅限壳层的本地能力，例如对话框或系统打开路径
- 前端业务调用不再直接依赖完整 Wails 后端绑定，而是由 `ui` 通过本地鉴权 loopback 网关转发给 `daemon`
- 关闭或隐藏主窗口时，`ui` 进程会直接退出，但 `daemon` 会继续常驻；再次显示应用时会重新冷启动一个新的 `ui`

## 后台定时器与启动任务

壳层启动任务（`cmd/skillflow/app_startup.go`，仅 daemon/server 宿主执行）：

| 任务 | 延迟 | 用途 |
|------|------|------|
| `git.pull` | 750ms | 启用 git 备份 provider 时的启动拉取 |
| `starred.refresh` | 3s | 刷新全部收藏仓库缓存，随后强制应用待更新的技能 |
| `skills.reconcile_installs` | 4s | 将安装记录与文件系统对账 |
| `app.check_update` | 8s | 应用自更新检查（保持不变） |

原 `skills.check_updates` 任务已删除：更新检测与应用合并为一个强制步骤。

后台定时器位于 daemon 运行时（`core/platform/daemon`），由共享的 `daemonHost` 启动，UI 进程绝不运行：

- 云自动备份定时器，由 `cloud.syncIntervalMinutes` 驱动（保持不变）
- 固定 24h 的强制技能更新定时器（`StartSkillUpdateTimer`）：先刷新全部收藏仓库缓存，再对刷新成功的仓库强制应用待更新；设置重载时会重启该定时器

## 无头 Server 构建

server 构建把同一个包变成单个无头进程，用于没有桌面会话的机器，例如 Linux 服务器。

构建选择：

- `main.go` 只负责内嵌 `frontend/dist` 并调用 `runEntry`，不包含平台相关的入口代码
- `main_wails.go`（`//go:build !server`）负责 Wails UI 以及 daemon/UI 进程角色分发
- `main_server.go`（`//go:build server`）负责参数解析、监听地址守卫、启动横幅和信号处理
- 仅 server 使用的代码永远不会编译进桌面二进制，server 二进制也永远不链接 Wails

后端托管：

- `process_host.go` 中的 `daemonHost` 是唯一的实现，负责构建 App transport adapter、daemon 运行时、网关和后台定时器
- 桌面 daemon 进程（`initializeDaemonBackend`）与 server 都调用 `startDaemonHost`，两者都不保留各自的装配副本
- server 进程没有托盘、窗口、UI 进程和单实例协调

网关选项：

- `StartService` 保持桌面契约不变：随机 loopback 监听、随机 token、通配 CORS，以及 endpoint 状态文件
- `StartServiceWithOptions` 在此基础上增加显式 listener、Web 会话鉴权（`GET/POST/DELETE /api/session`，含 `WebAuth`、`SessionStore`、`LoginLimiter` 与 `SKILLFLOW_WEB_TLS=1`）、多文件上传（`POST /api/upload`，256 MB 上限，暂存于 `runtime/uploads/`）、origin 策略与浏览器安全响应头、带 SPA 回退的静态文件服务、免鉴权的 `GET /healthz`、8 MB 的 `/invoke` 请求体上限，以及优雅的 `Shutdown`
- `cmd/skillflow/app_web.go` 注册仅服务端使用的 Web 桥接方法（`GetWebAccessSettings`、`SetWebAccessToken`、`ListServerDirectory`、`PrepareImportPromptsFromUpload`、`ExportPromptsToBytes`、`CleanupUploadDir`、`GetAppVersion`、`GetAppDataDir`、`GetLogDir`）

server 策略：

- 默认监听地址为 `127.0.0.1:7390`
- 监听地址可被其它主机访问时，必须已初始化主密码（`<AppDataDir>/vault.json`，首次部署可通过 `SKILLFLOW_MASTER_PASSWORD` 初始化），或显式配置了 `SKILLFLOW_WEB_TOKEN`、`--token-file` / 旧版 `web.accessTokenHash`，否则拒绝启动
- 无头服务端不再生成随机 IPC token，也不会写入 `runtime/daemon-service.json`；使用主密码登录 Web 会同时解锁后台内存中的主密码加密库
- 网关只响应同源请求；跨域访问交给反向代理处理
- `SIGINT` 与 `SIGTERM` 会触发优雅关闭，结束事件流并停止定时器

server 构建不新增按资源划分的 REST API。浏览器客户端使用与桌面 UI 进程相同的 `/invoke` 与 `/events` 协议（外加用于 Cookie 登录的 `/api/session` 和浏览器文件上传的 `/api/upload`）。

## 仓库结构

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

## 存储布局

逻辑归属按 bounded context 拆分，物理存储保持简单可运维。

`<AppDataDir>` 由 `core/platform/appdata` 解析：

- Windows：`%USERPROFILE%\.skillflow`
- macOS：`~/Library/Application Support/SkillFlow`
- Linux 及其它系统：`~/.skillflow`
- 设置 `SKILLFLOW_DATA_DIR` 会覆盖所有构建形式的平台默认值；server 构建通过该变量应用 `--data-dir`

当前持久化布局分为固定的应用数据根目录，以及可选的本地仓库缓存根目录两部分：

```text
<AppDataDir>/
  config.json          # shared 的可同步设置负载（含 skillInstallMode）
  config_local.json    # local-only 设置、路径、密钥与运行时状态
  star_repos.json      # skillsource 的仓库跟踪状态
  star_repos_local.json
  agent_installs_local.json  # agentintegration 安装记录（skillID x agentName -> mode/installedAt）；仅本机保存
  skills/
    <category>/<skill>/
  meta/                # 共享技能元数据（含 ContentHash 内容指纹）
  meta_local/          # 本机专属技能元数据（含 lastUpdateError/lastUpdateErrorAt）
  skill_update_backups/      # 强制覆盖前的本地修改备份（<name>-<时间戳>，每技能留 3 份）；排除出备份
  prompts/
    <category>/<name>/
  memory/
    main.md             # 共享主记忆 Markdown
    rules/<name>.md     # 共享模块记忆 Markdown 文件
    memory_local.json   # 仅本机保存的记忆自动同步与推送状态
  subagents/
    <category>/<slug>/
      agent.md          # 智能体角色 Markdown（frontmatter + 正文）
      subagent.json     # 卡片元数据 sidecar
  mcp/
    servers.json        # 可同步 MCP 服务定义（不含密钥明文）
    mcp_local.json      # 仅本机保存的 MCP 密钥、推送配置与托管键清单
  hooks/
    index.json          # 可同步 Hook 元数据索引（仅存相对 ID）
    <hook-id>/
      hook.json         # 可同步规范化 Hook 定义（脚本通过 ${HOOK_DIR}/scripts/... 引用）
      secrets.sfenc     # 经 Vault 加密的密文环境变量/请求头（AAD = hooks/<id>/secrets.sfenc）
      scripts/*         # 随 Hook 同步的配套脚本
  hooks_local.json      # 仅本机保存的每 Agent Hook 勾选、autoPush、allowSecretPush 与 managedSignatures
  vault.json            # 可同步的主密码加密库元数据（Argon2id 盐值与 KEK 封装 DEK；密码绝不落盘）
  personas_local.json   # 仅本机保存的平台扫描根目录与 personaId -> localPath 绑定
  personas/
    <persona-id>/
      persona.json      # 可同步数字分身元数据（不含本机绝对路径）
      files/**          # 双向同步镜像文件树（敏感文件以 *.sfenc 密文信封保存）
      sync_state_local.json # 仅本机保存的三方同步基准哈希与挂起冲突
  hosts/
    hosts.json          # 可同步远程 SSH 主机拓扑、远端智能体配置与远程数字分身绑定
    hosts_secrets.sfenc # 经 Vault 加密的 SSH 凭据（密码 / 私钥 PEM / 口令）
    hosts_local.json    # 仅本机保存的私钥文件路径覆盖与 TOFU 信任指纹
  cache/
    remote_hosts/       # 远端 managed_state.json 的本地只读缓存快照
    viewstate/
    backup_snapshot.json
  runtime/
    mcp-backups/        # 修改智能体 MCP 配置前的本机备份
    hooks-backups/      # 修改智能体 Hooks 配置前的本机备份
    persona-backups/    # Mirror 写回覆盖本机分身文件前的本机保护快照
    uploads/            # 服务端模式下的浏览器上传暂存目录
  logs/

<RepoCacheDir>/        # 本地专属的仓库 clone cache 根目录；默认值为 <AppDataDir>/cache/repos
  <git-cache-hosts...>
```

`config.json` 和 `config_local.json` 是通过 `core/config` 管理的扁平 shared/local 负载。字段归属是逻辑上的，而不是字面上的顶层 namespace，因此物理文件不需要与 bounded context 做 1:1 映射。

备份范围由 `core/backup/infra/snapshot/path_filter.go` 过滤：排除目录为 `cache`、`runtime`、`logs`、`meta_local`、`skill_update_backups`、`.git`；匹配 `*local.json` 的文件（含 `agent_installs_local.json`）绝不进入云备份或 git 同步。因此安装记录仅本机保存：云恢复到新设备后技能显示为未安装，由用户重新安装。

## 配置归属

`config.json` 和 `config_local.json` 是共享存储文件，但其中字段的逻辑归属仍然按上下文和 platform 关注点划分。

逻辑归属：

- `skillcatalog`
  - 默认技能分类
- `skillsource`
  - 收藏仓库 clone cache 的本地根目录
- `agentintegration`
  - Agent 配置
  - 技能安装方式（`skillInstallMode`，共享；默认软链接，仅对新安装生效）
  - 仓库/智能体递归扫描深度
- `backup`
  - 当前备份配置
  - provider 与同步间隔
  - shared/local 配置中的云配置与凭据拆分
- 壳层 / platform
  - 开机自启
  - 窗口状态
  - 跳过更新版本
  - 代理与日志级别偏好

位于 `config*.json` 之外的额外持久化归属：

- `promptcatalog`
  - `prompts/` 下的 Prompt 内容与元数据
- `memorycatalog`
  - `memory/main.md` 与 `memory/rules/<name>.md` 中的可同步记忆；`memory/memory_local.json` 中的本机分发状态
- `subagentcatalog`
  - `subagents/<category>/<slug>/` 下的子代理角色 Markdown 与元数据
- `mcpcatalog`
  - `mcp/servers.json` 中的可同步服务定义；`mcp/mcp_local.json` 中的本机密钥与分发状态
- `hookcatalog`
  - `hooks/` 下的可同步 Hook 规则包与 Vault 密文；`hooks_local.json` 中的每 Agent 本机分发状态与签名指纹
- `skillsource`
  - `star_repos.json` / `star_repos_local.json` 中的收藏仓库状态
  - 当前 `repoCacheDir` 下的 repo cache（默认 `<AppDataDir>/cache/repos`）
- `agentintegration`
  - `agent_installs_local.json` 中的安装记录（仅本机保存，经 `infra/installrepo` 原子读写）
- `orchestration`
  - `skill_update_backups/` 下强制覆盖前的本地修改备份（仅本机保存，排除出备份）

实现归属：

- app data 路径归属位于 `core/platform/appdata`
- HTTP 网关及其选项位于 `core/platform/daemon`；把运行时接到网关的共享后端宿主位于 `cmd/skillflow/process_host.go`
- 壳层的 proxy、window、log level、skipped update 与 Web 访问偏好位于 `core/platform/shellsettings`、`core/platform/websettings` 与 `core/platform/settingsstore`
- import、安装/卸载、pull、强制更新、restore compensation 等跨上下文写流程位于 `core/orchestration`，按 `skillID` 串行化
- 容忍链接源的目录复制位于 `core/platform/fscopy`（先经 `EvalSymlinks` 解析源根）；跨平台链接创建/识别位于 `core/agentintegration/infra/link`（Go 1.23+ 把 Windows junction 报告为 `ModeIrregular`，识别必须覆盖 `ModeSymlink | ModeIrregular`）
- 一次性安装模型 cutover（存量拷贝收编、`ContentHash` 回填、清除旧 `autoUpdateSkills` / `autoPushAgents` 配置键）位于 `core/platform/upgrade`，在加载配置前执行
- installed skills、starred skills、agent presence 与智能体记忆预览的组合位于 `core/readmodel/skills`、`core/readmodel/viewstate` 与 `core/readmodel/agentmemory`
- `core/config` 是面向前端的设置门面与 split/merge 持久化适配器，底层委托给这些上下文与 platform 拥有的设置组件

## Repository 与 Gateway 示例

Repository：

- 已安装技能元数据存储
- Prompt 库存储
- Agent 配置存储
- 技能安装记录存储（`agent_installs_local.json`）
- 来源跟踪存储
- 设置门面的持久化视图

Gateway：

- Agent 工作区适配器
- 用于同步外部来源的 Git 客户端封装
- 云备份 provider 适配器
- GitHub Releases API 客户端
- Wails runtime 适配器，例如文件对话框或系统打开路径能力

## 事件与派生状态

转发事件给前端仍然属于壳层集成职责。事件发布点应位于应用服务和 orchestration 服务附近。

强制技能更新每个成功发布 `skills.updated`，payload 为 `{skillId, skillName, trigger, localEditsBackedUp}`；每个失败发布 `skills.update_failed`，payload 为 `{skillId, skillName, reason, trigger}`；前端聚合为状态条。`core/platform/eventbus` 中其余活跃事件族包括 `backup.*`、`star.sync.*`、`git.sync.*`、`git.conflict`、`memory:content:changed`（由 `cmd/skillflow/app_memory_external_watch.go` 驱动）与 `app.update.*`。旧的 `update.available`、`skill.conflict`、`sync.completed` 技能事件类型已删除。Web 端通过 daemon 事件流（`GET /events`，ndjson）投递同一 payload 形状。

安装技能卡片、Agent 聚合存在状态等派生快照，应放在 `readmodel/` 或上下文本地的 `infra/projection/`，不应塞进领域模型。

## 日志与路径可移植性

以下规则仍然有效：

- 日志仍然限制为 `skillflow.log` 和 `skillflow.log.1`
- 位于同步根目录下的路径，应以正斜杠相对路径持久化
- 机器相关路径只保留在本地配置 namespace 中
- 敏感信息不能写入日志

*最后更新：2026-12-31*
