# SkillFlow 配置文件参考

> 🌐 **中文** | [English](config.md)

本文档说明 SkillFlow 持久化到磁盘的配置文件与元数据文件格式。

下文使用了 `<AppDataDir>` 与 `<RepoCacheDir>` 这类占位符：

- `<AppDataDir>`：`config.AppDataDir()` 返回的应用数据目录
  - Windows：`%USERPROFILE%\.skillflow`
  - macOS：`~/Library/Application Support/SkillFlow`
  - Linux 及其它系统：`~/.skillflow`
  - 设置环境变量 `SKILLFLOW_DATA_DIR` 会覆盖平台默认值；无头 server 构建通过该变量应用 `--data-dir` 参数
- `<RepoCacheDir>`：`config_local.json.repoCacheDir` 中保存的本地仓库克隆缓存根目录；默认为 `<AppDataDir>/cache/repos`

当前所有会参与同步的应用内容都固定保存在 `<AppDataDir>` 下。只有体积较大的收藏仓库 clone cache 可以单独迁移到本地专属的 `<RepoCacheDir>`。

## 快速概览

| 文件 | 作用 | 是否参与同步 |
|------|------|--------------|
| `config.json` | 共享的、可同步的安全配置 | 是 |
| `config_local.json` | 机器相关路径、敏感信息、Web 访问口令哈希和本地运行状态 | 否 |
| `star_repos.json` | 收藏仓库的身份元数据 | 是 |
| `star_repos_local.json` | 收藏仓库本地同步状态覆盖文件 | 否 |
| `prompts/<category>/<name>/prompt.json` | 提示词卡片元数据，如描述、关联图片和网页链接 | 是 |
| `subagents/<category>/<name>/subagent.json` | 导入/同步的子代理角色元数据（同目录包含 `agent.md`） | 是 |
| `meta/<skill-id>.json` | 每个已安装 Skill 的 sidecar 元数据 | 是 |
| `meta_local/<skill-id>.local.json` | 每个 Skill 的本地易变元数据覆盖文件 | 否 |
| `agent_installs_local.json` | 技能×智能体的托管安装记录（安装方式与时间） | 否 |
| `skill_update_backups/` | 强制更新覆盖前备份的本地已修改技能副本 | 否 |
| `memory/main.md`、`memory/rules/<name>.md` | 可同步的主记忆与模块记忆 Markdown 文件 | 是 |
| `memory/memory_local.json` | 本机专属记忆自动同步配置、模块启停与推送状态 | 否 |
| `mcp/servers.json` | MCP 服务结构定义与敏感键名声明（不含密钥明文） | 是 |
| `mcp/mcp_local.json` | 本机专属 MCP 敏感密钥值、自动同步策略与托管清单 | 否 |
| `hooks/index.json` | 可同步 Hook 元数据索引（仅存相对 ID/Slug） | 是 |
| `hooks/<hook-id>/hook.json` | 可同步规范化 Hook 定义（使用 `${HOOK_DIR}/scripts/...`，不含密文值） | 是 |
| `hooks/<hook-id>/secrets.sfenc` | 经 Vault 加密的 Hook 密文环境变量与请求头（AAD 为 `hooks/<hook-id>/secrets.sfenc`） | 是 |
| `hooks/<hook-id>/scripts/*` | 随 Hook 一同同步的配套脚本目录 | 是 |
| `hooks_local.json` | 本机专属每 Agent Hook 勾选、`autoPush`、`allowSecretPush` 与 `managedSignatures` | 否 |
| `vault.json` | 主密码加密库元数据（Argon2id 盐值与 KEK 封装后的 DEK，绝不保存主密码明文） | 是 |
| `personas/<id>/persona.json` | 可同步的数字分身元数据（平台、slug、名称、智能体、头像、可选同步规则，不含绝对路径） | 是 |
| `personas/<id>/files/**` | 数字分身双向同步镜像文件树（`AGENTS.md`、`SOUL.md`、`MEMORY.md`、`memory/**`、`skills/**` 及 `*.sfenc` 加密敏感配置） | 是 |
| `personas/<id>/sync_state_local.json` | 本机专属三方同步基准哈希表与待解决冲突记录 | 否 |
| `personas_local.json` | 本机专属平台扫描根目录与 `personaId -> localPath` 绑定关系 | 否 |
| `cache/viewstate/*.json`、`cache/backup_snapshot.json` | 本地派生 UI / 缓存快照与备份差异基线 | 否 |
| `runtime/*.json`、`runtime/helper.lock`、`runtime/mcp-backups/`、`runtime/hooks-backups/`、`runtime/uploads/` | 本地 daemon/UI 进程协调状态、MCP/Hooks 写入前备份及服务端上传暂存 | 否 |
| `logs/skillflow.log`、`logs/skillflow.log.1` | 后端有界滚动日志文件（单文件上限 1 MB） | 否 |

这个表描述的是文件职责。会参与同步的内容目录固定保存在 `<AppDataDir>` 下；而收藏仓库的 clone 数据则允许位于单独的本地 `<RepoCacheDir>`。

## `cache/viewstate/*.json`

路径：`<AppDataDir>/cache/viewstate/*.json`

这些文件保存只属于当前设备的派生状态，用于加快页面进入速度并减少重复目录扫描。典型内容包括已安装 Skill 卡片快照和智能体 presence 索引。

规则：

- 它们只是性能优化产物，不是权威真值。
- 必须从 `skills/`、`meta/`、智能体目录等现有真值层文件重建。
- 不能被云备份上传，也不能反向写回任何可同步元数据文件。
- 不同设备上的缓存内容不同是正常且无害的。

## `runtime/*.json`、`runtime/helper.lock`

路径：`<AppDataDir>/runtime/`

这些文件保存 daemon/UI 双进程在当前设备上的本地协调状态。典型文件包括 `helper-control.json`、`ui-control.json`、`daemon-service.json` 和 `helper.lock`。

规则：

