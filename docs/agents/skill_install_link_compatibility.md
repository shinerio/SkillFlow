# 技能安装链接兼容矩阵

Issue #104 引入软链接安装（`PushDir/<技能名>` → SkillFlow 库目录；Windows 为目录 junction）。本矩阵记录各内置智能体对"技能目录本身是符号链接/junction"的识别行为，是 `domain.AgentLinkSupport` 的证据来源。

- 结论分级：**follows**（跟随，可默认软链接）/ **not-follows**（不跟随，按 agent 自动降级拷贝）/ **unknown**（未确认，尝试软链接 + 创建失败降级拷贝）
- 调研日期：2026-12-11 / 2026-12-12（Pi、DeepSeek Harness）

## 汇总

| 智能体 | 技能目录 | 结论 | 置信度 | Windows junction |
|--------|----------|------|--------|------------------|
| Claude Code | `~/.claude/skills` | follows | 高（macOS 实测） | 未实测 |
| OpenCode | `~/.config/opencode/skills` | follows | 高（源码核验） | 源码层面跟随，未实测 |
| Codex | `~/.agents/skills` | follows | 高（源码核验） | 源码论证跟随（Rust std 将 junction 判为 symlink），未实测 |
| Antigravity | `~/.gemini/config/skills` | follows | 高（macOS 实测） | 未实测 |
| OpenClaw | `~/.openclaw/skills` | follows（管理目录无条件） | 高（文档+源码） | Node 语义同等处理，未实测 |
| Copilot CLI | `~/.copilot/skills` | unknown（倾向 follows） | 低-中（间接证据） | unknown |
| Pi | `~/.pi/agent/skills` | follows | 高（源码核验） | Node 语义同等处理，未实测 |
| DeepSeek Harness | `~/.dsh/skills` | follows | 高（源码核验） | Node 语义同等处理，未实测 |

## 证据

### Claude Code — follows（实测）

2026-12-11 macOS 实测：将探针技能目录软链接到 `~/.claude/skills/link-probe-skill`，`claude -p` 子会话的可用技能列表中出现该技能。

### OpenCode — follows（源码）

- v2.x（v2.5.1）：`packages/core/src/config/plugin/skill-scan.ts` 对 `SymbolicLink` 条目显式 `fs.stat` 解析（跟随）；`skill.ts` 的 `watchDirectory`/`CompatibilityPlugin` 先 `fs.realPath(directory)` 解析根目录。
- v1.x（v1.18.35）：`packages/opencode/src/skill/index.ts` glob 扫描显式 `symlink: true`，映射到 npm glob 的 `follow: true`。
- junction：Node `stat`/`realpath` 透明跟随 junction；libuv readdir 将 junction 报告为 link，落入显式 stat 分支。

### Codex — follows（源码）

- `codex-rs/ext/skills/src/loader/host.rs`（rust-v0.177.1）：`SkillScope::User | Repo | Admin => DirectorySymlinkPolicy::Follow`；`~/.agents/skills` 注册为 User scope（`host_roots.rs`）。仅 System（内置 bundled skills）不跟随，与 SkillFlow 安装路径无关。
- `codex-rs/exec-server/src/local_file_system.rs`：`walk_metadata` 对 symlink 改用 `std::fs::metadata`（跟随）；根目录为 symlink 时 Follow 策略接受并 canonicalize。
- junction：Rust std `FileType::new` 按 name-surrogate 位（`0x20000000`）判定，`IO_REPARSE_TAG_MOUNT_POINT` 与 symlink 同走 `is_symlink()` 分支。

### Antigravity — follows（实测）

2026-12-12 macOS 实测：将探针技能目录软链接到 `~/.gemini/config/skills/link-probe-skill`，`agy -p` 子会话的可用技能列表中出现该技能。

### OpenClaw — follows（文档+源码）

- 官方文档 `docs/tools/skills-config.md` "Symlinked skill roots"：管理目录 `~/.openclaw/skills` 与个人目录 `~/.agents/skills` **无条件接受**技能目录 symlink；`allowSymlinkTargets` 白名单仅约束 workspace/extraDirs/project-agent 根。
- 源码 `src/skills/loading/skill-root-discovery.ts`：managed/personal 来源豁免 containment；根目录先 `realpathSync`；子目录用 `statSync` 判定（跟随）。
- 残留约束：per-skill containment 仍生效——`SKILL.md` 必须解析在技能目录 realpath 之内（整目录链接满足；`SKILL.md` 文件自身指向目录外会被拒绝）。SkillFlow 安装形态为整目录链接，满足条件。

### Copilot CLI — unknown（间接证据倾向 follows）

- 闭源（npm 分发）；官方技能文档未提及 symlink/junction。
- 官方 changelog 1.0.115（2026-11-23）："Skills with sibling symlinks keep their folder names and no longer hide other skills named after the symlinks"——说明 symlink 形态技能文件夹参与发现与加载，但非行为承诺。
- 处置：按 unknown 处理；后续在装有 Copilot CLI 的环境用探针实测后更新本矩阵与 `AgentLinkSupport`。

### Pi — follows（源码）

- `packages/coding-agent/src/core/skills.ts`（earendil-works/pi，main）：目录扫描对 `isSymbolicLink()` 条目显式 `statSync`（跟随）判定文件/目录，注释明确 "For symlinks, check if they point to a directory and follow them"；坏链接跳过。
- 加载去重按 `realpath`（`getResourcePathKey`），同一技能经不同 symlink 路径只加载一次。
- junction：Node `stat`/`realpath` 透明跟随 junction，与 OpenCode 的论证相同。

### DeepSeek Harness — follows（源码）

- `packages/skill/skill-filesystem/src/discover.ts`（deepseek-ai/deepseek-harness，master）：按 `entry.type === 'directory'` 判定技能目录并读取 `<dir>/SKILL.md`。
- `packages/util/file-operations/src/index.ts` 的 `list` 操作：对每个子条目先 `resolveTarget`（realpath 解析，跟随 symlink）再 `probe(real)`（`fs.stat`，跟随），因此软链接目录被报告为 `directory` 而非 `symlink`；`lstat` 才报告 `symlink`，技能发现不使用它。
- junction：Node `stat`/`realpath` 透明跟随 junction，未实测。

## 对实现的约束

1. `AgentLinkSupport` 返回 not-follows 的智能体一律拷贝安装；unknown 尝试软链接，创建失败降级拷贝并提示。
2. Windows junction 在各开源工具均为源码级论证，发布前应在 Windows 环境各做一次探针实测。
3. 自定义智能体一律按 unknown 处理（尝试软链接 + 降级兜底）。
4. 本矩阵更新时同步更新 `core/agentintegration/domain/install.go` 的 `AgentLinkSupport`。