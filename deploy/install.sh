#!/bin/sh
set -eu

REPO=${VPSWATCH_REPO:-Khaymah/vpswatch}
VERSION=${VPSWATCH_VERSION:-latest}
DESTDIR=${DESTDIR:-}
BIN_DIR=${BIN_DIR:-/usr/local/bin}
MODE=""
LISTEN=""
PUBLIC_URL=""
ACME_EMAIL=""
AUTO_UPDATE=1
ALLOW_UNSIGNED=${VPSWATCH_ALLOW_UNSIGNED:-0}
RELEASE_KEY='ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBLXE/w/YzXrTqjT9rJ4Y1CC0p8pSRX6+cSvXbb8dekn'

usage() {
	cat <<'USAGE'
usage: install.sh [--mode ssh|proxy|private|direct] [--public-url URL] [--listen HOST:PORT] [--acme-email EMAIL] [--version vX.Y.Z] [--no-auto-update] [--allow-unsigned]

  ssh      dashboard only over "vpswatch open user@host" (default, nothing listens on the network)
  proxy    listen on 127.0.0.1:8787 behind nginx/Caddy/Cloudflare Tunnel; needs --public-url https://...
  private  listen on a VPN address (Tailscale/WireGuard); needs --listen 100.x.y.z:8787
  direct   serve HTTPS on :443 with Let's Encrypt; needs --public-url https://your.domain

Re-running the script upgrades in place and keeps /etc/vpswatch/config.yaml.
The download is refused unless the release signature verifies (cosign, or
ssh-keygen from OpenSSH 8.1+). --allow-unsigned checks the sha256 only.
Auto-update is on: a daily timer installs signed releases from the same channel
(rc installs follow rc releases, stable installs follow stable ones).
USAGE
}

die() {
	echo "install.sh: $*" >&2
	exit 1
}

latest_release() {
	fetch "https://api.github.com/repos/$REPO/releases?per_page=30" "$1"
	tags=$(tr ',' '\n' <"$1" | sed -n 's/^[[{ ]*"tag_name": *"\([^"]*\)".*/\1/p')
	printf '%s\n' "$tags" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n1 | grep . ||
		printf '%s\n' "$tags" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+-rc\.[0-9]+$' | head -n1 || true
}

while [ $# -gt 0 ]; do
	case "$1" in
	--mode) MODE=${2:-}; shift 2 ;;
	--public-url) PUBLIC_URL=${2:-}; shift 2 ;;
	--listen) LISTEN=${2:-}; shift 2 ;;
	--acme-email) ACME_EMAIL=${2:-}; shift 2 ;;
	--version) VERSION=${2:-}; shift 2 ;;
	--no-auto-update) AUTO_UPDATE=0; shift ;;
	--allow-unsigned) ALLOW_UNSIGNED=1; shift ;;
	-h | --help) usage; exit 0 ;;
	*) usage >&2; die "unknown argument: $1" ;;
	esac
done

if [ -z "$DESTDIR" ]; then
	[ "$(id -u)" -eq 0 ] || die "run as root (sudo sh install.sh ...)"
fi
[ "$(uname -s)" = "Linux" ] || die "the agent runs on Linux only"

case "$(uname -m)" in
x86_64 | amd64) ARCH=amd64 ;;
aarch64 | arm64) ARCH=arm64 ;;
*) die "unsupported architecture: $(uname -m)" ;;
esac

if [ -n "${VPSWATCH_INIT:-}" ]; then
	INIT=$VPSWATCH_INIT
elif [ -d /run/systemd/system ]; then
	INIT=systemd
elif command -v openrc-run >/dev/null 2>&1; then
	INIT=openrc
else
	die "no systemd or OpenRC found; run the binaries yourself (see README)"
fi

valid() {
	[ "$(printf '%s' "$1" | wc -l)" -eq 0 ] && printf '%s' "$1" | grep -Eq "$2"
}

[ -z "$PUBLIC_URL" ] || valid "$PUBLIC_URL" '^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?/?$' || die "--public-url must look like https://host[:port]"
[ -z "$LISTEN" ] || valid "$LISTEN" '^([A-Za-z0-9.-]*|\[[0-9A-Fa-f:]+\]):[0-9]{1,5}$' || die "--listen must look like host:port"
[ -z "$ACME_EMAIL" ] || valid "$ACME_EMAIL" '^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+$' || die "--acme-email is not a valid address"
[ "$VERSION" = "latest" ] || valid "$VERSION" '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$' || die "--version must look like v1.2.3"

