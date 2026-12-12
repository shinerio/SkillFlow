<div align="center">

<img src="cmd/skillflow/frontend/src/assets/branding/skillflow-wordmark-icon.png" alt="SkillFlow Logo" width="76" />

# SkillFlow

**学于一瞬，用于万境。**

[![GitHub Release](https://img.shields.io/github/v/release/shinerio/SkillFlow?color=3b82f6&label=Release)](https://github.com/shinerio/SkillFlow/releases/latest)
[![Platforms](https://img.shields.io/badge/支持平台-macOS%20%7C%20Windows%20%7C%20Linux%20Web-10b981)](#下载安装)
[![License](https://img.shields.io/github/license/shinerio/SkillFlow?color=6366f1)](LICENSE)
[![Ask DeepWiki](https://img.shields.io/badge/DeepWiki-Ask-8A2BE2)](https://deepwiki.com/shinerio/SkillFlow)

🌐 **中文** | [English](README.md)

</div>

---

**SkillFlow** 是一款跨平台桌面应用（同时提供单二进制的无界面 Linux Web 服务端），用来在多个 AI 编程智能体之间统一管理可复用的 **Skill（技能）**、**Prompt（提示词）**、**Memory（记忆）**、**Subagent（子代理角色）** 与 **MCP 服务**。告别把配置零散堆在 `~/.claude`、`~/.codex`、`~/.gemini/config` 和云笔记里的混乱状态——沉淀一次，同步到所有智能体与多台设备。

![SkillFlow 演示](docs/skillflow.gif)

## 目录

- [为什么选择 SkillFlow？](#为什么选择-skillflow)
- [下载安装](#下载安装)
- [支持的智能体](#支持的智能体)
- [功能页面与使用说明](#功能页面与使用说明)
  - [1. 我的技能（Skill 库）](#1-我的技能skill-库)
  - [2. 我的提示词](#2-我的提示词)
  - [3. 我的记忆](#3-我的记忆)
  - [4. 我的子代理](#4-我的子代理)
  - [5. 我的智能体](#5-我的智能体)
  - [6. 仓库收藏](#6-仓库收藏)
  - [7. 云备份](#7-云备份)
  - [8. 设置与个性化](#8-设置与个性化)
- [无界面 Linux 服务端](#无界面-linux-服务端)
- [Skill 目录格式](#skill-目录格式)
- [详细文档与参与贡献](#详细文档与参与贡献)

---

## 为什么选择 SkillFlow？

- **📦 资产内化**：终结“收藏即吃灰”。将日常实践、博客和开源社区里发现的 Skill、Prompt、Memory 与角色沉淀为可分类、可迭代、可淘汰的个人 AI 资产库。
- **🔄 打破智能体孤岛**：同一套技能、记忆、子代理角色与 MCP 服务无缝复用于 **Claude Code**、**Codex**、**Antigravity**、**OpenCode**、**GitHub Copilot**、**OpenClaw**、**Pi**、**DeepSeek Harness** 及自定义智能体（如 Cursor / Windsurf）。
- **🔌 MCP 统一纳管与密钥门禁**：粘贴 README JSON 或一键扫描本机存量配置即可入库；MCP 结构随云端安全同步，敏感密钥仅存本地且配齐后才允许一键无损合并到各智能体的 JSON / JSON5 / TOML 配置文件。
- **🧠 模块化记忆管理**：同时维护一份全局 **主记忆** 与多份可独立启停的 **模块记忆**，按智能体选择 **自动合并（不破坏原有内容）** 或 **自动覆盖** 策略同步。
- **⚡ 始终最新**：持续追踪 Git 技能仓库，自动检测上游提交并强制更新库内副本与全部托管安装，全程无需手动点击；覆盖前会先备份你的本地修改。
- **☁️ 跨设备一致体验**：支持通过 **Git 仓库** 或主流 **对象存储**（OSS / S3 / COS / OBS / Azure Blob / GCS）同步安全资产，本机路径与密钥严格隔离在本地不上传。
- **🖥️ 桌面端与 Linux Web 全平台一致**：macOS / Windows 提供托盘常驻与极速重开体验；Linux 服务器提供单二进制 HTTP 服务，打开浏览器即可使用完整功能。

---

## 下载安装

### 桌面端

前往 **[GitHub Releases](https://github.com/shinerio/SkillFlow/releases/latest)** 下载对应平台的最新版本：

| 平台 | 安装包 / 可执行文件 | 说明 |
|------|---------------------|------|
| **macOS（Apple Silicon）** | `SkillFlow-macos-apple-silicon.dmg` | 菜单栏后台常驻，点击更新跳转发布页 |
| **macOS（Intel）** | `SkillFlow-macos-intel.dmg` | 菜单栏后台常驻，点击更新跳转发布页 |
| **Windows（x64）** | `SkillFlow-windows.exe` | 系统托盘常驻，支持应用内一键下载自动重启更新 |

### 无界面 Linux Web 服务端

针对无桌面环境的 Linux 主机或远程开发机，下载 Releases 中的静态二进制 `skillflow-server`（支持 `linux/amd64` / `linux/arm64`），默认监听 `7390` 端口：

```bash
chmod +x skillflow-server
SKILLFLOW_WEB_TOKEN="your-secret-token" ./skillflow-server --listen 0.0.0.0:7390 --data-dir ~/.skillflow
```

在浏览器打开 `http://<服务器地址>:7390/` 并输入访问口令即可使用。`systemd --user` 托管与反向代理配置请参考 **[docs/server/README-server.md](docs/server/README-server.md)**。

---

## 支持的智能体

SkillFlow 内置主流 AI 编程智能体适配器，开箱即用：

| 智能体 | Skill 安装/扫描 | 记忆与规则同步 | 子代理角色安装 | MCP 一键分发 |
|--------|:---------------:|:--------------:|:--------------:|:------------:|
| **Claude Code** | ✅ | ✅（`CLAUDE.md` + `rules/`） | ✅（`~/.claude/agents`） | ✅（`~/.claude.json`） |
| **Codex** | ✅（支持启用/停用） | ✅（`AGENTS.md` + `rules/`） | 可自定义配置 | ✅（`~/.codex/config.toml`） |
| **Antigravity**（App + CLI） | ✅ | ✅（`GEMINI.md` + `rules/`） | ✅（`~/.gemini/config/agents`） | ✅（`~/.gemini/config/mcp_config.json`） |
| **OpenCode** | ✅ | ✅（`AGENTS.md` + `rules/`） | ✅（`~/.config/opencode/agents`） | ✅（`~/.config/opencode/opencode.json`） |
| **GitHub Copilot** | ✅ | ✅（`copilot-instructions.md`） | ✅（`~/.copilot/agents`） | ✅（`~/.copilot/mcp-config.json`） |
| **OpenClaw** | ✅ | ✅ | 可自定义配置 | ✅（`~/.openclaw/openclaw.json`） |
| **Pi** | ✅ | ✅（`AGENTS.md`） | 可自定义配置 | ✅（`~/.pi/agent/mcp.json`） |
| **DeepSeek Harness** | ✅ | ✅（`AGENTS.md`） | 可自定义配置 | 可自定义配置（无官方 MCP 配置文件） |
| **自定义智能体** | ✅ | ✅ | ✅（可选） | ✅（可选，标准 `mcpServers` JSON） |

你也可以在 **设置 → 智能体路径** 中自由添加任意 **自定义智能体**，配置其本地技能、记忆与角色目录。

---

## 功能页面与使用说明

### 1. 我的技能（Skill 库）

集中管理本地所有 Skill，支持按场景分类、拖拽整理、按智能体安装与全自动更新。

![我的技能](docs/screenshots/zh/dashboard.png)

**使用说明：**
1. **导入技能**：点击工具栏 **导入** 选择本地目录，或直接把文件夹拖入应用窗口即可导入（Web 端支持点击 **上传文件夹** 直接上传目录或 ZIP）。
2. **分类整理**：在左侧分类栏新建场景分类，直接将技能卡片拖拽到对应分类完成归档。
3. **安装到智能体**：点击技能卡片查看详情与 SKILL.md 全文，在 **管理安装** 中勾选目标智能体（如 `claude-code`、`codex`、`antigravity`），一次确认即可完成安装或卸载。安装方式（**软链接**（默认）/ **拷贝**）在设置中全局选择。
4. **批量管理**：点击 **批删** 进入多选清理模式；删除库内技能时会清理托管软链接，拷贝安装保留。
5. **更新全自动**：启动刷新、仓库刷新与 24 小时定时轮询会自动强制更新 Git 来源技能及其全部托管安装——没有更新按钮，也没有开关；本地修改会先备份再覆盖，并以状态条提示更新结果。

---

### 2. 我的提示词

将高频复用的系统提示词沉淀为可检索、可分组、可云端同步的提示词卡片库。

![我的提示词](docs/screenshots/zh/prompts.png)

**使用说明：**
1. **创建与编辑提示词**：点击 **+ 添加提示词** 填写名称、分类、简介与完整正文，支持附带最多 3 张参考图预览和可点击的 Markdown 网页链接。
2. **高效检索**：支持左侧分类筛选、A–Z / Z–A 排序，以及 `and` / `or` 组合关键词检索（如 `review and golang` 或 `translate or polish`）。
3. **一键复制**：悬停卡片即可一键复制完整多行提示词到剪贴板；点击卡片可展开查看或修改全文。
4. **团队导入与导出**：点击 **导出** 可按「全部 / 当前分类 / 自由勾选」导出 JSON 包；点击 **导入** 合并他人分享的提示词，同名冲突支持单独处理或一键应用到其余冲突项。

---

### 3. 我的记忆

一次编写你的全局协作原则与模块化编码规范，自动分发到多个 AI 编程工具。

![我的记忆](docs/screenshots/zh/memory.png)

**使用说明：**
1. **维护主记忆**：点击 **主记忆** 卡片打开宽屏侧边抽屉，支持 Markdown 编辑与实时预览，也可一键在系统外部编辑器中打开并自动回读变更。
2. **拆分模块记忆**：点击 **+ 新建模块** 创建按主题拆分的规则文件（如 `coding-style`、`git-workflow`、`testing-rules`）。每个模块支持随时 **启用 / 停用**，停用后将自动从自动同步目标中移除而不丢失本地源文件。
3. **按智能体设置自动同步模式**：
   - **自动合并**：将 SkillFlow 托管内容写入 `<skillflow-managed>` 与 `<skillflow-module>` 区块中，完整保留区块外你自己写的内容。
   - **自动覆盖**：由 SkillFlow 完整托管该智能体的主记忆文件与 `sf-*.md` 规则文件。
4. **手动批量推送**：点击 **批量推送** 可按需挑选部分模块推送给选定智能体，主记忆卡片右侧实时显示各智能体的同步状态（已同步 / 待推送 / 未推送）。

---

### 4. 我的子代理

集中浏览、搜索并一键安装可复用的 AI 角色定义（Subagent Personas）。

![我的子代理](docs/screenshots/zh/subagents.png)

**使用说明：**
1. **内置高质量角色合集**：开箱内置英文原版 `agency-agents` 与中文社区版 `agency-agents-zh`，顶部支持 **自动 / 中文 / English** 一键切换来源，点击 **检查更新** 随时拉取最新角色。
2. **导入自定义角色目录**：点击 **导入目录** 自动递归扫描包含 YAML frontmatter（含 `name` 与 `description`）的 Markdown 角色文件并按目录结构自动分类。
3. **一键安装到多智能体**：点击卡片查看完整角色定义，或点击卡片上的管理按钮勾选目标智能体（Claude Code、Antigravity、OpenCode、Copilot 及自定义智能体），一次确认即可完成 `<slug>.md` 的批量安装或卸载。

---

### 5. 我的智能体

全景掌握每个智能体目录里的真实技能与记忆状态，支持跨智能体分组管理、启停控制与双向拉取。

![我的智能体](docs/screenshots/zh/agents.png)

**使用说明：**
1. **全局分组视图（全部）**：聚合所有已启用智能体中的技能实例，点击 **新建分组** 创建跨工具分组（如「工程效率」「前端设计」「运维诊断」），拖拽卡片即可快速归类。
2. **单智能体技能管理与启停**：点击左侧具体智能体，可浏览其推送目录与扫描目录中的实际技能，点击 **手动拉取** 将智能体本地已有技能回收到「我的技能」，或进入 **启停管理** 按单个技能/整组启用或停用（Codex 自动同步写入 `config.toml`）。
3. **落盘记忆与 MCP 核验**：在具体智能体顶部切换到 **记忆** 或 **MCP** 面板，可直接核验该智能体磁盘上的真实记忆文件与生效 MCP 条目（支持一键将本地未纳管 MCP 反向导入库中）。

---

### 6. 仓库收藏

在 **技能**、**子代理**、**MCP** 三个独立面板中订阅社区或团队的 Git 仓库，浏览自动发现的内容并按需导入，无需手动克隆整仓。

![仓库收藏](docs/screenshots/zh/starred.png)

**使用说明：**
1. **三面板分类收藏**：在 **技能 / 子代理 / MCP** 三个功能面板中点击 **+ 添加仓库** 输入 HTTPS 或 SSH 地址（私有仓库支持 HTTP 凭据认证或 SSH 配置指引）；首次启动还会自动预置热门精选技能仓库。
2. **文件夹 / 平铺双视图与详情预览**：在 **文件夹** 视图下按仓库查看来源与数量并钻取详情；切换到 **平铺** 视图即可跨仓库统一搜索与排序；点击子代理或 MCP 卡片可直接预览配置详情。
3. **仅导入到收藏库**：进入批量选择模式，将感兴趣的内容分别 **导入到我的技能**、**导入到我的子代理** 或 **导入到我的 MCP**（不支持直接推送到智能体），再由对应收藏库按需安装或分发；刷新技能仓库时还会自动更新已导入的技能。

---

### 7. 云备份

将你的技能、提示词、记忆、子代理与可同步配置安全镜像到云端，多台设备无缝接续。

![云备份](docs/screenshots/zh/backup.png)

**使用说明：**
1. **多种云后端可选**（在 **设置 → 云存储** 中配置）：
   - **Git 仓库**（GitHub、GitLab、Gitee 或自建 Git 服务）
   - **对象存储**：阿里云 OSS、AWS S3、Azure Blob Storage、Google Cloud Storage、腾讯云 COS、华为云 OBS
2. **自动备份与定时同步**：开启自动备份后，每次增删改都会自动触发备份，也可配置定时同步间隔。
3. **变更可视化与冲突处理**：随时点击 **立即备份** 或 **拉取远端 / 从云端恢复**，清晰查看本次同步涉及的新增/修改/删除文件明细；Git 出现分歧时弹出交互式冲突对话框，支持 **保留本地**、**保留远端** 或 **手动处理**。
4. **隐私安全隔离**：机器相关路径、代理配置和所有云端密钥仅保存在本地 `config_local.json` 中，绝不会上传到云端或 Git 仓库。

---

### 8. 设置与个性化

一站式管理智能体目录、云存储配置、网络代理、多语言、多主题与 Web 访问安全。

![设置](docs/screenshots/zh/settings.png)

**使用说明：**
1. **智能体路径**：启停内置智能体，自定义各智能体的 Skill 推送/扫描路径、记忆文件、规则目录与子代理目录，或添加自定义智能体。
2. **云存储配置**：各云服务商配置相互独立保存，切换提供商不会丢失已填写的草稿。
3. **代理配置与连通性测试**：支持 **不使用代理 / 系统代理 / 手动代理**（`http://`、`https://`、`socks5://`），保存前可直接点击 **测试连接** 实时查看目标连通性与延迟。
4. **通用与外观体验**：支持随时切换 **中文 / English** 与 4 套预设主题（**Young / Dark / Light / Sport**，也可直接点击侧边栏左上角快捷图标切换），选择 **技能安装方式**（软链接 / 拷贝），支持开机自启、扫描深度调节，并支持 `Ctrl+S` / `Cmd+S` 快捷保存。

---

## 无界面 Linux 服务端

在远程 Linux 服务器或容器环境中运行 `skillflow-server`，即可通过浏览器获得与桌面端一致的完整能力：

- **访问口令鉴权**：支持通过 `SKILLFLOW_WEB_TOKEN`、`--token-file` 或页面内 **设置 → 通用 → Web 访问** 配置口令（本地仅存 PBKDF2 哈希，浏览器使用 HttpOnly `SameSite=Strict` 会话 Cookie）。
- **面向浏览器的文件交互**：支持从本地浏览器直接选择/拖拽文件夹或上传 ZIP 导入技能与子代理、使用内置目录选择器浏览服务器路径，以及通过浏览器导入/导出提示词 JSON。

完整部署与配置文档请参考 **[docs/server/README-server.md](docs/server/README-server.md)**。

---

## Skill 目录格式

一个有效的 Skill 目录必须在根目录包含 `skill.md` 文件（文件名大小写不敏感，如 `SKILL.md`），支持可选 YAML frontmatter：

```text
my-skill/
  SKILL.md
  ...其他脚本、模板或参考文件
```

---

## 详细文档与参与贡献

- 完整 UI / UX 功能参考手册：**[docs/features_zh.md](docs/features_zh.md)**
- 落盘文件与配置结构参考：**[docs/config_zh.md](docs/config_zh.md)**
- 无界面 Linux 服务端部署指南：**[docs/server/README-server.md](docs/server/README-server.md)**
- 源码构建与参与贡献指南：**[contributing_zh.md](contributing_zh.md)**
