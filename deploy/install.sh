#!/bin/sh
set -eu

BIN_DIR=${BIN_DIR:-/usr/local/bin}
SRC_DIR=$(cd "$(dirname "$0")" && pwd)
ARCH=$(uname -m)
case "$ARCH" in
  x86_64) GOARCH=amd64 ;;
  aarch64|arm64) GOARCH=arm64 ;;
  *) echo "unsupported arch: $ARCH" >&2; exit 1 ;;
esac

if [ "$(id -u)" -ne 0 ]; then
  echo "run as root: sudo $0" >&2
  exit 1
fi

if [ "$(stat -fc %T /sys/fs/cgroup)" != "cgroup2fs" ]; then
  echo "warning: cgroup v2 not mounted at /sys/fs/cgroup; per-service cpu and memory will fall back to process sums" >&2
fi
if [ ! -r /proc/pressure/cpu ]; then
  echo "warning: /proc/pressure missing (kernel < 4.20 or psi=0); pressure stays at zero" >&2
fi

find_bin() {
  for candidate in "$SRC_DIR/$1" "$SRC_DIR/../bin/linux-$GOARCH/$1" "$SRC_DIR/bin/linux-$GOARCH/$1"; do
    if [ -x "$candidate" ]; then
      echo "$candidate"
      return 0
    fi
  done
  echo "binary $1 not found next to install.sh or in bin/linux-$GOARCH/ (run make build-linux)" >&2
  return 1
}

AGENT_BIN=$(find_bin vpswatch-agent)
CLI_BIN=$(find_bin vpswatch)

getent group vpswatch >/dev/null || groupadd --system vpswatch
id vpswatch >/dev/null 2>&1 || useradd --system --gid vpswatch --no-create-home --home-dir /var/lib/vpswatch --shell /usr/sbin/nologin vpswatch
id vpswatch-web >/dev/null 2>&1 || useradd --system --gid vpswatch --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin vpswatch-web

install -m 0755 "$AGENT_BIN" "$BIN_DIR/vpswatch-agent"
install -m 0755 "$CLI_BIN" "$BIN_DIR/vpswatch"

install -d -m 0750 -o root -g vpswatch /etc/vpswatch
if [ ! -f /etc/vpswatch/config.yaml ]; then
  install -m 0640 -o root -g vpswatch "$SRC_DIR/config.example.yaml" /etc/vpswatch/config.yaml
fi

install -m 0644 "$SRC_DIR/vpswatch.tmpfiles.conf" /usr/lib/tmpfiles.d/vpswatch.conf
systemd-tmpfiles --create /usr/lib/tmpfiles.d/vpswatch.conf
install -m 0644 "$SRC_DIR/vpswatch-agent.service" /etc/systemd/system/vpswatch-agent.service
install -m 0644 "$SRC_DIR/vpswatch-web.service" /etc/systemd/system/vpswatch-web.service

SSH_USER=${SUDO_USER:-}
if [ -n "$SSH_USER" ] && [ "$SSH_USER" != "root" ]; then
  usermod -aG vpswatch "$SSH_USER"
  echo "added $SSH_USER to group vpswatch (log in again for it to apply)"
fi

systemctl daemon-reload
systemctl enable --now vpswatch-agent.service vpswatch-web.service
systemctl restart vpswatch-agent.service vpswatch-web.service

echo
echo "installed. check: systemctl status vpswatch-agent vpswatch-web && vpswatch status"
echo "from your laptop: vpswatch open ${SSH_USER:-root}@<this-host>"
