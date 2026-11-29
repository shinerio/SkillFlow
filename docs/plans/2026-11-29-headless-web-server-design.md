# Headless Linux Web 服务模式设计

> 状态：方案已确认（2026-11-29）。已决策事项见文末「决策记录」。

## 背景

SkillFlow 目前只提供 Windows 与 macOS 客户端，基于 Wails v2 桌面壳。在无图形界面的 Linux 服务器（headless）上无法使用：

- Wails v2 在 Linux 上依赖 webkit2gtk + cgo，需要 X11/图形库，headless 环境既装不上也跑不起来。
- 从 macOS/Windows 交叉编译 Linux 版本需要 cgo 工具链，成本高且不稳定。
- 产品的核心使用场景（管理 Claude Code / Codex / Gemini CLI 等 agent 的 skill、prompt、subagent、memory）恰恰大量发生在远端 Linux 开发机与容器里，而这些机器通常没有桌面。

### 现有基础（决定方案成本的关键）

调研代码后确认，仓库已经具备远超预期的 Web 化基础：

| 现有能力 | 位置 | 对本方案的意义 |
|---|---|---|
| daemon / UI 进程拆分 | `cmd/skillflow/process_*.go`、`docs/plans/2026-04-06-daemon-ui-process-separation-design.md` | 后端早已可以脱离 Wails 运行 |
| daemon 已暴露 HTTP 网关：`POST /invoke` + `GET /events`(ndjson)，随机端口 + 随机 token | `core/platform/daemon/service.go` | **传输协议已经是 HTTP，不是只有 Wails 绑定** |
| macOS helper 进程完全无 Wails 地托管后端并启动网关 | `cmd/skillflow/process_helper.go` `initializeDaemonBackend()` | "无头运行后端"这条路径已被验证过 |
| 前端业务调用 100% 走 `backendClient.invoke(method, ...params)` → `/invoke` | `frontend/src/lib/backendClient.ts`、`lib/backend.ts` | 前端几乎不用改传输层 |
| 事件订阅是注入式的 `subscribeToEvents(EventsOn, [...])` | `frontend/src/lib/wailsEvents.ts` | 换成 fetch 流只需替换传入的 register 函数 |
| 剪贴板已有浏览器降级链（`navigator.clipboard` → `execCommand`） | `frontend/src/lib/clipboard.ts` | 非安全上下文（纯 HTTP 远程）下也能复制 |
| 静态资源已 `//go:embed all:frontend/dist` | `cmd/skillflow/main.go` | server 二进制天然自带前端 |
| Linux 桩实现已存在：`tray_stub.go`、`app_autostart_other.go`、`single_instance_other.go`、`process_helper_other.go` | `cmd/skillflow/` | Linux 下无 GUI 的代码分支基本能编译 |

对 `*App` 的 127 个导出方法与 `daemonAppMethodAllowlist` 做全量差集，结果如下：

- **93 个方法**已经在白名单中，UI 进程通过网关代理到 daemon —— Web 下原样可用。
- **34 个方法**目前只在 UI 进程本地执行，其中：
  - 13 个壳方法（`OpenURL`、`OpenPath`、`OpenFolderDialog`、`OpenMemoryInEditor`、`OpenLogDir`、`OpenGitBackupDir`、`OpenAppDataDir`、`GetLogDir`、`GetAppVersion`、`GetAppDataDir`、`DownloadAppUpdate`、`ApplyAppUpdate`、`GetBackendClientConfig`）
  - 3 个绑定测试/问候方法（`Greet`、`DaemonTestEcho`、`DaemonTestJoin`）
  - **18 个业务方法**（自定义 agent、memory 推送目标与状态、prompt 导入导出、云文件列表、跳过更新版本等）。它们之所以没进白名单，是因为在 UI 进程里直接访问同一台机器的数据目录即可工作，而不是因为有桌面依赖。

真正"绑定本机"的只有壳方法与少数在**后端内部调用原生对话框**的方法（见「功能对齐矩阵」）。

### 现有网关与"远程可用"之间的差距

| 差距 | 现状 | 问题 |
|---|---|---|
| 监听地址 | 硬编码 `127.0.0.1:0` | 只能本机访问 |
| 鉴权 | 随机 token 写入本地 state 文件，请求头 `X-SkillFlow-Token` | 浏览器拿不到文件；token 无法跨重启保持 |
| CORS | `Access-Control-Allow-Origin: *` | 仅因 loopback + 随机 token 才安全，暴露到网络后不可接受 |
| 静态资源 | 网关不服务前端 | 需要另起静态服务 |
| 事件流 | 需要请求头带 token | 浏览器 `EventSource` 无法设置请求头 |
| 后端原生对话框 | `PrepareImportPrompts` 调 `runtime.OpenFileDialog`；`ExportPromptsByNames` 调 `runtime.SaveFileDialog`；`OpenFolderDialog` 调 `runtime.OpenDirectoryDialog` | 在服务器上会弹出服务器本机的对话框（或直接失败） |
| 文件语义 | 默认"浏览器所在机器 == 数据所在机器"：Dashboard 拖拽文件夹导入依赖 Wails 注入的 `file.path` | 远程访问时两者分离：导入要上传，导出要下载 |
| 路径语义 | "打开目录"按钮、Settings 路径选择 | 远程时没有意义或需要服务端目录浏览 |
| Linux 路径 | `appdata.Dir()` 非 Windows 分支落到 `~/Library/Application Support/SkillFlow` | Linux 上用了 macOS 路径 |
| 启动流程 | `helperBootstrapEnabled()` 在非 darwin 平台返回 `true` | Linux 会尝试走 helper 拉起 UI 流程并调用 `wails.Run` |

## 目标

- 提供一个可在 headless Linux 上直接运行的单二进制 `skillflow-server`，`CGO_ENABLED=0` 交叉编译，无需 webkit / X11 / cgo。
- 内嵌现有 React 前端，浏览器远程访问后拥有与 Windows / macOS 客户端**完全一致的功能**。
- 复用现有 `/invoke` + `/events` 协议与现有 daemon 运行时，不新造 REST 层，不复制业务代码。
- **桌面端行为、代码路径、产物完全不变**；Web 专属代码不进入桌面二进制。
- 默认安全：默认只监听 loopback；监听非 loopback 时必须配置访问口令，否则拒绝启动（fail-closed）。
- 支持在页面内修改访问口令。

## 非目标

- 不做多用户、权限分级。SkillFlow 是单用户、直接读写本机文件系统的工具，一个实例对应一个管理员。
- 不在进程内实现 TLS。公网访问交给反向代理（Caddy / Nginx）或 Tailscale / SSH 隧道。
- 不重写为独立的前端工程或改为 REST API；不引入第二个前端仓库。
- 不发布 Docker 镜像 / 包管理器渠道（只发布二进制）。
- 不追求在 Linux 桌面上提供 GUI 客户端（本方案只解决 headless）。