- 文件里保存的是回环地址、随机 token 和 PID，只对当前设备、当前这次运行有效。
- `helper-control.json` 与 `helper.lock` 仍沿用历史文件名，但它们现在对应的是长期驻留的后台 `daemon` 进程宿主。
- 它们必须被排除在云备份、Git 同步和跨设备恢复之外。
- 如果旧版本曾把 `runtime/` 跟踪进 Git 备份，下一次推送时会自动清理掉。
- 在 SkillFlow 完全退出时可以删除；应用下次启动会自动重建。
- 在无头 server 构建中，只要未通过环境变量或文件传入口令（`SKILLFLOW_WEB_TOKEN` / `--token-file`），`daemon-service.json` 就会保存配置的监听地址和生成的随机 IPC token，并在优雅停止时删除；若通过 `SKILLFLOW_WEB_TOKEN` 或 `--token-file` 配置了口令则不会写入该文件（仅通过 `config_local.json` 的 `web.accessTokenHash` 配置口令时仍会写入随机 IPC token）。

## `config.json`

路径：`<AppDataDir>/config.json`

`config.json` 只保存可跨设备移动的安全配置，不应包含机器相关绝对路径或敏感凭据。

在真正加载配置之前，SkillFlow 会先执行 `core/platform/upgrade` 里的单次术语割接。旧版基于 `tools` 的键会被原地改写为新版基于 `agents` 的 schema，已经移除的旧字段 `skillStatusVisibility` 也会在启动时被原地删除，运行时代码只读取最新 schema。

### 示例

```json
{
  "defaultCategory": "Default",
  "logLevel": "info",
  "repoScanMaxDepth": 5,
  "skillInstallMode": "symlink",
  "agents": [
    { "name": "claude-code", "enabled": true },
    { "name": "codex", "enabled": true },
    { "name": "copilot", "enabled": true },
    { "name": "antigravity", "enabled": false },
    { "name": "pi", "enabled": true },
    { "name": "deepseek-harness", "enabled": true }
  ],
  "cloud": {
    "provider": "git",
    "enabled": true,
    "syncIntervalMinutes": 30
  },
  "cloudProfiles": {
    "git": {
      "bucketName": "",
      "remotePath": "skillflow/",
      "credentials": {
        "repo_url": "https://github.com/example/skillflow-backup.git",
        "branch": "main",
        "username": "alice"
      }
    }
  },
  "skippedUpdateVersion": "v1.2.3",
  "subagentSourceLang": ""
}
```

### 键说明

| 键 | 类型 | 作用 |
|----|------|------|
| `defaultCategory` | string | 导入或创建 Skill 时默认使用的分类。 |
| `logLevel` | string | 后端日志级别。可选值为 `debug`、`info`、`error`；非法值会被归一化为 `error`。 |
| `repoScanMaxDepth` | number | 扫描智能体目录与仓库时允许的最大递归深度。会被归一化到 `1-20` 范围内，默认值是 `5`。 |
| `skillInstallMode` | string | 技能安装到智能体的默认方式：`symlink`（软链接，默认）或 `copy`（拷贝）。**仅对新安装生效**；已有安装保持原方式，取消勾选后重新勾选可按当前方式重装。非法值归一化为 `symlink`。Windows 无法创建链接时自动降级为拷贝。 |
| `agents` | object[] | 只保存内置智能体的启用/停用状态。路径相关设置保存在 `config_local.json`。 |
| `agents[].name` | string | 内置智能体名，例如 `claude-code`、`codex`、`copilot`、`antigravity`、`opencode`、`openclaw`、`pi`、`deepseek-harness`。 |
| `agents[].enabled` | boolean | 该内置智能体是否在界面与扫描/推送流程中启用。 |
| `cloud` | object | 当前选中的云备份提供方及调度状态。 |
| `cloud.provider` | string | 当前激活的 provider 名称（`git`）。旧版非 Git 对象存储配置会在启动割接时自动清理。 |
| `cloud.enabled` | boolean | 是否启用云备份。 |
| `cloud.syncIntervalMinutes` | number | 自动备份间隔（分钟）。`0` 表示“仅在状态变更后备份”。 |
| `cloudProfiles` | object | 以 provider 名称（`git`）为键的同步安全配置。 |
| `cloudProfiles.<provider>.bucketName` | string | 保留字段；`git` 下为空。 |
| `cloudProfiles.<provider>.remotePath` | string | 规范化备份前缀（`skillflow/`）。 |
| `cloudProfiles.<provider>.credentials` | object | 允许同步的 Git 仓库配置项（`repo_url`、`branch`、`username`）。敏感凭据（如 `token`）会拆分到 `config_local.json`。 |
| `skippedUpdateVersion` | string | 用户在启动更新提示里选择“跳过此版本”后记录的应用版本号。 |
| `subagentSourceLang` | string | **我的子代理**的内置源语言。`""`（默认）表示自动跟随界面语言，`"en"` 固定英文仓库（`msitarzewski/agency-agents`），`"zh"` 固定中文仓库（`jnMetaCode/agency-agents-zh`）。持久化并随云备份同步。 |

对于内置智能体，`pushDir` 与 `scanDirs` 可以不同。Copilot 就是一个典型例子：SkillFlow 会把用户安装的 Copilot Skill 推送到 `~/.copilot/skills`，同时默认扫描共享个人 Skill 目录，以及本机存在时自动发现的 Copilot CLI 版本化 `builtin-skills` 目录。

### 会写入 `config.json` 的云配置键

只有下面这些凭据键会出现在 `config.json` 中：

| Provider | 保存在 `config.json` 的键 | 作用 |
|----------|---------------------------|------|
| `git` | `repo_url`, `branch`, `username` | 远端 Git 仓库地址、分支、可选的 HTTPS 用户名。 |

启动时，`core/platform/upgrade` 会自动清理已下线的对象存储条目（`aliyun`、`aws`、`azure`、`google`、`huawei`、`tencent`）。若旧版 `cloud.provider` 指向已移除的对象存储，启动割接会将其关闭，并在存在 `git` 配置时切至 `git`（否则清空）。

## `config_local.json`

路径：`<AppDataDir>/config_local.json`

`config_local.json` 保存机器相关路径、本地运行状态与敏感凭据。它会被明确排除在云备份和 Git 同步之外。

同一套启动割接逻辑也会在读取 `config_local.json` 之前，把旧版 `tools` 改写成新版 `agents`，并删除已废弃的 `autoPushTools` / `autoPushAgents` / `autoUpdateSkills` / `agentSkillManagement` 键。

### 示例

