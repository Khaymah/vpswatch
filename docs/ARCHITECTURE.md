# المعمارية (Architecture)

> **English summary:** vpswatch is a report-only analyzer for a single Linux VPS. A systemd agent
> collects `/proc`, cgroup v2 and PSI data, records CPU spike incidents and per-service memory
> breakdowns, and judges each service. An unprivileged web process serves a React dashboard over a
> unix socket, reachable only through an SSH tunnel opened by `vpswatch open` with a one-time
> launch token (ADR-0001). It never changes the host.

## الهدف

vpswatch بيجاوب على 4 أسئلة عن VPS واحد:

1. **مين عمل الـ CPU spike؟** (spike forensics)
2. **مين ماسك الرام فعلاً؟** (memory attribution)
3. **إيه اللي شغال، وهل مستخدم فعلاً؟** (service inventory + verdicts)
4. **الملفات دي تبع مين، وإيه اللي بيكبر أو مهجور أو اتغير؟** (file audit + file watch)

الأداة **report + توصيات فقط**، عمرها ما بتعمل kill أو renice أو restart أو delete لأي حاجة.

## المكونات

```text
                 ┌─────────────── السيرفر ───────────────────────────────────────────┐
 /proc ─────────►│ vpswatch-agent (systemd, CAP_SYS_PTRACE + CAP_DAC_READ_SEARCH)     │
 /sys/fs/cgroup ►│   collect → classify → analyze → store (SQLite)                    │
 /proc/pressure ►│   ring + live                                                      │
 /proc/net ─────►│   ipc server ── /run/vpswatch/agent.sock (0660 root:vpswatch)      │
                 │                         ▲                                          │
                 │ vpswatch web (user vpswatch-web, من غير صلاحيات)                    │
                 │   JSON API + React SPA (embedded) ── /run/vpswatch/web.sock (0660) │
                 └─────────────────────────▲──────────────────────────────────────────┘
                                           │ SSH tunnel (unix socket forwarding)
                 ┌──────── اللابتوب ────────┴─────────┐
                 │ vpswatch open                      │
                 │   127.0.0.1:<random> → المتصفح     │
                 └────────────────────────────────────┘
```

| المكون | بيشتغل فين | صلاحياته | دوره |
|---|---|---|---|
| `vpswatch-agent` | السيرفر، systemd | قراءة `/proc` لكل الـ processes | الجمع والتصنيف والتحليل والتخزين |
| `vpswatch web` | السيرفر، systemd | user عادي، بيقرا من `agent.sock` بس | الـ API والـ UI والـ sessions |
| `vpswatch open` | اللابتوب (Windows / macOS / Linux) | — | بيفتح الـ tunnel، ويطلب launch token، ويفتح المتصفح |

## الوصول والحماية (ADR-0001)

1. **مفيش TCP port على السيرفر.** ‏`vpswatch web` بيسمع على unix socket بس.
2. `vpswatch open` بيفتح SSH tunnel من port عشوائي على اللابتوب للـ socket، وبيطلب عبر SSH **launch token**: ‏128-bit، صالح 60 ثانية، ويتستخدم مرة واحدة.
3. المتصفح بيفتح على `http://127.0.0.1:<port>/?t=<token>`، والـ token بيتبدّل بـ session cookie (HttpOnly و SameSite=Strict) ويتحرق.
4. Host header allowlist علشان DNS rebinding. والـ session بتموت مع الـ tunnel، أو بعد 15 دقيقة idle.
5. ‏API read-only. ‏Redaction للـ secrets في الـ cmdlines (`-p…`, `--password=`, `--token=`, `*_KEY=`). ومحتوى `.env` عمره ما يتقري، الـ metadata بس.
6. الـ SPA بيتبني ويتعمله embed جوه الـ binary. مفيش CDN ولا third-party scripts، والـ CSP بيمنع أي مصدر خارجي.

## مسؤولية كل package

| Package | مسؤول عن | ممنوع |
|---|---|---|
| `model` | الـ types المشتركة | أي I/O، أي import من الـ repo |
| `collect` | قراءة الـ kernel (`/proc`, cgroup, PSI, sockets) | أي حكم أو تحليل |
| `classify` | تحديد `Kind` وتجميع الـ processes في `Group` | قراءة `/proc` مباشرة |
| `analyze` | spike detection و incidents و memory breakdown و rules | أي I/O، لازم يكون pure |
| `redact` | شيل الـ secrets من الـ cmdlines والـ env قبل ما تخرج من الـ agent | — |
| `ring` / `live` | آخر N ثانية في الرام + آخر view | — |
| `store` | SQLite: incidents و samples و rollups | — |
| `ipc` | الـ protocol والـ server والـ client بين الـ agent والـ web | — |
| `web` | ‏HTTP handlers و launch tokens و sessions و host check، وبيعمل serve للـ SPA | import لـ `collect` أو `store` أو `classify` أو `analyze` |
| `opener` | جانب اللابتوب: ‏ssh tunnel و token و فتح المتصفح | — |
| `ui/` (مش Go) | ‏React SPA ‏(Vite + TypeScript)، بيتبني بـ bun، والـ `dist` بيتعمله embed | يكلم أي حاجة غير `/api` |

