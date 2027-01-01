# HookCatalog（Hooks 管理模块）架构与设计文档

> **状态**：设计定稿（已按评审意见修订，进入实施）  
> **适用范围**：SkillFlow 桌面端（Windows / macOS）及无头服务端 Web（`-tags server`）

---

## 1. 背景与目标

在 AI Coding Agent 生态中，Hooks 已成为确定性治理、安全拦截与工作流自动化的核心原语（与概率性的 `CLAUDE.md` / `AGENTS.md` 提示词形成互补）。然而，各 Agent 的 Hooks 配置路径、Schema、事件命名与工具名均存在显著碎片化。

本模块为 SkillFlow 引入 **`hookcatalog`** 核心限界上下文，提供：
1. **统一抽象与跨 Agent 编译**：一份规范化 Hook 定义，自动编译下发至目标 Agent 原生配置。
2. **条目级无损合并（Surgical Reconcile）与漂移检测**：保留用户手写 Hook，仅增量更新与清理 SkillFlow 托管条目，并闭环处理 Adopt 收编与漂移冲突。
3. **Bundle-first 脚本管理与 Vault 加密**：支持随 Hook 同步的配套脚本目录与基于 `core/platform/vault` 的密文环境变量。
4. **本地全局 + RemoteHost SSH/SFTP 同步**：覆盖本机与远程开发主机，复用 `managed_state.json` 乐观锁。
5. **开箱即用安全预设、Starred Hook 仓库发现与 Dry-Run 沙箱测试**。

### 开源生态参考与核心借鉴

| 参考项目 | 借鉴机制 |
|---|---|
| `Ar9av/hook-factory` | 统一事件与语义工具能力匹配器（如 `shell` / `file_write`）+ 多 Agent 编译输出 |
| `barndog-ai/barndog-cli` | 集中维护配置并按目标工具原生格式非破坏性写入，不覆盖未托管配置 |
| `owayo/claw-hooks` | 托管脚本与统一执行模型，解决跨工具/跨项目路径复用 |
| `weykon/agent-hooks` / `cclayer` / `ggshield` | 自动探测与收编（Adopt）、安全护栏预设（防密钥泄漏/防高危命令） |
| `karanb192/claude-code-hooks` | Bundle 包化管理思想（配置 + 脚本目录一体分发） |

---

## 2. 目标 Agent 适配矩阵与能力边界

v1 覆盖 SkillFlow 全部内置 Agent（[defaults.go](../../core/agentintegration/domain/defaults.go)）与自定义 Agent，并明确标注**适配器成熟度、支持事件、支持 Handler 与阻断语义**：

| Agent | 默认全局 Hook 路径 | 原生格式 | 成熟度 | 支持 Handler | 阻断语义（Pre-tool） | 文本格式说明 |
|---|---|---|---|---|---|---|
| **Claude Code** | `~/.claude/settings.json` | JSON（`.hooks.<Event>[]`） | Verified | `command`, `http`, `prompt` | `exit 2` 或 stdout JSON `hookSpecificOutput.permissionDecision: "deny"` / Stop `decision: "block"` | 保留其余顶层字段，JSON 格式化写回 |
| **Custom** | 用户自定义 `hooksConfigPath` | 标准 Claude-compatible JSON | Verified | `command`, `http`, `prompt` | 同 Claude Code | Standard JSON Adapter |
| **Antigravity** | `~/.gemini/config/hooks.json` | JSON（顶层 named hook map，无 `"hooks"` 包装；`PreToolUse`/`PostToolUse` 分组、`SessionStart`/`Stop` 平铺） | Verified | `command` | **`exit 0`** + 严格 camelCase stdout JSON `{"decision":"deny"\|"continue","reason":"..."}`（非零退出 fail-open） | 完整保留未托管的顶层 named hook 与 `PreInvocation`/`PostInvocation` |
| **Codex** | `~/.codex/hooks.json` | JSON（`.hooks.<Event>[]`，`type`/`command`/`timeout`） | Verified | `command` | `exit 2` + `stderr` 或 stdout JSON `{"decision":"block","reason":"..."}` | 条目级无损（独立于 MCP `config.toml`，修改后在 Codex TUI `/hooks` 重新信任） |
| **OpenCode** | `~/.config/opencode/opencode.json` + `~/.config/opencode/plugins/` | 自动发现 TypeScript SDK 桥接插件（`event` 分发 `session.*`，顶层方法处理 `tool.execute.*`） | Verified（桥接层） | `command`, `http` | 桥接将 `exit 2` / `deny` 转为阻断异常；`session.idle` 通过 `client.session.prompt` 回注续跑（超时上限 600s） | 自动发现 `plugins/skillflow-hooks.ts`，不污染 `opencode.json` |
| **Copilot** | `~/.copilot/hooks/sf-managed.json` | JSON（`version: 1`，`.hooks.<camelCaseEvent>[]` 平铺数组，双 `bash`/`powershell` + `timeoutSec`） | Verified | `command` | `preToolUse` stdout JSON `hookSpecificOutput.permissionDecision: "deny"` | 独立托管分片写入与清理 |
| **OpenClaw / Pi / DeepSeek Harness** | — | OpenClaw 为 Gateway JS/TS 钩子（`HOOK.md` + `handler.ts`）；Pi 为 TS 扩展（`extensions/*.ts`）；DeepSeek Harness 无声明式全局 Hook | Unsupported | — | 不支持 | 能力矩阵标记为不支持，UI 明确标注“无阻断保护” |

