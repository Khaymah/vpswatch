# ADR-0011: تنفيذ أفعال من allowlist ثابتة، بموافقة الـ owner من SSH بس (المرحلة 2)

- **Status:** Accepted (2026-12-18)
- **Date:** 2026-12-18
- **Deciders:** Sabry Dawood
- **Project:** vpswatch
- **Tags:** security, write-api, operations, ai
- **Amends:** قاعدة «Report فقط» في `CLAUDE.md` و ADR-0003 (‏`internal/update` ماكانش الاستثناء الوحيد)
- **Extends:** ADR-0005 (مسار كتابة جديد) و ADR-0010 (الـ AI يقترح فعل)

> **English summary:** the first exception to report-only beyond self-update. vpswatch may run three fixed
> verbs: restart a pm2 app, restart a systemd/OpenRC unit, and test-then-reload nginx. Only targets the owner listed
> in a root-owned file (`/etc/vpswatch/actions.yaml`) can run; that file is never editable from the API. A separate
> root executor started per connection by a socket unit re-reads the allowlist itself and runs a fixed argv (no
> shell), so even a compromised agent or web process can only trigger listed actions. Approval is a click in the
> dashboard opened over SSH (`vpswatch open`); in proxy, private and direct modes the buttons are disabled. The chat
> may propose an action as a card; nothing runs without the click. Every run is audited, rate limited and alerted.

## Context

- الـ owner سأل: «أقوله صلّح حاجة يصلّحها؟». اللي بيحصل أغلب الوقت بعد مشكلة: restart لتطبيق pm2 واقف أو بيسرّب ذاكرة، أو restart لخدمة، أو reload لـ nginx بعد تعديل.
- vpswatch دلوقتي report-only. الـ agent شغال بالمستخدم `vpswatch` (مش root)، والـ web بـ `vpswatch-web`، والاتنين بـ `NoNewPrivileges`. الاستثناء الوحيد هو الـ updater (ADR-0003)، وبيبدّل binaries بتاعته هو بس.
- أي باب تنفيذ معناه إن ثغرة في الـ web أو الـ agent أو prompt injection في المحادثة ممكن تتحول لفعل على السيرفر. فالحدود لازم تكون في مكان ما يقدروش يغيّروه.

## Decision

### الأفعال (قرار الـ owner: restart و reload بس)

| الفعل | الأمر بالظبط (argv، من غير shell) | الهدف |
|---|---|---|
| `pm2_restart` | `<pm2_bin> restart <name>` بـ uid المستخدم و env ثابت (مش `runuser`، شوف «تقوية») | اسم التطبيق ومستخدمه من الـ allowlist |
| `unit_restart` | `systemctl --no-ask-password restart -- <unit>` (‏OpenRC مؤجل) | اسم الخدمة من الـ allowlist |
| `nginx_reload` | `nginx -t -c /etc/nginx/nginx.conf` ثم `systemctl reload nginx`، والـ reload ما بيحصلش لو `-t` فشل | ثابت |

مفيش مسح، ولا تعديل ملفات، ولا أمر بيكتبه حد. أي فعل جديد محتاج ADR.

### الـ allowlist

- ملف منفصل `/etc/vpswatch/actions.yaml`، ملك root وصلاحياته `0644`. الـ agent والـ web يقدروا يقروه بس.
- **ما بيتعدّلش من الـ API ولا من الإعدادات.** الـ owner بيكتبه بإيده، أو بـ `sudo vpswatch actions add pm2_restart shop-api --user deploy`.
- كل سطر فيه id، والفعل، والهدف. الأسماء لازم تطابق regex ضيق (حروف وأرقام و `-_.@`) وما تبدأش بـ `-`.

```yaml
actions:
  - id: restart-shop
    verb: pm2_restart
    target: shop-api
    user: deploy
  - id: restart-redis
    verb: unit_restart
    target: redis-server.service
  - id: reload-nginx
    verb: nginx_reload
```

### الـ Executor

- binary فرعي `vpswatch act` بيشتغل root، و systemd بيشغّله لكل اتصال من `vpswatch-act.socket` (‏`Accept=yes`).
- الـ socket ‏`/run/vpswatch-act/act.sock` بـ `SocketUser=vpswatch` و `SocketMode=0600`. **مش `0660` للـ group**، لأن مستخدم الـ web (`vpswatch-web`) عضو في group ‏`vpswatch`. والـ executor كمان بيتأكد بـ `SO_PEERCRED` إن الـ uid اللي بيكلّمه هو uid الـ agent، وإلا بيقفل الاتصال.
- الـ executor **بيقرا الـ allowlist بنفسه من الملف** وبيرفض أي id مش موجود فيه، حتى لو الـ agent اتخرق.
- بيشغّل الـ argv الثابت بـ timeout ‏60 ثانية، وبيرجّع exit code وآخر 2KB من الـ output بعد `Redact`.
- الـ unit عليه sandbox: ‏`ProtectHome=read-only` و `PrivateTmp` و `RestrictAddressFamilies=AF_UNIX`، ومن غير شبكة.
- في Docker مقفول: الـ container ما يقدرش يعمل restart لحاجة برّاه.