## 方案对比

| 方案 | 做法 | 评价 |
|---|---|---|
| **A. 原生 server 进程角色（推荐）** | 在 `cmd/skillflow/` 内通过构建标签 `server` 产出一个无 Wails 的 HTTP 入口，复用 daemon 运行时与网关 | 改动集中在壳层，业务代码零改动；交叉编译简单；一份代码三种形态（Win / mac / Linux server） |
| B. 虚拟帧缓冲 + noVNC | 用 Xvfb 跑 Wails Linux 版，再通过 x11vnc/noVNC 投到浏览器 | 需要在服务器装 webkit2gtk 与 X11；体积大、体验差、维护脆弱；交叉编译难题并没有解决 |
| C. 仅做端口转发 | 现有 daemon 网关 + 另起静态服务器，用 SSH 转发访问 | 验证了可行性但没有解决鉴权、CORS、静态资源、壳方法降级，仍然要回到 A |

选择 A。B 作为"临时应急"可以在文档里提一句，但不作为交付形态。

## 总体架构

```text
┌──────────────────────────── 桌面形态（不变） ────────────────────────────┐
│  Wails ui 进程 (React + backendClient)  ──HTTP /invoke /events──▶ daemon │
│  直接绑定：13 个壳方法（对话框 / 打开目录 / 自更新）+ 21 个本地业务方法      │
└──────────────────────────────────────────────────────────────────────┘
                    共享：App 传输适配层 · daemon Runtime · core/*

┌──────────────────────────── server 形态（新增） ─────────────────────────┐
│  skillflow-server (go build -tags server, CGO_ENABLED=0)                  │
│                                                                         │
│   Browser ──▶ Static (embed frontend/dist, SPA fallback)                │
│          ──▶ POST /api/session   登录：口令 → HttpOnly 会话 Cookie        │
│          ──▶ POST /invoke        复用现有协议（Cookie 或 token 头鉴权）    │
│          ──▶ POST /api/upload    上传导入（目录 / zip / JSON）            │
│          ──▶ POST /invoke { ListServerDirectory | UploadSkills |        │
│                                   PrepareImportPromptsFromUpload |       │
│                                   ExportPromptsToBytes |                 │
│                                   GetWebAccessSettings |                 │
│                                   SetWebAccessToken }                     │
│          ──▶ GET  /events        复用现有 ndjson 事件流（Cookie 鉴权）     │
│                                                                         │
│   daemonHost（从 initializeDaemonBackend 抽取）                          │
│     ├─ daemonruntime.Runtime（升级 / 配置 / 日志 / 仓储 / 事件总线）       │
│     ├─ App 业务方法（见「方法暴露集合」）                                  │
│     ├─ 启动后台任务 git.pull / starred.refresh / check_updates            │
│     └─ 自动备份定时器                                                   │
└──────────────────────────────────────────────────────────────────────┘
```

核心思想：**server 形态 = macOS helper 进程 + 可配置监听地址的网关 + 静态资源 + Cookie 会话 + Web 专属的文件桥接方法**。不新增分层，不移动业务代码。

## 详细设计

### 1. 进程角色与入口

沿用 `cmd/skillflow/process_role.go` 的角色模型，新增 `server` 角色，通过构建标签选择入口：

| 文件 | 构建标签 | 内容 |
|---|---|---|
| `main.go` | 无 | 保留 `//go:embed all:frontend/dist`、`main()`、`runEntry()` 角色分发 |
| `main_wails.go`（从 `main.go` 拆出） | `//go:build !server` | `runUIProcess`、`buildUIOptions`、`wails.Run` |
| `main_server.go`（新增） | `//go:build server` | `runServerProcess(args)`：解析参数 → 启动 daemonHost → 启动 HTTP → 阻塞等待信号 → 优雅关闭 |
| `app_web.go`（新增） | `//go:build server` | Web 专属方法：上传导入、服务端目录浏览、导入/导出内容版、口令管理 |

规则：

- `-tags server` 构建的二进制**只会**进入 server 角色，`wails.Run` 及 `github.com/wailsapp/wails/v2` 根包不参与编译；`pkg/runtime` 是纯 Go 调度器（无 cgo），可以继续被 `app.go` 等文件引用，不需要为了编译而改动业务文件。
- `runEntry` 在 `server` 标签下不经过 `determineProcessRole` / `bootstrapHelperProcess`，因此 `helperBootstrapEnabled()` 在 Linux 上返回 `true` 的问题被绕开，无需改动桌面端启动逻辑。
- Web 专属方法全部放在 `app_web.go`（`server` 标签）：默认构建与 `make generate`（`bindings` 标签）都看不到它们，**桌面二进制中不包含任何 Web 专属代码**，Wails 绑定文件也不会多出无关方法。
- `cmd/skillflow/*.go` 继续保持扁平，符合 AGENTS.md 的目录约束；不新增 `cmd/skillflow-server/` 目录。
- `wails.json` 不变。

为什么不用"独立包 + 新 `cmd/skillflow-server/`"：那需要先把 `App` 的 127 个传输适配方法从 `package main` 抽到可导入的包，是一次大范围搬迁，且 Wails 绑定生成对嵌入结构体的方法提升存在风险。构建标签方案改动最小；将来如果再增加 CLI 入口，再按 overview.md 的指引把传输适配层抽成 `core/` 内的包。

### 2. daemonHost：复用 helper 的后端托管逻辑

目前"初始化后端 + 启动网关 + 定时器 + 后台任务"的逻辑在 `helperController.initializeDaemonBackend()`（macOS helper）与 `app.startup()`（Windows 单进程）里各有一份。server 角色不应再复制第三份，而是抽取一个无 Wails 依赖的 `daemonHost`（仍放在 `cmd/skillflow/` 扁平目录，例如 `process_host.go`）：

```go
type daemonHost struct {
    app       *App
    service   *daemonruntime.Service
    statePath string
}

func startDaemonHost(dataDir string, opts hostOptions) (*daemonHost, error)
func (h *daemonHost) Shutdown()
```