> **说明**：
> - **安全预设阻断力矩阵**：内置安全预设（`Secret Guard`、`Dangerous Shell Guard`）均自动识别目标协议——在 Antigravity 下输出严格 protojson `{"decision":"deny","reason":"..."}` + `exit 0`，在 Claude Code / Custom / Codex / Copilot / OpenCode 下输出 `hookSpecificOutput.permissionDecision: "deny"` + `exit 2`；内置 `Auto Cross-Model Review Loop` 在 Antigravity 下输出 `{"decision":"continue","reason":"..."}` + `exit 0`，在 Claude Code / Codex / OpenCode 下输出 `stderr` + `exit 2`。对标记为 `Unsupported` 的 Agent（OpenClaw / Pi / DeepSeek Harness），UI 明确标示“无阻断保护”，避免错误安全感。

### 2.1 Canonical Event → 各 Agent 事件映射矩阵

| Canonical Event | Claude Code / Custom | Antigravity | Codex | Copilot | OpenCode (Bridge SDK) |
|---|---|---|---|---|---|
| `session_start` | `SessionStart` | `SessionStart` (flat) | `SessionStart` | `sessionStart` (flat) | `event: session.created` |
| `session_end` | `SessionEnd` | — (`unsupported_event`) | `SessionEnd` | `sessionEnd` (flat) | `event: session.deleted` |
| `user_prompt_submit` | `UserPromptSubmit` | — (`unsupported_event`) | `UserPromptSubmit` | `userPromptSubmitted` (flat) | `chat.message` |
| `pre_tool_use` | `PreToolUse` | `PreToolUse` (grouped) | `PreToolUse` | `preToolUse` (flat) | `tool.execute.before` |
| `post_tool_use` | `PostToolUse` | `PostToolUse` (grouped) | `PostToolUse` | `postToolUse` (flat) | `tool.execute.after` |
| `permission_request` | `PermissionRequest` | — (`unsupported_event`) | `PermissionRequest` | — (`unsupported_event`) | `permission.ask` |
| `stop` | `Stop` | `Stop` (flat) | `Stop` | — (`unsupported_event`) | `event: session.idle` |
| `error` | `PostToolUseFailure` | — (`unsupported_event`) | — (`unsupported_event`) | `errorOccurred` (flat) | `event: session.error` |

---

## 3. DDD 架构与目录规划

严格遵循仓库分层规范（业务逻辑置于 `core/`，不向根目录或 `cmd/skillflow/` 子目录放置业务逻辑）：

