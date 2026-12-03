# vpswatch v2: من "عرض أرقام" إلى "مساعد يفهم السيرفر ويقول ماذا أفعل"

Status: in progress. Owner on 2026-12-03 (after 0.2 landed): "اشتغل بلا توقف على جميع البنود حرفيا حتى ينتهي كل شيء": finish the remaining UX notes, then 0.3, 0.4 and 0.5 in order, without stopping to ask. This replaces the note "nothing from 0.3+ starts before 0.2 is verified". Work order: UX leftovers -> W (ADR-0005) -> N -> D2 -> C -> 0.3 UI + onboarding -> X (ADR-0006) -> M -> R -> AI. Commit and push after each item with `make lint test`; check `git status -sb` shows the branch (not a detached HEAD) before every push.
Owner's words:
- "محتاج أفهم السيرفر ببساطة … أعرف مشاكل السيستم فين … تحليل أتخذ قرار بناءً عليه … الخدمات الميتة ميتة ليه، هل لم تُستخدم منذ زمن … المستهلك كثير مستهلك فين بالضبط جواه عشان أصلحه"
- UI: Arabic first, built RTL, simplified MSA, English optional.
- "زود اللي برا الخطة … طورها أكتر بكتير … إشعارات ديسكورد وسلاك كمان حسب الإعدادات … يقدر يغير الإعدادات كاملة من الداشبورد … setup script بسيط … onboarding أسئلة، حتى شخص غير تقني يقدر يثبت على الـ VPS وجهازه"

Real server facts: aaPanel, ~20 pm2 apps under two users (bun/node), 11 nginx vhosts proxy to ports nobody listens on, mysqld + postgres, 6 cores, 11.7 GiB RAM, disk 78%, Windows laptop.

## The product in one line

A person who is not a sysadmin installs it with one command, answers a few questions, and from then on gets, in plain Arabic: is my server fine, what needs me, why, and what to do; on the dashboard and in the chat app they already use.

## Seven questions the product answers
1. هل السيرفر بخير الآن؟
2. ما الذي يحتاج انتباهي، مرتباً بالأهمية؟
3. ما الذي يمكن حذفه أو إيقافه بأمان؟
4. من يستهلك الموارد، وأين بالضبط داخله؟
5. لماذا حدثت المشكلة، وما الذي تغيّر قبلها؟
6. متى سأحتاج سيرفراً أكبر؟
7. هل السيرفر آمن ومواقعي تعمل من الخارج ونسخي الاحتياطية سليمة؟

## Structural decisions (each needs an ADR before code)
- **App as the unit** (ADR-0004): one App = processes (pm2 app / systemd unit / php site) + domains nginx sends to it + folder + logs + cron + database share. Everything is shown per app, apps group into projects (clients).
- **Insight as the output** (ADR-0004): {what, since when, why with evidence, impact, action as text, confidence, stable id}. Charts are evidence inside an insight.
- **Settings writable from the dashboard** (ADR-0005, replaces "API is read-only"): see Release 2. The host stays untouched; only vpswatch's own settings change.
- **Checks that leave the box** (ADR-0006): uptime/TLS checks call the server's own domains from the server; nothing else is contacted.

## Release 0.2 "أفهم سيرفري" (first value on the real server)

### A. App model
- [x] model.App: id, name, kind (pm2, systemd, php-site, static-site, cron-only, database), owner user, state, processes, listening ports, domains, dir, log files, cron entries, started_at, restarts, project
- [x] link rules with kept evidence: vhost→app by upstream port = listening port; php/static site → app by root dir; pm2 app → dir by pm_cwd; cron → app by path prefix; database → app by connection string host/db name found in the app's env file names only (never values) or left unlinked
- [x] orphans stay visible: domains with no app, apps with no domain, listening ports with no domain
- [x] app registry in the store with first_seen/last_seen/state history, so "since when" survives restarts
- [x] fixtures copied from the real layout (aaPanel + pm2 two users + bun)

