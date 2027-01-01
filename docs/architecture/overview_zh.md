# 总体架构

## 架构风格

SkillFlow 的后端架构是一个运行在 Wails 桌面应用中的、基于 DDD 的模块化单体。

这套设计的目标是：

1. 明确业务真相的归属。
2. 把领域逻辑和壳层、OS 集成逻辑分开。
3. 用 bounded context 替代按技术能力切分的包边界。
4. 让 Wails 相关 transport 和壳层代码留在 `cmd/skillflow/`，可复用业务代码沉淀到 `core/`。
5. 让跨上下文写流程进入 `core/orchestration/`，跨上下文读组合进入 `core/readmodel/`。

## 高层结构

```text
cmd/skillflow/          Wails 壳层、daemon/ui 进程宿主、loopback 网关、无头 server 入口、OS 集成
core/
  platform/             纯技术能力
  shared/               最小共享内核
  orchestration/        跨上下文写协调
  readmodel/            跨上下文读视图组合
  config/               面向前端的设置门面
  skillcatalog/         核心域
  promptcatalog/        核心域
  memorycatalog/        核心域
  subagentcatalog/      核心域
  mcpcatalog/           核心域
  hookcatalog/          核心域
  agentintegration/     核心域
  skillsource/          支撑域
  backup/               支撑域
```

## 真相归属规则

- `skillcatalog` 拥有已安装技能的真相。
- `promptcatalog` 拥有 Prompt 库的真相。
- `memorycatalog` 拥有主记忆、模块记忆与向各智能体记忆/规则目录同步状态的真相。
- `subagentcatalog` 拥有子代理角色卡片及其在各智能体 persona 目录中安装状态的真相。
- `mcpcatalog` 拥有 MCP 服务定义库、本地敏感密钥门禁与向各智能体全局配置文件无损分发状态的真相。
- `hookcatalog` 拥有统一生命周期 Hook 库、基于 Vault 的密文变量与配套脚本、多智能体无损编译/收编/漂移检测及沙箱试运行能力的真相。
- `agentintegration` 拥有 Agent 配置、技能安装记录（托管软链接/拷贝安装）、安装/卸载与拉取语义，以及 Agent 侧存在状态规则的真相。
- `skillsource` 拥有被跟踪的仓库、逻辑上的技能来源以及来源发现状态的真相。
- `backup` 拥有备份与恢复规划的真相，不拥有 Skill 或 Prompt 的业务真相。
- `core/config` 只是 transport / 壳层使用的设置门面，本身不拥有业务真相。
- tray、窗口状态、单实例、开机自启、应用更新等壳层关注点应归于 `cmd/skillflow/` 与 `platform/`，而不是单独的 bounded context。
- 后台 `daemon` 持有长期驻留的后端运行时；前台 `ui` 只是可销毁、可冷启动的 Wails 壳层，并通过 loopback 网关把业务调用转发给 daemon。
- 无头 server 构建（`-tags server`）通过共享的 `daemonHost` 托管与桌面 daemon 相同的后端运行时，并通过网关提供同一份前端；它没有托盘、窗口和独立的 UI 进程。
- `Settings` 不是 bounded context，而是多个上下文在 UI 层的组合面。

在当前产品形态下，`skillsource` 按四种内置类型（`StarRepoKind`：`skill`、`subagent`、`mcp`、`hook`）跟踪 Git 仓库，并区分仓库级跟踪与条目级来源身份：

- `StarRepo`：用户收藏并跟踪的 Git 仓库（携带 `Kind`：`skill`、`subagent`、`mcp` 或 `hook`）
- `SkillSource`（概念模型）：某个 Skill 的逻辑来源，由 `repo + subpath` 唯一标识

一个 `StarRepo` 可按所属面板类型暴露多个技能、子代理、MCP 服务定义或 Hook 规则包。

技能向智能体的安装以记录为真相：仅本机保存的安装记录（默认软链接，拷贝兜底）决定"已安装到智能体"状态；文件系统存在性仅用于非托管内容警告与拉取候选。来自被跟踪来源的更新会被自动强制应用（启动、收藏仓库刷新、仅 daemon 的 24h 定时器），并传播到托管安装；自动推送管线已不存在。

## 核心原则

### 以真相归属为边界，而不是以页面为边界

Dashboard、Settings、My Agents、Starred Repos 这些页面都不是领域边界。后端边界应由谁拥有业务真相决定，而不是由前端导航决定。

### transport adapter 保持在模块边界

由于 Wails 要求绑定方法必须位于 `cmd/skillflow/package main`，transport adapter 保留在 `cmd/skillflow/`。它们负责把 Wails 请求转换成应用层用例或 read model 调用。

如果以后增加 CLI 或 API 入口，也应采用相同的模块边界适配角色，而不是把 Wails 专属代码带进 `core/`。

### 先按上下文纵向切分，再在上下文内部做分层

推荐按 bounded context 组织代码，再在上下文内部拆成 `app`、`domain`、`infra`。这样可以避免代码退化成巨大的公共 `service`、`repository` 或 `domain` 包。

### orchestration 与 read model 分离

- 写操作跨上下文时，放到 `orchestration/`
- 读操作跨上下文聚合时，放到 `readmodel/`
- 不要把跨域编排偷偷塞进某个上下文的领域模型里

### 共享内核必须足够小

只有那些跨多个上下文都必须复用、并且语义稳定的概念，才允许进入 `shared/`，例如逻辑键、通用领域错误和基础事件契约。上下文内部的实例 ID 应保留在所属上下文中，除非未来被证明必须跨域共享。

## 核心业务概念

`Skill`、`Prompt`、`Memory`、`Subagent`、`MCPServer`、`Persona` 和 `Hook` 是并列的一等业务概念，不应该在领域层强行抽象成统一的 `Asset` 父模型。

如果需要统一的内容视图，应当通过 `readmodel/` 或应用层查询来实现，而不是通过领域继承体系实现。

*最后更新：2026-12-31*