- 内部调用 `newDaemonAppFn()` → `newDaemonRuntimeFn(...)` → `app.applyRuntime(rt)` → `startDaemonService(...)` → `service.SetEventHub(app.hub)` → 启动定时器与后台任务，与 `initializeDaemonBackend` 完全一致。
- 18 个"UI 进程本地业务方法"必须在 `daemonHost` 环境下可用。实施时逐一验证它们只依赖 `applyRuntime` 注入的服务，而不依赖 `startup()` 的 UI 初始化（`startupUILightweight` 路径）；若有个别方法依赖 UI 态，把它们改为依赖 `applyRuntime` 已提供的字段，桌面端调用路径不变。验证方式见「不破坏桌面端的保障措施」。
- macOS helper 改为调用 `startDaemonHost`（纯等价重构，由现有 `app_daemon_service_test.go` / `process_helper_test.go` 保障）。
- server 模式下 `app.ctx == nil`，`startup()` 中的 `go forwardEvents(ctx, hub)`（依赖 `runtime.EventsEmit`）不会启动；`app_memory.go` 中的 `if a.ctx != nil { runtime.EventsEmit(...) }` 也会被跳过，事件完全由网关的 `/events` 提供。前提是 `app_memory.go` 等处的事件在走 `runtime.EventsEmit` 之前已经 `hub.Publish`——实施时逐处确认（现有 macOS UI 进程从 daemon 订阅事件能正常工作，说明 daemon 侧的事件总线已是完整来源）。

### 3. 泛化网关：`core/platform/daemon/service.go`

现有 `StartService(statePath, handlers)` 保持签名不变（桌面路径与测试零改动），内部改为调用新的带选项版本：

```go
type ServiceOptions struct {
    Listener       net.Listener        // nil → 维持 127.0.0.1:0
    Token          string              // "" → 随机生成
    WriteEndpoint  bool                // 是否写 daemonipc state 文件
    StaticFS       fs.FS               // 非空 → 服务前端静态资源
    Sessions       *SessionStore       // 非空 → 启用 Cookie 会话鉴权
    AllowedOrigins []string            // 空 → 仅同源
    UploadHandler  http.Handler        // 非空 → /api/upload
    RequestBodyCap int64               // /invoke 请求体上限
}

func StartServiceWithOptions(opts ServiceOptions, handlers map[string]ServiceHandler) (*Service, error)
```

路由与行为变化：

| 路由 | 桌面形态（不变） | server 形态 |
|---|---|---|
| `POST /invoke` | 需 `X-SkillFlow-Token` | 需会话 Cookie **或** token 头（保留给脚本 / 程序化调用） |
| `GET /events` | 需 token 头 | 需会话 Cookie（浏览器端用 `fetch` 流读取） |
| `GET /`、`/assets/*` | 无 | 服务 `frontend/dist`；未命中的路径回退 `index.html`（SPA） |
| `POST /api/session` | 无 | 登录：`{"token": "..."}` → 校验 → 下发 Cookie |
| `DELETE /api/session` | 无 | 登出 |
| `POST /api/upload` | 无 | 上传导入（见第 6 节） |
| `GET /healthz` | 无 | 无鉴权，仅返回 `ok` 与版本号，供探活 / 反向代理使用 |
| CORS | `Access-Control-Allow-Origin: *` | 同源；仅 `AllowedOrigins` 中的来源会被回显 |

鉴权判定统一封装为 `authorize(r *http.Request) bool`，避免 `/invoke`、`/events`、`/api/upload` 各写一份。

### 4. 访问控制

#### 4.1 口令来源与优先级

| 优先级 | 来源 | 说明 |
|---|---|---|
| 1 | 环境变量 `SKILLFLOW_WEB_TOKEN` | 运维接管，页内修改不生效 |
| 2 | `--token-file <path>` | 同上 |
| 3 | `config_local.json` 的 `web.accessTokenHash` | 页内修改口令写入这里 |

第 3 项是"页内修改口令"的落点。高优先级来源存在时，页面显示"当前由环境变量 / 文件接管，页内修改不会生效"并禁用表单，避免"改了却不生效"的困惑。

#### 4.2 启动时的 fail-closed 规则

| 监听地址 | 是否有口令（任一来源） | 行为 |
|---|---|---|
| loopback（`127.0.0.1` / `::1`） | 否 | 允许启动，免登录访问（与 SSH 隧道场景等价），页面顶部显示"未设置访问口令"提示 |
| loopback | 是 | 需登录 |
| 非 loopback（`0.0.0.0` / 局域网 IP） | 否 | **拒绝启动**，日志说明原因 |
| 非 loopback | 是 | 需登录 |

#### 4.3 口令哈希与持久化

- 口令**只存哈希**，永不存明文：PBKDF2-HMAC-SHA256（Go 1.24+ 标准库 `crypto/pbkdf2`，不引入新依赖），≥ 600,000 次迭代，16 字节随机盐，存储格式 `pbkdf2-sha256$<iterations>$<salt-b64>$<dk-b64>`。
- 落盘位置：`config_local.json` 新增 `web` 命名空间：

```json
{
  "repoCacheDir": "...",
  "web": {
    "accessTokenHash": "pbkdf2-sha256$600000$...$..."
  }
}
```

- 归属：平台/壳层配置（与 `launchAtLogin`、`repoCacheDir` 同类），实现在 `core/platform/shellsettings` 或同级的 `core/platform/websettings`，通过 `core/config` 的本地配置读写。**不**进入前端可见的 `AppConfig`：`GetConfig` 不返回哈希，`SaveConfig` 回写整体配置时也不会触碰 `web` 命名空间——否则前端把不含哈希的配置整体回存会把口令清空，或把哈希泄露到浏览器。
- `config_local.json` 本就不参与云备份与同步，符合 Path Persistence Rule 对"机器本地、敏感配置"的要求。
- 口令强度：8–128 字符，允许任意可打印字符（含空格），不做字符类要求。
- 登录校验：常量时间比较；失败返回 401；同 IP 每分钟最多 10 次尝试；PBKDF2 校验本身约数百毫秒，天然拖慢暴力破解。

#### 4.4 页内修改口令

两个 Web 专属方法（`app_web.go`）：

| 方法 | 入参 | 返回 | 行为 |
|---|---|---|---|
| `GetWebAccessSettings` | 无 | `{ source: "none"\|"file"\|"env"\|"stored", configured: bool, loopbackOnly: bool, tls: bool }` | 用于渲染设置页与页面顶部横幅；不返回哈希 |
| `SetWebAccessToken` | `currentToken string, newToken string` | `error` | 校验 `currentToken` → 校验新口令强度 → 生成哈希 → 写 `config_local.json` → 使**其它**会话失效（当前会话保留） |

约束：

