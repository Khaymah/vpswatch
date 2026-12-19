# المعمارية (Architecture)

> **English summary:** vpswatch is a report-only analyzer for a single Linux VPS. A systemd agent
> collects `/proc`, cgroup v2 and PSI data, records CPU spike incidents and per-service memory
> breakdowns, and judges each service. An unprivileged web process serves a React dashboard over a
> unix socket, reachable by default only through an SSH tunnel opened by `vpswatch open` with a
> one-time launch token (ADR-0001). Optional `proxy`, `private` and `direct` modes add one guarded
> TCP listener, always entered with a one-time token from `vpswatch login` (ADR-0002). It never
> changes the host, except self-update (ADR-0003) and the owner-allowlisted restart/reload actions
> run by a separate root executor on a click over SSH (ADR-0011).

## الهدف

vpswatch بيجاوب على 4 أسئلة عن VPS واحد:

1. **مين عمل الـ CPU spike؟** (spike forensics)
2. **مين ماسك الرام فعلاً؟** (memory attribution)
3. **إيه اللي شغال، وهل مستخدم فعلاً؟** (service inventory + verdicts)
4. **الملفات دي تبع مين، وإيه اللي بيكبر أو مهجور أو اتغير؟** (file audit + file watch)

الأداة **report + توصيات**، وما بتعملش kill أو renice أو limit أو delete لأي حاجة. الاستثناءين الوحيدين: تحديث vpswatch نفسه (ADR-0003)، والأفعال المسموحة (ADR-0011): restart أو reload لهدف كتبه الـ owner بإيده في `/etc/vpswatch/actions.yaml`، بضغطة منه من الـ dashboard عبر SSH، وعن طريق executor ‏root منفصل. والملف مش موجود by default، فمفيش أي فعل.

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

## الوصول والحماية (ADR-0001 و ADR-0002)

الـ default هو mode ‏`ssh` (ADR-0001)، والنقط من 1 لـ 6 تحت تخصه. ADR-0002 بيضيف modes اختيارية بـ listener واحد جنب الـ unix socket، وتفاصيلها في القسم اللي بعد النقط.

1. **مفيش TCP port على السيرفر** في الـ default. ‏`vpswatch web` بيسمع على unix socket بس.
2. `vpswatch open` بيفتح SSH tunnel من port عشوائي على اللابتوب لـ `web.sock`، وبيشغّل عبر SSH ‏`vpswatch launch --port <port>` اللي بيكلم `launch.sock` ويطلب **launch token**: ‏128-bit، صالح 60 ثانية، ويتستخدم مرة واحدة، ومربوط بالـ Host ‏`127.0.0.1:<port>`. الـ connection بتفضل مفتوحة، ولما تتقفل كل الـ sessions بتاعتها بتتلغي.
   - **Fallback ‏`--stdio`:** كل TCP connection على اللابتوب بتتوصّل بـ `ssh host vpswatch bridge`، وده بيوصّل stdin/stdout بـ `web.sock`. بيشتغل في 3 حالات:
     - **على Windows:** هو الـ default، لأن الـ OpenSSH بتاع Windows بيرجّع `channel open failed` على الـ unix socket forwarding (اتأكدنا منه على سيرفر حقيقي في 2026-12-03).
     - **لما الـ token ما يوصلش.**
     - **لما الـ probe يفشل:** `open` بيبعت `HEAD /` عبر الـ tunnel قبل ما يفتح المتصفح، ولو مفيش HTTP reply خلال 10s بيحوّل لـ stdio.
   - **الـ front proxy وتبديل السيرفر:** المتصفح بيكلّم HTTP proxy صغير في `open` على `127.0.0.1:<port>`، وهو اللي بيوصّل للـ tunnel أو الـ bridge بتاع السيرفر الحالي، ومن غير ما يغيّر الـ Host. المسارات اللي تحت `/__opener/` بيرد عليها `open` نفسه ومش بتوصل للسيرفر:
     - `GET /__opener/servers` بيرجّع أسماء السيرفرات المحفوظة في `servers.json` والسيرفر الحالي بس، من غير host ولا user ولا port.
     - `POST /__opener/switch {name}` بيفتح SSH للسيرفر ده ويطلب launch token جديد، وبعدين بيحوّل الـ upstream ويقفل الـ SSH القديم، وبيرجّع `/?t=<token>` على نفس الـ port.
     - **الحماية:** cookie عشوائي (`HttpOnly`، `SameSite=Strict`، `Path=/__opener/`) بيتحط مرة واحدة على أول طلب فيه الـ launch token. والـ switch كمان محتاج `Origin` مطابق و `X-Vpswatch-Write: 1`، والاسم لازم يكون محفوظ، ومفيش target حر. ولو `open` اشتغل بـ `user@host` من غير profile، المسارات دي بترجّع 404 والقائمة ما بتظهرش.
     - **حد الثقة:** الصفحة اللي جاية من السيرفر الحالي على نفس الـ origin بتاع الـ proxy، فهي تقدر تطلب الـ switch. يعني لو سيرفر محفوظ اتخترق بالكامل (root وبدّل الـ binary بتاع `vpswatch web`)، يقدر يفتح Dashboard أي سيرفر تاني محفوظ وإعدادات vpswatch بتاعته، ما دام `open` شغّال. لكنه مش بياخد أي SSH access ولا host. والـ cookie اسمه فيه الـ port (`vpswatch_opener_<port>`) عشان نسختين من `open` ما يكتبوش فوق بعض، والـ launch token بيدّي الـ cookie خلال 60 ثانية بس.