case "$MODE" in
"" | ssh) ;;
proxy)
	case "$PUBLIC_URL" in https://*) ;; *) die "--mode proxy needs --public-url https://your.domain" ;; esac
	[ -n "$LISTEN" ] || LISTEN=127.0.0.1:8787
	;;
private)
	[ -n "$LISTEN" ] || die "--mode private needs --listen <vpn-ip>:8787"
	[ -n "$PUBLIC_URL" ] || PUBLIC_URL="http://$LISTEN"
	;;
direct)
	case "$PUBLIC_URL" in https://*) ;; *) die "--mode direct needs --public-url https://your.domain" ;; esac
	[ -n "$LISTEN" ] || LISTEN=":443"
	;;
*) die "unknown mode: $MODE" ;;
esac

fetch() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	else
		die "curl or wget is required"
	fi
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

SRC=""
DEPLOY=""
case "$0" in
*/install.sh)
	if [ -f "$0" ]; then
		DEPLOY=$(cd "$(dirname "$0")" && pwd)
		for d in "$DEPLOY/.." "$DEPLOY/../bin/linux-$ARCH"; do
			if [ -x "$d/vpswatch-agent" ] && [ -x "$d/vpswatch" ] && [ -f "$DEPLOY/vpswatch-agent.service" ]; then
				SRC=$(cd "$d" && pwd)
				break
			fi
		done
	fi
	;;
esac

if [ -z "$SRC" ]; then
	TMP=$(mktemp -d)
	trap 'rm -rf "$TMP"' EXIT
	if [ "$VERSION" = "latest" ]; then
		VERSION=$(latest_release "$TMP/releases.json")
		[ -n "$VERSION" ] || die "could not find the latest release of $REPO"
	fi
	NAME="vpswatch_${VERSION#v}_linux_$ARCH"
	BASE="https://github.com/$REPO/releases/download/$VERSION"
	echo "downloading $NAME.tar.gz"
	fetch "$BASE/$NAME.tar.gz" "$TMP/$NAME.tar.gz"
	fetch "$BASE/checksums.txt" "$TMP/checksums.txt"
	if command -v cosign >/dev/null 2>&1; then
		fetch "$BASE/checksums.txt.sigstore.json" "$TMP/checksums.txt.sigstore.json"
		cosign verify-blob --bundle "$TMP/checksums.txt.sigstore.json" \
			--certificate-identity-regexp "^https://github.com/$REPO/\.github/workflows/release\.yml@refs/tags/v" \
			--certificate-oidc-issuer https://token.actions.githubusercontent.com \
			"$TMP/checksums.txt" >/dev/null 2>&1 || die "checksums.txt signature does not verify"
		echo "signature of checksums.txt verified with cosign"
	elif command -v ssh-keygen >/dev/null 2>&1 && [ "$REPO" = "Khaymah/vpswatch" ]; then
		fetch "$BASE/checksums.txt.sig" "$TMP/checksums.txt.sig" || [ "$ALLOW_UNSIGNED" = "1" ] || die "this release has no checksums.txt.sig; pass --allow-unsigned to check the sha256 only"
		printf 'vpswatch-release %s\n' "$RELEASE_KEY" >"$TMP/signers"
		if ssh-keygen -Y verify -f "$TMP/signers" -I vpswatch-release -n vpswatch-release -s "$TMP/checksums.txt.sig" <"$TMP/checksums.txt" >/dev/null 2>&1; then
			echo "signature of checksums.txt verified with the release key"
		elif [ "$ALLOW_UNSIGNED" = "1" ]; then
			echo "warning: the release signature was NOT verified (--allow-unsigned); checking sha256 only" >&2
		else
			die "the release signature does not verify (needs OpenSSH 8.1+ or cosign); nothing was installed. --allow-unsigned checks the sha256 only"
		fi
	elif [ "$ALLOW_UNSIGNED" = "1" ]; then
		echo "warning: no cosign or ssh-keygen; the release signature was NOT verified (--allow-unsigned)" >&2
	else
		die "cannot verify the release signature: install cosign or OpenSSH 8.1+ (ssh-keygen), or pass --allow-unsigned to check the sha256 only"
	fi
	WANT=$(grep " $NAME.tar.gz\$" "$TMP/checksums.txt" | cut -d' ' -f1)
	[ -n "$WANT" ] || die "$NAME.tar.gz is not listed in checksums.txt"
	[ "$(sha256 "$TMP/$NAME.tar.gz")" = "$WANT" ] || die "checksum mismatch for $NAME.tar.gz"
	tar -xzf "$TMP/$NAME.tar.gz" -C "$TMP"
	SRC="$TMP/$NAME"
	DEPLOY="$SRC/deploy"
fi