- 需要已登录会话；且必须重新输入当前口令，防止"borrowed session"直接改口令。
- 当高优先级来源（环境变量 / 文件）存在时返回明确错误，前端已先行禁用表单。
- 请求若是**非 loopback 且非 TLS**，允许执行但前端必须弹出"当前连接未加密，新口令将以明文经网络传输"的二次确认。
- 日志仅记录 `web access token change completed`，不记录口令或哈希（遵循 AGENTS.md Logging Rule）。
- 这是配置变更：按 AGENTS.md Configuration Documentation Sync Rule，必须在同一提交更新 `docs/config.md` / `docs/config_zh.md`。

#### 4.5 会话

- `POST /api/session` 成功后生成 32 字节随机会话 ID，服务端内存保存（单进程，重启即失效，用户需重新登录，可接受）。
- Cookie：`skillflow_session`；`HttpOnly`；`SameSite=Strict`；`Path=/`；12 小时滑动过期；当请求携带 `X-Forwarded-Proto: https` 时附加 `Secure`。
- CSRF：`SameSite=Strict` 已阻断跨站携带；`/invoke` 与 `/api/upload` 额外要求 `Content-Type: application/json` / `multipart/form-data`（现有客户端已满足）。
- 口令与会话 ID 不得出现在日志中。

### 5. 方法暴露集合：以"拒绝名单"保证功能对齐

为了"功能与 Windows / macOS 完全一致"，Web 形态采用**拒绝名单**而不是在白名单上做加法：

```text
web 可调用 = App 全部导出方法 − 拒绝名单
```

| 分类 | 方法 | 处理 |
|---|---|---|
| 业务方法 | `daemonAppMethodAllowlist` 的 93 个 | 原样暴露 |
| UI 进程本地业务方法 | `AddCustomAgent`、`RemoveCustomAgent`、`CheckAppUpdate`、`ExportPrompts`、`ExportPromptsByNames`、`GetAllModulePushTargets`、`GetMemoryPushConfig`、`GetMemoryPushStatus`、`GetModuleMemory`、`GetModulePushTargets`、`GetSkippedUpdateVersion`、`ListCloudFiles`、`PromptRootDir`、`PushAllMemory`、`PushMemoryToAgent`、`SaveModulePushTargets` | 原样暴露 |
| 只读壳信息 | `GetAppVersion`、`GetAppDataDir`、`GetLogDir` | 暴露（Settings 页需要，数据来自服务端） |
| 对话框耦合 | `PrepareImportPrompts`、`ImportPrompts`、`ExportPrompts*` | `ExportPrompts*` 仍暴露但 Web 前端改调 `ExportPromptsToBytes`；`PrepareImportPrompts` / `ImportPrompts` 不暴露 |
| 壳方法 | `OpenURL`、`OpenPath`、`OpenFolderDialog`、`OpenMemoryInEditor`、`OpenLogDir`、`OpenGitBackupDir`、`OpenAppDataDir`、`DownloadAppUpdate`、`ApplyAppUpdate`、`GetBackendClientConfig` | 不暴露（前端由 `lib/shell.ts` 在浏览器内实现或降级，见第 7 节） |
| 测试/问候 | `Greet`、`DaemonTestEcho`、`DaemonTestJoin` | 不暴露 |

**自动保障**：增加一个 `-tags server` 下的单元测试，用反射枚举 `*App` 全部导出方法，断言每个方法要么在 Web 可调用集合中，要么在显式拒绝名单中并带有注释。今后任何人新增 `App` 方法时，如果既没有归入拒绝名单也没有评估，测试失败——这是"功能对齐不会随迭代腐化"的机制。`daemonAppMethodAllowlist` 保持不变，桌面路径不受影响。

### 6. 功能对齐矩阵（Windows / macOS ↔ Web）

原则：凡是"数据在用户本机"的能力，Web 下通过**上传 / 下载 / 服务端目录浏览**桥接，保证用户最终能完成同样的任务。所有项都在第一期交付。

| 能力 | 桌面实现 | Web 实现 | 新增后端方法 |
|---|---|---|---|
| 导入本地 skill 文件夹 | `OpenFolderDialog` → `ImportLocal(dir)` | ① 服务端目录：`<ServerDirectoryPicker>` 选服务器上的目录 → `ImportLocal(dir)` 不变；② 从用户电脑上传：选文件夹（`webkitdirectory`）/ 拖拽文件夹（`webkitGetAsEntry` 递归）/ zip → `/api/upload` → 同一 `ImportLocal(dir)` | `ListServerDirectory` |
| 拖拽文件夹到 Dashboard 导入 | 依赖 Wails 注入的 `file.path` | 同上 ②：拖入文件夹 → 递归读取 → 上传 → 导入；进度条与桌面端一致 | 复用 `/api/upload` |
| 导入 prompt（JSON） | 后端 `OpenFileDialog` → `PrepareImportPrompts()` | 前端 `<input type="file">` 读取 JSON → `PrepareImportPromptsFromUpload(data)`；冲突预览、覆盖选择、取消流程不变 | `PrepareImportPromptsFromUpload` |
| 导出 prompt | 后端 `SaveFileDialog` → `ExportPromptsByNames` | `ExportPromptsToBytes(names)` 返回 JSON → 浏览器 Blob 下载，文件名规则不变 | `ExportPromptsToBytes` |
| 导入 subagent 目录 | `OpenFolderDialog` → `ImportSubagentsFromDir(dir)` | ① 服务端目录；② 上传目录 / zip → 同一 `ImportSubagentsFromDir(dir)` | 复用 `/api/upload` |
| Settings 中选择路径（`RepoCacheDir`、agent 的 `ScanDirs` / `PushDir` / `AgentsDir` / `MemoryPath`） | `OpenFolderDialog(currentPath)` | `<ServerDirectoryPicker>`：路径输入框 + 子目录列表 + 快捷书签（DataDir / SkillsDir / AgentsDir） | `ListServerDirectory` |
| 浏览 GitHub / 反馈链接 | `runtime.BrowserOpenURL` | `window.open(url, '_blank', 'noopener')` | 无 |
| 打开 skill / memory / 日志 / 备份 / 数据目录 | `runtime.BrowserOpenURL` / 资源管理器 | 复制**服务端路径**到剪贴板 + toast「已复制服务端路径」 | 无 |
| 在编辑器中打开 memory | `OpenMemoryInEditor` | 隐藏入口（Memory 页自带内置编辑器，可直接编辑保存） | 无 |
| 查看版本 / 数据目录 / 日志目录 | Wails 绑定 | `backendClient.invoke` 调用同名方法 | 无 |
| 应用内检查更新 | `CheckAppUpdate` / `CheckAppUpdateAndNotify` | 一致：显示新版本提示 + 发布页链接 | 无 |
| 应用内下载并安装更新 | `DownloadAppUpdate` / `ApplyAppUpdate` | **有意差异**：headless 服务端不能可靠地自替换二进制；改为提示"服务端模式请下载新版本二进制后重启服务"。见「有意差异」 | 无 |
| 复制到剪贴板 | `runtime.ClipboardSetText` | 已有浏览器降级链（`navigator.clipboard` / `execCommand`），非 HTTPS 下也能用 | 无 |
| 实时事件（同步进度、备份、更新） | Wails `EventsOn` | `fetch('/events')` 逐行读 ndjson，复用 `subscribeToEvents` | 无 |
| 其余全部业务（星标仓库、推送 / 拉取 agent、分组、memory、云备份与恢复、云文件列表、自定义 agent、代理测试…） | 经网关 `/invoke` | 原样可用 | 无 |

