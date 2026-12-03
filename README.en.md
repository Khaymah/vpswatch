# vpswatch

[العربية](README.md)

A monitor and analyzer for a single Linux VPS. It tells you who caused a CPU spike, who really holds the memory, which services run but are not used, and who owns which files. You open the dashboard from your laptop over SSH, with no port open on the server. Other modes exist for a reverse proxy, a VPN, or direct HTTPS.

**vpswatch is report-only.** It never kills, renices, restarts, limits or deletes anything on the server.

Screenshots will live in `docs/screenshots/` (none yet).

## Features

- **Spike forensics:** when CPU jumps, it records an `Incident` with the culprit service, the processes that started, and whether the cause was real work, disk wait (iowait) or hypervisor steal.
- **Memory attribution:** per-service RAM split into anonymous memory (what the service really holds), reclaimable page cache, tmpfs/shm, kernel and swap.
- **Services:** systemd units, timers, cron, pm2, ports and nginx vhosts, a verdict per service (Active / Idle / Orphan / Dead), and findings such as memory leak and crash loop.
- **File audit:** which service owns each directory, what grows, what nobody touches, and waste (logs without rotation, backups, `node_modules`, deleted-but-open files, duplicates). File contents are never read.
- **Events and Telegram:** changes in `/etc`, `/var/www` and cron, incidents, findings, failed units, and Telegram alerts with a cooldown and an hourly cap.
- **Dashboard:** Dashboard, CPU Forensics, Memory, Services, System Health, File Audit, Events and Settings (read-only) pages.

## Requirements

- Linux server with systemd or OpenRC (Alpine), amd64 or arm64.
- cgroup v2. This must print `cgroup2fs`:

```bash
stat -fc %T /sys/fs/cgroup
```

- Kernel 4.20 or newer for PSI (`/proc/pressure`). Without it, pressure stays at zero.

## Quick start (from your computer)

One command on your computer, then three questions: server address, user and port. The rest is automatic: an SSH key if you have none, vpswatch installed on the server, and the dashboard opened.

**Windows (PowerShell):**

```powershell
irm https://github.com/Khaymah/vpswatch/releases/latest/download/get.ps1 | iex
```

**macOS and Linux:**

```bash
curl -fsSL https://github.com/Khaymah/vpswatch/releases/latest/download/get.sh | sh
```

The script verifies the release signature and the sha256 before installing anything. After that:

```bash
vpswatch
```

opens the dashboard of your default server. `vpswatch setup` adds another server, `vpswatch servers` lists them, `vpswatch open <name>` opens one.

You need the server address and its SSH password (once) or an existing SSH key.

## Manual install on the server

### 1. One-liner (recommended)

It detects arch and init, downloads the tarball, verifies its checksum, then installs.

```bash
curl -fsSL https://github.com/Khaymah/vpswatch/releases/latest/download/install.sh | sudo sh
```

On a server managed through a panel (aaPanel and the like), run the same line in the panel's terminal. When it finishes, the script prints the command to run on your own computer to open the dashboard.

This is the default `ssh` mode: nothing listens on the network. For the other modes, pass flags after `-s --`:

```bash
curl -fsSL https://github.com/Khaymah/vpswatch/releases/latest/download/install.sh | sudo sh -s -- --mode proxy --public-url https://vps.example.com
```

```bash
curl -fsSL https://github.com/Khaymah/vpswatch/releases/latest/download/install.sh | sudo sh -s -- --mode private --listen 100.64.1.2:8787
```

```bash
curl -fsSL https://github.com/Khaymah/vpswatch/releases/latest/download/install.sh | sudo sh -s -- --mode direct --public-url https://vps.example.com --acme-email you@example.com
```

All flags: `--mode ssh|proxy|private|direct`, `--public-url`, `--listen HOST:PORT`, `--acme-email`, `--version vX.Y.Z`.

- The mode values are written to `/etc/vpswatch/config.yaml` only when that file is new. If it exists, the script prints a note and changes nothing; set `web.listen` and `web.public_url` yourself.
- When run through `sudo` by a normal user, that user is added to group `vpswatch`. Log out and in again.
- On systemd, every mode except `ssh` gets a drop-in at `/etc/systemd/system/vpswatch-web.service.d/remote.conf` that removes `PrivateNetwork=yes`.