### B. Last use and "why stopped"
- [x] nginx access logs as aggregates only, per vhost: last request, requests/hour, status classes, top 20 paths without query string, p50/p95 request_time when logged; no client IPs, no raw lines stored; rotated .gz read once for history; incremental by offset+inode
- [x] last_used per app = max(last request, last CPU activity above idle, last cron run)
- [x] stop reasons as distinct states with a date: nginx points to a port nobody listens on; pm2 stopped or daemon down (pid files; pm2.log is not read); unit failed with systemd's Result and exit status; crash loop
- [ ] stop reasons not done yet: "not started since boot" and "disabled on purpose"
- [x] "unused" = running, no requests and no CPU for N days (default 14)

### D1. First insights (pure, table-driven, fixture tests)
- [x] rule table: condition + evidence builder + impact + action text (ar/en) + confidence
- [x] ranking by impact × confidence; grouping (11 dead sites → one insight with a list)
- [x] cleanup candidates with the saving in RAM and disk
- [x] capacity: days until each mount is full, RAM headroom at peak hour

### E. Arabic-first UI
- [ ] glossary in simplified MSA agreed with the owner (written in `ui/src/i18n/ar.ts` and shown in screenshots; the owner has not confirmed it yet) (تطبيق، موقع، مشروع، الذاكرة المستخدمة فعلاً، متوقف، غير مستخدم، يحتاج انتباهك …)
- [x] i18n ar (default, RTL) + en (LTR), two string files, logical CSS, numbers/paths LTR-isolated, Arabic UI font
- [x] pages: الرئيسية (جملة الحالة، المشاكل مرتبة، ما يمكن حذفه، السعة) · التطبيقات (الاسم، الحالة، آخر استخدام، حصته) · صفحة التطبيق (ما هو، هل يُستخدم، أين استهلاكه، ما المشكلة، ماذا أفعل، السجل الزمني) · الإعدادات
- [x] RTL designed from scratch; every number has a plain sentence; jargon under "تفاصيل تقنية"; reviewed at 1440 and 390

### S. Setup a non-technical person can finish
- [x] one line on the laptop (PowerShell and sh): downloads the CLI for the OS, verifies its signature, puts it on PATH
- [x] `vpswatch setup` wizard (English prompts for now: Arabic renders unreliably in Windows terminals; the Arabic part is the dashboard): asks server address and user; tests SSH; if there is no key, creates one and installs it after one password prompt; runs the server installer over SSH; saves the server as a profile
- [x] after setup: `vpswatch` alone opens the dashboard of the default server; desktop/start-menu shortcut on Windows and macOS; `vpswatch servers` lists/adds/removes profiles
- [x] server-only path for panel users: one line in the panel terminal installs and prints what to run on the laptop
- [x] security review of B and S (2026-12-03): 2 High, 5 Medium fixed with tests; accepted risks recorded in ADR-0004

## Release 0.3 "أعرف السبب وأُبلَّغ"

### C. Where exactly inside
- [ ] per app process tree with CPU/RAM per process and child (server vs worker), threads, FDs, open sockets/files counts
- [ ] patterns: hour-of-day × day-of-week heatmap; "always high" vs "spikes at 03:00"
- [ ] correlation of a spike with request rate (traffic), cron entries at that minute (job), deploy/restart just before (change), none (leak/loop)
- [ ] memory growth MiB/day with R², resets on restart, ETA to the limit or to host pressure
- [ ] disk per app: folder, logs, uploads, growth/day, biggest subfolders, logs without rotation
- [ ] databases at file level, no credentials: size and growth per database and biggest tables from the data dir (mysql, postgres); slow-query log aggregates when it exists
- [ ] nginx per app: most-hit and slowest paths, 5xx bursts with their window
- [ ] app logs (pm2 out/err, php-fpm, nginx error): error lines per hour and the top repeated messages with numbers and ids masked; nothing stored raw

### D2. Root cause and change timeline
- [ ] incident → culprit app → trigger (traffic on domain D, cron job J, deploy at T, unknown) with the timeline
- [ ] change timeline: file changes, deploys (app dir mtime, git HEAD change), restarts, config edits, package upgrades (dpkg/rpm log) shown before each incident
- [ ] `vpswatch ignore <id>` and "تجاهل" in the dashboard hide accepted insights, with expiry