`ListServerDirectory` 的边界：只返回目录项（不返回文件内容），接受绝对路径；对不存在的路径返回空列表而非错误（便于输入框边输入边补全）；不限制只能浏览 DataDir——因为 Settings 允许把 agent 目录配置到任意位置。这是单管理员工具的预期行为，与桌面端对话框可以浏览全盘一致。

上传约束（`/api/upload`）：

- `multipart/form-data`；字段 `kind` 取 `directory` | `zip`；每个文件字段名携带相对路径（`webkitdirectory` 的 `webkitRelativePath` 或拖拽递归得到的路径）。
- 单次上传总大小上限 256MB，请求体超限直接 413；超出时前端提示改用 zip 或服务端目录方式。
- 服务端写入 `<DataDir>/runtime/uploads/<uploadID>/`；相对路径做 `filepath.Clean` + 前缀校验，拒绝 `..`、绝对路径、符号链接条目（zip-slip 防护）。
- 返回 `{ uploadID, dir }`，前端随后调用现有 `ImportLocal(dir, category)` / `ImportSubagentsFromDir(dir, source)`。
- 导入完成（无论成败）后由服务端清理该临时目录；进程启动时清理 `runtime/uploads/` 残留。
- 上传期间前端显示进度（`XMLHttpRequest.upload.onprogress`），与拖拽导入的即时反馈对齐。

### 7. 前端适配

新增壳能力适配层 `lib/shell.ts`，把 11 个直接引用 `wailsjs/go/main/App` 的文件改为依赖它，运行时根据 `window.go?.main?.App` 是否存在选择实现：

```ts
export const isWeb = !(window as any).go?.main?.App
export const shell = isWeb ? webShell : wailsShell
export const register: WailsEventRegister = isWeb ? createWebEventRegister() : EventsOn
```

| 壳方法 | `wailsShell`（桌面，1:1 转调现有绑定） | `webShell` |
|---|---|---|
| `OpenURL` | `App.OpenURL` | `window.open` |
| `OpenPath` / `Open*Dir` | `App.Open*` | 复制服务端路径 + toast |
| `OpenFolderDialog(defaultDir)` | `App.OpenFolderDialog` | 打开 `<ServerDirectoryPicker>`（Promise 返回路径或空串，与原生对话框签名一致） |
| `OpenMemoryInEditor` | `App.OpenMemoryInEditor` | 隐藏入口 |
| `GetAppVersion` / `GetAppDataDir` / `GetLogDir` | 现有绑定 | `backendClient.invoke` |
| `DownloadAppUpdate` / `ApplyAppUpdate` | 现有绑定 | 不提供；更新弹窗切换为"下载新版二进制"文案 |

其它前端改动：

- `backendClient.ts` 的 `getConfig` 在 web 下返回 `{ baseUrl: location.origin, token: '' }`（Cookie 鉴权），收到 401 时跳转登录页。
- `lib/wailsEvents.ts` 的 `WailsEventRegister` 保持不变，新增 `createWebEventRegister()`：`fetch('/events')` + `ReadableStream` 逐行解析 ndjson，断线后指数退避重连，重连成功后调用各页面已有的 `load()` 回调刷新状态。
- 新增 `lib/upload.ts`：目录递归读取、拖拽 `webkitGetAsEntry` 遍历、`FormData` 组装、进度回调；Dashboard 与 Subagents 页复用。
- 新增 `components/ServerDirectoryPicker.tsx`；Settings 与 Dashboard / Subagents 页的目录选择统一改为 `shell.pickDirectory(...)`。
- 新增 `pages/Login.tsx`：`POST /api/session`；未登录时所有业务请求 401 → 回到登录页。
- Settings 页新增「Web 访问」区块（仅 `isWeb` 显示）：显示口令来源、连接是否加密、是否仅本机；"修改访问口令"表单（当前口令 + 新口令 + 确认）。
- 模式探测在运行时完成，不需要构建期变量：`frontend/dist` 一份产物同时服务桌面端与 server 端，避免双构建矩阵。

### 8. 命令行参数、环境变量与数据目录

| 参数 / 环境变量 | 默认值 | 说明 |
|---|---|---|
| `--listen` / `SKILLFLOW_WEB_LISTEN` | `127.0.0.1:7390` | 监听地址 |
| `--data-dir` / `SKILLFLOW_DATA_DIR` | `appdata.Dir()` | 数据目录；`--data-dir` 通过设置 `SKILLFLOW_DATA_DIR` 生效，保证所有组件解析到同一目录 |
| `SKILLFLOW_WEB_TOKEN` / `--token-file` | 无 | 运维接管口令，见第 4 节；环境变量优先于 `--token-file` |
| `--allowed-origins` | 空 | 允许跨源的来源列表（一般留空，走同源）；PR2 随 CORS 收紧一起实现 |

`core/platform/appdata.Dir()` 的平台默认值：

| 平台 | 默认数据目录 |
|---|---|
| Windows | `%USERPROFILE%\.skillflow` |
| macOS | `~/Library/Application Support/SkillFlow` |
| Linux 及其它系统 | `~/.skillflow`（与 Windows 一致；此前非 Windows 平台一律落到 macOS 路径） |

任何平台都可用 `SKILLFLOW_DATA_DIR` 覆盖。这一修改不改变已持久化文件的格式，但 `docs/config.md` / `docs/config_zh.md` 中关于数据目录位置的说明需要同步补充 Linux。

### 9. 安全威胁模型

server 形态的信任边界从"本机 loopback"扩大到"网络"。明确一个前提：**通过鉴权的用户等价于以运行进程的身份 SSH 登录了服务器**——`SaveConfig` 可写任意路径的 agent 目录、`ImportLocal` 可读服务器任意目录、`ListServerDirectory` 可列任意目录、`TestProxyConnection` 会让服务器发起任意 URL 请求。对单用户自托管工具这是预期行为（与桌面端对话框可以浏览全盘一致），但要做到：