### الموافقة (قرار الـ owner: SSH بس)

- **الخطوة الأولى:** ‏`POST /api/actions/prepare` بـ `{id}` بيرجّع الأمر بالظبط وnonce لمرة واحدة صالح 60 ثانية.
- **الخطوة التانية:** ‏`POST /api/actions/run` بـ `{id, nonce}`، والـ UI بيعرض «نفّذ: `pm2 restart shop-api`» قبل الضغط.
- المسارين تحت guards الكتابة (ADR-0005)، وفوقها شرط إن الـ web يكون **شغال على unix socket من غير `web.listen`**، يعني مفتوح من `vpswatch open` عبر SSH. في proxy و private و direct المسارين بيرجعوا 403، والأزرار ظاهرة ومقفولة ومعاها السبب.
- فعل واحد في المرة، و 10 أفعال في الساعة.

### المحادثة (قرار الـ owner: كارت وانت تضغط)

- أداة `propose_action` بتاخد id من الـ allowlist بس، وبترجّع block ‏`vpswatch-action`. الـ UI بيعرض كارت فيه الأمر بالظبط وزرار «نفّذ» بيمشي بنفس الخطوتين.
- الموديل ما يقدرش يخترع فعل، لأن الكارت بيتبني من الـ allowlist اللي راجعة من الـ agent، مش من نص الموديل.
- الأمر الحر اللي الموديل بيكتبه بيفضل نص بعلامة «اقتراح آلي» زي ما هو.

### السجل والرؤية

- كل فعل بيتسجّل event ‏`action_run`: الـ id، والأمر، ومصدر الطلب (dashboard أو كارت المحادثة)، والنتيجة، والمدة.
- الـ severity ‏warning، فبيوصل لقنوات الإشعارات. ولو الفعل فشل الـ severity بتبقى critical.
- صفحة «الأفعال» بتعرض الـ allowlist وآخر 50 تنفيذ.

## Quality axes

- **Security (الأساس):**
  - الحد الحقيقي في ملف root والـ executor، مش في الـ agent أو الـ web. لو حد خرق الاتنين هيقدر ينفّذ الأفعال المسجّلة بس، والأفعال دي كلها بترجّع الحاجة زي ما كانت.
  - الـ argv ثابت ومفيش shell، فمفيش command injection من الأسماء.
  - SSH بس معناه إن الـ token المتسرّب في الـ remote modes ما ينفّذش حاجة.
  - **Trade-off:** بنتنازل عن التنفيذ من الموبايل مقابل إن الحماية تفضل هي مفتاح SSH بتاعك.
- **Reliability:** restart تطبيق شغال ممكن يقطع طلبات لثواني. علشان كده كل تنفيذ بموافقة، و `nginx -t` قبل أي reload، والـ timeout بيمنع إن العملية تعلق.
- **Observability:** كل فعل event وإشعار، فلو حد نفّذ حاجة من غير ما تعرف هتعرف فوراً.
- **Maintainability:** ‏3 أفعال بس بـ argv ثابت وجدول اختبارات. أي فعل جديد = ADR جديد.
- **Scalability / Cost / Performance / Availability:** مش مؤثرين. سيرفر واحد ومستخدم واحد، ومن غير تكلفة. ولو الـ executor مش متثبّت، المراقبة شغالة زي ما هي.

## Consequences

- ✅ «صلّح» بقت ضغطة: المشكلة ← الاقتراح ← «نفّذ» ← event بالنتيجة.
- ✅ اللي مش عايز تنفيذ خالص ما بيكتبش `actions.yaml`، فمفيش أي فعل متاح. ‏(**Default:** الملف مش موجود.)
- ⚠️ **vpswatch مابقاش report-only بالكامل.** لازم نعدّل القاعدة في `CLAUDE.md` و `docs/ARCHITECTURE.md` والـ README، ونقول بوضوح إن التنفيذ اختياري ومحدود.
- ⚠️ وحدة root جديدة (`vpswatch-act`) لازم الـ installer والـ updater يتعاملوا معاها، والـ updater لازم يحدّثها مع باقي الـ binaries.
- ⚠️ الـ owner بيخسر التنفيذ من الـ remote modes. ولو احتاجه بعدين، ده ADR جديد بـ passkey أو تأكيد من قناة تانية.

## Alternatives

| البديل | ليه اترفض |
|---|---|
| الـ agent ينفّذ بنفسه (‏sudoers أو capabilities) | الـ agent بيقرا بيانات غير موثوقة طول الوقت. لو اتخرق، الحد يبقى في sudoers، وده أصعب في المراجعة من executor بيقرا ملف root |
| الـ allowlist في الإعدادات من الـ dashboard | خرق الـ web يقدر يضيف فعل وينفّذه. الملف root بيقفل الباب ده |
| أي أمر shell بموافقة | ده remote shell عبر المتصفح. كل حماية vpswatch بتقع |
| الموافقة من أي mode بـ session حديثة | الـ owner اختار SSH بس |
| الـ AI ينفّذ من غير ضغطة لو الفعل «آمن» | مفيش فعل آمن دايماً، و restart في وقت غلط بيقطع طلبات. والـ prompt injection ممكن يكرره |

