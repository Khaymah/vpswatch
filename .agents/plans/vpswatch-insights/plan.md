# vpswatch v2: من "عرض أرقام" إلى "مساعد يفهم السيرفر ويقول ماذا أفعل"

Status: in progress. Owner on 2026-12-03: "اشتغل بلا توقف على جميع البنود حرفيا" and later "كمل ... وكله بلا توقف والشغل ارفعه على جيت هب أول بأول": finish every item of this plan in order without stopping to ask, and push after each piece (nothing stays only in the cloud session). This replaces the note "nothing from 0.3+ starts before 0.2 is verified". The plan ends at 0.5; the owner also said "0.6, 0.7" but no such releases are defined here.
Progress log (update on every push): backend for W, N, D2, C and X is merged; UI for settings/onboarding is merged; UI for app analysis, incident trigger, databases and the security page is being built by a subagent (uncommitted work under ui/ belongs to it until it reports). Next after that: M, R, AI (0.5), docs (README, ARCHITECTURE), security review of W and X, PR body. Before every push: `git status -sb` must show the branch, and the secret scanner needs `// allow-secret` on false positives (Go) or a named constant (TS).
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
- [x] nginx access logs as aggregates only, per vhost: last request, requests/hour, status classes, top 20 paths without query string, average, p95 and longest request_time per path when logged; no client IPs, no raw lines stored; rotated .gz read once for history; incremental by offset+inode
- [x] last_used per app = max(last request, last CPU activity above idle, last cron run)
- [x] stop reasons as distinct states with a date: nginx points to a port nobody listens on; pm2 stopped or daemon down (pid files; pm2.log is not read); unit failed with systemd's Result and exit status; crash loop
- [x] stop reasons "not started since boot" and "disabled on purpose": services the admin added under `/etc/systemd/system` that are inactive are listed with the reason (disabled on purpose, enabled but not run since boot, stopped after running); oneshot and timer-driven units are left out; a disabled unit raises no insight; pm2 whose daemon was last seen before the boot says so. Not verified on the real server
- [x] "unused" = running, no requests and no CPU for N days (default 14)

### D1. First insights (pure, table-driven, fixture tests)
- [x] rule table: condition + evidence builder + impact + action text (ar/en) + confidence
- [x] ranking by impact × confidence; grouping (11 dead sites → one insight with a list)
- [x] cleanup candidates with the saving in RAM and disk
- [x] capacity: days until each mount is full, RAM headroom at peak hour