### 2. `.deb` or `.rpm`

Download the package from the release page (`https://github.com/Khaymah/vpswatch/releases/latest`) and install it (these commands are untested):

```bash
sudo apt install ./vpswatch_*.deb
```

```bash
sudo dnf install ./vpswatch-*.rpm
```

Binaries go to `/usr/bin` and the services start in `ssh` mode. For the other modes:

1. Set `web.listen` and `web.public_url` (and `web.tls` for `direct`) in `/etc/vpswatch/config.yaml`.
2. Copy the drop-in from `/usr/share/vpswatch/systemd/`: `web-remote.conf` for `proxy` and `private`, `web-direct.conf` for `direct` (it adds `CAP_NET_BIND_SERVICE` for port 443):

```bash
sudo install -D -m 0644 /usr/share/vpswatch/systemd/web-remote.conf /etc/systemd/system/vpswatch-web.service.d/remote.conf
```

```bash
sudo systemctl daemon-reload && sudo systemctl restart vpswatch-web
```

Packages support systemd only. On OpenRC use the script.

### 3. Docker compose

A documented exception for people who want it. The recommended deployment is the binary under systemd.

The agent must see the whole host, so the compose file runs it with `pid: host`, mounts `/` read-only at `/host`, and sets `proc_root: /host`. It runs with `network_mode: none`; remove that line if you want Telegram alerts. The web process runs in a second container with `network_mode: host` in `proxy` mode, listening on `127.0.0.1:8787` of the host. You put a TLS reverse proxy in front of it.

`compose.yaml` and `config.yaml` are in `deploy/docker/` (in the tarball or the repo). Put them side by side, edit `web.public_url` in `config.yaml` (it must be `https`), then:

```bash
docker compose up -d
```

Log in:

```bash
docker compose exec web vpswatch login
```

Limits:

- Inventory (systemd units and timers) is **not available** in a container, because `systemctl` cannot see the host's systemd.
- Numbers can be less precise (cgroup paths and the mount namespace).
- The image is published at `ghcr.io/khaymah/vpswatch` with a version tag and `latest`.

### 4. Manual tarball

Download `vpswatch_<ver>_linux_<arch>.tar.gz` and `checksums.txt` from the release. Verify the checksum (see "Verifying releases"), then:

```bash
tar -xzf vpswatch_<ver>_linux_<arch>.tar.gz
```

```bash
sudo sh vpswatch_<ver>_linux_<arch>/deploy/install.sh
```

When the binaries sit next to the script, it installs them without downloading anything. `VPSWATCH_INIT=systemd|openrc` forces the init system and `BIN_DIR` changes the install directory (default `/usr/local/bin`).

With neither systemd nor OpenRC, run `vpswatch-agent` and `vpswatch web` yourself. The config comes from `--config` or `VPSWATCH_CONFIG`, default `/etc/vpswatch/config.yaml`.

## Dashboard access

There are no passwords and no login form. Entry is always a one-time token.