```json
{
  "repoCacheDir": "/Users/demo/Library/Application Support/SkillFlow/cache/repos",
  "launchAtLogin": true,
  "agents": [
    {
      "name": "claude-code",
      "scanDirs": [
        "/Users/demo/.claude/skills",
        "/Users/demo/.claude/plugins/marketplaces"
      ],
      "pushDir": "/Users/demo/.claude/skills",
      "memoryPath": "/Users/demo/.claude/CLAUDE.md",
      "rulesDir": "/Users/demo/.claude/rules",
      "agentsDir": "/Users/demo/.claude/agents",
      "mcpConfigPath": "/Users/demo/.claude.json",
      "custom": false,
      "enabled": true
    },
    {
      "name": "copilot",
      "scanDirs": [
        "/Users/demo/.claude/skills",
        "/Users/demo/.agents/skills",
        "/Users/demo/.copilot/pkg/universal/1.0.31/builtin-skills"
      ],
      "pushDir": "/Users/demo/.copilot/skills",
      "memoryPath": "/Users/demo/.copilot/copilot-instructions.md",
      "rulesDir": "",
      "agentsDir": "/Users/demo/.copilot/agents",
      "mcpConfigPath": "/Users/demo/.copilot/mcp-config.json",
      "custom": false,
      "enabled": true
    },
    {
      "name": "deepseek-harness",
      "scanDirs": [
        "/Users/demo/.dsh/skills",
        "/Users/demo/.agents/skills"
      ],
      "pushDir": "/Users/demo/.dsh/skills",
      "memoryPath": "/Users/demo/.dsh/AGENTS.md",
      "rulesDir": "",
      "agentsDir": "",
      "mcpConfigPath": "",
      "custom": false,
      "enabled": true
    },
    {
      "name": "my-custom-agent",
      "scanDirs": ["/Users/demo/work/my-agent/skills"],
      "pushDir": "/Users/demo/work/my-agent/skills",
      "memoryPath": "/Users/demo/work/my-agent/AGENTS.md",
      "rulesDir": "/Users/demo/work/my-agent/rules",
      "agentsDir": "/Users/demo/work/my-agent/agents",
      "mcpConfigPath": "/Users/demo/work/my-agent/mcp.json",
      "custom": true,
      "enabled": true
    }
  ],
  "cloudCredentialsByProvider": {
    "git": {
      "token": "ghp_xxx"
    }
  },
  "proxy": {
    "mode": "manual",
    "url": "http://127.0.0.1:7890"
  },
  "window": {
    "width": 1440,
    "height": 920
  },
  "web": {
    "accessTokenHash": "pbkdf2-sha256$210000$<salt-b64>$<derived-key-b64>"
  }
}
```

### 键说明

| 键 | 类型 | 作用 |
|----|------|------|
| `repoCacheDir` | string | 本机用于保存收藏仓库 clone cache 的绝对根路径。为空时会回退到 `<AppDataDir>/cache/repos`。 |
| `launchAtLogin` | boolean | 当前设备上桌面客户端是否将自身注册为开机/登录自启动项。仅本机保存（不参与云端/Git 备份同步），headless `-tags server` 服务端构建会忽略且保持该值不变。 |
| `agents` | object[] | 智能体路径配置，既包含内置智能体，也包含自定义智能体。 |
| `agents[].name` | string | 智能体标识名。 |
| `agents[].scanDirs` | string[] | 扫描该智能体外部 Skill 的本地目录列表。 |
| `agents[].pushDir` | string | 将 Skill 安装（软链接或拷贝）到该智能体时使用的目标目录。 |
| `agents[].memoryPath` | string | 智能体主记忆文件的本地路径，供 **记忆** 推送和 **智能体** 记忆预览使用。 |
| `agents[].rulesDir` | string | 智能体规则目录的本地路径，供记忆模块推送和预览使用。对于没有官方规则目录语义的内置智能体（如 Copilot、Pi、DeepSeek Harness），这里可以为空字符串。 |
| `agents[].agentsDir` | string | 智能体子代理（persona）目录的本地路径，供 **子代理** 安装以及 **智能体 → 子代理** 预览与管理使用。留空时回退到内置默认（`~/.claude/agents`、Antigravity 的 `~/.gemini/config/agents`、`~/.config/opencode/agents`、`~/.copilot/agents`）；自定义智能体留空则不作为子代理安装目标。 |
| `agents[].mcpConfigPath` | string | 智能体全局 MCP 配置文件的本地路径，供 **MCP** 分发/扫描及 **智能体 → MCP** 预览使用。内置智能体留空时回退到默认值（`~/.claude.json`、`~/.gemini/config/mcp_config.json`、`~/.codex/config.toml`、`~/.config/opencode/opencode.json`、`~/.copilot/mcp-config.json`、`~/.openclaw/openclaw.json`、`~/.pi/agent/mcp.json`）；自定义智能体留空则不作为 MCP 分发目标。DeepSeek Harness 没有官方 MCP 配置文件（使用 Cordis YAML overlay），默认留空，未手动配置路径时不作为 MCP 分发目标。 |
| `agents[].hooksConfigPath` | string | 智能体全局 Hooks 配置文件的本地路径，供 **Hooks** 分发、扫描与预览使用。内置智能体留空时回退到默认值（`~/.claude/settings.json`、`~/.gemini/config/hooks.json`、`~/.codex/hooks.json`、`~/.config/opencode/opencode.json`、`~/.copilot/hooks/sf-managed.json`、`~/.openclaw/openclaw.json`）；Pi 与 DeepSeek Harness 默认留空（不支持）。自定义智能体配置非空路径后使用 Claude 兼容 Standard JSON 适配器。 |
| `agents[].custom` | boolean | `true` 表示用户创建的自定义智能体，`false` 表示内置智能体。 |
| `agents[].enabled` | boolean | 每个智能体都会带上这个字段，但在 `config_local.json` 中它只对自定义智能体有实际意义；内置智能体的启用状态以 `config.json` 为准。 |
| `cloudCredentialsByProvider` | object | 以 provider 名称为键的敏感凭据集合。 |
| `cloudCredentialsByProvider.<provider>` | object | 某个 provider 的本地专属凭据键值表。 |
| `proxy` | object | 出站 HTTP 请求使用的本地代理设置。 |
| `proxy.mode` | string | 代理模式：`none`、`system`、`manual`。 |
| `proxy.url` | string | 手动代理 URL。仅在 `mode` 为 `manual` 时使用。 |
| `window` | object | 最近一次保存的窗口尺寸。只有保存过有效尺寸后才会出现。 |
| `window.width` | number | 窗口宽度（像素）。 |
| `window.height` | number | 窗口高度（像素）。 |
| `web` | object | 无界面 Linux 服务端 Web 访问配置（未设置前省略）。 |
| `web.accessTokenHash` | string | Web 访问口令的 PBKDF2-HMAC-SHA256 哈希（`pbkdf2-sha256$<iterations>$<salt-b64>$<derived-key-b64>`）。在 **设置 → 通用 → Web 访问** 修改口令时写入，明文口令永不落盘。 |