## تقوية من المراجعة الأمنية (جزء من القرار)

المراجعة الأمنية على التصميم (قبل أي كود) طلّعت 3 مشاكل High و 4 Medium. الحلول دي بقت ملزمة:

1. **أسماء الخدمات (High):** الـ regex لوحده كان بيعدّي `reboot.target`.
   - لازم الاسم ينتهي بـ `.service`، وممنوع templates (`@`).
   - ممنوع `vpswatch-*` و `sshd` و `ssh` و `systemd-*` و `dbus*`.
   - قبل التنفيذ: `systemctl show -p LoadState,Id` لازم يرجّع `loaded` ونفس الاسم.
   - الأمر: `systemctl --no-ask-password restart -- <unit>`.
2. **pm2 (High):**
   - من غير `runuser`. الـ executor بيغيّر الـ uid والـ gid والـ groups بنفسه (`SysProcAttr.Credential`) من `getpwnam`.
   - env ثابت: ‏`HOME` و `PM2_HOME=<home>/.pm2` و `USER` و PATH بيبنيه الـ executor.
   - مسار pm2 مطلق ومكتوب في `actions.yaml` (`pm2_bin`)، وما بيتدوّرش عليه في PATH.
   - لو daemon بتاع pm2 مش شغال (`rpc.sock` مش موجود) الفعل بيترفض، علشان ما يتولدش daemon جوه cgroup الـ executor ويموت معاه.
   - ممنوع الهدف `all` أو رقم بس. والرفض بيكون لـ uid ‏0 بعد الـ lookup، مش لاسم `root`.
   - الـ sandbox بيتظبط على كده: `ProtectHome=no` مع capabilities محددة (`SETUID` و `SETGID` و `KILL`).
3. **OpenRC (High):** مفيش socket activation فيه. **أول نسخة systemd بس**، و OpenRC بيعرض «غير متاح» لحد ما يتكتب له تصميم منفصل.
4. **حد الموافقة (Medium):** الـ nonce والـ session في الـ web. علشان كده **الـ agent بيرفض الأفعال لو `web.listen` متحدد**، إلا لو `allow_with_listener: true` مكتوب في `actions.yaml` (ملف root). وموثّق إن خرق الـ web يقدر يشغّل الـ allowlist في حدود الـ rate limit.
5. **nginx (Medium):** الأمر `nginx -t -c /etc/nginx/nginx.conf`. والـ executor بيرفض لو أي ملف أو مجلد في شجرة الـ includes مش ملك root أو قابل للكتابة من group أو other.
6. **TOCTOU (Medium):**
   - الـ nonce مربوط بـ SHA-256 للـ argv اللي اتعرض، والـ executor بيحسبه تاني وبيرفض لو اختلف.
   - الملف بيتفتح بـ `O_NOFOLLOW`، ولازم يكون regular file ملك root ومش قابل للكتابة من group أو other، والمجلد ملك root.
   - الـ parse صارم: حد للحجم، ومفيش id متكرر، والحقول المجهولة مرفوضة.
7. **الـ rate limit والسجل (Medium):**
   - flock عام في الـ executor، والعدّاد بيزيد قبل التنفيذ، و `MaxConnections=2`، وحد أدنى بين تنفيذين لنفس الـ id.
   - الـ executor بيكتب سجل root-only. والـ agent بيقارنه بالـ store عند البداية، ولو لقى تنفيذ مش متسجّل بيطلّع تنبيه critical.
8. **Low:**
   - الـ executor في مسار ملك root.
   - اختلاف النسخة بين الـ agent والـ executor بيرفض.
   - الـ updater بيعمل restart للـ socket unit.
   - الـ output بيتعرض escaped، وما بيروحش للموديل.

## Threat model

في `Plan/ADR/0011-threat-model.md`. الحمايات اللي زادت منه وبقت جزء من القرار:

- الـ executor بيرفض `user: root` لـ pm2.
- حد الـ 10 في الساعة متكرر في الـ executor نفسه، مش في الـ agent بس.
- الـ nonce مربوط بالـ `id` وبالـ session.
- الـ unit بتاع الـ executor عنده `RuntimeMaxSec=90`.

## Verification قبل الـ merge

- threat model مكتوب ومراجعة أمنية (`security-reviewer`) على الكود.
- اختبارات بتثبت:
  - الـ executor بيرفض id مش في الملف، أو اسم يبدأ بـ `-`، أو اسم فيه مسافة أو `;`.
  - الـ run من غير nonce أو بـ nonce قديم مرفوض.
  - الـ remote modes بترجع 403.
- تجربة على VM حقيقي بـ systemd ومرة بـ OpenRC.
