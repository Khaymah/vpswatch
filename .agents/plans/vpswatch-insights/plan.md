# vpswatch v2: من "عرض أرقام" إلى "تشخيص وقرار"

Status: proposed v2 (owner: "خطتك جيدة ولكن تحتاج تحسين أكثر بكثير")
Owner's words: "محتاج أفهم السيرفر ببساطة … أعرف مشاكل السيستم فين … تحليل أتخذ قرار بناءً عليه … الخدمات الميتة ميتة ليه، هل لم تُستخدم منذ زمن … المستهلك كثير مستهلك فين بالضبط جواه عشان أصلحه". UI: Arabic first, built RTL, simplified MSA, English optional.
Real server facts (2026-12-03): aaPanel, ~20 pm2 apps under two users, 11 nginx vhosts proxy to ports nobody listens on, bun/node apps, mysqld + postgres, 6 cores, 11.7 GiB RAM, disk 78%.

## The idea

The product answers six questions, each on one screen, in plain Arabic, with evidence and a next step:
1. هل السيرفر بخير الآن؟
2. ما الذي يحتاج انتباهي، مرتباً بالأهمية؟
3. ما الذي يمكن حذفه أو إيقافه بأمان؟
4. من يستهلك الموارد، وأين بالضبط داخله؟
5. لماذا حدثت المشكلة (ما الذي تغيّر قبلها)؟
6. متى سأحتاج سيرفراً أكبر؟

Two structural changes make that possible:
- **التطبيق (App) as the unit**, not process/unit/vhost separately: one App = its processes (pm2 app or systemd unit) + the domains nginx sends to it + its folder + its logs + its cron jobs + its share of DB. Everything the owner sees is "per app".
- **Insight as the output**, not a chart: {what, since when, why (evidence), impact (RAM/disk/CPU/requests), what to do (commands as text), confidence}. Charts become evidence inside an insight.

Acceptance: on the real server, the home screen lists the 11 dead sites as one grouped insight with "since when" and "last request", names the stopped pm2 apps with last activity, shows the top 3 consumers with what inside them is heavy, and says in days when the disk fills. The owner can decide on each without opening a terminal first.

## Phase A: App model (the base for everything)
- [ ] model.App: id, name, kind (pm2, systemd, panel-site, cron-only), owner user, state, processes, listens (ports), domains (vhosts by upstream port or by root dir), dir, log files, cron entries, started_at, restarts
- [ ] link rules, each with evidence kept: vhost→app by upstream port = app listen port; static/php site → app by root dir; pm2 app → dir by pm_cwd; cron → app by path prefix
- [ ] orphans stay visible: domains with no app, apps with no domain, listening ports with no domain
- [ ] store: app registry with first_seen/last_seen so "since when" survives restarts
- [ ] fixtures from the real server layout (aaPanel + pm2 two users + bun)

## Phase B: Last-use and "why dead"
- [ ] nginx access logs read as aggregates only (per vhost: last request time, requests per hour, status classes, top 20 paths without query string, p50/p95 request_time when logged); no client IPs, no raw lines stored; rotated .gz files read once for history
- [ ] per app last_used = max(last request, last CPU activity above idle, last cron run)
- [ ] dead reasons, each a distinct state with its date: nginx points to a port nobody listens on; pm2 stopped/errored (from ~/.pm2/pm2.log and pids); unit failed (ExecMainStatus, Result from systemctl show); crash loop; never started since boot
- [ ] "unused" = running but no requests and no CPU for N days (default 14)

## Phase C: "Where exactly inside"
- [ ] per app process tree with CPU/RAM per process and per child (bun worker vs server), threads, FDs, top open files/sockets counts
- [ ] time patterns from history: hour-of-day and day-of-week heatmap, "always high" vs "spikes at 03:00"
- [ ] correlation: an app's CPU spike vs its request rate (traffic), vs cron entries at that minute (job), vs neither (leak/loop)
- [ ] memory: growth rate MiB/day with R², resets on restart detected, ETA to the unit/pm2 limit or to host pressure
- [ ] disk per app: folder + logs + uploads growth/day, biggest subfolders, log files with no rotation
- [ ] databases (file level only, no credentials): size and growth per database from the data dir (mysql/postgres), biggest tables by file; slow-query log aggregates when the log exists
- [ ] nginx: slowest and most-hit paths per app, 5xx bursts with their time window

## Phase D: Insights engine (pure, table-driven, fixture tests)
- [ ] rule table: each rule = condition + evidence builder + impact estimate + action text (ar/en) + confidence
- [ ] ranking by impact (what it costs now: RAM held, disk held, errors served) × confidence
- [ ] grouping: 11 dead sites become one insight with a list, not 11 rows
- [ ] cleanup candidates with the saving: "حذف هذه 11 موقعاً يحرر X، وإيقاف 3 تطبيقات غير مستخدمة يحرر Y RAM"
- [ ] root cause for incidents: culprit app → trigger (traffic burst on domain D, cron job J, deploy at T, unknown) with the timeline
- [ ] change timeline: file changes, deploys (app dir mtime), restarts, config edits shown before each incident
- [ ] capacity: days until disk full, RAM headroom at peak hour, CPU headroom, "next bottleneck"
- [ ] each insight has a stable id; `vpswatch ignore <id>` (CLI, writes only vpswatch's own state) hides accepted ones

## Phase E: Arabic-first UI
- [ ] i18n ar (default, RTL) + en (LTR); strings in two files; logical CSS; numbers/paths LTR-isolated; Arabic font with good digits
- [ ] simplified MSA glossary agreed first (تطبيق، موقع، الذاكرة المستخدمة فعلاً، ضغط، متوقف، غير مستخدم…); jargon only under "تفاصيل تقنية"
- [ ] 4 pages: الرئيسية (جملة الحالة + المشاكل مرتبة + ما يمكن حذفه + السعة) · التطبيقات (قائمة: الاسم، الحالة، آخر استخدام، حصته من السيرفر) · صفحة التطبيق (ما هو، هل يُستخدم، أين استهلاكه، ما المشكلة، ماذا أفعل، السجل الزمني) · الإعدادات
- [ ] RTL design from scratch (reading order, chart axes, drawers from the left), reviewed at 1440 and 390
- [ ] every number has a plain sentence next to it

## Phase F: Reports
- [ ] weekly Arabic digest (Telegram + page): حالة السيرفر، أهم 3 مشاكل، ما كبر هذا الأسبوع، ما يمكن حذفه، توقع السعة
- [ ] share per app/project of CPU, RAM, disk over the month (export CSV): who uses the server

## Phase G: Verify on the real server
- [ ] the six questions answered correctly for this host; each wrong or unclear insight becomes a fixture and a fix
- [ ] agent budget holds with log reading on (RAM < 30 MiB, CPU < 1% of host outside audits)

## Notes
- Report only stays: actions are commands shown as text.
- Privacy: no client IPs, no query strings, no request bodies, no DB credentials; aggregates only.
- Out of scope unless asked: security scanning (open ports to the internet, failed logins), uptime checks from outside, multi-server.