3. المتصفح بيفتح على `http://127.0.0.1:<port>/?t=<token>`، والـ token بيتبدّل بـ session cookie (HttpOnly و SameSite=Strict) ويتحرق.
4. Host header allowlist علشان DNS rebinding. والـ session بتموت مع الـ tunnel، أو بعد 15 دقيقة idle.
5. ‏API read-only. ‏Redaction للـ secrets في الـ cmdlines (`-p…`, `--password=`, `--token=`, `*_KEY=`). ومحتوى `.env` عمره ما يتقري، الـ metadata بس.
6. الـ SPA بيتبني ويتعمله embed جوه الـ binary. مفيش CDN ولا third-party scripts، والـ CSP بيمنع أي مصدر خارجي.

### الـ modes (ADR-0002)

الـ mode بيتحدد من الـ config (`Web.Mode()`)، مش من flag منفصل.

| Mode | الـ config | الـ TLS |
|---|---|---|
| `ssh` (default) | `web.listen` فاضي. مفيش TCP | SSH |
| `proxy` | `web.listen` على loopback (مثلاً `127.0.0.1:8787`) و `web.public_url` | الـ reverse proxy |
| `private` | `web.listen` على IP بتاع VPN، و `web.allow_plain_http: true` | WireGuard أو Tailscale |
| `direct` | `web.listen: ":443"` و `web.tls.acme_domain` أو `cert_file`/`key_file` | vpswatch نفسه |

