# المعمارية (Architecture)

> **English summary:** vpswatch is a report-only monitor for a single Linux VPS: a systemd agent
> collects `/proc`, cgroup v2 and PSI data, records CPU spike incidents and per-service memory
> breakdowns in SQLite, and serves a read-only TUI over a unix socket. It never changes the host.

## الهدف

vpswatch بيجاوب على 4 أسئلة عن VPS واحد:

1. **مين عمل الـ CPU spike؟** (spike forensics)
2. **مين ماسك الرام فعلاً؟** (memory attribution)
3. **إيه اللي شغال، وهل مستخدم فعلاً؟** (service inventory)
4. **الملفات دي تبع مين، وإيه اللي بيكبر أو مهجور؟** (file audit)

الأداة **report + توصيات فقط**، عمرها ما بتعمل kill أو renice أو restart أو delete لأي حاجة.

## الـ Processes

```text
                ┌──────────────── vpswatch-agent (systemd, 24/7) ─────────────────┐
 /proc ────────►│ collect ──Snapshot──► analyze ──Incident/Finding──► store (SQLite)│
 /sys/fs/cgroup►│    │                     ▲                                       │
 /proc/pressure►│    └──► classify ─Groups─┘                                       │
 /proc/net ────►│                 │                                                │
                │                 ▼                                                │
                │        ring (last N s) + live (latest view)                      │
                │                 │                                                │
                │             ipc/server  ── /run/vpswatch/agent.sock ──┐          │
                └───────────────────────────────────────────────────────┼──────────┘
                                                                        ▼
                                                           vpswatch (TUI, over SSH)
```

- **vpswatch-agent:** systemd service. محتاج قراءة لكل `/proc/<pid>` ‏(`CAP_SYS_PTRACE` + `CAP_DAC_READ_SEARCH`)، مش root.
- **vpswatch (TUI):** client للقراءة فقط، بيتكلم مع الـ socket بس، فيشتغل بأي user في group ‏`vpswatch`.

## مسؤولية كل package

| Package | مسؤول عن | ممنوع |
|---|---|---|
| `model` | الـ types المشتركة بين كل الطبقات | أي I/O، أي import من الـ repo، أي logic غير accessors بسيطة و text encoding |
| `collect` | قراءة الـ kernel (`/proc`, cgroup, PSI, sockets) | أي حكم أو تحليل |
| `classify` | تحديد `Kind` لكل process وتجميعهم في `Group` | قراءة `/proc` مباشرة |
| `analyze` | spike detection، incidents، memory breakdown، rules | أي I/O، لازم يكون pure |
| `ring` / `live` | آخر N ثانية في الرام + آخر view للـ IPC | — |
| `store` | SQLite: incidents، samples، rollups | — |
| `ipc` | الـ protocol والـ server والـ client | — |
| `tui` | الواجهة | import لـ `collect` أو `store` أو `classify` أو `analyze` |

## قواعد الاعتماد بين الـ packages

```text
model  ◄── collect  ◄── cmd/vpswatch-agent (wiring)
       ◄── classify ◄──┤
       ◄── analyze  ◄──┤
       ◄── store    ◄──┤
       ◄── ring/live◄──┤
       ◄── ipc      ◄──┴── tui ◄── cmd/vpswatch
```

1. `model` مش بيعمل import لأي package من الـ repo.
2. `tui` بيتكلم مع الـ agent عن طريق `ipc` بس.
3. `analyze` بياخد `model` ويرجّع `model`، ويتختبر بـ fixtures مش بـ `/proc` حقيقي.
4. `collect` بيقرا من filesystem root ‏(`Source`) علشان الاختبارات تشتغل على `testdata/proc`.
5. الـ wiring بيحصل في `cmd/*` بس.

## قرارات الـ model

