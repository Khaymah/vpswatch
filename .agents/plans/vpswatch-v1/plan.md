# vpswatch v1

- Status: active
- Goal: Report-only analyzer for one VPS: spike forensics, memory attribution, service verdicts, file audit, served as a React dashboard over SSH only (ADR-0001)
- Started: 2026-11-30

## Phase 1: Phase 1 Forensics
Acceptance: On a real VPS, running a CPU burn records an incident naming the right service and processes, visible in the dashboard opened with vpswatch open; agent under 30 MB RAM and 1% CPU
- [x] Scaffold: go.mod, internal/model contracts, docs, lint, signed commits (7c95ede)
- [x] UI prototype approved in the owner's reference style (artifact Vt7K3SzPz32Bff1E3162xY)
- [x] Access model decided: SSH only, unix socket, one-time launch token (Plan/ADR/0001)
- [x] collect: Source interface + testdata/proc fixture tree
- [x] collect: host_stat (cpu breakdown incl. iowait/steal), meminfo, loadavg, pressure
- [x] collect: proc_stat, proc_status, proc_io, cmdline, exe, cgroup path; ProcKey tracking and rates
- [x] collect: cgroup v2 cpu.stat and memory.stat per unit
- [x] collect: smaps_rollup PSS on the slow tick; net_sockets listening ports to pid
- [x] collect: loop with fast/slow ticks producing model.Snapshot
- [x] redact: cmdline and env secret patterns, table tests
- [x] classify: signatures.yaml loader, matcher scoring, grouper by cgroup/unit/exe
- [x] analyze: spike detector (baseline, threshold, sustain, hysteresis) and incident builder with cause and culprits
- [x] analyze: host and per-group memory breakdown
- [x] ring + live: generic ring buffer and latest view
- [x] ipc: protocol, server on agent.sock, client
- [x] cmd/vpswatch-agent: wiring, config defaults, signal handling
- [x] web: unix socket server, launch token mint/exchange, session, Host allowlist, CSP, read-only API (/api/live, /api/incidents, /api/groups)
- [x] opener: vpswatch open (ssh -L to remote socket, token via ssh, open browser); verify Windows OpenSSH supports remote unix socket forwarding, else TCP fallback (verified on Linux OpenSSH 9.6 against a real sshd; Windows not testable here, so open falls back automatically to a per-connection ssh stdio bridge, no TCP port on the server)
- [x] ui: Vite + React + TS scaffold with Aurora tokens, built by bun, embedded via go:embed
- [x] ui: Dashboard page (KPIs, CPU chart with incidents, top memory, services summary, events)
- [x] ui: CPU Forensics page
- [x] ui: Memory Analysis page
- [x] deploy: systemd units (agent, web), users, socket dirs, install.sh
- [ ] verify on a real VPS: CPU burn → incident with correct culprit; agent RAM/CPU budget (owner runs `Plan/vps-verification.md`; local container evidence only so far)

## Phase 2: Phase 2 Services intelligence
Acceptance: History survives restarts, 6h-7d ranges work, every group has a usage verdict and findings with evidence and advice, Services and System Health pages done
- [x] store: SQLite (modernc), migrations, incidents and samples, batch writer
- [x] store: rollups 1s→1m→1h and retention
- [x] analyze: baselines (EWMA, p95, RSS slope)
- [x] analyze: rules memory_leak, cpu_spin, idle_hog, over_provisioned, fd_leak, starved, crash_loop
- [x] inventory: systemd units/timers state, crontabs, pm2 list, nginx vhost → upstream port mapping and last request
- [x] usage verdicts: Active / Idle / Orphan / Dead
- [x] ui: range selector backed by rollups
- [x] ui: Services page (search, filters, detail with evidence and advice)
- [x] ui: System Health page (PSI, steal history, failed units, agent self-usage)

## Phase 3: Phase 3 Files and alerts
Acceptance: Disk is attributed to owners with flags and reclaimable totals, watched paths report changes, Telegram alert on incidents and findings, Settings page shows config
- [x] files: ownership mapping (WorkingDirectory, cwd, nginx root, open files)
- [x] files: daily size snapshots and growth, staleness with mount atime accuracy
- [x] files: waste detectors (unrotated logs, backups, node_modules, deleted-but-open, duplicates)
- [x] files: change watch on /etc, /var/www, cron (fanotify or inotify), metadata only
- [x] events feed in the agent
- [x] alerts: Telegram with rate limiting
- [x] ui: File Audit page, Recent events, Settings (read-only view of config)

## Notes
- Owner wants laptop-only access; no mobile, no public exposure (ADR-0001).
- UI target is the approved prototype; Aurora Dark tokens, violet active nav per owner reference.
- Existing tools checked: `below` covers forensics/memory; inventory, file ownership and verdicts are not covered by any lightweight tool. Owner chose to build for personal use first.
- Code only on explicit "نفّذ" from the owner.