- **Guardrails:** الـ config بيفشل في `validate()` (يعني الـ web process مش بيبدأ) لو `web.listen` من غير `web.public_url` صالح، أو الـ listen على عنوان غير loopback من غير TLS ومن غير `allow_plain_http`، أو `web.tls` متضارب (`acme_domain` مع الملفات، أو cert من غير key)، أو `acme_domain` مع port غير 443 أو host مختلف عن `public_url`. الـ host بتاع `public_url` هو الـ Host الوحيد المسموح. ‏`X-Forwarded-*` بيتقري بس من `web.trusted_proxies`.
- **الدخول:** ‏`vpswatch login` (لازم تكون في group ‏`vpswatch`) بيكلم `launch.sock` وبيطبع `<public_url>/?t=<token>`. الـ token ‏128-bit، صالح `web.login_ttl` (10 دقايق)، ويتستخدم مرة واحدة. بيتبدّل بـ cookie اسمه `__Host-vpswatch` ‏(Secure و HttpOnly و SameSite=Strict). الـ session بتنتهي بعد `web.remote_session_idle` (ساعة) أو `web.session_max` (12 ساعة). ‏`vpswatch sessions` بيعرضها و `vpswatch sessions revoke` بيلغيها كلها. الـ login الفاشل بيتسجّل والـ exchange عليه rate limit.
- **على systemd:** الـ modes غير `ssh` محتاجة drop-in بيشيل `PrivateNetwork=yes` (`deploy/systemd/web-remote.conf`، و `web-direct.conf` للـ `direct` وفيه `CAP_NET_BIND_SERVICE`).
- **ممنوع:** أي listener تاني، وأي write في الـ API، وأي password متخزّن.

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
| `opener` | جانب اللابتوب: ‏ssh tunnel و token و فتح المتصفح، و front proxy بيبدّل السيرفر من الـ Dashboard | — |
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
| `MemBreakdown.PSSBytes` و `Proc.Ports` | بيتقروا كل 5 دقايق (`DeepEvery`)، وللـ process الجديد أول ما يظهر. الـ ports محتاجة `readlink` لكل fd، وكانت حوالي 1.2% من core كل 10s. والـ PSS لأن `smaps_rollup` مكلف جداً على الـ kernel (على سيرفر فيه حوالي 240 process، كان بياخد 75% من الـ CPU بتاع الـ agent وهو بيتقري كل 10s) |
| `Proc` rates | بتتحسب من الـ sample اللي قبلها لنفس الـ `ProcKey`، وبتبقى صفر أول مرة |
| `Kind` من نوع `string` | الأنواع جاية من `signatures.yaml` |
| `Verdict` / `Cause` من نوع `uint8` | ثابتة، وبتتعمل encode في الـ JSON كأسماء |
| `Incident.EndedAt` بصفر | الـ incident لسه مفتوح (`IsOpen()`) |
| `Incident.NewProcs` بيتحفظ كامل | الـ processes دي غالباً هتكون ماتت وقت ما حد يبص |
| `Pressure.Full*` على CPU | الـ kernels القديمة مش بتطلّعها، فبتفضل صفر |

## نموذج التشغيل

| Goroutine | Tick | الشغل |
|---|---|---|
| collector (fast) | 1s | ‏host stat و `cpu.stat` بتاع الـ cgroups و process stat. ملفات `stat` و `cpu.stat` بتفضل مفتوحة وبتتقري بـ `pread` من أول الملف، والملف بيتقفل لما الـ process أو الـ cgroup تختفي |
| collector (slow) | 10s | ‏status و io، وعدد الـ fds كل دقيقة (`FDEvery`)، و `memory.stat` بتاع الـ cgroups، والـ PSS والـ ports للـ processes الجديدة (وكل الـ processes كل 5 دقايق)، و cmdline للـ processes الجديدة، و `statfs` لكل mount حقيقي (من غير pseudo fs و NFS و overlay، ومن غير تكرار لنفس الـ device) |
| analyzer | كل snapshot | ‏spike detection ← incidents |
| store writer | batch كل 10s | ‏transaction واحدة لكل batch |
| inventory | أول مرة بعد 15s، وبعدين كل 5m | ‏units و timers و cron و pm2 و vhosts، وبيطلّع event ‏`unit_failed` |
| evaluate | أول مرة بعد 30s، وبعدين كل 5m | ‏baselines من الـ store و rules و usage verdicts، وبيطلّع events للـ findings |
| file audit | أول مرة بعد 2m، وبعدين كل 6h (`files.audit_every`) | ‏walk بحد أقصى 200k entry لكل root، بيقرا الـ directories على batches، وما بيعديش لـ mount تاني (NFS أو fuse)، والـ owners المتداخلة بتتحسب مرة واحدة. بيحفظ size يومي، والـ growth بيتقارن بقراءة عمرها من 6 لـ 8 أيام |
| events | queue (1024) | ‏insert على batches في transaction واحدة. أكتر من 20 تغيير في الـ debounce الواحد بيتجمعوا في event واحد لكل watch path |
| profile | عند `SIGUSR1` | ‏CPU profile لمدة 5 دقايق، وبعده heap profile، في `agent.state_dir` باسم `cpu-<UTC>.pprof` و `heap-<UTC>.pprof`. بيتشغل بـ `sudo systemctl kill -s USR1 vpswatch-agent`، وبيتقري بـ `go tool pprof`. مفيش endpoint ولا port |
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

