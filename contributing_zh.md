# 参与贡献

## 环境要求

- macOS 11+ 或 Windows 10+（用于桌面端构建；Linux 支持无头服务端构建与测试）
- Go 1.26+
- Node.js 20.19+（或 22.12+，Vite 7 要求）
- Wails v2 CLI（仅桌面端构建需要）：`go install github.com/wailsapp/wails/v2/cmd/wails@latest`

## 构建步骤

```bash
git clone https://github.com/shinerio/SkillFlow
cd SkillFlow
make install-frontend
make dev
make test
make build
```

说明：

- `make dev`、`make build` 和 `make generate` 都会在 `cmd/skillflow/` 下执行 Wails 命令。
- `make test` 会运行 `go test ./core/... ./cmd/skillflow`，并执行 `cmd/skillflow/frontend` 下的前端单元测试。
- 如果改动了 `cmd/skillflow/tools/` 下的构建或服务端脚本，还应运行 `node --test cmd/skillflow/tools/*.test.mjs`。
- 如果改动了仅 server 使用的代码（`//go:build server`）或 `process_host.go` 中共享的后端宿主，还应额外执行 `make test-server`，并确认 `go vet -tags server ./cmd/skillflow` 通过。
- `make build-server` 不需要 Wails CLI，也不需要 cgo。它会先构建前端，再交叉编译 `linux/amd64` 与 `linux/arm64` 两个 server 二进制。
- 生产构建输出位于 `cmd/skillflow/build/bin/`；无头 server 二进制输出到 `cmd/skillflow/build/bin/server/`。

## 常用 Make 目标

| 目标 | 说明 |
|------|------|
| `make dev` | 启动 Wails 开发模式并联动前端热更新 |
| `make build` | 构建桌面端生产版本 |
| `make build-version` | 指定 `VERSION="vX.Y.Z"` 并写入对应安装包版本进行桌面端构建 |
| `make build-server` | 构建无头 Linux server 二进制（`linux/amd64`、`linux/arm64`） |
| `make test` | 运行 Go 测试（`./core/...`、`./cmd/skillflow`）和前端单元测试 |
| `make test-server` | 运行无头 server 构建的 Go 测试（`-tags server`） |
| `make tidy` | 同步 Go 模块依赖 |
| `make generate` | 重新生成 Wails TypeScript 绑定 |
| `make install-frontend` | 安装前端 npm 依赖 |
| `make clean` | 清理构建产物 |
| `make help` | 列出所有可用 Make 目标 |

面向贡献者的内部说明请查阅 **[docs/architecture/README_zh.md](docs/architecture/README_zh.md)**。
