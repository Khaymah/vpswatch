# vpswatch: تعليمات الـ agents

> **English summary:** open-source (Apache-2.0), report-only Go monitor for one Linux VPS (agent + web UI over SSH, or a
> token-protected listener per ADR-0002). Docker image is for users only, never our own deployment. No cgo, no code comments,
> signed commits with no AI attribution. Read `docs/ARCHITECTURE.md` and
> `docs/CONVENTIONS.md` before changing code.

أداة مراقبة open source (Apache-2.0) لـ VPS واحد مكتوبة بـ Go، وفيها: agent (systemd أو OpenRC daemon)، و web process من غير صلاحيات بيعمل serve لـ React UI على unix socket، و `vpswatch open` على اللابتوب بيفتحه عبر SSH (ADR-0001). وفيه modes اختيارية (proxy و private و direct) بـ login token لمرة واحدة من `vpswatch login` (ADR-0002).
اقرا `docs/ARCHITECTURE.md` و `docs/CONVENTIONS.md` قبل أي تعديل.

## قواعد ثابتة

- **Report فقط.** ممنوع أي كود بيعمل kill أو renice أو restart أو limit أو delete لأي حاجة على السيرفر. الاستثناء الوحيد هو `internal/update` (ADR-0003): بيبدّل binaries بتاعة vpswatch ويعمل restart لخدماتها هي بس، وده بعد ما يتأكد من التوقيع. والاستثناء التاني ADR-0011: ‏executor ‏root منفصل (`vpswatch act`) بينفّذ 3 أفعال بس (restart لتطبيق pm2 أو لخدمة، و `nginx -t` ثم reload) لأهداف مكتوبة في `/etc/vpswatch/actions.yaml`، بـ argv ثابت من غير shell، وبضغطة من الـ owner في الـ dashboard المفتوح عبر SSH بس. الـ allowlist ما بتتعدّلش من الـ API، وممنوع أي فعل تاني من غير ADR.
- **Docker للمستخدمين بس** (`Dockerfile` و `deploy/docker/`، ADR-0002). الـ deployment بتاعنا والموصى بيه هو static binary + systemd/OpenRC (`deploy/`).
- الـ release builds بـ `CGO_ENABLED=0`، وممنوع أي dependency محتاجة cgo.
- `internal/model` مش بيعمل import لأي package من الـ repo ومش بيعمل I/O.
- `internal/web` بيتكلم مع الـ agent عن طريق `internal/ipc` بس.
- **مفيش TCP port على السيرفر إلا لو `web.listen` اتحدد** (ADR-0002)، وساعتها الـ guardrails بتاعة `config.Web.validate` لازم تفضل شغالة: TLS أو loopback أو `allow_plain_http` صريح، و `public_url` هو الـ Host الوحيد المسموح. الـ API read-only، ما عدا إعدادات vpswatch نفسه (ADR-0005)، وأي cmdline لازم يعدّي على `redact` قبل ما يخرج من الـ agent.
- **الكتابة من الـ Dashboard** (ADR-0005) لإعدادات vpswatch بس، عن طريق `POST` على المسارات المحددة في `internal/web/write.go`، وبالـ guards بتاعته (header ‏`X-Vpswatch-Write`، و `Origin`، وsession حديثة في الـ remote modes، و rate limit). إعدادات الـ listener و TLS والـ sockets ما بتتغيّرش من الـ API. أسرار القنوات write-only: ما بترجعش في أي response ولا event ولا log. ومحادثة الـ AI (ADR-0010) ليها مساراتها في نفس الملف وبنفس الـ guards، وأدواتها read-only.
- **الإشعارات** بتخرج لعناوين المستخدم، فأي sender جديد لازم يستخدم `alert.PublicClient` (بيرفض العناوين الداخلية والـ redirects) وقواعد `config.ValidateSecret`.
- `internal/analyze` لازم يكون pure، ويتختبر بـ fixtures.
- **محتوى الملفات ما بيتقريش**، إلا الاستثناءات المحددة في ADR-0004: الـ access logs (أرقام مجمّعة بس، من غير عنوان الزائر ولا query string ولا تخزين سطور)، والـ pm2 dump (الاسم والمسار والـ `PORT` ومسارات الـ logs بس)، وسجلات التطبيق (سجلات pm2 وسجل أخطاء nginx الخاص بموقعه: آخر 256KiB عند الطلب، الرسائل المتكررة بس وبعد `applog.Mask`، ومن غير تخزين). ومن سجل الاستعلامات البطيئة (MySQL و PostgreSQL) بناخد أرقام بس (المدة وعدد الصفوف واسم القاعدة)، ونص الاستعلام ما بيخرجش. ومن ملف فهرس PostgreSQL (`global/1262`) بناخد أسماء القواعد بس. ومن سجل php-fpm البطيء بناخد اسم الدالة وعدد المرات بس.
- الوحدة اللي بتتعرض للمستخدم هي `App`، والناتج هو `Insight` بنصّين (`Text{AR, EN}`). العربي فصحى مبسطة.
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