if [ "$INIT" = "systemd" ] && [ "$(stat -fc %T /sys/fs/cgroup 2>/dev/null)" != "cgroup2fs" ]; then
	echo "warning: cgroup v2 is not mounted; per-service CPU and memory fall back to process sums" >&2
fi
[ -r /proc/pressure/cpu ] || echo "warning: /proc/pressure is missing (kernel < 4.20 or psi=0); pressure stays at zero" >&2

add_group() {
	getent group "$1" >/dev/null 2>&1 && return 0
	if command -v groupadd >/dev/null 2>&1; then groupadd --system "$1"; else addgroup -S "$1"; fi
}

add_user() {
	id "$1" >/dev/null 2>&1 && return 0
	if command -v useradd >/dev/null 2>&1; then
		useradd --system --gid vpswatch --no-create-home --home-dir "$2" --shell /sbin/nologin "$1"
	else
		adduser -S -D -H -h "$2" -G vpswatch -s /sbin/nologin "$1"
	fi
}

install_owned() {
	if [ -n "$DESTDIR" ]; then
		install "$@"
	else
		install -o root -g vpswatch "$@"
	fi
}

if [ -z "$DESTDIR" ]; then
	add_group vpswatch
	add_user vpswatch /var/lib/vpswatch
	add_user vpswatch-web /var/lib/vpswatch-web
fi

install -d "$DESTDIR$BIN_DIR"
install -m 0755 "$SRC/vpswatch-agent" "$DESTDIR$BIN_DIR/vpswatch-agent"
install -m 0755 "$SRC/vpswatch" "$DESTDIR$BIN_DIR/vpswatch"

install_owned -d -m 0750 "$DESTDIR/etc/vpswatch"
CONFIG=$DESTDIR/etc/vpswatch/config.yaml
NEW_CONFIG=0
if [ ! -f "$CONFIG" ]; then
	install_owned -m 0640 "$DEPLOY/config.example.yaml" "$CONFIG"
	NEW_CONFIG=1
fi

set_web() {
	sed -i "s|^  $1: .*|  $1: $2|" "$CONFIG"
}

if [ -n "$MODE" ] && [ "$MODE" != "ssh" ]; then
	if [ "$NEW_CONFIG" -eq 1 ]; then
		set_web listen "\"$LISTEN\""
		set_web public_url "\"$PUBLIC_URL\""
		[ "$MODE" = "private" ] && set_web allow_plain_http true
		if [ "$MODE" = "direct" ]; then
			DOMAIN=$(echo "$PUBLIC_URL" | sed 's|^https://||; s|[:/].*$||')
			sed -i "s|^    acme_domain: .*|    acme_domain: \"$DOMAIN\"|; s|^    acme_email: .*|    acme_email: \"$ACME_EMAIL\"|" "$CONFIG"
		fi
	else
		echo "note: $CONFIG already exists and was not changed; set web.listen and web.public_url there for --mode $MODE" >&2
	fi
fi

if ! grep -q '^update:' "$CONFIG"; then
	printf '\nupdate:\n  channel: auto\n' >>"$CONFIG"
fi
if [ "$AUTO_UPDATE" -eq 0 ]; then
	sed -i 's|^  channel: .*|  channel: off|' "$CONFIG"
fi

REMOTE=0
has_value() {
	grep -Eq "^$1: *(\"[^\"]+\"|[^\" #][^ ]*)" "$CONFIG"
}
if has_value "  listen"; then
	REMOTE=1
fi
DIRECT=0
if has_value "    acme_domain" || has_value "    cert_file"; then
	DIRECT=1
fi

run() {
	if [ -n "$DESTDIR" ]; then
		echo "skipped (DESTDIR): $*"
	else
		"$@"
	fi
}

