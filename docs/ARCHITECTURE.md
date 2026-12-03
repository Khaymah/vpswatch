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
2. `vpswatch open` بيفتح SSH tunnel من port عشوائي على اللابتوب لـ `web.sock`، وبيشغّل عبر SSH ‏`vpswatch launch --port <port>` اللي بيكلم `launch.sock` ويطلب **launch token**: ‏128-bit، صالح 60 ثانية، ويتستخدم مرة واحدة، ومربوط بالـ Host ‏`127.0.0.1:<port>`. الـ connection بتفضل مفتوحة، ولما تتقفل كل الـ sessions بتاعتها بتتلغي.
   - **Fallback ‏`--stdio`:** لو الـ OpenSSH client مش بيدعم forwarding لـ unix socket (أو الـ forward فشل)، كل TCP connection على اللابتوب بتتوصّل بـ `ssh host vpswatch bridge` اللي بيوصّل stdin/stdout بـ `web.sock`.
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
| `store` | SQLite: incidents و samples و rollups و findings و path sizes و events | — |
| `inventory` | ‏systemd units و timers و cron و pm2 و nginx vhosts (بيشغّل `systemctl show` read-only) | أي أمر بيغيّر حالة |
| `files` | ‏ownership للـ directories و sizes و staleness و waste detectors | قراءة محتوى الملفات (غير sample hash للـ duplicates) |
| `watch` | ‏inotify على الـ watch paths، metadata بس، مع debounce | قراءة محتوى الملفات |
| `alert` | ‏Telegram مع cooldown لكل key و حد أقصى في الساعة | — |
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
| `Group.Key` | ‏`<unit>` للـ systemd units، و `exe:<path>` للباقي |
| `MemBreakdown.AnonBytes` | الرقم اللي بنحكم بيه. ‏`FileBytes` عبارة عن page cache قابل للتحرير |
| `MemBreakdown.PSSBytes` | بيتقري كل 10s، لأن `smaps_rollup` مكلف |
| `Proc` rates | بتتحسب من الـ sample اللي قبلها لنفس الـ `ProcKey`، وبتبقى صفر أول مرة |
| `Kind` من نوع `string` | الأنواع جاية من `signatures.yaml` |
| `Verdict` / `Cause` من نوع `uint8` | ثابتة، وبتتعمل encode في الـ JSON كأسماء |
| `Incident.EndedAt` بصفر | الـ incident لسه مفتوح (`IsOpen()`) |
| `Incident.NewProcs` بيتحفظ كامل | الـ processes دي غالباً هتكون ماتت وقت ما حد يبص |
| `Pressure.Full*` على CPU | الـ kernels القديمة مش بتطلّعها، فبتفضل صفر |

## نموذج التشغيل

| Goroutine | Tick | الشغل |
|---|---|---|
| collector (fast) | 1s | ‏host stat و cgroup stats و process stat |
| collector (slow) | 10s | ‏PSS و sockets و cmdline للـ processes الجديدة، و `statfs` لكل mount حقيقي (من غير pseudo fs و NFS و overlay، ومن غير تكرار لنفس الـ device) |
| analyzer | كل snapshot | ‏spike detection ← incidents |
| store writer | batch كل 10s | ‏transaction واحدة لكل batch |
| inventory | أول مرة بعد 15s، وبعدين كل 5m | ‏units و timers و cron و pm2 و vhosts، وبيطلّع event ‏`unit_failed` |
| evaluate | أول مرة بعد 30s، وبعدين كل 5m | ‏baselines من الـ store و rules و usage verdicts، وبيطلّع events للـ findings |
| file audit | أول مرة بعد 2m، وبعدين كل 6h (`files.audit_every`) | ‏walk بحد أقصى 200k entry لكل root، بيقرا الـ directories على batches، وما بيعديش لـ mount تاني (NFS أو fuse)، والـ owners المتداخلة بتتحسب مرة واحدة. بيحفظ size يومي، والـ growth بيتقارن بقراءة عمرها من 6 لـ 8 أيام |
| events | queue (1024) | ‏insert على batches في transaction واحدة. أكتر من 20 تغيير في الـ debounce الواحد بيتجمعوا في event واحد لكل watch path |
| watch | inotify | ‏`file_changed` events كل 2s debounce |
| alerts | queue | ‏Telegram للـ events اللي severity بتاعتها ≥ `alerts.min_severity` |
| ipc server | لكل connection | بيقرا من `live` تحت RWMutex |

الـ UI بيعمل poll على `/api/live` كل 2s. مفيش WebSocket في v1، لأن الـ poll كفاية لمستخدم واحد.

### الـ disk والـ network