```text
core/
  hookcatalog/
    domain/
      hook.go              # Hook, HookEvent, HookMatcher, HookHandler, AgentHookOverride, CapabilityMatrix, 校验与签名算法
      presets.go           # 内置预设（Secret Guard / Dangerous Shell / Auto-Format / Notify / Auto Cross-Model Review Loop）
      push_config.go       # PushConfig, PushState, ManagedSignature, Conflict, CompatibilityWarning, DryRunResult
      errors.go            # 领域错误定义
    app/
      service.go           # CRUD, 预设导入, 脚本读写/上传, Adopt 收编, Push/Sync/Prune, Dry-Run 沙箱
      port/
        repository/
          repository.go    # HookCatalogRepository 接口
        gateway/
          adapter.go       # AgentHookAdapter 接口与 ReconcileRequest/Result 契约
    infra/
      repository/
        filesystem_repo.go # <AppDataDir>/hooks/ 与 hooks_local.json 读写 + Vault secrets.sfenc（AAD 相对路径）
      discovery/
        repo_scanner.go    # 仓库目录扫描（识别 hook.json bundle 与 hooks.json / .claude/settings.json）
      adapters/
        registry.go        # Adapter 路由注册表与能力矩阵查询
        reconcile.go       # 通用签名比对、漂移相似度检测、ForceOverwrite 计划器
        json_hooks.go      # Claude / Codex / Standard 适配器（复用 configfile.WithPathLock）
        antigravity.go     # Antigravity 官方 named-hook JSON 适配器（grouped PreToolUse/PostToolUse + flat SessionStart/Stop）
        copilot.go         # GitHub Copilot CLI 官方 version:1 flat 适配器（双 bash/powershell + timeoutSec）
        opencode.go        # OpenCode 自动发现桥接插件生成器（event hook + functional hooks + session.idle 续跑）
  agentintegration/        # AgentProfile 扩展 HooksConfigPath 字段与默认值
  config/                  # localAgentConfig 扩展 HooksConfigPath 持久化与默认值回填
  remotehost/              # RemoteAgentProfile/DiscoveredRemoteAgent 扩展 HooksConfigPath；RemoteManagedState 扩展 HookStates
  skillsource/             # 扩展 StarRepoKind 支持 "hook"
  orchestration/
    remote_hooks.go        # RemoteHost SFTP 脚本镜像与远程 managed_state.json（revision 乐观锁）协调
```

**跨上下文边界说明**：
- `core/hookcatalog/infra/discovery` 仅接收本地目录路径与仓库元信息进行扫描，不直接依赖 `core/skillsource`。
- 仓库列表查询由 `cmd/skillflow`（或 `core/orchestration`）从 `core/skillsource` 取得后交由 `hookcatalog` 扫描，避免发现逻辑双归属。

---

## 4. 领域模型与持久化规范

### 4.1 统一规范模型（Canonical Model）

- **Canonical Events (`HookEvent`)**：
  - `session_start`、`session_end`、`user_prompt_submit`、`pre_tool_use`、`post_tool_use`、`permission_request`、`stop`、`error`
- **双层 Matcher (`HookMatcher`)**：
  - `Capabilities []string`：语义能力标签（`shell`、`file_write`、`file_read`、`mcp`），编译时由各 Agent Adapter 自动展开为对应工具名正则：

| 语义能力 | Claude Code / Custom | Antigravity | Codex | Copilot | OpenCode (Bridge) |
|---|---|---|---|---|---|
| `shell` | `Bash` | `run_command` | `shell\|bash` | `shell\|bash` | `bash\|shell` |
| `file_write` | `Write\|Edit\|MultiEdit` | `write_file\|write_to_file\|edit_file\|replace_file_content\|multi_replace_file_content` | `fs_write\|file_edit` | `write\|edit` | `write\|edit` |
| `file_read` | `Read\|Grep\|Glob` | `read_file\|view_file\|grep_search\|find_by_name` | `fs_read` | `read` | `read\|grep\|glob` |
| `mcp` | `mcp__.*` | `mcp_.*` | `mcp__.*` | `mcp__.*` | `mcp_.*` |

  - `Pattern string`：原生正则透传（与 `Capabilities` 展开结果通过 `|` 组合）。
- **Handler (`HookHandlerType`)**：
  - `command`：执行终端命令或 `${HOOK_DIR}/scripts/...` 相对路径脚本。
  - `http`：HTTP Webhook 调用（支持 `URL`、`Headers` 与 `SecretHeaderKeys`）。不支持原生 `http` 的 Agent 跳过并标记 `unsupported_handler`（不静默降级为 curl）。
  - `prompt`：LLM 条件评估型 Hook（仅 Claude Code / Custom 原生支持；其余 Agent 跳过并标记 `unsupported_handler`）。