无界面服务端按以下顺序解析访问口令：`SKILLFLOW_WEB_TOKEN` → `--token-file` → `web.accessTokenHash` → 无。环境变量或口令文件存在时，页面内的修改表单会被禁用。非 loopback 监听在没有任何口令时拒绝启动。`SKILLFLOW_WEB_LISTEN` 修改监听地址，`SKILLFLOW_WEB_TLS=1` 将 Cookie 标记为 Secure，`SKILLFLOW_DATA_DIR` 覆盖数据目录。

### 只保存在 `config_local.json` 的云凭据键

下面这些键不会写入 `config.json`：

| Provider | 保存在 `config_local.json` 的键 | 作用 |
|----------|---------------------------------|------|
| `git` | `token` | HTTPS 访问令牌。 |

## `star_repos.json`

路径：`<AppDataDir>/star_repos.json`

`star_repos.json` 保存收藏仓库的一级分组（内置分组与用户自定义分组）、各分组下的二级分组，以及已收藏仓库及其可选 Markdown 笔记介绍。

旧版顶层数组格式（`[...]`）会在启动升级迁移（`core/platform/upgrade`）或云端恢复后自动原地重写为规范的对象格式 `{ "groups": [...], "repos": [...] }`。

### 示例

```json
{
  "groups": [
    {
      "id": "skill",
      "builtin": true,
      "subGroups": ["官方", "工具"]
    },
    {
      "id": "subagent",
      "builtin": true
    },
    {
      "id": "mcp",
      "builtin": true
    },
    {
      "id": "hook",
      "builtin": true
    },
    {
      "id": "custom-a1b2c3d4",
      "name": "开源项目",
      "builtin": false,
      "subGroups": ["前端", "AI"]
    }
  ],
  "repos": [
    {
      "kind": "skill",
      "subGroup": "官方",
      "note": "## 官方技能仓库\nAnthropic 官方维护的技能集合。",
      "url": "https://github.com/example/awesome-skills.git",
      "name": "example/awesome-skills",
      "source": "github.com/example/awesome-skills"
    },
    {
      "kind": "subagent",
      "url": "https://github.com/msitarzewski/agency-agents.git",
      "name": "msitarzewski/agency-agents",
      "source": "github.com/msitarzewski/agency-agents"
    },
    {
      "kind": "mcp",
      "url": "https://github.com/modelcontextprotocol/servers.git",
      "name": "modelcontextprotocol/servers",
      "source": "github.com/modelcontextprotocol/servers"
    },
    {
      "kind": "custom-a1b2c3d4",
      "subGroup": "AI",
      "note": "# 参考项目\n收藏用于查阅架构设计。",
      "url": "https://github.com/example/ai-toolkit",
      "name": "example/ai-toolkit",
      "source": "github.com/example/ai-toolkit"
    }
  ]
}
```

### 键说明

| 键 | 类型 | 作用 |
|----|------|------|
| `groups` | array | 一级收藏分组列表。内置分组（`"skill"`、`"subagent"`、`"mcp"`、`"hook"`）固定排在最前，随后是用户新增的自定义分组。 |
| `groups[].id` | string | 稳定的分组唯一标识：`"skill"`、`"subagent"`、`"mcp"`、`"hook"` 或自动生成的自定义分组 ID（如 `"custom-a1b2c3d4"`）。 |
| `groups[].name` | string | 自定义分组的用户显示名称；内置分组省略（由前端按语言本地化展示）。 |
| `groups[].builtin` | boolean | 是否为内置分组（`true`）或自定义分组（`false`）。内置分组不可重命名或删除。 |
| `groups[].subGroups` | string[] | 可选，该一级分组下维护的二级分组名称有序列表。 |
| `repos` | array | 所有分组下可同步的收藏仓库条目。 |
| `repos[].kind` | string | 所属一级分组 ID（`"skill"`、`"subagent"`、`"mcp"`、`"hook"` 或自定义分组 ID）。 |
| `repos[].subGroup` | string | 可选，在 `kind` 所属一级分组下的二级分组名称；为空或省略表示「未分组」。 |
| `repos[].note` | string | 可选，仓库的 Markdown 笔记介绍；为空时省略。 |
| `repos[].url` | string | 用户输入或系统内置的原始仓库地址。 |
| `repos[].name` | string | 便于展示的仓库名，通常是 `<owner>/<repo>` 或 `<group>/<subgroup>/<repo>`。 |
| `repos[].source` | string | 跨模块关联使用的规范化仓库源键，通常形如 `<host>/<repo-path>`。 |

运行时里的 `StarRepo.LocalDir` 仅对内置分组（`skill`、`subagent`、`mcp`、`hook`）根据当前 `config_local.json.repoCacheDir` 与仓库 URL 即时推导；自定义分组仓库属于轻量书签与笔记，不执行本地 git clone（`localDir` 为空）。`localDir` 不会写入可同步的 `star_repos.json`。

## `star_repos_local.json`

路径：`<AppDataDir>/star_repos_local.json`

这个仅本地文件用于保存每个收藏仓库变化频繁、且不应跨设备同步的同步状态。

### 示例

```json
{
  "repos": {
    "github.com/example/awesome-skills": {
      "lastSync": "2026-03-11T08:15:00Z",
      "syncError": "authentication failed"
    }
  }
}
```

### 字段说明