## الإعدادات والإشعارات (ADR-0005)

- **الطبقات:** الـ defaults، ثم `/etc/vpswatch/config.yaml` (root)، ثم `settings.yaml` في `agent.state_dir` (ملك الـ agent، 0600). الـ agent هو الوحيد اللي بيطبّق الـ overlay؛ الـ web process والـ CLI بيقروا ملف root بس.
- **اللي بيتغيّر من الـ Dashboard:** ‏`config.Settings` (اللغة، الـ spike، الإشعارات وقنواتها، مسارات الملفات، الـ panel، مدة "غير مستخدم"، التجاهل، المشاريع، قناة التحديث). الباقي بيتعرض read-only.
- **المسار:** المتصفح ← ‏`POST /api/settings` ← guards في `internal/web/write.go` ← ‏ipc ‏`settings.set` ← الـ agent بيعمل validate بنفس `config.Validate`، ويكتب الملفين atomic، ويطبّق اللي ينفع فوراً، ويطلّع event ‏`settings_changed`.
- **الأسرار:** ‏`secrets.json` (0600) بمفتاح هو `id` القناة. الـ view بيرجّع `secret_set` بس.
- **الإشعارات:** ‏`alert.Dispatcher` بياخد قايمة الـ insights كل دقيقة. مشكلة جديدة بتتبعت مرة واحدة لكل قناة، ولما تختفي مرتين متتاليتين بتتبعت "تم الحل". كل قناة ليها حد أدنى للأهمية وأنواع ولغة وساعات هدوء، والعاجل بيتخطى ساعات الهدوء والحد الأقصى في الساعة. الحالة محفوظة في `notify-state.json` علشان الـ restart ما يعيدش الإرسال. ومن الأحداث بيتبعت `incident_opened` و `agent_updated` و `process_killed` و `account_added` بس، عن طريق `Dispatcher.Event` بنفس قواعد القناة، والحد في الساعة بيتحسب لكل عملية أو حساب.
- **القنوات:** Telegram و Discord و Slack و webhook عام (JSON). كل الإرسال بـ `alert.PublicClient`.
- **التقرير الأسبوعي:** ‏`analyze.Digest` بيبني النص من الـ overview، وبيتبعت في اليوم والساعة المحددين لكل القنوات المفعّلة.

## الفحوصات والتحليل والتقارير (ADR-0004 و ADR-0006 و ADR-0007)

