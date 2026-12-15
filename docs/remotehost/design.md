# 远程主机与远程智能体托管设计文档

> 状态：已确认（纯 SSH/SFTP，全范围托管，远端单一状态真相源，MCP 统一配置推送）  
> 最后更新：2026-12-14

## 1. 背景与目标

当前 SkillFlow 仅支持管理当前本机上的智能体与数字分身，所有业务上下文隐式假设：
1. 目标智能体位于本机，直接以 `agentName`（如 `claude-code`）作为全局唯一标识；
2. 底层文件读写直接调用本机 `os.*`，技能安装默认通过本机软链接指向 `<AppDataDir>/skills/...`。

本方案通过纯 **SSH / SFTP** 为 SkillFlow 增加远程主机及远程智能体的端到端托管能力，覆盖全部 5 大资源域：**Skills、Memory、Subagents、MCP、Personas（数字分身）**，并保证：
- 零远端守护进程部署，支持 Linux / macOS / Windows SSH 远程主机；
- 跨控制端状态一致：远端主机 `<remoteHome>/.skillflow/managed_state.json` 作为远端托管状态的单一权威真相源，控制端本地仅存只读快照缓存；
- 敏感凭据（SSH 密码、私钥 PEM、私钥口令）严格通过 `core/platform/vault/` 加密保存，绝不明文落盘；
- 三端一致（Windows 桌面、macOS 桌面、Linux 无头 Web），不破坏单机默认体验。

---

## 2. 架构与模块边界

遵循 SkillFlow 现有 DDD 边界（`core/<context>/{app,domain,infra}`、`core/platform/`、`core/shared/`、`core/orchestration/`、`core/readmodel/`、`cmd/skillflow/`）：

```text
core/
  shared/
    targetkey/                 # 统一目标键 TargetRef(hostId + agentName) 与字符串键编解码
  platform/
    hostfs/                    # 宿主机文件系统抽象（LocalFS + SSHFS）
    sshclient/                 # SSH 拨号、连接池（Keepalive/Idle TTL）、ProxyJump、ssh-agent、TOFU 指纹校验
  remotehost/                  # 【新增限界上下文】远程主机拓扑、Vault 加密凭据、连接生命周期、远端探测、远端状态读写
    domain/
    app/
    infra/
      repository/              # hosts.json / hosts_secrets.sfenc / hosts_local.json / 本机快照缓存
      remotestate/             # 远端 ~/.skillflow/managed_state.json 原子读写与 revision 乐观锁
      probe/                   # 探测远端 OS、$HOME、已安装智能体与 Persona 平台根目录
  agentintegration/            # 扩展远程技能扫描/安装(copy)/卸载/拉取与远端安装记录对账
  memorycatalog/               # 扩展基于 HostFS 的远端 Memory/Rules 合并与覆盖推送
  subagentcatalog/             # 扩展基于 HostFS 的远端 Subagent 安装/卸载/预览/导入
  mcpcatalog/                  # 扩展基于 HostFS 的远端 MCP 无损合并与反向纳管（统一配置）
  personacatalog/              # 扩展支持 1 Persona -> N 宿主绑定（本机 + 多远程主机）与远端三方同步
  orchestration/               # 跨主机批量技能安装/卸载/同步与按目标串行化
  readmodel/                   # 跨主机聚合视图、离线快照降级与过期技能提示
cmd/skillflow/
  app_remote_hosts.go          # Wails + Headless Web 共享的远程主机 transport 方法
  app_daemon_service.go        # 全部远程方法注册到 daemonAppMethodAllowlist
```

---

## 3. 存储与真相归属（三层分离）

### 3.1 控制端 `<AppDataDir>`

```text
<AppDataDir>/
  hosts/
    hosts.json                 # [云同步] 远程主机拓扑配置、远端智能体清单、远端 Persona 绑定（不含密钥与本机路径）
    hosts_secrets.sfenc        # [云同步·Vault 加密] SSH 密码、私钥 PEM、私钥口令
    hosts_local.json           # [仅本机] 本机私钥文件路径覆盖、TOFU 信任指纹、最近延迟（*local.json 排除备份）
  cache/
    remote_hosts/
      <hostId>.json            # [仅本机缓存] 远端 managed_state.json 副本与最近一次探测快照
  runtime/
    mcp-backups/<hostId>/      # [仅本机] 修改远端 MCP 配置前的原始内容快照
    persona-backups/<hostId>/  # [仅本机] 写回覆盖远端 Persona 文件前的保护快照
```

### 3.2 远程主机 `<remoteHome>/.skillflow/`

```text
<remoteHome>/.skillflow/
  managed_state.json           # [远端单一真相源] Skills/Memory/Subagents/MCP/Personas 托管状态，绝不含密钥明文
```

