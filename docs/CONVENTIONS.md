# قواعد الكود (Conventions)

> **English summary:** one name per concept across every layer (see the glossary); Go names follow
> idiomatic Go with units in every raw number's name; code carries no comments (rationale lives in
> `docs/`); Conventional Commits, signed with the owner's key, with no AI attribution.

## المصطلحات الموحّدة (Glossary)

كل مفهوم ليه اسم واحد بس في كل الطبقات.

| المفهوم | Go type | SQL | JSON / IPC | UI label | ممنوع نسميه |
|---|---|---|---|---|---|
| السيرفر ككل | `Host` | — | `host` | Host | system, machine, server |
| process واحد | `Proc` | — | `proc` | Process | task, job |
| هوية الـ process | `ProcKey` | `pid`, `start_time` | `pid`, `start_time` | — | id |
| cgroup خام من الـ kernel | `Cgroup` | — | `cgroup` | — | slice, container |
| خدمة (مجموعة procs) | `Group` | `group_key` | `group` | Service | service, app, unit |
| نوع الخدمة | `Kind` | `kind` | `kind` | Type | category, type |
| تعريف نوع | `Signature` | — | — | — | rule, pattern |
| قراءة واحدة | `Sample` | `samples` | `sample` | — | metric, point |
| كل القراءات في tick | `Snapshot` | — | `snapshot` | — | state, frame |
| الـ spike المسجّل | `Incident` | `incidents` | `incident` | Incident | spike, event, alert |
| حكم على خدمة | `Finding` | `findings` | `finding` | Finding | issue, problem |
| نتيجة الحكم | `Verdict` | `verdict` | `verdict` | Status | status, level |

استخدمنا `Group` بدل `Service` لأن مش كل مجموعة تبقى systemd unit؛ فيه processes متجمعة بالـ executable، وفيه cron jobs و user sessions. لكن الـ UI بيعرضها "Service" لأن ده الاسم اللي المستخدم بيفكر بيه.

## التسمية في Go

| العنصر | القاعدة | ✅ | ❌ |
|---|---|---|---|
| Package | كلمة واحدة، lowercase، مفرد | `collect`, `classify` | `utils`, `helpers`, `common` |
| Stutter | الاسم ميكررش اسم الـ package | `collect.Loop`, `classify.New()` | `collect.CollectCollector` |
| Initialisms | كلها caps | `PID`, `CPUPct`, `PSSBytes` | `Pid`, `CpuPct` |
| **الوحدات** | **أي رقم خام لازم وحدته تبقى في اسمه** | `RSSBytes`, `CPUPct`, `UsageUsec` | `RSS`, `CPU`, `Usage` |
| المدة | `time.Duration` جوه Go، والوحدة suffix برّاه | `Interval time.Duration`, `duration_ms` | `IntervalSec int` |
| Interfaces | اسم الدور، و `-er` لو method واحدة | `Source`, `Detector` | `ISource`, `SourceInterface` |
| Constructors | `New` للـ type الأساسي، و `NewX` لغيره | `ring.New[T](n)` | `CreateRing()` |
| Sentinel errors | بادئة `Err` | `ErrNoCgroupV2` | `NoCgroupErr` |
| Error wrapping | `pkg: op target: %w` | `fmt.Errorf("collect: read %s: %w", p, err)` | `"error reading file"` |
| Receivers | حرف أو اتنين، ثابت في كل الـ methods | `func (d *Detector)` | `this`, `self` |
| Booleans | بتتقري كسؤال | `IsKernelThread`, `HasUnit` | `KernelThread`, `Flag` |
| Enums | `uint8` typed + prefix موحّد + text encoding | `VerdictOK`, `VerdictLeaking` | `OK`, `LEAKING` |
| Tests | `Test<Type>_<Method>_<Case>` | `TestDetector_Observe_IgnoresShortBurst` | `TestSpike1` |

الـ enums اللي جاية من config (زي `Kind`) بتبقى `string` علشان تزيد من غير recompile.

## الملفات