- **逃生舱 (`AgentOverrides`)**：
  - 允许按 Agent ID 覆盖 `event`、`matcher`、`command` 或 `enabled`。
  - **路径持久化约束**：`hook.json` 属于同步文件，`Command`、`Env`、`Headers`、`AgentOverrides` 禁止持久化机器特定绝对路径，脚本引用统一使用 `${HOOK_DIR}/...` 相对占位符；机器特定路径配置归入 `config_local.json` / `hooks_local.json`。
- **来源去重身份 (`LogicalKey`)**：
  - 来自 Git 仓库的 Hook 记录 `SourceRepoURL`、`SourceSubPath`，并按 Cross-Module Skill Identity Rule 派生规范逻辑键 `git:<repo-source>#<subpath>`。
  - 手动新建或 Adopt 导入的 Hook 使用 `local:<hook-id>` 或内容哈希键。

### 4.2 存储布局与路径持久化规则

严格遵守 `Path Persistence Rule` 与 `Secret Backup Encryption Rule`：

```text
<AppDataDir>/
  hooks/                        # Synced（自动命中备份非排除目录，随 Git / 云备份跨设备同步）
    index.json                  # Hook 元数据索引（仅存相对 ID/Slug，无绝对路径）
    <hook-id>/
      hook.json                 # Hook 完整定义（命令中引用 ${HOOK_DIR}/scripts/...）
      secrets.sfenc             # Vault 加密的 SecretEnv/SecretHeaders 密文（AAD = "hooks/<hook-id>/secrets.sfenc"）
      scripts/                  # 配套脚本目录
  hooks_local.json              # Local-only（自动命中 *local.json 排除规则，不入同步范围）
                                # - targets: map[agentName]LocalTargetPushState
                                #   - autoPush: bool（对齐 MCP autoPush 语义，默认 false）
                                #   - allowSecretPush: bool（是否允许将解密后的密文写入该 Agent 配置，默认 true；可关闭）
                                #   - selectedHookIds: []string（每 Agent 勾选列表；新设备拉取同步后默认空/opt-in）
                                #   - managedSignatures: []ManagedSignature（按 Agent 隔离的托管条目指纹，避免跨 Agent 误删）
                                #   - lastPushedAt, lastPushedHash, lastError（status 由运行时即时计算：neverPushed / pendingPush / synced / error / unsupported）
                                #   - warnings: []CompatibilityWarning (unsupported_event / unsupported_handler / vault_locked / secret_push_blocked / experimental_adapter)
```

---

## 5. 核心机制设计

### 5.1 Push 触发时机与状态流转（对齐 MCP）

- **状态定义**：
  - `neverPushed`：从未向该目标下发过 Hook。
  - `synced`：当前应下发 Hook 集合的内容哈希与 `lastPushedHash` 一致。
  - `pendingPush`：Hook 定义、启停状态、脚本或目标勾选发生变化，尚未同步至目标。
  - `error`：上次推送或写入失败。
- **触发时机**：
  - 每个本地/远程 Agent 目标均提供独立的 **`autoPush` 开关**（默认 `false`）及手动 **Push / Sync** 按钮。
  - 当开启 `autoPush` 时，保存/启停/删除 Hook 或修改勾选后，自动同步所有开启 `autoPush` 的本机目标及**当前已连接**的远程目标（不主动拨号离线主机）。
  - 新设备首次通过同步拉取 `hooks/` 后，本地 `hooks_local.json` 为空，所有目标默认 `autoPush: false`、勾选列表为空（opt-in），不会未经确认静默执行陌生 Hook。

### 5.2 无损合并（Surgical Reconcile）、Adopt 闭环与漂移检测

1. **零侵入与按 Agent 隔离签名**：
   - 不向目标 Agent 配置文件注入 `_managedBy` 等非标 JSON 字段。
   - 在 `hooks_local.json` 的 `targets[agentName].managedSignatures`（本机）或 `<remoteHome>/.skillflow/managed_state.json` 的 `hookStates[agentName].managedSignatures`（远程）中维护每 Agent 独立的 `ManagedSignature`（包含 `hookId`、`nativeEvent`、`matcher`、`handlerType`、`target`、`signature`，其中 `target` 已脱敏，绝不保存明文密文）。