- 写入采用同目录临时文件 + 原子 `rename`，并校验 `revision` 防多控制端并发覆盖。
- 控制端每次成功读取或更新远端状态后刷新 `cache/remote_hosts/<hostId>.json`，主机离线时 UI 直接回退展示本地缓存。

---

## 4. 核心数据模型

### 4.1 统一目标标识（`core/shared/targetkey`）

- `LocalHostID = "local"`
- 本机键：`agentName`（例如 `"claude-code"`），100% 兼容存量本机存储文件。
- 远程键：`"remote:<hostId>:<agentName>"`（例如 `"remote:h_7f3a9c2e:claude-code"`）。

### 4.2 远程主机模型（`core/remotehost/domain`）

- `RemoteHost`：`ID`, `Name`, `Tags`, `Enabled`, `SSH(Host, Port, User, AuthMethod, SSHConfigAlias, ProxyJump, ConnectTimeoutSec)`, `RemoteOS`, `RemoteHome`, `AutoSyncOnline`, `Agents([]RemoteAgentProfile)`, `PersonaRoots`, `PersonaBindings([]RemotePersonaBinding)`, `CreatedAt`, `UpdatedAt`。
- `RemoteAgentProfile`：区分主机内实例名 `Name` 与协议类型 `Kind`（`claude-code` / `codex` / `opencode` / `openclaw` / `antigravity` / `copilot` / `pi` / `deepseek-harness` / `custom`）。
- `AuthMethod`：`ssh_agent` | `ssh_config` | `local_key_file` | `vault_key` | `vault_password`。
- `ConnectionState`：`disconnected` | `connecting` | `connected` | `vault_locked` | `host_key_untrusted` | `auth_failed` | `unreachable`。

### 4.3 远端权威状态模型（`RemoteManagedState`）

包含：
- `SchemaVersion`, `Revision`, `UpdatedAt`, `UpdatedBy`
- `SkillInstalls[skillID][agentName] = { Mode("copy"), SkillName, ContentHash, InstalledAt }`
- `MemoryStates[agentName] = { Mode, AutoPush, LastPushedAt, LastPushedHash }`
- `SubagentInstalls[agentName] = []slug`
- `MCPStates[agentName] = { Mode, AutoPush, ManagedServers, LastPushedAt, LastPushedHash }`
- `PersonaStates[bindingKey] = { PersonaID, RemotePath, LastSyncedAt, LastSyncError, Files(baseHashes), Conflicts }`

---

## 5. 各业务域远程语义

1. **Skills**：远程安装固定 `copy` 模式（优先 tar-over-SSH 原子替换，无 `tar` 自动降级 SFTP 递归）；技能库强制更新时不阻塞离线远端，通过比对 `skill.ContentHash != remoteInstall.ContentHash` 标注 `outdated`，支持一键补推。
2. **Memory**：通过 `HostFS` 读写远端 `MemoryPath` 与 `RulesDir/sf-*.md`，完整保留 `<skillflow-managed>` 无损合并、接管与 Antigravity `always_on` frontmatter 语义。
3. **Subagents**：通过 `HostFS` 读写远端 `AgentsDir/<slug>.md`，支持批量安装、卸载、预览、反向导入回本地库。
4. **MCP**：统一使用控制端已就绪的 `ResolvedMCPServer`；推送前将远端原配置备份到本机 `runtime/mcp-backups/<hostId>/`，按 `AgentKind` 无损合并后原子写回远端，支持反向扫描与纳管。
5. **Personas**：1 个 Persona 支持同时绑定本机与多台远程主机；远端发现支持 Orca / OpenClaw / Hermes / Custom；远程三方同步在控制端内存中经 Vault 加解密敏感文件（Mirror 保持 `*.sfenc`，远端落明文，远端不存主密码），三方基准存于远端 `managed_state.json#personaStates`，多控制端交替同步无伪冲突。

---

## 6. 前端交互与平台一致性

- **我的智能体（ToolSkills）**：左侧栏升级为 `本机` + `远程主机` 两级分组导航，底部提供 `+ 添加远程主机`，离线主机展示缓存快照横幅与一键重连，远程路径提供复制而非打开本地目录。
- **统一分组选择器（GroupedTargetPicker）**：Skills / Memory / Subagents / MCP 四处分发弹窗复用，无远程主机时保持现有扁平样式，有远程主机时按主机分组并标注连接态、`copy`、`outdated`。
- **数字分身（Personas）**：支持按主机发现与纳管、详情页展示多宿主绑定列表（本机 + 远程）、支持跨主机绑定部署与分绑定冲突解决。
- **添加/编辑远程主机弹窗**：两步式向导（Step 1 连接认证 + TOFU 指纹确认，Step 2 自动探测远端智能体与 Persona 根目录）；Web 端支持 Vault 凭据与服务端目录选择器，满足三端一致。
- **事件流**：新增 `remote.host.status_changed`、`remote.op.progress`、`remote.op.completed`，桌面端与 Web 端 `GET /events` 同构投递。