- **Network:** ‏rx/tx bytes/s من `/proc/net/dev` لكل الـ interfaces ما عدا `lo` والـ virtual (veth و docker و br- و cni). الـ status بتاعه دايماً `unknown`، لأن سعة الـ link مش معروفة.
- **Disk I/O:** ‏read/write bytes/s من `/proc/diskstats` للـ disks الكاملة اللي في `/sys/block` بس، ومن غير loop و dm و md علشان ما يتحسبش نفس الـ I/O مرتين.
- **Host status:** ‏`analyze.HostStatus` بيدّي level لكل إشارة (cpu و memory و disk و network و load و steal) بـ thresholds ثابتة. الـ CPU والـ steal بيتحسبوا كمتوسط آخر دقيقة. مفيش health score مركّب.
- **Findings:** ‏`disk_full` عند 90% و `disk_critical` عند 95% (bytes أو inodes)، والـ group key بتاعهم `host:<mount>`.

### نسبة الـ CPU

كل `CPUPct` (process أو group أو host) هي **نسبة من سعة الـ host كلها**: ‏100% يعني كل الـ cores مشغولة. الـ process: ‏`ticks / CLK_TCK / seconds / cpuCount × 100`، والـ group: ‏delta ‏`usage_usec` بنفس القسمة.

### التخزين (SQLite)

| Table | المحتوى | الـ retention |
|---|---|---|
| `host_samples` | ‏res 1 كل ثانية، و res 60 و 3600 rollups | ‏raw 24h، minute 7d، hour 90d |
| `group_samples` | ‏raw كل 10s، ونفس الـ rollups | نفس اللي فوق |
| `incidents` | الـ incident كامل JSON، بيتحدّث كل 10s وهو مفتوح | ‏hour retention |
| `findings` | ‏upsert لكل `(group_key, rule)` مفتوح، و resolved لما الـ rule تبطل | الـ resolved بتتمسح بعد الـ hour retention |
| `path_sizes` | حجم كل root يومياً، لحساب الـ growth | ‏hour retention |
| `events` | الـ events feed | ‏hour retention |

الـ range بيختار الـ resolution: ‏≤1h raw، ‏≤48h minute، غير كده hour.

### الـ events

| Kind | Severity | المصدر |
|---|---|---|
| `incident_opened` / `incident_closed` | warning / info | الـ spike detector |
| `finding_opened` / `finding_resolved` | warning للـ leaking و unstable و starved، غير كده info | الفرق بين الـ findings المفتوحة في كل evaluate (أول evaluate بعد الـ start بيعمل seed من غير events) |
| `unit_failed` | critical | انتقال unit لـ `failed` بين inventory والتاني |
| `file_changed` | info | ‏`watch` |
| `agent_started` | info | الـ start |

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
| `/proc` | parsers داخلية في `collect` | محتاجين fields قليلة، والـ parsers بتتختبر على `testdata/root`، ومن غير dependency |
| cgroup v2 | reader داخلي صغير | المكتبات الموجودة تقيلة أو v1 بس |
| SQLite | `modernc.org/sqlite` | ‏pure Go، و `CGO_ENABLED=0` |
| HTTP | `net/http` (Go 1.22+ routing) | مفيش داعي لـ framework |
| UI | React + Vite + TypeScript، بيتبني بـ bun | الـ default بتاع الـ owner للـ dashboards |
| UI design | Aurora Dark tokens + reference prototype | الـ prototype المعتمد |
| Config | `gopkg.in/yaml.v3` | الـ path من `VPSWATCH_CONFIG` أو `/etc/vpswatch/config.yaml` |
| File watch | ‏`syscall` inotify | من غير dependency، و fanotify محتاج `CAP_SYS_ADMIN` |
| Telegram | ‏`net/http` | الـ credential بيتقري من `alerts.telegram.credential_file` (لازم يكون مش readable لـ others)، والـ `api_url` لازم https. الـ credential عمره ما بيظهر في الـ errors، والـ `chat_id` بيتعمله mask في `/api/config`. الـ critical بيعدّي الـ hourly cap بس مش الـ cooldown |

## المراحل

التفاصيل والـ checkboxes في `.agents/plans/vpswatch-v1/plan.md`.

1. **Phase 1، Forensics:** ‏collector و classifier و spike detection و memory breakdown و redaction و IPC و web + الوصول عبر SSH، وصفحات Dashboard و CPU Forensics و Memory.
2. **Phase 2، Services intelligence:** ‏SQLite history و rollups و ranges، والـ baselines، والـ rules (leak و idle و orphan و dead و over-provisioned و crash loop)، وصفحتي Services و System Health.
3. **Phase 3، Files + alerts:** ‏file audit (ownership و growth و staleness و waste و deleted-open)، و file change watch، و Recent events، و Telegram alerts، وصفحة Settings (للقراءة فقط في v1).