| 键 | 类型 | 说明 |
|----|------|------|
| `repos` | object | 以仓库 source 键（或 URL 兜底）为 key 的本地同步状态映射。 |
| `repos.<key>.lastSync` | string | 当前设备最近一次成功同步时间（RFC3339）。 |
| `repos.<key>.syncError` | string | 当前设备最近一次同步失败错误信息；为空时省略。 |

## `prompts/<category>/<name>/prompt.json`

路径：`<AppDataDir>/prompts/<category>/<name>/prompt.json`

每个提示词的正文保存在同级的 `system.md` 中，提示词卡片元数据则保存在 `prompt.json`。

### 示例

```json
{
  "name": "Review API",
  "description": "Review backend changes",
  "imageURLs": [
    "https://cdn.example.com/review-1.png",
    "https://cdn.example.com/review-2.png"
  ],
  "webLinks": [
    {
      "label": "PRD",
      "url": "https://docs.example.com/prd"
    },
    {
      "label": "Preview",
      "url": "https://preview.example.com/review"
    }
  ],
  "createdAt": "2026-03-15T13:00:00Z",
  "updatedAt": "2026-03-15T13:05:00Z"
}
```

### 字段说明

| 键 | 类型 | 说明 |
|----|------|------|
| `name` | string | 提示词名称。通常与提示词目录名一致，并在整个提示词库内保持全局唯一。 |
| `description` | string | 可选的简短描述，会显示在提示词卡片上。 |
| `imageURLs` | string[] | 可选的关联图片 URL。当前最多支持 3 条，且必须是 `http` 或 `https` URL。 |
| `webLinks` | object[] | 可选的结构化网页链接，会渲染为提示词卡片上的可点击胶囊。 |
| `webLinks[].label` | string | 链接展示文本。 |
| `webLinks[].url` | string | 点击卡片胶囊后打开的外部 URL。持久化时只允许 `http` 和 `https`。 |
| `createdAt` | string | 提示词创建时间（RFC3339）。 |
| `updatedAt` | string | 最近一次元数据更新时间（RFC3339）。 |

## `meta/<skill-id>.json`

路径：`<AppDataDir>/meta/<skill-id>.json`

每个已安装 Skill 都会有一个 sidecar JSON，文件名使用 `Skill.ID`，而不是 Skill 名称。

### 示例

```json
{
  "ID": "0f4b6f23-4f1e-4c56-a1fa-7fa0f7ce1234",
  "Name": "code-review",
  "Path": "skills/Engineering/code-review",
  "Category": "Engineering",
  "Source": "github",
  "SourceURL": "https://github.com/example/skill-collection.git",
  "SourceSubPath": "engineering/code-review",
  "SourceSHA": "8f3d4c2",
  "LatestSHA": "",
  "ContentHash": "content:9a1f…",
  "InstalledAt": "2026-03-10T09:30:00Z",
  "UpdatedAt": "2026-03-11T07:45:00Z"
}
```

### 键说明

| 键 | 类型 | 作用 |
|----|------|------|
| `ID` | string | 已安装 Skill 的稳定实例 UUID，同时也是元数据文件名。 |
| `Name` | string | Skill 目录名。 |
| `Path` | string | Skill 的本地目录路径。如果位于同步根目录内，会以正斜杠相对路径保存，例如 `skills/Engineering/code-review`。 |
| `Category` | string | 当前 Skill 所在的 SkillFlow 分类目录。 |
| `Source` | string | 安装来源类型。当前取值有 `github` 和 `manual`。 |
| `SourceURL` | string | Git 安装来源的原始仓库或来源地址；手动导入通常为空。 |
| `SourceSubPath` | string | 如果 Skill 来自仓库子目录，这里保存其仓库内相对路径。 |
| `SourceSHA` | string | 该 Skill 最近一次导入或更新时记录的提交 SHA。 |
| `LatestSHA` | string | 更新检测发现的最新 SHA。issue #104 后更新为强制即时应用，成功后即清空，通常为空。 |
| `ContentHash` | string | 库内副本的规范化内容指纹，导入/更新时记录。强制更新前用它检测用户本地修改：不一致时先把旧内容备份到 `skill_update_backups/` 再覆盖。旧版本升级时由启动割接回填。 |
| `InstalledAt` | string | Skill 首次导入到 SkillFlow 的时间。 |
| `UpdatedAt` | string | 最近一次修改元数据的时间，例如移动分类或完成更新。 |

### 重要说明

`meta/<skill-id>.json` 保存的是安装状态，不是 `SKILL.md` 里的 YAML frontmatter。像 `name`、`description`、`allowed-tools` 这类 frontmatter 字段仍然保存在 Skill 内容本身。

## `meta_local/<skill-id>.local.json`

路径：`<AppDataDir>/meta_local/<skill-id>.local.json`

这个文件用于保存当前设备本地、变化频繁且不应跨设备同步的 Skill 字段。

### 示例

```json
{
  "lastCheckedAt": "2026-03-11T08:00:00Z",
  "lastUpdateError": "local cache missing for repo: https://github.com/example/skill-collection.git",
  "lastUpdateErrorAt": "2026-03-11T08:00:05Z"
}
```

### 字段说明

| 键 | 类型 | 说明 |
|----|------|------|
| `lastCheckedAt` | string | 当前设备最近一次执行更新检查的时间。 |
| `lastUpdateError` | string | 最近一次强制更新失败的原因；下次更新成功即清除。技能详情对话框展示。 |
| `lastUpdateErrorAt` | string | 最近一次强制更新失败的时间。 |

## `agent_installs_local.json`

路径：`<AppDataDir>/agent_installs_local.json`

技能×智能体的**托管安装记录**，是"已安装到智能体"状态的唯一真相源（issue #104）。本地专属：文件名保持 `*local.json` 后缀以命中备份排除规则，不参与云备份与 Git 同步——安装是设备本地状态，云恢复到新设备后技能显示为未安装，由用户重新安装。

### 示例

```json
{
  "cutoverDone": true,
  "installs": {
    "0f4b6f23-4f1e-4c56-a1fa-7fa0f7ce1234": {
      "claude-code": { "mode": "symlink", "installedAt": "2026-12-11T10:00:00Z" },
      "codex": { "mode": "copy", "installedAt": "2026-12-11T10:00:00Z" }
    }
  }
}
```

### 字段说明

