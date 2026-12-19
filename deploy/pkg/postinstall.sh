#!/bin/sh
set -e

getent group vpswatch >/dev/null || groupadd --system vpswatch
id vpswatch >/dev/null 2>&1 || useradd --system --gid vpswatch --no-create-home --home-dir /var/lib/vpswatch --shell /usr/sbin/nologin vpswatch
id vpswatch-web >/dev/null 2>&1 || useradd --system --gid vpswatch --no-create-home --home-dir /var/lib/vpswatch-web --shell /usr/sbin/nologin vpswatch-web

chgrp vpswatch /etc/vpswatch /etc/vpswatch/config.yaml
chmod 0750 /etc/vpswatch
chmod 0640 /etc/vpswatch/config.yaml

if [ -d /run/systemd/system ]; then
	systemd-tmpfiles --create /usr/lib/tmpfiles.d/vpswatch.conf || true
	systemctl daemon-reload || true
	systemctl enable vpswatch-agent.service vpswatch-web.service >/dev/null 2>&1 || true
	systemctl enable --now vpswatch-act.socket >/dev/null 2>&1 || true
	systemctl restart vpswatch-agent.service vpswatch-web.service || true
fi

echo "vpswatch installed. Add yourself to the group: sudo usermod -aG vpswatch \$USER"