- ‏`snake_case.go`، واسمه هو المفهوم الوحيد اللي جواه (`smaps_rollup.go`، `cpu_stat.go`).
- ملف لكل kernel source في `collect`، وملف لكل صفحة في `ui/src/pages`.
- حد مرن حوالي **300 سطر**. لو عدّاه يتقسم حسب المفهوم، مش حسب الحجم.
- الـ test جنب الملف: `cgroup.go` ← `cgroup_test.go`.
- الـ fixtures في `testdata/` الخاص بالـ package.
- الكود الخاص بـ Linux عليه `//go:build linux`، ومعاه ملف `_other.go` بيرجّع `ErrUnsupported` علشان `vpswatch open` يتبني على Windows و macOS.
- مسؤولية كل package وممنوعاته متوثقة في `docs/ARCHITECTURE.md`، مش في `doc.go`.

## الـ Comments

**الكود من غير comments.** ممنوع line comments و block comments و doc comments.

الاستثناءات:
- `IMPORTANT: <السبب>` لحاجة حرجة فعلاً.
- `shortcut: <الحد>, <إمتى نطوّره>` لاختصار مقصود ليه حد معروف.
- الـ directives اللي ليها وظيفة (`//go:build`، `//go:embed`، `//nolint:<linter> // <reason>`).

أي سبب أو شرح بيتكتب في `docs/` (قسم "قرارات الـ model" في `ARCHITECTURE.md`) أو في ADR.

## خارج Go

| الطبقة | القاعدة | مثال |
|---|---|---|
| Module | — | `github.com/Khaymah/vpswatch` |
| Binaries | kebab-case | `vpswatch-agent`, `vpswatch` |
| CLI flags | kebab-case | `--socket-path`, `--spike-threshold-pct` |
| Env vars | `VPSWATCH_` + SCREAMING | `VPSWATCH_SOCKET_PATH` |
| YAML config | snake_case | `spike.threshold_pct`, `retention.raw_hours` |
| SQL tables | snake_case، جمع | `samples`, `incidents`, `incident_culprits` |
| SQL columns | snake_case + الوحدة | `cpu_pct`, `anon_bytes`, `started_at` (unix seconds)، `duration_ms` |
| SQL indexes | `idx_<table>_<cols>` | `idx_samples_group_key_ts` |
| Migrations | `NNN_verb_noun.sql` | `001_init.sql`, `002_add_findings.sql` |
| JSON | snake_case بنفس أسماء الـ SQL، والأوقات RFC 3339 | `{"group_key":"postgresql.service","cpu_pct":12.4}` |
| IPC methods | `noun.verb` | `snapshot.get`, `incidents.list`, `live.subscribe` |
| Log keys | snake_case (`slog`) | `slog.Info("incident opened", "group_key", k, "peak_cpu_pct", p)` |
| مسارات السيرفر | FHS | `/etc/vpswatch/`, `/var/lib/vpswatch/vpswatch.db`, `/run/vpswatch/agent.sock` |
| Branches | `type/short-desc` | `feat/phase1-collector`, `fix/cgroup-v1-fallback` |

## Git

- **Conventional Commits** والـ scope هو اسم الـ package: `feat(collect): read cgroup v2 cpu.stat`.
- رسايل الـ commits ونصوص الـ PRs بالإنجليزي.
- **كل commit موقّع بمفتاح الـ owner** (SSH signing). اتأكد قبل أول commit بـ `git log --show-signature -1`.
- **ممنوع أي AI attribution** في commits أو tags أو PRs أو issues أو comments أو releases، زي `Co-Authored-By` لـ AI أو `Generated with` أو `Claude-Session` أو أي session link أو 🤖.
- الـ author والـ committer دايماً الـ owner.

## قبل ما تضيف كود

1. دوّر على implementation موجود (`grep`، `gopls references`) قبل ما تكتب helper جديد.
2. اقرا الـ contracts في `internal/model` ومسؤولية الـ package في `docs/ARCHITECTURE.md`.
3. لأي حاجة في `collect` أو `analyze`، اكتب الـ test على `testdata/` الأول.