## قواعد الاعتماد

```text
model  ◄── collect  ◄── cmd/vpswatch-agent (wiring)
       ◄── classify ◄──┤
       ◄── analyze  ◄──┤
       ◄── redact   ◄──┤
       ◄── store    ◄──┤
       ◄── ring/live◄──┤
       ◄── ipc      ◄──┴── web ◄── cmd/vpswatch (web | open | status)
                                    opener ◄──┘
```

1. `model` مش بيعمل import لأي package من الـ repo.
2. `web` بيتكلم مع الـ agent عن طريق `ipc` بس، علشان كده بيشتغل من غير صلاحيات.
3. `analyze` بياخد `model` ويرجّع `model`، ويتختبر بـ fixtures.
4. `collect` بيقرا من filesystem root ‏(`Source`) علشان الاختبارات تشتغل على `testdata/proc`.
5. الـ wiring بيحصل في `cmd/*` بس.

## قرارات الـ model

| القرار | السبب |
|---|---|
| `ProcKey = PID + StartTime` | الـ kernel بيعيد استخدام الـ PIDs. ‏`StartTime` هو field 22 في `/proc/<pid>/stat` وبيفرّق بينهم |
| `CPUBreakdown.BusyPct()` من غير iowait و steal | الـ spike اللي سببه disk أو hypervisor مش process بيحرق CPU، والـ incident لازم يفرّق |
| `Group.CPUPct` من `cpu.stat` بتاع الـ cgroup | بيشمل الـ children اللي ماتت جوه الـ interval |
| `Group.Key` | ‏`<unit>` لأقرب `.service` (أو container scope زي `docker-<id>.scope`) في الـ cgroup path. الـ user units بتاخد prefix ‏`user@<uid>.service/` علشان نفس الاسم عند users مختلفين مايتجمعش. ‏`exe:<path>` للباقي (من غير ` (deleted)`)، و `comm:<name>` لو الـ exe مش متاح، و `kernel` لكل الـ kernel threads |
| أرقام الـ `Group` | الـ unit groups بتاخد CPU والـ memory من الـ cgroup (أو مجموع الـ child cgroups). الباقي مجموع الـ procs. ‏`PSSBytes` دايماً مجموع الـ procs |
| ‏`Kind` بالـ scoring | كل `Signature` بتدّي نقط: unit 3، exe 3، comm 2، cmdline 2، port 1. أعلى score يكسب (التعادل للأقدم في الملف)، وأقل من 2 يبقى `unknown`. ‏`KindConfidence` = الـ score على أقصى score للـ signature |
| ‏`signatures.yaml` جوه الـ binary | ‏`go:embed` كـ default، والـ signatures المحددة قبل العامة (node و python) علشان تكسب التعادل. الـ procs اللي جوه `user.slice` ومالهاش signature بتبقى `user-session` |
| الـ cgroups المتداخلة | لو الـ unit cgroup نفسه مش موجود، بنجمع أعلى الـ descendants بس، لأن `cpu.stat` هرمي |
| ‏`Classifier` فيه cache | الـ match لكل process بيتحفظ بـ `ProcKey` + comm + exe + cmdline، فأي `exec` أو تغيير title بيتحسب من جديد. بيتنادى من loop واحد، ومش goroutine-safe |
| ‏pm2 apps في group واحد | ‏`pm2-root.service` cgroup واحد. التقسيم لكل app محتاج `pm2 jlist` (Phase 2 inventory) |
| `MemBreakdown.AnonBytes` | الرقم اللي بنحكم بيه. ‏`FileBytes` عبارة عن page cache قابل للتحرير |
| `MemBreakdown.PSSBytes` | بيتقري كل 10s، لأن `smaps_rollup` مكلف |
| `Proc` rates | بتتحسب من الـ sample اللي قبلها لنفس الـ `ProcKey`، وبتبقى صفر أول مرة. الـ process اللي بدأ جوه الـ interval بيتحسب من صفر، علشان الـ burst القصير يبان |
| `CPUPct` (لـ `Proc` و `Cgroup` و `Group`) | نسبة من كل الـ CPUs مش core واحد، فبتتجمع وبتتقارن مباشرة بـ `Host.CPU.BusyPct()` |
| `Snapshot.Cgroups` | ‏`collect` بيطلّع الأرقام الخام لكل cgroup فيه process، و `classify` بيبني منها الـ `Group`. الـ cgroup اللي آخر process فيه مات بيفضل tick واحد علشان الـ CPU بتاعه يتحسب |
| ‏`Proc.Cmdline` و `Proc.ListenPorts` | بيشاركوا الـ memory مع الـ cache جوه `collect`، فـ `redact` لازم يعمل copy قبل ما يعدّل |
| `Cgroup.CPUPct` هرمي | الـ parent بيشمل الـ children، فممنوع نجمع parent و child |
| الـ cgroup الجديد بعد أول tick بيبدأ بـ CPU صفر | ممكن يكون cgroup قديم لسه شايفينه، وحساب كل الـ `usage_usec` بتاعه هيعمل spike وهمي |
| ‏`collect.PartialError` | الـ cgroup أو الـ process اللي اتقرا غلط بيتساب، والـ snapshot بيطلع مع الـ error. الـ rates بتتحسب من وقت آخر sample لكل entry |
| الـ root cgroup `/` مستبعد | أرقامه هي إجمالي السيرفر، ومش خدمة |
| `Kind` من نوع `string` | الأنواع جاية من `signatures.yaml` |
| `Verdict` / `Cause` من نوع `uint8` | ثابتة، وبتتعمل encode في الـ JSON كأسماء |
| `Incident.EndedAt` بصفر | الـ incident لسه مفتوح (`IsOpen()`) |
| `Incident.NewProcs` بيتحفظ كامل | الـ processes دي غالباً هتكون ماتت وقت ما حد يبص |
| `Pressure.Full*` على CPU | الـ kernels القديمة مش بتطلّعها، فبتفضل صفر |

