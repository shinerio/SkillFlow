# SkillFlow Server (headless Linux)

This package contains a single static binary that serves the full SkillFlow UI
over HTTP. It requires no webkit, X11, or cgo. Git must be installed on the host
if you use Git-based cloud backup.

## Layout

Each GitHub Release archive (`skillflow-server_<version>_linux_amd64.tar.gz` or `arm64.tar.gz`) contains the static `skillflow-server` binary. This repository also provides the accompanying reference files under `docs/server/`:

```text
skillflow-server          linux/amd64 or linux/arm64 binary (from release tarball)
skillflow-server.service  systemd --user unit template (in docs/server/)
README-server.md          this file (in docs/server/)
```

## Quick start

```bash
mkdir -p ~/run/data
tar -xzf skillflow-server_<version>_linux_amd64.tar.gz -C ~/run/
chmod +x ~/run/skillflow-server

# Option 1: Reuse an existing synced data directory containing vault.json (Master Password)
~/run/skillflow-server --listen 0.0.0.0:7390 --data-dir ~/run/data

# Option 2: First-boot headless initialization of vault.json via SKILLFLOW_MASTER_PASSWORD
# (The password itself is never written to disk — only Argon2id salt + wrapped DEK in vault.json.)
SKILLFLOW_MASTER_PASSWORD="your-master-password" ~/run/skillflow-server --listen 0.0.0.0:7390 --data-dir ~/run/data
```

Open `http://<host>:7390/` and sign in with your **Master Password**. Signing in with the Master Password issues an HttpOnly session cookie and automatically unlocks the in-memory encrypted vault for the session — no random token is generated and no `daemon-service.json` is written.

For local loopback-only access (`127.0.0.1:7390`) on a fresh directory without `vault.json`, the server starts with authentication disabled so you can open the UI locally and initialize your Master Password under **Settings → Cloud Storage**. Once `vault.json` exists, remote listeners (`--listen 0.0.0.0:7390`) authenticate directly with the Master Password.

To listen on the LAN, set `--listen 0.0.0.0:7390` (or `SKILLFLOW_WEB_LISTEN=0.0.0.0:7390`); the server refuses to start on a non-loopback address if no Master Password (`vault.json` / `SKILLFLOW_MASTER_PASSWORD`) or optional `SKILLFLOW_WEB_TOKEN` / `--token-file` override is configured. Put a TLS reverse proxy (for example Caddy) in front of the server before exposing it beyond a trusted network.

## systemd --user

```bash
mkdir -p ~/.config/systemd/user
cp docs/server/skillflow-server.service ~/.config/systemd/user/skillflow-server.service
systemctl --user daemon-reload
systemctl --user enable --now skillflow-server.service
loginctl enable-linger "$USER"
```

Edit `~/run/skillflow.env` to change `SKILLFLOW_WEB_TOKEN`, `SKILLFLOW_WEB_LISTEN`, or `SKILLFLOW_DATA_DIR`, then run `systemctl --user restart skillflow-server.service`.

## Configuration

| Source | Meaning |
|--------|---------|
| `SKILLFLOW_WEB_LISTEN` / `--listen` | Listen address, default `127.0.0.1:7390` |
| `<data-dir>/vault.json` | Primary remote Web authentication via **Master Password** (also unlocks the in-memory vault on sign-in) |
| `SKILLFLOW_MASTER_PASSWORD` | Optional first-boot helper to initialize `<data-dir>/vault.json` if it does not exist yet (password is never persisted to disk) |
| `SKILLFLOW_WEB_TOKEN` / `--token-file` | Optional access token override (takes precedence over `vault.json` when explicitly set) |
| `SKILLFLOW_WEB_TLS=1` | Marks the session cookie Secure when TLS is terminated upstream |
| `SKILLFLOW_DATA_DIR` / `--data-dir` | Data directory; default `~/.skillflow` on Linux |

Uploads are written below `<data-dir>/runtime/uploads/` and cleaned after
import. `/invoke` accepts up to 8 MB; `/api/upload` accepts up to 256 MB.

## HTTP endpoints

- `GET /healthz`: Unauthenticated health probe returning `{"ok":true,"version":"..."}`.
- `GET` / `POST` / `DELETE /api/session`: Session status check, token login (rate-limited, 12-hour sliding HttpOnly `skillflow_session` cookie), and logout.
- `POST /invoke`: Daemon method gateway used by the web frontend.
- `GET /events`: Authenticated newline-delimited JSON (NDJSON) backend event stream.
- `POST /api/upload`: Authenticated multipart file upload staging endpoint.

## Known difference from desktop

In-app binary replacement is Windows-desktop-only. On Linux, download the new
release and replace the binary manually, then restart the service. Every other
feature is available in the browser; directory and path operations use
server-side paths because a remote browser cannot open the host's file manager.