- 进程身份最小化：以专用低权限用户运行，只对 DataDir 与 agent 目录有写权限。
- 默认 loopback + 非 loopback 强制口令，防止"无意识暴露"。
- 公网访问必须经过 TLS 终止（反向代理或 Tailscale），文档给出 Caddy 三行配置示例；`GetWebAccessSettings().tls == false && !loopbackOnly` 时页面顶部显示"未加密连接"横幅。
- 安全响应头：`Content-Security-Policy: default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; connect-src 'self'`（上线前用实际页面校验）、`X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: no-referrer`。
- `/invoke` 请求体上限 8MB；`/api/upload` 上限 256MB。
- `GetConfig` 会把云备份凭据返回给浏览器（桌面端同样如此），在 TLS 下可接受；文档中明确提示。口令哈希**不**包含在 `GetConfig` 返回值中。
- 日志中不得出现口令、哈希、会话 ID、Cookie。

### 10. 打包与发布（只做二进制）

**构建**：

```bash
make build-server            # 当前平台
make build-server-linux      # CGO_ENABLED=0 GOOS=linux GOARCH=amd64
make build-server-linux-arm  # GOARCH=arm64
```

Makefile 新目标复用现有 `PROVIDER_BUILD_TAGS`（`provider_select`、`backup_<provider>`）与 `WAILS_SKIP_FLAGS`（build-plan.mjs）机制，流程为：`npm run build` → `go build -tags "server <provider tags>" -ldflags "-s -w -X main.Version=..."`。因为产物不再依赖 webkit，`go build` 即可完成交叉编译，无需 wails CLI。

**发布物**：GitHub Release 增加两个资产，与现有桌面安装包并列：

```text
skillflow-server_<version>_linux_amd64.tar.gz
skillflow-server_<version>_linux_arm64.tar.gz
  ├─ skillflow-server
  ├─ skillflow-server.service      # systemd unit 模板
  └─ README-server.md             # 启动、口令、反向代理、systemd 说明
```

运行依赖：`git`、`ca-certificates`（`core/platform/git/client.go` 通过 `exec.CommandContext(ctx, "git", ...)` 调用外部 git）。README 说明。

**systemd**：`Type=simple`、`EnvironmentFile=`、`Restart=on-failure`；进程处理 `SIGINT` / `SIGTERM`：停止 HTTP → 关闭网关 → 停止定时器 → 刷新日志。

**Docker**：不在交付范围。README 给出"容器内运行时需带 git、挂载数据目录与 agent 目录、以 `SKILLFLOW_WEB_TOKEN` 提供口令"的提示即可，不维护 Dockerfile。

**CI**：GitHub Actions 增加 `build-server` 矩阵（linux/amd64、linux/arm64）并附加到 release；`go test -tags server ./cmd/skillflow` 需要先 `npm run build` 生成 `frontend/dist`（`//go:embed` 要求目录存在）。

## 不破坏桌面端的保障措施

"功能与 Win/mac 一致"的前提是桌面端一个字节的行为都不能变。约束与机制如下：

| 风险点 | 保障机制 |
|---|---|
| Web 专属后端代码进入桌面包 | 全部放在 `app_web.go` / `main_server.go`（`server` 标签），默认构建不编译 |
| 抽取 `daemonHost` 改变 macOS helper 行为 | 纯等价重构：`initializeDaemonBackend` 改为调用 `startDaemonHost`，现有 `app_daemon_service_test.go`、`process_helper_test.go` 全部保留且必须全绿；macOS 真机验证 helper 启动 / UI 冷启动 / 事件转发 |
| 网关泛化改变桌面路径 | `StartService(statePath, handlers)` 签名与行为不变，内部委托给 `StartServiceWithOptions`，默认选项等价于旧行为（loopback、随机 token、`*` CORS、写 state 文件）；现有 `service_test.go` 不改一行 |
| 导入会话结构改动（支持内容版） | `promptImports` 新增可选 `content` 字段；`filePath` 路径的逻辑分支一字不改，桌面端仍走 `filePath` |
| 导出重构 | 抽出 `exportPromptsJSON(names) ([]byte, error)`；`ExportPromptsByNames` 改为调用它后写入用户选择的文件，行为不变 |
| `appdata.Dir()` 新增 Linux 分支 | 只增加 `case "linux"`；Windows / macOS 分支不动，`appdata_test.go` 保留并新增 Linux 用例 |
| 前端 `lib/shell.ts` 误改桌面行为 | `wailsShell` 必须是**逐字转调**现有 Wails 绑定；单测以 mock `window.go.main.App` 断言每个壳方法的入参与返回值原样透传；`isWeb` 判定有单测覆盖两种环境 |
| Web 前端代码进入桌面包 | 接受同一份 `dist` 含少量 web 死代码（体积增量很小）；换来的是无双构建矩阵、桌面前端源文件零分支——所有差异都收敛在 `lib/shell.ts` 内部 |
| 18 个 UI 本地业务方法在 daemonHost 下可用性 | `-tags server` 测试逐个调用（以临时数据目录）断言不 panic、不返回"服务未初始化"类错误 |
| 新增 `App` 方法遗漏评估 | 第 5 节的反射测试：任何未归类的导出方法都会让 `-tags server` 测试失败 |
| 回归验证门禁 | 每个 PR 合并前必须：`make build`、`make generate`（绑定文件无 diff）、`go test ./core/... ./cmd/skillflow`、`go test -tags server ./cmd/skillflow`、`npm run test:unit`、`npm run build`；macOS 与 Windows 各做一次手工冒烟（启动、导入、导出、推送、托盘 / 关窗） |

## 有意差异（唯一一处，需要知悉）

| 能力 | 桌面 | Web | 原因 |
|---|---|---|---|
| 应用内下载并安装更新 | 一键下载 → 替换二进制 → 重启 | 提示新版本 + 发布页链接，手动替换二进制后重启 | headless 服务端自替换需要处理文件锁 / 权限 / 进程管理器，收益低风险高。若后续确有需求，可在单独的后续方案中实现"下载到临时文件 → rename 替换 → 退出由 systemd 拉起" |

其余"打开目录 / 在编辑器中打开"类按钮在 Web 下变为"复制服务端路径"，这是远程场景下同一目标的等价达成，不算功能缺失。

## 实施计划

目标是一个完整交付，按可独立评审的 PR 拆分，全部合入后才算第一期完成。