2. **并发与原子写保障**：
   - 所有本地配置文件读写必须经过 `core/platform/configfile.WithPathLock(configPath, ...)`（与 `mcpcatalog` 共享同一进程内路径锁，避免同进程并发写互踩；远程主机同样在 `remote_hooks.go` 与 `remote_mcp.go` 共享 `remote-host:<hostId>:<path>` 锁）。
   - 写入统一通过 `configfile.WriteAtomicWithBackup` 落盘，降低写入撕裂风险；注意 `WithPathLock` 仅串行化 SkillFlow 进程内写入，无法阻止外部进程（如 Claude Code 自身）在读与替换之间并发修改，因此写前保留原子备份。
3. **Reconcile 与漂移冲突处理**：
   - 精确匹配 `managedSignatures` 的旧托管条目直接替换或移除（当 Hook 被取消勾选/禁用/删除时清理）。
   - 若某 `managedSignature` 精确匹配缺失，但目标文件中存在“同事件 + 同 matcher 或相似 command/url”的条目，判定为**用户手改漂移冲突（Drift Conflict）**：
     - 默认保留用户手改条目并上报 `conflicts`（跳过覆盖，防止重复执行或静默丢失手改）。
     - 用户在 UI 确认后，通过 `forceOverwrite: true` 覆盖接管并刷新签名。
4. **Adopt（收编）闭环**：
   - 支持扫描本机 Agent 配置（及预览远程 Agent 配置）中不在 `managedSignatures` 内的原生 Hook。
   - 一键 Adopt 时：
     1. 将该原生条目规范化导入 `hookcatalog`。
     2. **同步将该原条目的原始 `ManagedSignature` 登记到对应目标的 `managedSignatures`（并勾选该 Hook）**。
     3. 下次 Reconcile 时，原条目会被托管编译结果无缝原位替换，**彻底避免同一 Hook 双重执行**。

### 5.3 SecretEnv 投递边界、Vault 锁定与降级策略

- **明文落盘安全边界（显式披露）**：
  - Sync 根目录内密文始终以 `secrets.sfenc` 密文保存，AAD 绑定相对路径 `hooks/<hook-id>/secrets.sfenc`，支持跨设备恢复。
  - 下发至 Agent 原生配置文件（如 `~/.claude/settings.json` 或 `sf-hooks-manifest.json`）时，需将解密后的 `SecretEnv` / `SecretHeaders` 写入目标配置文件（位于 `AppDataDir` 之外、不受 Vault 保护，与 MCP/Persona 现状一致）。
  - **防护与可控开关**：
    - UI 在编辑含密文 Hook 及推送确认前显式展示明文落盘提示（远程主机额外提示“密文将写入远程主机磁盘”）。
    - 每个目标提供 `allowSecretPush` 开关（关闭时自动跳过含密文 Hook 并标记 `secret_push_blocked`）。
    - Vault 锁定或未初始化时，自动跳过声明了 `SecretEnvKeys` / `SecretHeaderKeys` 的 Hook 并标记 `vault_locked`，不阻断非敏感 Hook 同步。
- **能力降级**：
  - 若 Hook 使用目标 Agent 不支持的 `HookEvent` 或 `HookHandlerType`，跳过该条并记录 `unsupported_event` / `unsupported_handler` 诊断告警，其余兼容 Hook 正常下发。

### 5.4 OpenCode 共享桥接插件

- 在 `~/.config/opencode/plugins/` 下生成：
  - `sf-hooks-manifest.json`：由 SkillFlow 编译生成的标准化 Hook 规则清单（按 OpenCode SDK 事件分组）。
  - `skillflow-hooks.ts`：幂等的通用轻量级桥接插件，监听 OpenCode SDK 事件（覆盖 §2.1 中全部 8 个 Canonical Event 映射），按 matcher 匹配后通过子进程调用命令（或 fetch 执行 `http`），透传 `stdin` JSON，并将 exit code `2` 或 `permissionDecision: "deny"` 转为 `throw new Error(...)` 阻断工具执行。