### E. Arabic-first UI
- [x] glossary in simplified MSA agreed with the owner (written in `ui/src/i18n/ar.ts` and shown in screenshots; approved by the owner on 2026-12-03) (تطبيق، موقع، مشروع، الذاكرة المستخدمة فعلاً، متوقف، غير مستخدم، يحتاج انتباهك …)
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
- [x] per app process tree with CPU/RAM per process and child (server vs worker), threads, FDs, open sockets/files counts (the open-descriptor count is split into connections, files and pipes on demand for the app page)
- [x] patterns: hour-of-day × day-of-week heatmap; "always high" vs "spikes at 03:00"
- [x] correlation of a spike with request rate (traffic), cron entries at that minute (job), deploy/restart just before (change), none (leak/loop) (hourly resolution for traffic)
- [x] memory growth MiB/day with R², resets on restart, ETA to the limit or to host pressure (ETA is to the host's free memory; resets on restart are not marked)
- [x] disk per app: folder, logs, uploads, growth/day, biggest subfolders, logs without rotation (from the file audit paths owned by the app, with the five biggest first-level subfolders of each path)
- [x] databases at file level, no credentials: size and growth per database and biggest tables from the data dir (mysql; postgres with names read from the catalog file `global/1262`, falling back to the number)
- [x] slow-query log aggregates: MySQL only, count and time per database in 24h from the conventional log paths; the query text, user and host are never read (ADR-0004 amendment 2). PostgreSQL too, from `LOG:  duration:` lines of the server log. An insight per engine is raised from 10 logged queries a day (warning from 100 a day or a query of 60 s); the thresholds are a first guess, and the numbers refresh with the file audit (every 6 hours by default). Not verified on the real server
- [x] nginx per app: most-hit paths, 5xx bursts by hour
- [x] nginx slowest paths: average, p95 and longest request time per path, and p50/p95 per site, when the log format has `$request_time` (bare 3-decimal field or `rt=`); top 5 with at least 5 timed requests
- [x] app logs (pm2 out/err): the top repeated messages with personal and variable parts masked; nothing stored
- [x] the site's own nginx error log (PHP messages from php-fpm arrive there), masked like pm2 logs, with error lines per hour for 24h; the shared nginx error log is not read because it cannot be tied to one site; from the php-fpm slow log, the slow requests of this site and the function they waited in

### D2. Root cause and change timeline
- [x] incident → culprit app → trigger (traffic on domain D, cron job J, deploy at T, unknown) with the timeline
- [x] change timeline: file changes, deploys (app dir mtime, git HEAD change), restarts, config edits, package upgrades (dpkg/rpm log) shown before each incident (deploys by mtime of .git/ORIG_HEAD, .git/HEAD, package.json, composer.lock; packages by mtime of the package database; no package names)
- [x] `vpswatch ignore <id>` and "تجاهل" in the dashboard hide accepted insights, with expiry

### N. Notifications by settings
- [x] channels: Telegram, Discord webhook, Slack webhook, generic webhook (JSON), each optional and many at once
- [x] per channel: minimum severity, which kinds, quiet hours, language (ar/en); shared cooldown and hourly cap; critical bypasses quiet hours
- [x] messages are insights (what, why, what to do), not raw events; grouped; recovery sent once
- [x] "أرسل رسالة تجريبية" from the dashboard; delivery failures become an insight
- [x] weekly digest in Arabic: حالة السيرفر، أهم 3 مشاكل، ما كبر هذا الأسبوع، ما يمكن حذفه، توقع السعة (status sentence, top 3 problems, disk growth this week, cleanup totals, capacity; sent in each channel's language)

### W. Settings from the dashboard (ADR-0005)
- [x] first-open onboarding in the dashboard (5 questions): language; confirm detected panel and apps; name projects (group apps by client); where to notify + send a test; weekly report day (moved from 0.2: every answer but the language needs the write path)
- [x] agent-owned settings file layered over /etc/vpswatch/config.yaml; every change validated by the same config.Validate, applied live when possible, with "يحتاج إعادة تشغيل" when not
- [x] all settings editable, in plain Arabic with defaults and help; the few that need root (listen address, TLS, sockets) show the exact command instead of failing silently
- [x] secrets (webhook URLs, bot credentials) are write-only: stored 0600 by the agent, never returned by the API, shown as "مضبوط"
- [x] write path hardening: POST only on /api/settings and /api/insights/*/ignore, Origin + custom header check, SameSite=Strict session, session younger than 15 min in remote modes, rate limit, body size cap, CSP unchanged (the ignore path is /api/insights/ignore with the id in the body)
- [x] every change is an event (who, what key, when; never the value of a secret) and goes to notifications when severity allows
- [x] export/import settings as a file; reset to defaults

## Release 0.4 "آمن ويعمل من الخارج"

### X. Outside view and safety (previously out of scope)
- [x] uptime from the server itself to each domain it serves (through public DNS): status, response time, wrong-vhost detection; clear note that this is not an outside probe (wrong-vhost shows as a certificate issued for another name)
- [x] TLS certificates: expiry per domain, chain problems, days left; renewal job present or not
- [x] exposure: ports listening on public addresses with the app behind each; databases/redis/admin panels reachable from outside; firewall state (ufw/firewalld/nft) read-only (firewall: active or not from ufw/firewalld/nftables units; rules are not read)
- [x] logins: failed SSH logins per day and top sources as counts, new successful login from a new address, password login still enabled, root login enabled (from journalctl for the last 24h; needs systemd)
- [x] updates: pending security updates count, reboot required, kernel age, EOL distro (apt, dnf, yum and apk from the local package cache; the security count is unknown on CentOS 7 and Alpine; dnf/yum/apk were tested on sample output only; kernel age is "a newer kernel is installed"; EOL from a table in the binary)
- [x] backups: where backups are written (panel backups, cron dumps), last successful one per app/database, size trend, "no backup found for X" (matched by file name; "successful" is not verified, only present and not shrunk by half)
- [x] secrets hygiene by metadata only: world-readable .env files, .git folders under web roots, backup archives inside web roots

## Release 0.5 "أكثر من سيرفر وتقارير"

### M. Several servers
- [x] CLI profiles for many servers (already in S); `vpswatch open <name>`
- [x] overview page across servers on the laptop: the CLI pulls each server's summary over SSH and shows one list of problems; no central service, no new listener (`vpswatch overview` in the terminal, `--html` writes a page to a local file)
- [x] compare servers: headroom, cost per project (headroom columns per server; cost per project from `vpswatch servers cost`)

### R. Reports
- [x] share per app and per project of CPU, RAM, disk, traffic over a month; CSV and printable page (for client maintenance pricing) (printable page is in the UI batch)
- [x] monthly server report in Arabic: what happened, what was fixed, what is next

### AI (optional, off by default)
- [x] "اشرح لي" on an insight: sends only that insight's aggregated evidence to a model the owner configures with their own key; redaction first; never raw logs, cmdlines or paths the owner marks private (Claude through the official Go SDK; paths marked private, addresses and emails are removed; cmdlines and raw logs are never part of an insight)

## Always
- [ ] Verify every release on the real server: each wrong or unclear insight becomes a fixture and a fix
- [x] Budget: agent RAM (`RssAnon`; `RssFile` is the binary, about 15 MiB) < 30 MiB and CPU < 1% of host outside audits, with log reading on (measured in the build container on 2026-12-03, 4 cores, no nginx logs to tail: RSS 24.2 and 28.4 MiB in two runs, CPU 1.6% of one core = 0.4% of the host before the first file audit. Open until measured on the real server with access logs; on a single-core host the same load would be about 1.6%. Real server, rc.3 after the file audit: 9.17% of one core = 1.53% of 6 cores, RssAnon 20.6 MiB; the rc.4 profile put the rest in per-fd readlink, per-second cgroup memory.stat and a duplicate fd readdir, fixed in rc.5; rc.6 keeps per-second /proc files open. Met on 2026-12-16 with rc.6 after the file audit: 5.22% of one core = 0.87% of the host, RssAnon 23.1 MiB)
- [x] Security review for B (log reading), W (write path), S (setup script, key handling), X (login data): two reviews on 2026-12-03 (0.2 backend, then 0.3 to 0.5), fixes and accepted risks recorded in ADR-0004 to ADR-0007; plus a code and UX review of the dashboard writes (import, revision check, timeouts)

## Notes
- The host is never changed: actions are commands shown as text. The exceptions are vpswatch's own files: settings (W), its updater (ADR-0003), its installer.
- Privacy: no client IPs stored, no query strings, no request bodies, no DB credentials, no secret values in API responses or events.
- Solo constraint: releases are sized so each one is usable alone; 0.2 first, nothing from 0.3+ starts before 0.2 is verified on the server.