| القرار | السبب |
|---|---|
| `ProcKey = PID + StartTime` | الـ kernel بيعيد استخدام الـ PIDs. ‏`StartTime` هو field 22 في `/proc/<pid>/stat` (clock ticks من الـ boot) وبيفرّق بينهم |
| `CPUBreakdown.BusyPct()` من غير iowait و steal | الـ spike اللي سببه disk بطيء أو hypervisor مش process بيحرق CPU، والـ incident لازم يفرّق |
| `Group.CPUPct` من `cpu.stat` بتاع الـ cgroup | بيشمل الـ children اللي ماتت جوه الـ interval ومتشافتش في الـ sampling |
| `Group.Key` | ‏`<unit>` للـ systemd units (مثلاً `postgresql.service`)، و `exe:<path>` للـ processes اللي من غير unit |
| `MemBreakdown.AnonBytes` | ده الرقم اللي بنحكم بيه على الخدمة. ‏`FileBytes` عبارة عن page cache قابل للتحرير |
| `MemBreakdown.PSSBytes` | بيتقري كل 10s مش كل ثانية، لأن قراية `smaps_rollup` مكلفة |
| `Proc` rates | بتتحسب من الـ sample اللي قبلها لنفس الـ `ProcKey`، وبتبقى صفر أول مرة نشوف الـ process |
| `Kind` من نوع `string` | أغلب الأنواع جاية من `signatures.yaml` ومحتاجة تزيد من غير recompile |
| `Verdict` / `Cause` من نوع `uint8` | ثابتة ومربوطة بـ logic في الكود. بتتعمل encode في الـ JSON كأسماء |
| `Incident.EndedAt` بصفر | معناه إن الـ incident لسه مفتوح (`IsOpen()`) |
| `Incident.NewProcs` بيتحفظ كامل (`[]Proc`) | الـ processes دي غالباً هتكون ماتت وقت ما حد يبص على الـ incident |
| `Snapshot.NewProcs` / `ExitedProcs` | نسبةً للـ snapshot اللي قبله |
| `Pressure.Full*` على CPU | الـ kernels القديمة مش بتطلّعها على مستوى الـ host، فبتفضل صفر |

## نموذج التشغيل

| Goroutine | Tick | الشغل |
|---|---|---|
| collector (fast) | 1s | ‏host stat و cgroup stats و process stat |
| collector (slow) | 10s | ‏PSS (`smaps_rollup`) و sockets و cmdline للـ processes الجديدة |
| analyzer | كل snapshot | ‏spike detection ← incidents |
| store writer | batch كل 10s | ‏transaction واحدة لكل batch |
| ipc server | لكل connection | بيقرا من `live` تحت RWMutex |

### ليه cgroup accounting

الـ sampling على `/proc` مش بيشوف الـ processes اللي عمرها أقل من tick (cron jobs، build scripts، forks). لكن `usage_usec` في `cpu.stat` بتاع كل cgroup بيشمل CPU الـ children اللي خلصت، فالـ CPU لكل خدمة بيطلع دقيق حتى لو الـ processes نفسها متشافتش.

### ليه iowait و steal منفصلين

على VPS، "CPU 80%" ممكن يبقى الـ hypervisor بيسحب وقت (`steal`)، أو الـ disk بطيء (`iowait`)، وفي الحالتين مفيش process محلي بيحرق CPU. كل incident بيتسجل معاه `Cause` علشان التقرير يقول السبب.

## Budget الأداة نفسها

- ‏RAM أقل من 30MB، و CPU أقل من 1% مع حوالي 300 process.
- الـ systemd unit بيشغّلها بـ `Nice=10` و `IOSchedulingClass=idle` و `MemoryMax=100M`.

## المكتبات

| الحاجة | الاختيار | السبب |
|---|---|---|
| `/proc` | `github.com/prometheus/procfs` | ناضجة، وبتغطي smaps_rollup و PSI |
| cgroup v2 | reader داخلي صغير | المكتبات الموجودة تقيلة أو v1 بس |
| SQLite | `modernc.org/sqlite` | ‏pure Go، و `CGO_ENABLED=0`، يعني static binary |
| TUI | `bubbletea` + `lipgloss` + `bubbles` | |
| Config | `gopkg.in/yaml.v3` | |

## المراحل

1. **Phase 1:** ‏collector و classifier و spike forensics و memory breakdown و IPC و TUI (overview و services و incidents).
2. **Phase 2:** ‏SQLite history و rollups و baselines، والـ rules engine (leak و spin و idle hog و over-provisioned و fd leak و starved و crash loop)، والـ service inventory (systemd و cron و timers و ports و nginx vhosts).
3. **Phase 3:** ‏file audit (ownership و growth و staleness و waste)، والـ alerts (Telegram/webhook)، وشرح بالـ LLM اختياري.