| Mode | Config | TLS | For |
|---|---|---|---|
| `ssh` (default) | no `web.listen`; no TCP port at all | SSH | your laptop only |
| `proxy` | `web.listen: "127.0.0.1:8787"`, `web.public_url: "https://vps.example.com"`, `web.trusted_proxies: [...]` | the reverse proxy (nginx, Caddy, Cloudflare Tunnel) | public host behind a proxy |
| `private` | `web.listen: "100.64.1.2:8787"`, `web.public_url: "http://100.64.1.2:8787"`, `web.allow_plain_http: true` | WireGuard or Tailscale | private network |
| `direct` | `web.listen: ":443"`, `web.public_url: "https://vps.example.com"`, `web.tls.acme_domain` (+ `acme_email`) or `web.tls.cert_file` and `web.tls.key_file` | vpswatch itself (Let's Encrypt or files) | no proxy |

The web process **refuses to start** when:

- `web.listen` is set and `web.public_url` is missing or is not `http(s)://host[:port]` without a path. Its host is the only allowed Host (DNS rebinding protection).
- it listens on a non-loopback address without TLS, unless `web.allow_plain_http: true` is set **and** the listen address is private (`100.64.0.0/10` for Tailscale, `10/8`, `172.16/12`, `192.168/16` or `fc00::/7`). `0.0.0.0`, `[::]` and public IPs are refused.
- `public_url` is `http` without `allow_plain_http`, so `proxy` mode needs `https`.
- `web.tls` has both `acme_domain` and `cert_file`/`key_file`, or `cert_file` without `key_file`.
- `web.tls` is set and `public_url` is not `https`.
- `acme_domain` is set and `listen` is not on port 443, or the `public_url` host differs from `acme_domain`.
- `login_ttl` is outside 30s to 1h, or `session_max` is smaller than `session_idle` or `remote_session_idle`.

Also: `X-Forwarded-For` is trusted only from peers in `web.trusted_proxies` (IPs or CIDRs); in `proxy` mode an empty list trusts loopback. The token exchange endpoint allows 10 attempts per minute per client.

### Logging in with the remote modes

On the server (you must be in group `vpswatch`):

```bash
vpswatch login
```

It prints a link like `https://vps.example.com/?t=<token>`. The token is valid for 10 minutes (`web.login_ttl`) and works once. The browser swaps it for a session cookie (`__Host-vpswatch`, Secure, HttpOnly, SameSite=Strict). A session ends after 1 hour idle (`web.remote_session_idle`) or 12 hours total (`web.session_max`).

If `web.listen` is empty the command refuses and points you to `vpswatch open`.

```bash
vpswatch sessions
```

Lists sessions (ID, KIND, HOST, STARTED, LAST SEEN).

```bash
vpswatch sessions revoke
```

Revokes all sessions.

### From your laptop over SSH (default mode)

Download the laptop CLI from the release page: `vpswatch-cli_<ver>_<os>_<arch>`, where `<os>` is `linux`, `darwin` or `windows` and `<arch>` is `amd64` or `arm64`. It is a `.tar.gz` (a `.zip` on Windows) holding one binary, `vpswatch`.

```bash
vpswatch open user@host
```

It opens an SSH tunnel from a random `127.0.0.1` port to the server's socket, requests a launch token (valid 60 seconds, one use), and opens your browser. Stop the command (Ctrl+C) and the session dies.

Flags (before the host): `--ssh <binary>`, `--remote-cmd <path>`, `--remote-socket <path>`, `--stdio`, `--no-browser`. Anything after `--` is passed to `ssh`. On Windows `--stdio` is the default, because Windows OpenSSH cannot forward unix sockets (confirmed on a real server). On other systems `open` probes the tunnel before opening the browser and falls back to stdio by itself. To force it:

```bash
vpswatch open --stdio user@host
```

**Plain OpenSSH alternative** (nothing to install on the laptop). The command prints a `token <token>` line. Open `http://127.0.0.1:8080/?t=<token>` in your browser and leave ssh running:

```bash
ssh -t -L 127.0.0.1:8080:/run/vpswatch/web.sock user@host vpswatch launch --port 8080
```

## aaPanel and other hosting panels

The agent detects aaPanel by `/www/server/panel`. It then:

- reads nginx vhosts from `/www/server/panel/vhost/nginx` as well as `/etc/nginx/sites-enabled` and `conf.d`,
- adds `/www/wwwroot`, `/www/wwwlogs`, `/www/backup` and `/www/server/data` to the file audit,
- watches `/www/wwwroot` and `/www/server/panel/vhost` for changes.

`vpswatch status` shows the detected panel. For other panels or layouts, configure it:

```yaml
inventory:
  panel: auto
  nginx_conf_dirs: [/etc/nginx/sites-enabled, /usr/local/lsws/conf/vhosts]
files:
  extra_roots: [/home/sites]
  watch_paths: [/etc, /var/www, /var/spool/cron, /home/sites]
```

`inventory.panel` accepts `auto`, `none` or `aapanel`. Setting `nginx_conf_dirs` replaces the defaults.

## Telegram alerts

1. Create a bot with `@BotFather` and get your chat id.
2. Store the bot credential in a file with mode `0640`, owner `root:vpswatch` (paste it, then press Ctrl+D):

```bash
sudo install -m 0640 -o root -g vpswatch /dev/stdin /etc/vpswatch/telegram.secret
```

3. In `/etc/vpswatch/config.yaml`:

```yaml
alerts:
  min_severity: warning
  telegram:
    enabled: true
    credential_file: /etc/vpswatch/telegram.secret
    chat_id: "123456789"
    api_url: https://api.telegram.org
```

4. Restart:

```bash
sudo systemctl restart vpswatch-agent
```

The agent refuses a credential file that others can read, and `api_url` must be `https`. `critical` events bypass the hourly cap (`alerts.max_per_hour`) but not the cooldown (`alerts.cooldown`).

## Upgrading (automatic)

The installer enables `vpswatch-update.timer` (a daily script on OpenRC). Once a day, at a random time, it:

1. looks for a newer release **on the same channel**: `-rc.N` installs move only to newer rc releases, `vX.Y.Z` installs only to newer stable ones;
2. verifies the signature on `checksums.txt` against the key compiled into the binary, then the sha256; anything wrong and nothing is installed;
3. swaps the binaries and restarts vpswatch;
4. rolls back by itself if the agent does not answer with the new version within 60 seconds.

Every update raises an `agent_updated` event, which also reaches Telegram when alerts are on.

```bash
vpswatch update
```

tells you whether a newer release exists on your channel; `sudo vpswatch update --apply` installs it now. To turn auto-update off:

```yaml
update:
  channel: off
```

or install with `--no-auto-update`. Channels: `auto` (from the installed version), `stable`, `rc`, `off`.

Auto-update skips `.deb`/`.rpm` installs (use apt or dnf), Docker (`docker compose pull && docker compose up -d`) and development builds.

## Verifying releases

Each release has a `checksums.txt` signed twice: with the release key (`checksums.txt.sig`, an SSH signature) and with cosign keyless (`checksums.txt.sigstore.json`). `install.sh`, `get.sh`, `get.ps1` and `vpswatch setup` verify the signature before installing anything, and refuse to continue when it fails or when no verifier is present (`cosign`, or `ssh-keygen` from OpenSSH 8.1 or newer). To continue with sha256 only, at your own risk: `--allow-unsigned` for `install.sh`, or `VPSWATCH_ALLOW_UNSIGNED=1` for `get.sh` and `get.ps1`. To verify by hand:

```bash
cosign verify-blob --bundle checksums.txt.sigstore.json --certificate-identity-regexp 'https://github.com/Khaymah/vpswatch/.github/workflows/release.yml@refs/tags/v.*' --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
```

```bash
sha256sum --check --ignore-missing checksums.txt
```

## Development

Needs Go 1.24 or newer, bun for the UI, and golangci-lint v2. Release builds use `CGO_ENABLED=0`.

| Command | What it does |
|---|---|
| `make build` | builds the binaries for this machine into `bin/` |
| `make build-linux` | builds `vpswatch-agent` and `vpswatch` for amd64 and arm64 into `bin/linux-<arch>/` |
| `make ui` | builds the React SPA into `internal/web/dist` (embedded by Go). Run it before `make build` |
| `make ui-dev` | Vite dev server for the UI |
| `make ui-test` | UI typecheck and tests |
| `make test` | Go tests with `-race` |
| `make lint` | golangci-lint |
| `make dist` | builds the UI, then tarballs, zips and `checksums.txt` in `dist/` |

Before any PR run `make lint test ui-test`. Rules: [CONTRIBUTING.md](CONTRIBUTING.md) and [docs/CONVENTIONS.md](docs/CONVENTIONS.md) (Arabic). Architecture: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) (Arabic). To report a vulnerability: [SECURITY.md](SECURITY.md).

Status: phases 1 to 3 are implemented and tested locally; a run on a real VPS is still pending (steps in `Plan/vps-verification.md`).

## License

Apache-2.0. See [LICENSE](LICENSE).