- 在 `~/.config/opencode/opencode.json`（经 `WithPathLock`）的 `plugin` 数组中增删 `./plugins/skillflow-hooks.ts` 桥接条目，实现一键启用与无残留回收（清空规则时同步删除 `sf-hooks-manifest.json` 与 `skillflow-hooks.ts`）。

### 5.5 跨平台脚本执行与 RemoteHost SSH/SFTP 同步

- **跨平台脚本执行**：
  - 优先在命令中显式指定解释器（如 POSIX `sh "${HOOK_DIR}/scripts/..."` 或跨平台命令，Windows 可配置 `pwsh` / `powershell` / `cmd`）。
  - 远程同步脚本时仅在非 Windows 远程主机（`remoteOs != "windows"`）对脚本执行 `0755` 可执行权限设置；Windows 远程主机保持正常文件写入而不依赖 POSIX exec 位。
- **RemoteHost SSH/SFTP 协调（`core/orchestration/remote_hooks.go`）**：
  - 复用 `core/remotehost`、`hostfs.FS` 与 `remotestate.Update`：
    - 将启用且含 `scripts/` 的 Hook Bundle 通过 `hostfs.FS` 同步至 `<remoteHome>/.skillflow/hooks/<hook-id>/scripts/`，并自动清理远端过期脚本（无脚本或删除 Hook 时自动回收远端目录）。
    - 编译远程配置时将 `${HOOK_DIR}` 展开为远程绝对路径（按 `rfs.RemoteOS()` 拼接）。
    - 在 `<remoteHome>/.skillflow/managed_state.json`（权限 `0600`）中扩展 `hookStates: map[agentName]RemoteHookState`（包含 `autoPush`、`allowSecretPush`、`selectedHookIds`、`managedSignatures`、`lastPushedAt`、`lastPushedHash`、`lastError`、`warnings`），沿用 `EnsureMaps()` 兼容演进与 `revision` 乐观检查（`ErrRevisionConflict` 自动重试；注意 SFTP 上检查与原子替换非跨主机事务原子操作，属尽力而为的冲突检测）。

### 5.6 试运行执行器（受信任代码测试）

- **执行位置与安全边界**：始终在当前 SkillFlow daemon / server 宿主机临时目录执行（远程 Hook 同样在控制端宿主机以当前 Bundle `HOOK_DIR` 试运行，UI 明确提示）。**注意：临时目录与精简环境变量并非安全隔离沙箱**，命令可访问宿主机文件与网络（Web 模式下运行在服务端主机），仅用于测试受信任 Hook。
- **按 Handler 类型分治**：
  - `command`：在 `os.MkdirTemp("", "sf-hook-test-*")` 中执行，结束后自动清理；环境变量隔离（保留最小 `PATH`，Windows 额外保留 `SystemRoot` / `COMSPEC` / `PATHEXT` / `TEMP`，注入 `HOOK_DIR`、Hook `Env` 与已解锁的 `SecretEnv`）；超时硬上限 `min(timeoutSec, 30)s`（默认 10s）。
  - `http`：默认执行静态校验与请求预览（`executeHttp: false`）；仅当用户显式勾选“发送真实 HTTP 请求”时发出受超时限制的 POST 请求。
  - `prompt`：因 SkillFlow 无内置 LLM 通道，执行静态校验并返回展开后的 Prompt 渲染预览（标记 `simulated: true`）。
- **安全与审计**：
  - 返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`simulated`、`maskedSecretsCount`，并对输出中出现的已解锁 `SecretEnv` / `SecretHeaders` 明文值执行 `[REDACTED]` 脱敏掩码。
  - 每次 Dry-Run 均记录 `info` / `error` 审计日志（不含密文）；在 `-tags server` 模式下受 HTTP 会话鉴权保护，并实施服务端最小调用间隔防滥用限制。

---

## 6. 前端 UI 与三端一致性规范

