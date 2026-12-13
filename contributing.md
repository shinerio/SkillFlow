# Contributing

## Prerequisites

- macOS 11+ or Windows 10+ (for desktop builds; Linux is supported for headless server builds and tests)
- Go 1.26+
- Node.js 20.19+ (or 22.12+, required by Vite 7)
- Wails v2 CLI (desktop builds only): `go install github.com/wailsapp/wails/v2/cmd/wails@latest`

## Build Steps

```bash
git clone https://github.com/shinerio/SkillFlow
cd SkillFlow
make install-frontend
make dev
make test
make build
```

Notes:

- `make dev`, `make build`, and `make generate` run Wails from `cmd/skillflow/`.
- `make test` runs `go test ./core/... ./cmd/skillflow` plus frontend unit tests from `cmd/skillflow/frontend`.
- When you touch build or server tooling scripts under `cmd/skillflow/tools/`, also run `node --test cmd/skillflow/tools/*.test.mjs`.
- When you touch server-only code (`//go:build server`) or the shared backend host in `process_host.go`, also run `make test-server` and confirm `go vet -tags server ./cmd/skillflow` passes.
- `make build-server` does not need the Wails CLI or cgo. It builds the frontend and then cross-compiles `linux/amd64` and `linux/arm64` server binaries.
- Production binaries are written under `cmd/skillflow/build/bin/`; headless server binaries go to `cmd/skillflow/build/bin/server/`.

## Common Make Targets

| Target | Description |
|--------|-------------|
| `make dev` | Run Wails dev mode with frontend hot reload |
| `make build` | Build the production desktop app |
| `make build-version` | Build the desktop app with explicit `VERSION="vX.Y.Z"` and matching bundle version |
| `make build-server` | Build the headless Linux server binaries (`linux/amd64`, `linux/arm64`) |
| `make test` | Run Go tests (`./core/...`, `./cmd/skillflow`) and frontend unit tests |
| `make test-server` | Run Go tests for the headless server build (`-tags server`) |
| `make tidy` | Sync Go module dependencies |
| `make generate` | Regenerate Wails TypeScript bindings |
| `make install-frontend` | Install frontend npm dependencies |
| `make clean` | Remove build artifacts |
| `make help` | List available Make targets |

For contributor-facing internals, see **[docs/architecture/README.md](docs/architecture/README.md)**.
