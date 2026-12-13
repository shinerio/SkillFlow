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

# Choose an access token. A token is mandatory for non-loopback listeners.
printf 'SKILLFLOW_WEB_TOKEN=%s\n' "$(openssl rand -hex 24)" > ~/run/skillflow.env
chmod 600 ~/run/skillflow.env

# Start with the configured token:
set -a && source ~/run/skillflow.env && set +a
~/run/skillflow-server --listen 127.0.0.1:7390 --data-dir ~/run/data
```

Open `http://127.0.0.1:7390/` and enter the access token on the login page. For local loopback-only access (`127.0.0.1`) you may omit the token — the server starts with authentication disabled and shows a reminder banner in the UI.

To listen on the LAN, set `--listen 0.0.0.0:7390` (or `SKILLFLOW_WEB_LISTEN=0.0.0.0:7390`) and configure a token first (via `SKILLFLOW_WEB_TOKEN`, `--token-file`, or `config_local.json`); the server refuses to start without one. Put a TLS reverse proxy (for example Caddy) in front of the server before exposing it beyond a trusted network.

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
| `SKILLFLOW_WEB_TOKEN` / `--token-file` | Access token; higher priority than the in-page setting |
| `SKILLFLOW_WEB_TLS=1` | Marks the session cookie Secure when TLS is terminated upstream |
| `SKILLFLOW_DATA_DIR` / `--data-dir` | Data directory; default `~/.skillflow` on Linux |
| `config_local.json` → `web.accessTokenHash` | Token changed in Settings → General → Web access |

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
