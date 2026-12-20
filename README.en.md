# vpswatch

[العربية](README.md)

A monitor and analyzer for a single Linux VPS. It tells you who caused a CPU spike, who really holds the memory, which services run but are not used, and who owns which files. You open the dashboard from your laptop over SSH, with no port open on the server. Other modes exist for a reverse proxy, a VPN, or direct HTTPS.

**vpswatch reports; it does not act on its own.** It never kills, renices, limits or deletes anything on the server. The only exception is optional: the restarts and reloads you list yourself in `/etc/vpswatch/actions.yaml`, each run only when you click it in a dashboard opened over SSH (see [Allowed actions](#allowed-actions-optional)).

Screenshots will live in `docs/screenshots/` (none yet).

## Features

vpswatch tells you in plain words whether the server is fine, what needs you, why, and what to do. Numbers and charts are there as evidence under each problem.

- **Problems ranked by importance:** nginx sites with no running app behind them, stopped pm2 apps, failed services with the reason, memory leaks, when the disk fills up, apps that run but nobody uses. Each comes with the cause, the next step and a command to copy.
- **The app is the unit:** every app (pm2, systemd or site) with its domains, folder and cron: is it running, is it used, how much it consumes, **and where exactly inside it** (process tree, weekly pattern, memory growth, disk, the slowest pages, the most repeated errors in its logs and in its site error log, MySQL and PostgreSQL slow-query counts, and slow PHP requests with the function they waited in). When an app is stopped it says why: failed, disabled on purpose, or not run since the last boot.
- **Why it happened:** every CPU spike carries its likely cause (a scheduled job, a deploy, a traffic rise, or the app itself) and what changed before it.
- **Security:** do your sites answer, when certificates expire, what listens on the network, password login, security updates, backups, and files that may expose secrets.
- **Notifications:** Discord, Slack, Telegram and a generic webhook. One message when a problem appears, one when it is resolved, and a weekly report. Severity, language and quiet hours per channel.
- **Settings from the dashboard:** no file editing, and no restart for most of them.
- **Reports:** each app's and project's share of the server over a month (CSV and a printable page), and all your servers in one place from your computer.
- **Arabic first:** the UI is built right-to-left; English is an option.

vpswatch is **read-only**: it never stops a service, deletes a file or changes anything on the server on its own. Commands are shown as text for you to run. The only exception is the [allowed actions](#allowed-actions-optional) you list yourself.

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
irm https://raw.githubusercontent.com/Khaymah/vpswatch/main/scripts/get.ps1 | iex
```

**macOS and Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/scripts/get.sh | sh
```

The script verifies the release signature and the sha256 before installing anything. On Windows it also adds a `vpswatch` shortcut to the Desktop and the Start menu that opens your default server (`VPSWATCH_NO_SHORTCUT=1` skips it). After that:

```bash
vpswatch
```

opens the dashboard of your default server. `vpswatch setup` adds another server, `vpswatch servers` lists them, `vpswatch open <name>` opens one.

You need the server address and its SSH password (once) or an existing SSH key.

## Manual install on the server

### 1. One-liner (recommended)

It detects arch and init, downloads the tarball, verifies its checksum, then installs.

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/deploy/install.sh | sudo sh
```

On a server managed through a panel (aaPanel and the like), run the same line in the panel's terminal. When it finishes, the script prints the command to run on your own computer to open the dashboard.

This is the default `ssh` mode: nothing listens on the network. For the other modes, pass flags after `-s --`:

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/deploy/install.sh | sudo sh -s -- --mode proxy --public-url https://vps.example.com
```

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/deploy/install.sh | sudo sh -s -- --mode private --listen 100.64.1.2:8787
```

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/deploy/install.sh | sudo sh -s -- --mode direct --public-url https://vps.example.com --acme-email you@example.com
```

All flags: `--mode ssh|proxy|private|direct`, `--public-url`, `--listen HOST:PORT`, `--acme-email`, `--version vX.Y.Z`.

- The mode values are written to `/etc/vpswatch/config.yaml` only when that file is new. If it exists, the script prints a note and changes nothing; set `web.listen` and `web.public_url` yourself.
- When run through `sudo` by a normal user, that user is added to group `vpswatch`. Log out and in again.
- On systemd, every mode except `ssh` gets a drop-in at `/etc/systemd/system/vpswatch-web.service.d/remote.conf` that removes `PrivateNetwork=yes`.

### 2. `.deb` or `.rpm`

Download the package from the release page (`https://github.com/Khaymah/vpswatch/releases`) and install it (these commands are untested):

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

The agent must see the whole host, so the compose file runs it with `pid: host`, mounts `/` read-only at `/host`, and sets `proc_root: /host`. It runs with `network_mode: none`; remove that line if you want notifications, the site checks or AI explanations. The web process runs in a second container with `network_mode: host` in `proxy` mode, listening on `127.0.0.1:8787` of the host. You put a TLS reverse proxy in front of it.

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

## Notifications (Discord, Slack, Telegram, webhook)

The easy way is the dashboard: **Settings → Notification channels → Add a channel**, then "Send a test message".

- **Discord:** channel settings → Integrations → Webhooks → copy the URL (it starts with `https://discord.com/api/webhooks/`).
- **Slack:** add an Incoming Webhook and copy the URL (it starts with `https://hooks.slack.com/services/`).
- **Telegram:** create a bot with `@BotFather` and get your chat id.
- **Generic webhook:** any `https` URL; it receives JSON with the problem in Arabic and English.

What you get:

- One message per new problem (what, why, what to do) and a "resolved" message when it goes away.
- Per channel: minimum severity, which kinds, language and quiet hours. Urgent problems bypass quiet hours.
- A weekly report on the day and hour you choose.
- A channel whose delivery fails shows up as a problem on the home page.

Webhook URLs and bot credentials are stored in a `0600` file owned by the agent and never come back in the UI or the API after saving.

Telegram can still be configured from the root config as before (`alerts.telegram` in `/etc/vpswatch/config.yaml` with a `credential_file`).

## Settings from the dashboard

- Editable in the UI: language, notifications, thresholds, file and watch paths, checks, ignored problems, projects, update channel.
- **Not** editable in the UI: listen address, TLS and sockets. Those live in `/etc/vpswatch/config.yaml` and need root.
- Changes are saved to `/var/lib/vpswatch/settings.yaml`, and every change is recorded as an event.
- In the network access modes, a change needs a `vpswatch login` that is less than 15 minutes old.
- To ignore a problem you accept, use "Ignore" on its card, or on the server:

```bash
vpswatch ignore --days 30 unused_apps
```

## Security and checks

The **Security** page answers: do my sites answer, when do certificates expire, what listens on the network, is password login on, are security updates waiting, are there recent backups, are there files that may expose secrets.

- The site check requests the home page of each nginx domain every 5 minutes **from the server itself**, so it is not an outside probe. Turn it off in Settings (`checks.sites`).
- The other checks read names, permissions, dates and a few specific settings values. The contents of `.env` files are never read.
- Firewall: we know whether it is active; we do not read its rules.

## Reports and several servers

On the server:

```bash
vpswatch report --days 30
```

```bash
vpswatch report --days 30 --csv > report.csv
```

From your computer, across all saved servers:

```bash
vpswatch overview
```

```bash
vpswatch overview --html
```

The second one writes an Arabic page on your computer and opens it. There is no central service: the CLI asks each server over SSH.

To price each project's share of a server:

```bash
vpswatch servers cost mail 20 USD
```

## AI explanations (optional)

Off by default. When you turn it on in **Settings** and add your own Anthropic API key, an "Explain" button appears on every problem.

- Only the problem you click is sent, after removing IP addresses, emails and any path you mark as private.
- Nothing is sent before you click, and the cost is on your Anthropic account.
- The limit is 10 explanations an hour.

## Allowed actions (optional)

Off by default: with no `/etc/vpswatch/actions.yaml`, nothing can run. To allow a few fixes from the dashboard, write the file as root:

```yaml
actions:
  - id: restart-shop
    verb: pm2_restart
    target: shop-api
    user: deploy
    pm2_bin: /home/deploy/.nvm/versions/node/v20.11.0/bin/pm2
  - id: restart-redis
    verb: unit_restart
    target: redis-server.service
  - id: reload-nginx
    verb: nginx_reload
```

Then check it:

```bash
sudo vpswatch actions
```

- Three verbs only: restart a pm2 app, restart a `.service`, or run `nginx -t` and reload nginx if the test passes. There is no free shell.
- nginx is tested with `/etc/nginx/nginx.conf`. If yours lives elsewhere (aaPanel: `/www/server/nginx/conf/nginx.conf`), add `conf: <path>` to the `nginx_reload` action.
- The file is owned by root and cannot be changed from the dashboard. A separate root executor (`vpswatch-act.socket`, systemd only) reads it again before each run and runs a fixed command with no shell.
- The **Actions** page shows the exact command before you confirm. The chat can suggest a listed action as a card, and it runs only when you click.
- Actions run only from a dashboard opened over SSH. With `web.listen` set they are off, unless the file has `allow_with_listener: true`.
- At most 10 runs an hour, two minutes between runs of the same action. Every run is logged and sent to your notification channels.

Design and threat model: [ADR-0011](Plan/ADR/0011-allowlisted-actions.md).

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

**On the laptop:** `vpswatch` (or `vpswatch open`) looks for a newer release in the background at most once a day, verifies its signature and installs it for the next launch. This applies when you installed with `get.ps1` or `get.sh` without sudo. `vpswatch update` tells you whether one is available and `vpswatch update --apply` installs it now. To turn it off, set `"auto_update": false` in `servers.json`. The dashboard header shows the server and laptop versions, and updates the laptop with one click. If your laptop runs a release older than rc.7, reinstall once with `get.ps1` or `get.sh`; self-update starts at rc.7.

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