| PR | 内容 | 验收 |
|---|---|---|
| PR1 后端入口与网关泛化 | `main.go` 拆分、`main_wails.go`（`!server`）、`main_server.go`（`server`）、`process_host.go`（`daemonHost`，daemon 进程改为复用）、`ServiceOptions`、`StartServiceWithOptions`（CORS 策略、静态资源 + SPA 回退、`/healthz`、请求体限制、优雅 `Shutdown`）、`appdata` Linux 分支 + `SKILLFLOW_DATA_DIR`、信号优雅关闭、`make build-server` / `make test-server`、CI 增加 server 构建测试步骤 | 桌面测试全绿；`-tags server` 下 `go test` 通过；`/healthz` 返回 200 |
| PR2 鉴权与口令 | `SessionStore`、`/api/session`、CORS 收紧、安全头、`websettings` 哈希、`GetWebAccessSettings` / `SetWebAccessToken`、`GetConfig` 隔离 `web` 命名空间 | fail-closed 四象限测试；哈希不出现于 `GetConfig`、日志；修改口令后旧会话失效 |
| PR3 文件桥接 | `/api/upload`、`ListServerDirectory`、`PrepareImportPromptsFromUpload`、`ExportPromptsToBytes`、导入 / 导出等价重构、zip-slip 防护、临时目录清理 | 桌面导入 / 导出行为不变（测试）；web 导入文件夹 / zip / 拖拽 / JSON 与桌面结果一致 |
| PR4 方法暴露集合与守护测试 | 反射枚举 + 拒绝名单测试；18 个 UI 本地方法在 daemonHost 下的可用性测试 | 新增未归类方法时测试失败 |
| PR5 前端适配 | `lib/shell.ts`、`createWebEventRegister`、`lib/upload.ts`、`ServerDirectoryPicker`、`Login` 页、Settings「Web 访问」区块、11 个文件改造、i18n 中英文案 | 桌面前端单测全绿且 `wailsShell` 透传测试通过；web 端功能对齐矩阵逐项手工验收 |
| PR6 打包与发布文档 | GitHub Actions 发布矩阵与 release 资产（`linux_amd64` / `linux_arm64` tar.gz）、`skillflow-server.service`、`README-server.md`；`docs/features*.md` 与 `README*.md` 的用户可见说明 | 产物在干净 Linux 上可运行 |

**第一期验收标准（全部满足）**：

- 在无图形界面的 Linux 上以单个二进制启动，`curl http://127.0.0.1:7390/healthz` 返回 200。
- 功能对齐矩阵逐项通过：skill / prompt / subagent 的导入（文件夹、拖拽、zip、JSON）、导出下载、分类管理、星标仓库、推送 / 拉取 agent、分组、memory 编辑与推送、云备份 / 恢复 / 云文件列表、自定义 agent、Settings 全部字段可保存、路径可选择、口令可修改、事件实时到达。
- 非 loopback 且无口令时拒绝启动；非 loopback 且有口令时未登录无法调用任何 `/invoke` 方法。
- 桌面端：`make build`、`make generate`（绑定文件无 diff）、全部测试通过；macOS 与 Windows 手工冒烟通过。

**后续可选增强**（不在第一期）：设置页"打开日志目录"在 Web 下改为在线查看最近 N 行日志（脱敏）；多会话管理；服务端自更新。

### 实施进度

| PR | 状态 | 说明 |
|---|---|---|
| PR1 后端入口与网关泛化 | 已完成（分支 `feat/headless-server-pr1`） | `go test -tags server ./cmd/skillflow` 通过；`CGO_ENABLED=0` 交叉编译 `linux/amd64`（约 28MB）与 `linux/arm64`（约 26MB）成功；用真实运行时冒烟：`/healthz` 200、SPA 深路由回退、同源 CORS、无 token 返回 401、非 loopback 且无口令时拒绝启动、`GetConfig` 经 `/invoke` 可用、日志不含 token。此时浏览器打开页面仍是 Wails 版前端，需等 PR5 的壳适配后才能在浏览器中操作 |
| 临时浏览器垫片（PR1 测试专用） | 已删除 | 当前前端在 `useEffect` 中调用 `EventsOn`，浏览器缺少 `window.runtime` 会同步抛错并卸载整棵 React 树导致白屏。垫片注入 `/__skillflow_dev_shim.js`。首版只覆盖 7 个 App 方法且事件为 noop；审计后补齐事件流、剪贴板、目录/路径、提示词导入导出等全部壳方法（详见下方"垫片覆盖审计"）。默认关闭，桌面构建完全不含；PR2/PR5 落地后删除 |
| PR2 鉴权与口令 | 已完成 | PBKDF2 哈希写入 `config_local.json.web.accessTokenHash`；HttpOnly 会话 Cookie、登录限流、安全头、页内改口令与会话失效；非 loopback 无口令拒绝启动 |
| PR3 文件桥接 | 已完成 | `/api/upload`（目录 / ZIP、256MB、zip-slip 防护）、`ListServerDirectory`、`PrepareImportPromptsFromUpload`、`ExportPromptsToBytes`、启动清理与导入后清理；桌面导入导出复用同一序列化 |
| PR4 守护测试 | 已完成 | `TestEveryAppMethodIsClassifiedForWeb` 反射枚举全部 App 方法并要求显式暴露或拒绝；`TestFrontendWailsImportsAreCentralized` 限制 Wails 直引只在壳边界 |
| PR5 前端适配 | 已完成 | `lib/shell.ts`、`createWebEventRegister`、`lib/upload.ts`、`ServerDirectoryPicker`、`Login`、Settings「Web 访问」区块；11 个直接引用 Wails 的页面已改走壳层；`npm run build` 与 117 个单测通过 |
| PR6 打包与发布 | 进行中 | `docs/server/` 提供 systemd unit 与 README；`build-release-server.mjs` 打包双架构 tarball；随本次发布附加到 GitHub Release |

### 垫片覆盖审计（2026-11-29）

对 `cmd/skillflow/frontend/src` 逐文件扫描 `wailsjs/go/main/App` 与 `wailsjs/runtime/runtime` 的导入，得到前端实际使用的壳方法集合，并与垫片实现逐一对照。审计结果已固化到 `TestDevShimCoversEveryFrontendShellMethod`：它直接读取前端源码，新增壳调用而未实现垫片时测试失败。