| 键 | 类型 | 说明 |
|----|------|------|
| `cutoverDone` | boolean | 一次性存量收编标记。首次启动割接把既有推送副本登记为 `copy` 安装后置 `true`；此后运行期对账**永不**把真实目录收编为托管安装，用户手动放入推送目录的内容始终是非托管的，不会被强制更新覆盖。 |
| `installs` | object | `skillID → agentName → 安装记录` 两级映射。 |
| `installs.<skillID>.<agentName>.mode` | string | 实际安装方式：`symlink`（软链接/junction）或 `copy`（拷贝）。Windows 降级或按智能体兼容矩阵降级时记录实际方式。 |
| `installs.<skillID>.<agentName>.installedAt` | string | 安装到该智能体的时间（区别于导入库的 `InstalledAt`）。 |

### 对账规则

读取安装状态与启动时，记录与文件系统互为校验：目标消失则删记录（推送目录根不存在时跳过，防外接盘未挂载误清）；托管软链接指向过期库路径（分类移动/重命名/存储迁移）则重建；无记录但链接指向本库该技能则收编；同名真实目录与指向外部的链接一律视为非托管。

## `skill_update_backups/`

路径：`<AppDataDir>/skill_update_backups/<技能名>-<时间戳>/`

强制更新检测到库内副本被用户本地修改（内容指纹与 `ContentHash` 不一致）时，覆盖前的旧内容备份。每个技能保留最近 3 份，自动清理。本地专属目录，已加入备份排除列表，不参与云备份与 Git 同步。

## `subagents/<category>/<name>/subagent.json`

路径：`<AppDataDir>/subagents/<category>/<name>/subagent.json`（同目录保存 `agent.md`）

保存每个已导入或同步的子代理角色可同步元数据。Markdown 正文与 YAML frontmatter 保存在同目录的 `agent.md` 中，两者均参与云备份与 Git 同步。

### 示例

```json
{
  "name": "frontend-architect",
  "displayName": "Frontend Architect",
  "description": "Designs scalable React and TypeScript architectures.",
  "color": "blue",
  "emoji": "🎨",
  "vibe": "Pragmatic, design-system minded",
  "source": "builtin",
  "sourceURL": "https://github.com/msitarzewski/agency-agents.git",
  "createdAt": "2026-12-11T10:00:00Z",
  "updatedAt": "2026-12-11T10:00:00Z"
}
```

### 字段说明

| 键 | 类型 | 说明 |
|----|------|------|
| `name` | string | 角色标识（slug），安装到智能体目录时对应 `<name>.md`。 |
| `displayName` | string | 从 frontmatter 或标题解析出的展示名称。 |
| `description` | string | 卡片与提示框中展示的简短角色简介。 |
| `color` | string | 可选的 frontmatter 强调色标记。 |
| `emoji` | string | 可选的 frontmatter 图标表情。 |
| `vibe` | string | 可选的 frontmatter 角色风格说明。 |
| `source` | string | 来源标识（`builtin`、`manual` 或 `starred`）。 |
| `sourceURL` | string | 来自内置合集或收藏仓库时的源仓库 URL；本地手动导入为空。 |
| `createdAt` | string | 首次加入子代理库的 RFC3339 时间戳。 |
| `updatedAt` | string | 最近一次更新元数据或内容的 RFC3339 时间戳。 |

## `memory/memory_local.json`

本地专用记忆配置，不参与云备份和 git 同步。

**路径：** `<AppDataDir>/memory/memory_local.json`

**Schema：**

```json
{
  "pushConfigs": {
    "<agentType>": {
      "mode": "merge" | "takeover",
      "autoPush": true | false
    }
  },
  "moduleStates": {
    "<moduleName>": {
      "enabled": true | false
    }
  },
  "pushState": {
    "<agentType>": {
      "lastPushedAt": "2026-03-21T10:00:00Z",
      "lastPushedHash": "<sha256-hex>"
    }
  }
}
```

**字段说明：**

| 分区 | 键 | 类型 | 说明 |
|------|----|------|------|
| `pushConfigs` | `<agentType>` | object | 各智能体推送配置 |
| `pushConfigs.<agent>.mode` | — | string | `"merge"`（合并）或 `"takeover"`（覆盖） |
| `pushConfigs.<agent>.autoPush` | — | bool | 该智能体在本地编辑后是否自动同步全部记忆 |
| `moduleStates` | `<moduleName>` | object | 单个模块记忆的本地全局状态 |
| `moduleStates.<module>.enabled` | — | bool | 该模块是否参与自动同步与默认的整智能体推送 |
| `pushState` | `<agentType>` | object | 各智能体最近推送记录 |
| `pushState.<agent>.lastPushedAt` | — | RFC3339 字符串 | 最近一次成功推送的时间戳 |
| `pushState.<agent>.lastPushedHash` | — | string | 最近一次实际推送到该智能体内容的 SHA-256 哈希 |

**说明：**

- 已不再持久化“按模块配置推送目标”的列表；手动批量推送里的选择仅存在于当前页面状态。
- `moduleStates` 属于本地 UI / 分发状态；如果某个模块还没有写入记录，SkillFlow 会为了兼容旧数据将其视为默认启用。
- 停用模块会把它排除在自动同步和默认整智能体推送之外，但手动批量推送仍可显式勾选它。
- 如果一次批量推送只推送了部分模块，`lastPushedHash` 会记录这次实际推送的快照，因此当本地记忆库比该快照包含更多模块时，该智能体仍会显示 `pendingPush`。

## `mcp/servers.json`

路径：`<AppDataDir>/mcp/servers.json`

保存所有 MCP 服务的可同步结构定义。凡是标记在 `secretEnvKeys` 或 `secretHeaderKeys` 中的敏感键，持久化时都会自动从明文 `env` / `headers` 字典中剥离，确保云备份与 Git 同步永不泄露密钥。

```json
{
  "servers": [
    {
      "name": "github",
      "description": "GitHub MCP",
      "enabled": true,
      "transport": "stdio",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {
        "GITHUB_API_URL": "https://api.github.com"
      },
      "secretEnvKeys": ["GITHUB_PERSONAL_ACCESS_TOKEN"],
      "createdAt": "2026-12-11T12:00:00Z",
      "updatedAt": "2026-12-11T12:00:00Z"
    }
  ]
}
```