- **页面入口**：侧边栏新增 `Hooks` 一级页面（与 `MCP`、`Memory`、`Subagents` 并列），路由 `/hooks`。
- **核心交互**：
  - 左侧列表：按 Category 筛选、关键词搜索、全局启停开关、**内置安全预设导入**、**从本机 Agent 扫描收编（Adopt）**、**从 Starred Hook 仓库发现导入**（同时在 `StarredRepos` 页面增加 `Hooks` 内置仓库分组）。
  - 右侧详情：
    - 基础信息、Canonical Event 与语义能力 Matcher 配置、Handler 编辑（`command` / `http` / `prompt`）、环境变量与 Vault 密文管理（附明文落盘安全提示）、`AgentOverrides` 配置。
    - **配套脚本管理**：脚本列表、只读/可编辑预览、新建/上传/删除脚本文件；Desktop 提供“打开脚本目录”按钮，Web 端通过 `shell.OpenPath` 复制服务端路径并明确展示 Web 端限制提示。
    - **Agent 分发矩阵（本地 + 远程主机）**：展示目标路径、成熟度徽章（Verified / Experimental / Unsupported）、`autoPush` 开关、`allowSecretPush` 开关、单目标 Push/Sync、Drift 冲突强制覆盖确认、以及兼容性/Vault 告警徽章。
    - **Dry-Run 试运行面板**：按事件预置 `stdin` JSON 模板、可选真实 HTTP 执行开关、输出与脱敏结果展示。
- **Settings 与 RemoteHostDialog 联动**：
  - 在 `Settings`（本地 Agent 配置）与 `RemoteHostDialog`（远程主机 Agent 配置）中增加 `Hooks Config Path` 编辑项。
- **Platform Parity**：
  - 全部新增后端业务方法注册至 `cmd/skillflow/app_daemon_service.go` 的 `daemonAppMethodAllowlist`，并通过 `TestEveryAppMethodIsClassifiedForWeb` 与 `TestFrontendWailsImportsAreCentralized` 校验。
  - 前端统一通过 `cmd/skillflow/frontend/src/lib/backend.ts` 与 `shell.ts` 调用，目录选择在 Web 端走 `ServerDirectoryPicker`，确保 Windows / macOS Desktop 与 Linux Headless Web（`-tags server`）三端一致。

---

## 7. 实施与同步收口清单

严格遵守 `AGENTS.md` 强制规则（功能实现与文档更新**同 commit 收口**）：

1. **核心领域与适配器**：实现 `core/hookcatalog/{domain,app,infra}`（含全部内置 Adapter、OpenCode 桥接生成器、签名与漂移 Reconciler、Vault 加密存储、内置安全预设库、Dry-Run 沙箱、仓库扫描发现器）及完备单元测试。
2. **跨上下文集成**：
   - `core/agentintegration` 与 `core/config` 扩展 `HooksConfigPath` 默认值与持久化。
   - `core/remotehost` 扩展 `RemoteAgentProfile.HooksConfigPath`、探针与 `RemoteManagedState.HookStates`。
   - `core/orchestration/remote_hooks.go` 实现远程 SFTP 脚本镜像、配置编译同步与 revision 乐观锁。
   - `core/skillsource` 扩展 `StarRepoKindHook = "hook"`。
3. **壳层绑定与 Web Parity**：实现 `cmd/skillflow/app_hooks.go`、扩展 `app_starred.go`、`app_daemon_service.go`、`web_parity_test.go` 与壳层测试。
4. **前端界面**：新增 `Hooks.tsx`、`lib/backend.ts` 封装、`App.tsx` 导航路由、`Settings.tsx` / `RemoteHostDialog.tsx` / `StarredRepos.tsx` 联动，补全中英文 i18n。
5. **文档同 commit 同步**：同步更新 `docs/features.md`、`docs/features_zh.md`、`docs/config.md`、`docs/config_zh.md`、`docs/architecture/README.md(_zh)`、`docs/architecture/contexts.md(_zh)`、`docs/architecture/runtime-and-storage.md(_zh)`、`README.md(_zh)` 及新增 `docs/agents/hooks_directory.md`。
6. **全量验证**：
   - `go test ./core/...`、`go test ./cmd/skillflow/...`
   - `go test -tags server ./core/...`、`go test -tags server ./cmd/skillflow/...`
   - `go vet -tags server ./cmd/skillflow/...`
   - 前端 `npm test` 与 `npm run build`。