- **`internal/checks`** (I/O): فحص المواقع والشهادات، وعناوين الاستماع من `/proc/net/tcp`، وإعداد SSH وسجل الدخول، والتحديثات، والنسخ الاحتياطية، ونظافة الأسرار. الناتج `model.Posture`، و `analyze.SecurityInsights` (pure) بيحوّله لمشاكل. المواقع كل 5 دقايق، والباقي كل 30 دقيقة، و `apt list` كل 6 ساعات.
- **`internal/netguard`**: الـ dialer اللي بيرفض أي عنوان مش عام. بيستخدمه الإشعارات وفحص المواقع والشرح بالـ AI.
- **تحليل التطبيق** (`analyze.AppAnalysis`، عند الطلب من `GET /api/app/analysis`): شجرة الـ processes من الـ snapshot، و heatmap ‏7×24 من تاريخ الـ group لأسبوع، واتجاه الذاكرة، والقرص من الـ file audit، والزيارات بالساعة، وأحداث التطبيق.
- **أخطاء الخدمة** (`checks.ServiceErrors`، عند الطلب من `GET /api/service/errors?id=<unit>`): `journalctl -u <unit> -p err` لآخر 24 ساعة، والرسائل بتعدّي على `applog.GroupLines` (يعني `applog.Mask` وأعلى 5 رسائل متكررة). الوحدة لازم تكون في الـ inventory، والنتيجة بتتخزن في الذاكرة 20 ثانية. ADR-0004 Amendment 4.
- **قراءات الـ journal** (`checks.Journal`، مع فحوصات الأمان كل 30 دقيقة، في `Posture.Journal`): آخر تشغيل لكل مهمة cron (متطابقة مع الـ inventory بعد `redact`)، و OOM و segfault من الـ kernel، و sudo (المستخدم والهدف والعدد بس)، والحسابات الجديدة. السطر بيتقبل بس لو `_UID=0` أو من الـ kernel. كل OOM أو حساب جديد بعد أول قراءة بيطلع حدث (`process_killed` و `account_added`).
- **سبب الارتفاع** (`analyze.IncidentTrigger`): بالترتيب: مهمة cron في نفس الدقيقة، ثم تغيير في آخر 10 دقايق (نشر، إعادة تشغيل، حزم، ملف إعداد)، ثم زيارات ضعف المعتاد في نفس الساعة، وإلا "من جوه التطبيق".
- **تكرار الارتفاع** (`analyze.Recurrence`): من أوقات بداية ارتفاعات نفس الـ Group في آخر 7 أيام (3 مرات على الأقل): كل N دقيقة (أقل من 50)، أو يومياً في نفس الساعة والدقيقة (±5 دقايق، 3 أيام على الأقل)، أو كل ساعة عند نفس الدقيقة (±2). الوقت بتوقيت السيرفر. بيظهر في تفاصيل الارتفاع، وفي Insight ‏`recurring_spikes` طول ما التشغيل الجاي لسه متوقع (3 أضعاف الفترة).
- **ما تأثّر بالارتفاع** (`analyze.ImpactEvent` و `analyze.SiteErrors`): في تفاصيل الارتفاع بس. الأحداث من البداية لحد النهاية + 5 دقايق (خدمة فشلت، إعادة تشغيل، OOM، مشكلة جديدة) من غير أحداث المتسبب نفسه، والمواقع اللي أخطاء 5xx فيها في أي ساعة من ساعات الارتفاع وصلت 5 وكمان 3 أضعاف الوسيط على الأقل (أعلى 10). القراءة بـ `store.EventsBetween` عشان الارتفاع القديم ما يتقطعش بحد الصفوف.
- **أحداث التغيير:** `app_restarted` (أقدم process في التطبيق اتغيّر)، و `app_deployed` (‏mtime بتاع `.git/logs/HEAD` أو `package.json` أو `composer.lock`. والـ reflog ده ما بيتغيّرش غير لما الـ commit يتغيّر، فالـ `git pull` اللي ما جابش جديد مش بيتحسب)، و `packages_changed` (‏mtime بتاع قاعدة الحزم). كله metadata.
- **`internal/applog`**: آخر 256KiB من سجلات pm2 عند الطلب، وبعد `Mask`. الملف لازم يكون مملوك لصاحب مجلد `.pm2`.
  وكمان سجل أخطاء nginx الخاص بموقع التطبيق (`SiteErrors`): بيتقطع عند `, client:`، وبيعدّ سطور الخطأ في الساعة.
- **`internal/files/slowlog.go`**: أرقام مجمّعة من الـ slow-query log بتاع MySQL (العدد والمدة لكل قاعدة). نص الاستعلام ما بيتقريش.
- **قواعد البيانات** (`files.Databases`): أحجام من ملفات الـ data dir. ‏MySQL بالاسم والجداول، و PostgreSQL بالـ oid.
- **التقرير** (`analyze.Report`): متوسطات كل group من عينات الساعة، والزيارات اليومية من جدول `traffic_days`، وحصة كل تطبيق ومشروع. الـ CSV بيتبني في الـ agent.
- **أكتر من سيرفر:** ‏`vpswatch overview` على جهاز المستخدم بيشغّل `vpswatch summary` على كل سيرفر عبر SSH. مفيش listener جديد ولا خدمة مركزية.
- **`internal/explain`**: طلب واحد لـ Claude بالـ SDK الرسمي، بعد `Redact`. مقفول by default.
- **الإجراءات المسموحة** (ADR-0011، `internal/act`): ‏`vpswatch act` بيشتغل root لكل اتصال من `vpswatch-act.socket` (`0600` للـ agent، و `SO_PEERCRED`).
  بيقرا `/etc/vpswatch/actions.yaml` بنفسه (ملك root، `O_NOFOLLOW`، و parse صارم)، وبيقارن hash الأمر اللي اتعرض، وبيرفض لو `web.listen` متحدد من غير `allow_with_listener`.
  وبعدها flock، وبيعدّ قبل التنفيذ (10 في الساعة، ودقيقتين لنفس الإجراء)، وبيفحص: ‏`LoadState` للخدمة، و daemon بتاع pm2، وملكية شجرة nginx.
  التنفيذ argv ثابت بـ timeout ‏60 ثانية، و pm2 بـ uid المستخدم و env ثابت، والسجل في `/var/lib/vpswatch-act/audit.log`.
  الـ agent (`cmd/vpswatch-agent/actions.go`) عنده `actions.list` و `action.prepare` (nonce لـ 60 ثانية مربوط بالـ id والـ hash والـ session) و `action.run`، وكل تنفيذ بيطلّع event ‏`action_run`، وعند البداية بيقارن سجل الـ executor بالـ store.
  الـ web بيرجّع 403 لأي session ‏remote على `/api/actions/*`. والمحادثة عندها `list_actions` و `propose_action`، وده كارت بس.
