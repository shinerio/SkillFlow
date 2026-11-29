# SkillFlow Server (headless Linux)

This package contains a single static binary that serves the full SkillFlow UI
over HTTP. It requires no webkit, X11, or cgo. Git must be installed on the host
if you use Git-based cloud backup.

## Layout

```text
skillflow-server          linux/amd64 or linux/arm64 binary
skillflow-server.service  systemd --user unit template
README-server.md          this file
```

## Quick start

```bash
mkdir -p ~/run/data
cp skillflow-server ~/run/
chmod +x ~/run/skillflow-server

# Choose an access token. A token is mandatory for non-loopback listeners.
printf 'SKILLFLOW_WEB_TOKEN=%s\n' "$(openssl rand -hex 24)" > ~/run/skillflow.env
chmod 600 ~/run/skillflow.env

# For local-only access you may omit the token and keep the default listener.
~/run/skillflow-server --listen 127.0.0.1:7390 --data-dir ~/run/data
```

Open `http://127.0.0.1:7390/` and enter the access token on the login page.

To listen on the LAN, set `--listen 0.0.0.0:7390` and configure a token first;
the server refuses to start without one. Put a TLS reverse proxy (for example
Caddy) in front of the server before exposing it beyond a trusted network.

## systemd --user

```bash
mkdir -p ~/.config/systemd/user
cp skillflow-server.service ~/.config/systemd/user/skillflow-server@.service
systemctl --user daemon-reload
systemctl --user enable --now skillflow-server@$USER.service
loginctl enable-linger "$USER"
```

Edit `~/run/skillflow.env` to change the token or listener configuration, then
run `systemctl --user restart skillflow-server@$USER.service`.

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

## Known difference from desktop

In-app binary replacement is Windows-desktop-only. On Linux, download the new
release and replace the binary manually, then restart the service. Every other
feature is available in the browser; directory and path operations use
server-side paths because a remote browser cannot open the host's file manager.
