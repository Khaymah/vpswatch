# vpswatch: تعليمات الـ agents

> **English summary:** report-only Go monitor for one Linux VPS (systemd agent + web UI over SSH). No Docker,
> no cgo, no code comments, signed commits with no AI attribution. Read `docs/ARCHITECTURE.md` and
> `docs/CONVENTIONS.md` before changing code.

أداة مراقبة لـ VPS واحد مكتوبة بـ Go، وفيها: agent (systemd daemon)، و web process من غير صلاحيات بيعمل serve لـ React UI على unix socket، و `vpswatch open` على اللابتوب بيفتحه عبر SSH (ADR-0001).
اقرا `docs/ARCHITECTURE.md` و `docs/CONVENTIONS.md` قبل أي تعديل.

## قواعد ثابتة

- **Report فقط.** ممنوع أي كود بيعمل kill أو renice أو restart أو limit أو delete لأي حاجة على السيرفر.
- **ممنوع Docker.** الـ deployment عبارة عن static binary + systemd unit (`deploy/`).
- الـ release builds بـ `CGO_ENABLED=0`، وممنوع أي dependency محتاجة cgo.
- `internal/model` مش بيعمل import لأي package من الـ repo ومش بيعمل I/O.
- `internal/web` بيتكلم مع الـ agent عن طريق `internal/ipc` بس.
- **مفيش TCP port على السيرفر**، والـ API read-only، وأي cmdline لازم يعدّي على `redact` قبل ما يخرج من الـ agent.
- `internal/analyze` لازم يكون pure، ويتختبر بـ fixtures.
- أي رقم خام لازم وحدته في اسمه: `RSSBytes`، `CPUPct`، `UsageUsec`.
- استخدم أسماء الـ glossary (`Group` مش `Service`، و `Incident` مش `Spike`).
- دوّر على helper موجود قبل ما تكتب واحد جديد.
- **الكود من غير comments** إلا `IMPORTANT:` و `shortcut:` والـ directives. الشرح مكانه `docs/`.

## Git

- ‏Conventional Commits والـ scope هو الـ package، زي `feat(collect): ...` و `fix(web): ...`.
- الـ commits موقّعة بمفتاح الـ owner. اتأكد بـ `git log --show-signature -1`.
- **ممنوع أي AI attribution** في الـ commits أو الـ PRs أو أي حاجة بتتنشر.
- ‏branch لكل phase أو feature (`feat/<desc>`)، وPR draft للمراجعة.
- قبل الـ commit: `make lint test`، وافحص الـ diff من الـ secrets.

## الأوامر

- `make build`: الـ binaries في `bin/`
- `make build-linux`: binaries للسيرفر amd64 و arm64
- `make test`: الاختبارات بـ `-race`
- `make lint` / `make fmt`: golangci-lint v2