if [ "$INIT" = "systemd" ]; then
	UNITS=$DESTDIR/etc/systemd/system
	install -d "$UNITS" "$DESTDIR/usr/lib/tmpfiles.d"
	sed "s|/usr/local/bin|$BIN_DIR|g" "$DEPLOY/vpswatch-agent.service" >"$UNITS/vpswatch-agent.service"
	sed "s|/usr/local/bin|$BIN_DIR|g" "$DEPLOY/vpswatch-web.service" >"$UNITS/vpswatch-web.service"
	install -m 0644 "$DEPLOY/vpswatch.tmpfiles.conf" "$DESTDIR/usr/lib/tmpfiles.d/vpswatch.conf"
	run systemd-tmpfiles --create /usr/lib/tmpfiles.d/vpswatch.conf
	DROPIN=$UNITS/vpswatch-web.service.d
	rm -f "$DROPIN/remote.conf"
	if [ "$REMOTE" -eq 1 ]; then
		install -d "$DROPIN"
		if [ "$DIRECT" -eq 1 ]; then
			install -m 0644 "$DEPLOY/systemd/web-direct.conf" "$DROPIN/remote.conf"
		else
			install -m 0644 "$DEPLOY/systemd/web-remote.conf" "$DROPIN/remote.conf"
		fi
		PORT=$(sed -n 's/^  listen: *"\{0,1\}[^"]*:\([0-9][0-9]*\)"\{0,1\}.*/\1/p' "$CONFIG" | head -n1)
		if [ -n "$PORT" ]; then
			printf 'SocketBindAllow=tcp:%s\nSocketBindDeny=any\n' "$PORT" >>"$DROPIN/remote.conf"
		fi
	fi
	sed "s|/usr/local/bin|$BIN_DIR|g" "$DEPLOY/systemd/vpswatch-update.service" >"$UNITS/vpswatch-update.service"
	install -m 0644 "$DEPLOY/systemd/vpswatch-update.timer" "$UNITS/vpswatch-update.timer"
	install -m 0644 "$DEPLOY/systemd/vpswatch-act.socket" "$UNITS/vpswatch-act.socket"
	sed "s|/usr/local/bin|$BIN_DIR|g" "$DEPLOY/systemd/vpswatch-act@.service" >"$UNITS/vpswatch-act@.service"
	run systemctl daemon-reload
	run systemctl enable --now vpswatch-act.socket
	run systemctl enable vpswatch-agent.service vpswatch-web.service
	if [ "$AUTO_UPDATE" -eq 1 ]; then
		run systemctl enable --now vpswatch-update.timer
	else
		run systemctl disable --now vpswatch-update.timer
	fi
	run systemctl restart vpswatch-agent.service vpswatch-web.service
else
	install -d "$DESTDIR/etc/init.d"
	for s in vpswatch-agent vpswatch-web; do
		if [ "$s" = "vpswatch-web" ] && [ "$DIRECT" -eq 0 ]; then
			sed "s|/usr/local/bin|$BIN_DIR|g; /^capabilities=/d" "$DEPLOY/openrc/$s" >"$DESTDIR/etc/init.d/$s"
		else
			sed "s|/usr/local/bin|$BIN_DIR|g" "$DEPLOY/openrc/$s" >"$DESTDIR/etc/init.d/$s"
		fi
		chmod 0755 "$DESTDIR/etc/init.d/$s"
		run rc-update add "$s" default
	done
	install -d "$DESTDIR/etc/periodic/daily"
	if [ "$AUTO_UPDATE" -eq 1 ]; then
		sed "s|/usr/local/bin|$BIN_DIR|g" "$DEPLOY/openrc/vpswatch-update" >"$DESTDIR/etc/periodic/daily/vpswatch-update"
		chmod 0755 "$DESTDIR/etc/periodic/daily/vpswatch-update"
	else
		rm -f "$DESTDIR/etc/periodic/daily/vpswatch-update"
	fi
	run rc-service vpswatch-agent restart
	run rc-service vpswatch-web restart
fi

LOGIN_USER=${SUDO_USER:-}
if [ -z "$DESTDIR" ] && [ -n "$LOGIN_USER" ] && [ "$LOGIN_USER" != "root" ]; then
	if command -v usermod >/dev/null 2>&1; then usermod -aG vpswatch "$LOGIN_USER"; else addgroup "$LOGIN_USER" vpswatch; fi
	echo "added $LOGIN_USER to group vpswatch (log in again for it to apply)"
fi

INSTALLED=$("$DESTDIR$BIN_DIR/vpswatch" version)
GET="https://raw.githubusercontent.com/$REPO/main/scripts"
if valid "$INSTALLED" '^[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$'; then
	GET="https://github.com/$REPO/releases/download/v$INSTALLED"
fi

echo
echo "vpswatch $INSTALLED installed ($INIT)."
echo "check:   vpswatch status"
if [ "$AUTO_UPDATE" -eq 1 ]; then
	echo "updates: daily, signed releases only (turn off with --no-auto-update or update.channel: off)"
fi
if [ "$REMOTE" -eq 1 ]; then
	echo "log in:  vpswatch login     (prints a one-time link)"
else
	echo
	echo "Next, on your own computer (not on this server):"
	echo "  Windows (PowerShell):  irm $GET/get.ps1 | iex"
	echo "  macOS or Linux:        curl -fsSL $GET/get.sh | sh"
	echo "  then:                  vpswatch setup"
	echo "It asks for this server's address and the user ${LOGIN_USER:-root}, then opens the dashboard."
fi