## نموذج التشغيل

| Goroutine | Tick | الشغل |
|---|---|---|
| collector (fast) | 1s | ‏host stat و cgroup stats و process stat و io |
| collector (slow) | 10s | ‏PSS و `status` و cgroup path و fds و listening sockets. الـ process الجديد بيتقري كامل أول ما يظهر، و cmdline و exe بيتقروا مرة واحدة لكل `ProcKey` |
| analyzer | كل snapshot | ‏spike detection ← incidents |
| store writer | batch كل 10s | ‏transaction واحدة لكل batch |
| ipc server | لكل connection | بيقرا من `live` تحت RWMutex |

الـ UI بيعمل poll على `/api/live` كل 2s. مفيش WebSocket في v1، لأن الـ poll كفاية لمستخدم واحد.

### ليه cgroup accounting

الـ sampling على `/proc` مش بيشوف الـ processes اللي عمرها أقل من tick. لكن `usage_usec` في `cpu.stat` بيشمل CPU الـ children اللي خلصت، فالـ CPU لكل خدمة بيطلع دقيق.

### ليه iowait و steal منفصلين

على VPS، "CPU 80%" ممكن يبقى hypervisor steal أو disk wait. كل incident بيتسجل معاه `Cause`.

## Budget

- ‏`vpswatch-agent`: ‏RAM أقل من 30MB، و CPU أقل من 1% مع حوالي 300 process.
- ‏`vpswatch web`: ‏RAM أقل من 20MB وهو idle.
- الـ systemd units بتشغّلهم بـ `Nice=10` و `IOSchedulingClass=idle` و `MemoryMax`.

## المكتبات

| الحاجة | الاختيار | السبب |
|---|---|---|
| `/proc` | `github.com/prometheus/procfs` | ناضجة، وبتغطي smaps_rollup و PSI |
| cgroup v2 | reader داخلي صغير | المكتبات الموجودة تقيلة أو v1 بس |
| SQLite | `modernc.org/sqlite` | ‏pure Go، و `CGO_ENABLED=0` |
| HTTP | `net/http` (Go 1.22+ routing) | مفيش داعي لـ framework |
| UI | React + Vite + TypeScript، بيتبني بـ bun | الـ default بتاع الـ owner للـ dashboards |
| UI design | Aurora Dark tokens + reference prototype | الـ prototype المعتمد |
| Config | `gopkg.in/yaml.v3` | |

## المراحل

التفاصيل والـ checkboxes في `.agents/plans/vpswatch-v1/plan.md`.

1. **Phase 1، Forensics:** ‏collector و classifier و spike detection و memory breakdown و redaction و IPC و web + الوصول عبر SSH، وصفحات Dashboard و CPU Forensics و Memory.
2. **Phase 2، Services intelligence:** ‏SQLite history و rollups و ranges، والـ baselines، والـ rules (leak و idle و orphan و dead و over-provisioned و crash loop)، وصفحتي Services و System Health.
3. **Phase 3، Files + alerts:** ‏file audit (ownership و growth و staleness و waste و deleted-open)، و file change watch، و Recent events، و Telegram alerts، وصفحة Settings (للقراءة فقط في v1).