| 能力 | 桌面实现 | 垫片补齐后的 Web 行为 |
|---|---|---|
| 业务方法（约 100 个：`ListSkills`、`BackupNow`、`ResolveGitConflict` 等） | Wails 绑定 | 经 `backendClient` 走同源 `/invoke`，网关 allowlist 覆盖，行为一致 |
| `EventsOn` / `EventsOnMultiple` / `EventsOnce` | `runtime.EventsEmit` | `fetch('/events')` 读 ndjson，按事件名分发，回调收到与桌面一致的 JSON 字符串 payload；断线 2 秒重连 |
| `ClipboardSetText` | Wails clipboard | `navigator.clipboard.writeText`，非安全上下文回退 `execCommand('copy')` |
| `OpenFolderDialog` | 原生目录选择器 | 提示输入服务器上的目录路径（桌面路径在服务器上不存在） |
| `OpenPath` / `OpenLogDir` / `OpenAppDataDir` / `OpenGitBackupDir` | 系统文件管理器 | 复制服务器路径并明确提示无法通过浏览器打开，不再静默 reject |
| `OpenMemoryInEditor` | 系统编辑器 | 计算服务器上的 memory 文件路径并复制到剪贴板 |
| `PrepareImportPrompts` / `ExportPromptsByNames` | 原生文件选择框 | 输入服务器路径，经 server-only 方法 `PrepareImportPromptsFromPath` / `ExportPromptsToPath` 复用桌面同一套校验、会话和导出序列化 |
| `DownloadAppUpdate` / `ApplyAppUpdate` | Windows 桌面自更新 | 打开下载链接 / 提示手动替换服务器二进制（与 macOS 桌面同样不支持自动更新） |
| `GetAppVersion` / `GetAppDataDir` / `GetLogDir` / `GetBackendClientConfig` | Wails 绑定 | 注入服务端实际值 |
| `OpenURL` | 系统浏览器 | `window.open` |

剩余差距属于 PR2 / PR3 / PR5 的正式适配，不是垫片缺失：浏览器直接上传文件夹 / zip、服务端目录浏览控件、登录页与页内修改口令、前端彻底脱离 `wailsjs` 直引。`AGENTS.md` 已新增 Platform Parity Rule，要求后续所有特性与修复同时覆盖 Windows、macOS、Linux Web 三端。

## 文档同步清单（AGENTS.md 强制规则）

实施时必须在同一提交内更新：

| 文件 | 更新内容 |
|---|---|
| `docs/architecture/README.md` / `README_zh.md` | 修改不变量："SkillFlow remains a Wails desktop app with direct bindings, not a REST service" → 桌面端保持直接绑定；`server` 构建标签产出 headless HTTP 入口，复用同一传输适配层与 `/invoke` 协议；"Current transport entrypoints" 增加 server 角色 |
| `docs/architecture/runtime-and-storage.md` / `_zh.md` | "Wails Shell Constraints" 与 "Daemon and UI Runtime Split" 增加 server 形态；网关鉴权模型；Linux 数据目录；`runtime/uploads/` 临时目录 |
| `docs/architecture/layers.md` / `_zh.md` | 传输适配层增加 HTTP 入口与 `app_web.go`；`lib/shell.ts` 壳能力适配 |
| `docs/architecture/overview.md` / `_zh.md` | "If CLI or API entrypoints are added later..." 段落改为引用已实现的 server 入口 |
| `docs/features.md` / `features_zh.md` | 新增"Web / Headless 模式"章节：启动、登录、功能对齐矩阵、有意差异、修改访问口令 |
| `README.md` / `README_zh.md` | Highlights 增加"Headless Linux / 远程浏览器访问"；安装说明增加 Linux 二进制 |
| `docs/config.md` / `config_zh.md` | `config_local.json` 新增 `web.accessTokenHash` 字段（格式、含义、本地不同步）；数据目录在 Linux 上的位置；`SKILLFLOW_*` 环境变量 |
| `contributing.md` / `contributing_zh.md` | `make build-server`、`go test -tags server` |
| `AGENTS.md` | "Architecture" 段落中 "There is **no REST API**" 的表述修订；Commands 增加 `make build-server`；新增 Platform Parity Rule（特性与修复必须同时覆盖 Windows / macOS / Linux Web，新增 Wails 壳调用必须有 Web 对应实现与守护测试）；目录树无需变化 |
| `docs/plans/` | 实施时新增 `2026-11-29-headless-web-server-implementation.md` |

## 风险与对策

| 风险 | 影响 | 对策 |
|---|---|---|
| `pkg/runtime` 在无 Wails 应用时被调用 | 行为未定义或静默失败 | server 形态用拒绝名单 + 反射测试守住；`app.ctx == nil` 时事件转发不启动；CI 增加 `-tags server` 的测试与 `go vet` |
| 前端仍有未被发现的 `window.go` 直引 | web 下运行时报错 | 增加单测：扫描 `src/` 禁止 `wailsjs/go/main/App` 与 `wailsjs/runtime` 出现在 `lib/shell.ts`、`lib/backendClient.ts` 之外 |
| 18 个 UI 本地业务方法中有个别依赖 UI 态 | web 下调用失败 | PR4 逐个测试暴露；修复方式限定为"改用 `applyRuntime` 已注入的依赖"，不改桌面调用路径 |
| 大目录上传（数千小文件）慢或超时 | 导入体验差 | 提示改用 zip；服务端流式写盘不缓冲整包；前端显示进度 |
| 浏览器拖拽目录 API（`webkitGetAsEntry`）非标准 | 部分浏览器不可用 | 仅作为快捷方式；保留"选择文件夹"与"上传 zip"两条标准路径 |
| 事件流经反向代理被缓冲 | 实时事件延迟 | `/events` 响应设置 `X-Accel-Buffering: no`，文档说明关闭代理缓冲 |
| Linux 上 `appdata.Dir()` 改变默认路径 | 已手工部署的旧路径用户数据"消失" | 仅 Linux 分支生效，启动日志打印实际 DataDir；文档说明 |
| 配置中的路径在服务器与桌面间同步（`config_local.json` 本地保存） | 跨设备路径不一致 | 已有"同步文件存相对路径"规则兜底；文档提示服务器上的 agent 目录需单独配置 |
| `SaveConfig` 整体回存误伤 `web` 命名空间 | 口令被清空 | `web` 不进入 `AppConfig`；单测：`GetConfig` → `SaveConfig` 往返后哈希不变 |
| PR 范围过大 | 评审困难 | 按六个 PR 拆分，每个 PR 独立可测、可回滚 |

## 决策记录

| 日期 | 事项 | 决策 |
|---|---|---|
| 2026-11-29 | 默认端口 | `7390` |
| 2026-11-29 | 上传导入 | 第一期必须交付；Web 与 Windows / macOS 功能完全一致；不得破坏桌面端既有功能 |
| 2026-11-29 | 发布渠道 | 只做二进制（GitHub Release，linux amd64 / arm64） |
| 2026-11-29 | 页内修改口令 | 支持；哈希存 `config_local.json` 的 `web.accessTokenHash` |

**已知的唯一有意差异**：应用内自更新在 Web 下改为"提示 + 手动替换二进制"。若这一点也需要完全一致，请告知，我会把"服务端自更新（下载 → rename 替换 → 退出由 systemd 拉起）"并入第一期。