- **المتابعات** (`watches` في الإعدادات): ‏`analyze.Watches` (pure) بيحوّل الشرط اللي استمر مدته لـ `Insight` نوعه `watch`، فالتنبيه بيخرج ويتقفل من الـ dispatcher الموجود. الـ agent شايل وقت بداية كل شرط في الذاكرة بس.
- **`internal/chat`** (ADR-0010): المحادثة بتشتغل في الـ agent (`chat.send` على الـ IPC)، بنفس المفتاح والتفعيل بتوع `explain`.
  الأدوات read-only على الـ view والـ store (`cmd/vpswatch-agent/chat.go`)، والأداة اللي الـ scope بتاعها مقفول (`ai.chat_scopes`) ما بتتبعتش للموديل أصلاً.
  كل نتيجة بتعدّي على `Sanitize`: ‏`Redact`، و `<>` بتتغيّر، وحد 8KB، وجوه `<tool_data>`. أوامر cron بتتشال إلا لو scope العمليات مفعّل.
  المحادثات في `chat_conversations` و `chat_messages` لحد ما الـ owner يمسحها، ونتايج الأدوات ما بتتخزنش. الحدود: 8 أدوات في الرد و20 رسالة في الساعة، وجواب واحد في المرة.
  أداة `propose_watch` بترجع اقتراح متابعة بس، والحفظ بزرار من الـ owner.
  الرد بيوصل stream: الـ handler بيبعت `ipc.Emit` قبل الرد الأخير (‏`Response.Event`)، والـ web بيحوّلها NDJSON في `/api/chat/send`. الـ UI صفحة `/chat` بـ Markdown renderer داخلي من غير `innerHTML`.

## Budget

- ‏`vpswatch-agent`: ‏`RssAnon` أقل من 30MB، و CPU أقل من 1% من الـ host مع حوالي 300 process، برا الـ file audit. ‏`RssFile` هو الـ binary نفسه (حوالي 15MB)، والـ kernel بيقدر يحرّره، فمش داخل في الحد.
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

## التوزيع