### N. Notifications by settings
- [ ] channels: Telegram, Discord webhook, Slack webhook, generic webhook (JSON), each optional and many at once
- [ ] per channel: minimum severity, which kinds, quiet hours, language (ar/en); shared cooldown and hourly cap; critical bypasses quiet hours
- [ ] messages are insights (what, why, what to do), not raw events; grouped; recovery sent once
- [ ] "أرسل رسالة تجريبية" from the dashboard; delivery failures become an insight
- [ ] weekly digest in Arabic: حالة السيرفر، أهم 3 مشاكل، ما كبر هذا الأسبوع، ما يمكن حذفه، توقع السعة

### W. Settings from the dashboard (ADR-0005)
- [ ] first-open onboarding in the dashboard (5 questions): language; confirm detected panel and apps; name projects (group apps by client); where to notify + send a test; weekly report day (moved from 0.2: every answer but the language needs the write path)
- [ ] agent-owned settings file layered over /etc/vpswatch/config.yaml; every change validated by the same config.Validate, applied live when possible, with "يحتاج إعادة تشغيل" when not
- [ ] all settings editable, in plain Arabic with defaults and help; the few that need root (listen address, TLS, sockets) show the exact command instead of failing silently
- [ ] secrets (webhook URLs, bot credentials) are write-only: stored 0600 by the agent, never returned by the API, shown as "مضبوط"
- [ ] write path hardening: POST only on /api/settings and /api/insights/*/ignore, Origin + custom header check, SameSite=Strict session, session younger than 15 min in remote modes, rate limit, body size cap, CSP unchanged
- [ ] every change is an event (who, what key, when; never the value of a secret) and goes to notifications when severity allows
- [ ] export/import settings as a file; reset to defaults

## Release 0.4 "آمن ويعمل من الخارج"

### X. Outside view and safety (previously out of scope)
- [ ] uptime from the server itself to each domain it serves (through public DNS): status, response time, wrong-vhost detection; clear note that this is not an outside probe
- [ ] TLS certificates: expiry per domain, chain problems, days left; renewal job present or not
- [ ] exposure: ports listening on public addresses with the app behind each; databases/redis/admin panels reachable from outside; firewall state (ufw/firewalld/nft) read-only
- [ ] logins: failed SSH logins per day and top sources as counts, new successful login from a new address, password login still enabled, root login enabled
- [ ] updates: pending security updates count, reboot required, kernel age, EOL distro
- [ ] backups: where backups are written (panel backups, cron dumps), last successful one per app/database, size trend, "no backup found for X"
- [ ] secrets hygiene by metadata only: world-readable .env files, .git folders under web roots, backup archives inside web roots

## Release 0.5 "أكثر من سيرفر وتقارير"

### M. Several servers
- [ ] CLI profiles for many servers (already in S); `vpswatch open <name>`
- [ ] overview page across servers on the laptop: the CLI pulls each server's summary over SSH and shows one list of problems; no central service, no new listener
- [ ] compare servers: headroom, cost per project

### R. Reports
- [ ] share per app and per project of CPU, RAM, disk, traffic over a month; CSV and printable page (for client maintenance pricing)
- [ ] monthly server report in Arabic: what happened, what was fixed, what is next

### AI (optional, off by default)
- [ ] "اشرح لي" on an insight: sends only that insight's aggregated evidence to a model the owner configures with their own key; redaction first; never raw logs, cmdlines or paths the owner marks private

## Always
- [ ] Verify every release on the real server: each wrong or unclear insight becomes a fixture and a fix
- [ ] Budget: agent RAM < 30 MiB and CPU < 1% of host outside audits, with log reading on
- [ ] Security review for B (log reading), W (write path), S (setup script, key handling), X (login data)

## Notes
- The host is never changed: actions are commands shown as text. The exceptions are vpswatch's own files: settings (W), its updater (ADR-0003), its installer.
- Privacy: no client IPs stored, no query strings, no request bodies, no DB credentials, no secret values in API responses or events.
- Solo constraint: releases are sized so each one is usable alone; 0.2 first, nothing from 0.3+ starts before 0.2 is verified on the server.