| 键 | 类型 | 说明 |
|----|------|------|
| `servers[].name` | string | MCP 服务唯一名称，同时作为分发到目标配置文件中的服务键名。 |
| `servers[].description` | string | 可选的简短描述。 |
| `servers[].enabled` | boolean | 该 MCP 是否参与自动同步基线。 |
| `servers[].transport` | string | 传输协议：`stdio`、`http` 或 `sse`。 |
| `servers[].command` / `args` | string / string[] | `stdio` 模式的启动命令与参数数组。 |
| `servers[].env` | object | `stdio` 模式下允许跨设备同步的非敏感环境变量。 |
| `servers[].secretEnvKeys` | string[] | 需要在本机 `mcp_local.json` 中配齐后才允许推送的敏感环境变量键名列表。 |
| `servers[].url` | string | `http` / `sse` 模式的远程端点 URL。 |
| `servers[].headers` | object | 允许跨设备同步的非敏感请求头。 |
| `servers[].secretHeaderKeys` | string[] | 需要在本机 `mcp_local.json` 中配齐后才允许推送的敏感请求头键名列表。 |
| `servers[].createdAt` | string | MCP 服务条目创建的 RFC3339 时间戳。 |
| `servers[].updatedAt` | string | MCP 服务条目最近一次修改的 RFC3339 时间戳。 |

## `mcp/mcp_local.json`

路径：`<AppDataDir>/mcp/mcp_local.json`

仅本机保存的 MCP 密钥与分发状态文件（匹配 `*local.json`，排除在云备份与 Git 同步之外）。

```json
{
  "secrets": {
    "github": {
      "env": {
        "GITHUB_PERSONAL_ACCESS_TOKEN": "ghp_xxx"
      }
    }
  },
  "pushConfigs": {
    "claude-code": {
      "mode": "merge",
      "autoPush": true
    }
  },
  "pushState": {
    "claude-code": {
      "managedServers": ["github"],
      "lastPushedAt": "2026-12-11T12:05:00Z",
      "lastPushedHash": "<sha256-hex>"
    }
  }
}
```

| 分区 | 键 | 类型 | 说明 |
|------|----|------|------|
| `secrets` | `<serverName>.env` / `headers` | object | 当前设备本地配置的敏感环境变量与请求头真实值。 |
| `pushConfigs` | `<agentName>.mode` / `autoPush` | object | 各智能体的推送模式（`merge` 或 `takeover`）与自动同步开关。 |
| `pushState` | `<agentName>.managedServers` | string[] | 该智能体配置文件中由 SkillFlow 托管的 MCP 键名集合，用于无损合并时精准增删而不误伤用户手配条目。 |
| `pushState` | `<agentName>.lastPushedAt` / `lastPushedHash` | string | 最近一次成功推送时间与已托管集合的 SHA-256 快照。 |

## `vault.json`

路径：`<AppDataDir>/vault.json`

**主密码加密库（Master Password Vault，`core/platform/vault`）** 的可同步元数据文件。随 Git / 云备份同步到其他设备，以便使用同一主密码解锁并还原所有 `*.sfenc` 加密文件。主密码和明文 DEK **全程绝不落盘**，仅在解锁期间驻留于后台进程内存中。

```json
{
  "version": 1,
  "kdf": {
    "name": "argon2id",
    "time": 3,
    "memory": 65536,
    "threads": 4,
    "keyLen": 32,
    "salt": "<base64-16-bytes>"
  },
  "wrappedDek": "<base64-aes-256-gcm-ciphertext>",
  "nonce": "<base64-12-bytes>",
  "createdAt": "2026-12-13T12:00:00Z",
  "updatedAt": "2026-12-13T12:00:00Z"
}
```

## `personas/<id>/persona.json` 与 `personas/<id>/files/**`

路径：`<AppDataDir>/personas/<id>/`

**数字分身（Personas）** 的可同步镜像目录，覆盖 Orca bots、OpenClaw workspace、Hermes Agent profile 以及自定义分身目录。

- `persona.json` 记录 `id`、`platform`（`orca` | `openclaw` | `hermes` | `custom`）、`slug`、`name`、`description`、`avatar`、`agent`、可选 `syncRules`、`createdAt` 与 `updatedAt`，绝不保存机器相关绝对路径。
- `files/**` 按平台白名单镜像受管文件（**Orca** 同步 `SOUL.md`、`MEMORY.md`、`memory/**`、`skills/**`、`import/**` 与加密的 `.orca/bot-tools.json`，刻意排除由 Orca 按宿主机自动生成的 `bot.json`、`AGENTS.md`、`CLAUDE.md`；**OpenClaw** / **Hermes** / **自定义** 同步 `AGENTS.md`、`SOUL.md`、`MEMORY.md`、`memory/**` / `memories/**`、`skills/**` 等）。
- 平台策略标记为敏感的文件（如 Orca 的 `.orca/bot-tools.json`、Hermes 的 `config.yaml`）会经主密码加密库以 `AES-256-GCM` 加密后落盘为 `*.sfenc` JSON 信封（AAD 为 `persona:<id>:<relPath>`）。
- 运行时绝对路径投影软链（如 Orca 的 `.agents/skills/*` 与 `.claude/skills/*`）不进入镜像，在同步或恢复到目标主机时自动重建。

## `personas_local.json` 与 `personas/<id>/sync_state_local.json`

路径：`<AppDataDir>/personas_local.json` 与 `<AppDataDir>/personas/<id>/sync_state_local.json`

仅本机保存的数字分身本地状态（均匹配 `*local.json`，自动排除在云备份与 Git 同步之外）：

- `personas_local.json` 保存各平台扫描根目录 `platformRoots`（`orca`、`openclaw`、`hermes`）以及本机路径绑定 `bindings`（`localPath`、`hostBotId`、`autoSync`、`lastSyncedAt`、`lastSyncError`）。其中 `hostBotId` 记录当前主机 Orca `bot.json` 的本地 ID，便于在同路径重建 Bot 时识别为新实例并安全恢复云端镜像；`autoSync` 仅控制当前主机是否将该分身纳入自动同步（备份前采集、恢复后应用与 **立即自动同步**，默认 `true`，不影响单个分身手动同步）。默认路径按操作系统自适应并优先读取官方环境变量：
  - **Orca**：`~/.orca/bots`（macOS / Linux）/ `%USERPROFILE%\.orca\bots`（Windows）
  - **OpenClaw**：优先 `$OPENCLAW_WORKSPACE_DIR`，否则 `~/.openclaw/workspace`（macOS / Linux）/ `%USERPROFILE%\.openclaw\workspace`（Windows）
  - **Hermes Agent**：优先 `$HERMES_HOME`，否则 `~/.hermes`（macOS / Linux）/ `%LOCALAPPDATA%\hermes`（Windows）