- **طلوع release:** بيتحدد من ملف `VERSION` في الـ root. أي push على `main` بيغيّر الملف ده بيشغّل `.github/workflows/tag-release.yml`. الـ workflow ده بيتأكد إن الرقم صيغته `vX.Y.Z` أو `vX.Y.Z-rc.N`، وإن الـ tag مش موجود، وإن الرقم أحدث من آخر tag. لو كله تمام، بيعمل الـ tag على نفس الـ commit وبيشغّل `release.yml` على الـ tag بـ `workflow_dispatch`، لأن الـ tag اللي بيعمله `GITHUB_TOKEN` ما بيشغّلش workflows تانية. ولأن الـ release بيشتغل على `refs/tags/v*`، شهادة cosign بتفضل زي ما هي. والـ push اليدوي لـ tag لسه شغال.
- **Release CI** (`.github/workflows/release.yml`) بيشتغل على أي tag ‏`v*`: بيشغّل `make test` و `make ui` و `make ui-test`، وبعدين `scripts/dist.sh` بيطلّع `vpswatch_<ver>_linux_<arch>.tar.gz` (الـ agent والـ CLI ومعاهم `deploy/`) و `vpswatch-cli_<ver>_<os>_<arch>` للابتوب (‏`.zip` على Windows)، و nfpm بيطلّع `.deb` و `.rpm`. بعد كده `checksums.txt` بيتوقّع بـ cosign keyless (`checksums.txt.sigstore.json`) وكله بيتنشر في GitHub Release.
- **`install.sh`** (`deploy/install.sh`) بيتنشر كـ asset في الـ release. بيعرف الـ arch والـ init (systemd أو OpenRC)، وبينزّل الـ tarball ويتأكد من الـ checksum، وبيثبّت الـ binaries والـ units. لو `/etc/vpswatch/config.yaml` موجود بيسيبه زي ما هو.
- **الحزم** (`deploy/pkg/nfpm.yaml`): الـ binaries في `/usr/bin`، والـ units في `/usr/lib/systemd/system`، والـ drop-ins في `/usr/share/vpswatch/systemd/`، والـ config بـ `noreplace`. الـ `postinstall.sh` بيعمل الـ user والـ group ويشغّل الـ services. مفيش OpenRC في الحزم.
- **الـ image** (`Dockerfile`): distroless static، بتتبني لـ amd64 و arm64 وبتتنشر على `ghcr.io/khaymah/vpswatch` بـ tag للـ version و `latest`. الـ entrypoint هو `vpswatch-agent`. الـ compose في `deploy/docker/` بيشغّل الـ web في service تاني بـ mode ‏`proxy`. الـ inventory مش شغال جوه container.
- **`vpswatch update`** على السيرفر (root) بيمشي على ADR-0003. وعلى اللابتوب (ADR-0008، `cmd/vpswatch/selfupdate.go`) بيطبع النسخة الأحدث، و `--apply` بيثبّتها بـ `update.Updater.ApplyCLI`: نفس توقيع `checksums.txt`، والأرشيف `vpswatch-cli_<ver>_<os>_<arch>`، و self-test، وبعدين `rename` للـ binary الشغّال لـ `.old`. و `open` بيعمل نفس الحاجة في الخلفية مرة في اليوم بالكتير (`update.json` في `UserConfigDir/vpswatch`)، إلا لو `auto_update: false` في `servers.json`. والتحديث ده بيحصل بس للـ binary اللي في مجلد ملك المستخدم، أو تحت `%LOCALAPPDATA%` على Windows.
- **النسخ في الـ Dashboard:** كل تشغيل لـ `vpswatch update` على السيرفر (root) بيكتب `<agent.state_dir>/update.json` (‏`update.State`: ‏`latest` و `installed` و `failed` و `channel` و `error`). الكتابة بتعدّي على `CreateTemp` وبعدين `rename`، فلو حد حط symlink مكانه مش هيتّبع. والـ agent بيرجّعه في `update` جوه `/api/status`. وعلى اللابتوب، الـ opener بيرد على `GET /__opener/cli` بالنسخة وحالة `update.json` المحلي، وعلى `POST /__opener/update` بنفس guards التبديل، وده بيعمل check وتثبيت فوراً. الـ chip اللي في الـ header بيعرض الاتنين. والأخطاء ومسارات المنع بتظهر لصفحة السيرفر الحالي، فهي جوه حد الثقة نفسه بتاع التبديل.

## المراحل

التفاصيل والـ checkboxes في `.agents/plans/vpswatch-v1/plan.md`.

1. **Phase 1، Forensics:** ‏collector و classifier و spike detection و memory breakdown و redaction و IPC و web + الوصول عبر SSH، وصفحات Dashboard و CPU Forensics و Memory.
2. **Phase 2، Services intelligence:** ‏SQLite history و rollups و ranges، والـ baselines، والـ rules (leak و idle و orphan و dead و over-provisioned و crash loop)، وصفحتي Services و System Health.
3. **Phase 3، Files + alerts:** ‏file audit (ownership و growth و staleness و waste و deleted-open)، و file change watch، و Recent events، و Telegram alerts، وصفحة Settings (للقراءة فقط في v1).
