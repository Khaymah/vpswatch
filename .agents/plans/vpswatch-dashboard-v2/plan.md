# Dashboard v2 + Disk/Network collectors

Source: owner-supplied dashboard concept (2026-12-03). Kept: KPI row, real-time chart, overview list, events timeline, top table, search, bell, server identity. Dropped (break report-only / ADR-0001 or carry no data): Live Terminal, Restart Services, composite health score, decorative illustrations, per-connection events.

Acceptance: Dashboard shows CPU, Memory, Disk and Network KPIs with 1h sparklines, a status list driven by thresholds, top groups, recent events, and server identity; disk and network history survive restarts and roll up like CPU.

## Phase 4: Collectors
- [x] collect: disk usage per real mount (statfs, skip pseudo fs) on the slow tick, bytes and inodes
- [x] collect: network rx/tx bytes per second from /proc/net/dev (all non-loopback interfaces)
- [x] collect: disk read/write bytes per second from /proc/diskstats (whole disks only)
- [x] model: Host.Disks, Host.Net, Host.DiskIO; HostPoint gains DiskUsedPct (fullest mount), NetRx/TxBytesPerSec, DiskRead/WriteBytesPerSec
- [x] store: migration 003 adds the new HostPoint columns to host_samples and rollups
- [x] analyze: HostStatus (normal/warning/critical per CPU, memory, disk, network, load) from fixed thresholds, pure, fixture tests
- [x] rules: disk_full finding at 90% bytes or inodes (critical at 95%), emits finding events and alerts
- [x] agent.status: hostname, OS pretty name, kernel release, uptime

## Phase 5: Dashboard v2 UI
- [x] header: identity (hostname, OS, kernel, uptime), live badge, bell (open findings + open incident), Ctrl+K search (pages, services, paths)
- [x] KPI row: CPU, Memory, Disk, Network with value, 1h sparkline, change vs 1h ago
- [x] real-time chart: CPU, Memory, Disk I/O, Network with 1h/6h/24h/7d
- [x] overview list: per-signal status from HostStatus
- [x] top groups table (by CPU or memory), recent events timeline with severity badges
- [x] System Health page: disk table per mount (bytes and inodes)

## Notes
- Report only: no action buttons that change the host.
- Network throughput is host-wide; per-process network is out of scope (needs eBPF or netlink accounting).