- `sync_state_local.json` 保存三方同步使用的明文 SHA-256 基准哈希（`files`）与挂起冲突记录（`conflicts`）。
- 从镜像覆盖写回本机文件前，原文件会自动快照备份到 `<AppDataDir>/runtime/persona-backups/<id>/<timestamp>/`（仅本机保存，每个分身最多保留 5 份）。

## `hosts/hosts.json`、`hosts/hosts_secrets.sfenc` 与 `hosts/hosts_local.json`

路径：
- `<AppDataDir>/hosts/hosts.json`（参与云同步）
- `<AppDataDir>/hosts/hosts_secrets.sfenc`（参与云同步，经 `core/platform/vault` AES-256-GCM 加密，AAD 为 `hosts/hosts_secrets.sfenc`）
- `<AppDataDir>/hosts/hosts_local.json`（仅本机保存，匹配 `*local.json`，自动排除出云备份与 Git 同步）

远程 SSH 主机配置按同步与安全边界拆分为三层：
- `hosts/hosts.json` 保存跨控制端通用的远程主机拓扑（`id`、`name`、`tags`、`enabled`、`ssh.{host,port,user,authMethod,sshConfigAlias,proxyJump,connectTimeoutSec}`、探测回填的 `remoteOs`/`remoteHome`、`autoSyncOnline`、远端托管的 `agents[]`、`personaRoots` 与 `personaBindings[]`），绝不保存明文密码、私钥或控制端本机路径。
- `hosts/hosts_secrets.sfenc` 保存经主密码加密库加密的 SSH 凭据（`password`、`privateKeyPem`、`passphrase`，按 `hostId` 索引）；主密码未解锁时，依赖加密库凭据的主机显示为 `vault_locked`。
- `hosts/hosts_local.json` 保存控制端本机私钥路径（`localKeyPath`）、TOFU 信任的远程主机公钥指纹（`hostKeyFingerprint`）、本机隐藏标记（`hidden`）及最近连接延迟元数据。
- 远端托管状态的只读缓存快照保存在 `<AppDataDir>/cache/remote_hosts/<hostId>.json`（位于 `cache/` 下，不参与备份）。

## 远程主机 `<remoteHome>/.skillflow/managed_state.json`

路径（位于每台被托管的远程主机上）：`<remoteHome>/.skillflow/managed_state.json`

作为远程主机托管状态的单一权威真相源，采用临时文件原子重命名 + 递增 `revision` 乐观锁写入，使多台控制端管理同一远程主机时状态一致：
- `skillInstalls`：`skillID -> agentName -> { mode: "copy", skillName, contentHash, installedAt }`
- `memoryStates`：`agentName -> { mode, autoPush, lastPushedAt, lastPushedHash }`
- `subagentInstalls`：`agentName -> string[]`（已托管子代理 slug 列表）
- `mcpStates`：`agentName -> { mode, autoPush, managedServers, lastPushedAt, lastPushedHash }`（仅存服务名与摘要，绝不存 MCP 密钥明文）
- `hookStates`：`agentName -> { autoPush, allowSecretPush, selectedHookIds, managedSignatures, lastPushedAt, lastPushedHash, lastError, warnings }`（仅存受管 Hook 签名指纹、哈希与非敏感诊断告警，绝不存密文明文；文件权限 `0600`）
- `personaStates`：`<personaId>@<remotePath> -> { personaId, remotePath, lastSyncedAt, lastSyncError, files, conflicts }`（跨控制端共享的远程数字分身三方同步基准）

## `hooks/` 与 `hooks_local.json`

路径：
- `<AppDataDir>/hooks/index.json`（参与云同步，仅存相对 Hook ID 与元数据索引，不含绝对路径）
- `<AppDataDir>/hooks/<hook-id>/hook.json`（参与云同步，统一规范化 Hook 定义；脚本引用必须使用 `${HOOK_DIR}/scripts/...`，禁止持久化机器特定用户目录绝对路径）
- `<AppDataDir>/hooks/<hook-id>/secrets.sfenc`（参与云同步，经 `core/platform/vault` AES-256-GCM 加密的密文环境变量/请求头，AAD 绑定相对路径 `hooks/<hook-id>/secrets.sfenc`）
- `<AppDataDir>/hooks/<hook-id>/scripts/*`（参与云同步，随 Hook 一同分发的配套脚本目录）
- `<AppDataDir>/hooks_local.json`（仅本机保存，匹配 `*local.json`，自动排除出云备份与 Git 同步）

`hooks_local.json` 在 `targets.<agentName>` 下按 Agent 隔离保存本机分发状态：
- `autoPush`：Hook 变更后是否自动同步到该本机 Agent（默认 `false`）
- `allowSecretPush`：是否允许将含密文 Hook 的解密值写入该 Agent 原生配置文件（默认 `true`）
- `selectedHookIds`：该本机 Agent 勾选的 Hook ID 列表（新设备首次同步默认空集合，避免静默执行）
- `managedSignatures`：按 Agent 隔离的托管条目指纹列表（`hookId`、`nativeEvent`、`matcher`、`handlerType`、`target`、`signature`），用于零侵入无损合并、Adopt 闭环替换与漂移冲突检测
- `lastPushedAt`、`lastPushedHash`、`lastError`、`warnings`：上次推送摘要及非阻塞诊断告警（`unsupported_event`、`unsupported_handler`、`vault_locked`、`secret_push_blocked`、`experimental_adapter`）

此外：
- `config_local.json` 中的 `agents[].hooksConfigPath` 保存各本机 Agent 的全局 Hooks 配置文件路径（仅本机保存）。
- `star_repos.json` 新增内置分组与类型 `"hook"`（与 `"skill"`、`"subagent"`、`"mcp"` 并列）。
