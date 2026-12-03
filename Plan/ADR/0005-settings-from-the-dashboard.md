# ADR-0005: إعدادات vpswatch بتتغيّر من الـ Dashboard، والسيرفر نفسه ما بيتلمسش

- **Status:** Accepted
- **Date:** 2026-12-03
- **Deciders:** Sabry Dawood
- **Project:** vpswatch
- **Tags:** security, api, settings, notifications
- **Changes:** قاعدة "الـ API read-only" في ADR-0001 و ADR-0002 بقى ليها استثناء واحد محدد.

## Context

- الـ owner طلب إن المستخدم "يقدر يغيّر الإعدادات كاملة من الداشبورد"، وإن الإشعارات (Discord و Slack و Telegram و webhook) تتظبط من هناك "على حسب الإعدادات".
- لحد دلوقتي أي تغيير محتاج تعديل `/etc/vpswatch/config.yaml` بـ root و restart، وده مش مناسب لشخص غير تقني.
- الـ API كان read-only بالكامل، وده كان بيخلّي أي CSRF أو session مسروقة ضررها قراءة بس. أي write path بيغيّر الحساب ده.
- الـ agent شغّال بـ user ‏`vpswatch` وما يقدرش يكتب في `/etc`.

## Decision

### 1. إيه اللي بيتغيّر من الـ Dashboard

- إعدادات vpswatch نفسه بس: اللغة، حدود الـ spike، الإشعارات وقنواتها، مسارات الملفات والمراقبة، الـ panel، مدة "غير مستخدم"، المشاكل المتجاهَلة، المشاريع، قناة التحديث.
- **ممنوع من الـ Dashboard** أي إعداد محتاج root أو بيفتح سطح هجوم: `web.listen` و `web.public_url` و TLS والـ sockets ومسار الـ store و `proc_root` و `alerts.telegram.api_url`. دول بيتعرضوا للقراءة ومعاهم الأمر اللي يتشغّل على السيرفر.
- **السيرفر ما بيتلمسش:** مفيش endpoint بيشغّل أمر أو يوقف خدمة أو يمسح ملف. الاستثناء الوحيد لقاعدة report-only لسه `internal/update` (ADR-0003).

### 2. التخزين

- ملف overlay ملك الـ agent: ‏`<مجلد الـ store>/settings.yaml` (‏`/var/lib/vpswatch` في التثبيت العادي)، بصلاحيات 0600.
- الترتيب: الـ defaults، ثم `/etc/vpswatch/config.yaml`، ثم الـ overlay. الناتج بيعدّي على نفس `config.Validate` قبل ما يتكتب، والكتابة atomic.
- **الأسرار** (روابط الـ webhooks وبيانات الـ bot) في ملف منفصل `secrets.json` بصلاحيات 0600. هي write-only: الـ API ما بيرجّعهاش أبداً، وبيرجّع `secret_set: true` بس.
- اللي ينفع يتطبّق من غير restart بيتطبّق فوراً (الإشعارات، حدود الـ spike، التجاهل، اللغة). الباقي بيرجع معاه `needs_restart` والأمر المطلوب.

### 3. الـ write path

- ‏`POST` بس، على `/api/settings` و `/api/settings/reset` و `/api/settings/test` و `/api/insights/ignore`.
- كل طلب لازم يعدّي على:
  - ‏session صالحة (نفس الـ cookie، و `SameSite=Strict`).
  - ‏header ‏`X-Vpswatch-Write: 1` و `Content-Type: application/json` (المتصفح ما يبعتهمش cross-site من غير preflight، والـ API ما عندوش CORS).
  - ‏`Origin` لو موجود لازم يطابق الـ Host المسموح.
  - في الـ modes اللي ليها listener ‏(proxy و private و direct): عمر الـ session أقل من 15 دقيقة من آخر `vpswatch login`. غير كده بيرجع 403 بكود `reauth_required`.
  - ‏rate limit ‏(30 كتابة في الدقيقة لكل session) وحد أقصى للـ body ‏(64KiB).
- الـ web process بيكلّم الـ agent عن طريق `internal/ipc` زي ما هو. الـ ipc socket بتاع الـ group ‏`vpswatch`، فأي عضو في الـ group يقدر يغيّر الإعدادات، وده نفس مستوى الثقة بتاع `vpswatch login`.
- الـ CSP ما اتغيّرش.

### 4. الإشعارات والـ SSRF

- الـ agent هو اللي بيبعت، فرابط القناة سطح SSRF. القواعد:
  - ‏https بس، ومن غير redirects.
  - ‏Discord: الـ host لازم يكون `discord.com` أو `discordapp.com` والمسار `/api/webhooks/`.
  - ‏Slack: ‏`hooks.slack.com`.
  - ‏Telegram: ‏`api.telegram.org` (أو `alerts.telegram.api_url` من ملف root).
  - ‏webhook عام: أي host، بس الاتصال بيترفض لو العنوان loopback أو private أو link-local أو metadata، والفحص بيحصل على الـ IP وقت الاتصال (مش وقت الحفظ).
- الرد من القناة ما بيتعرضش للمستخدم: بيتعرض "تم" أو "فشل" وكود الحالة بس.

### 5. السجل

- كل تغيير event من نوع `settings_changed`: مين (الـ session أو local)، وأسماء المفاتيح اللي اتغيّرت، والوقت. قيمة أي سر ما بتتسجّلش.

## Consequences

- ✅ شخص غير تقني يقدر يظبط الإشعارات واللغة والمسارات من غير terminal.
- ✅ إعدادات الأمان (الـ listener و TLS) لسه محتاجة root على السيرفر.
- ⚠️ session مسروقة بقت تقدر تغيّر إعدادات vpswatch: توقف الإشعارات، أو تضيف webhook يستقبل ملخصات المشاكل. العلاج: الـ session الحديثة في الـ remote modes، والـ event لكل تغيير، وقيود الروابط.
- ⚠️ الـ overlay بيخلّي الإعداد الفعلي في مكانين. `vpswatch status` والـ Dashboard بيعرضوا الناتج النهائي ومصدر كل قيمة متغيّرة.
- ⚠️ أسرار القنوات على القرص من غير تشفير (0600 للـ agent). root على السيرفر يقدر يقراها، وده مقبول لأن root يقدر يعمل أي حاجة.

## Security review (2026-12-03)

مفيش Critical ولا High. اللي اتصلح:

- **إسكات الإشعارات بـ session مسروقة:** حدث `settings_changed` بقى بيتبعت للقنوات **القديمة** قبل تطبيق التغيير، وبأهمية "تحذير"، ومن غير اعتبار لساعات الهدوء ولا فلاتر القناة.
- **المسارات من الـ Dashboard:** أي مسار جديد بيتراجع بـ `config.EditablePath`: ممنوع `/` و `/root` و `/proc` و `/sys` و `/dev` و `/run` و `/boot` و `/home/<user>` نفسه وأي مجلد مخفي ومجلد حالة vpswatch، وبعد حل الـ symlinks كمان. المسارات اللي في ملف root ما بتتأثرش.
- ملف overlay فاسد بقى بيتسجّل كخطأ بدل ما يتجاهل في صمت.
- التجاهل بقى بيقرا ويكتب تحت نفس الـ lock.

**Accepted risks:**

- **الـ ipc socket:** أي عضو في group ‏`vpswatch` يقدر ينادي `settings.set` و `channel.test` و `insight.explain` مباشرة، وحقل `actor` نص حر. ده نفس حد الثقة بتاع `vpswatch login`. لو الـ web process اتخترق بياخد نفس صلاحية الكتابة.
- **session مسروقة عمرها أقل من 15 دقيقة** لسه تقدر تغيّر الإعدادات المسموحة (تضيف webhook يستقبل ملخصات المشاكل، أو تضيف مسار مراقبة مسموح). التنبيه بيوصل للقنوات القديمة، والحدث بيتسجّل.
- **المسارات المسموحة** لسه بتكشف أسماء وأحجام وتواريخ ملفات تحتها لمستخدم الـ Dashboard، وده هو الغرض منها.

## Amendment (2026-12-03): حفظ مبني على نسخة قديمة

- الـ agent بيرجّع مع الإعدادات `revision` (عدّاد بيتغيّر مع كل حفظ أو reset أو تجاهل).
- الـ Dashboard بيبعت الـ `revision` اللي بنى عليه التعديل. لو الإعدادات اتغيّرت من تبويب أو جهاز تاني في النص، الـ agent بيرفض بـ `409 settings_changed` ومفيش حاجة بتتحفظ، والصفحة بتحدّث القيم وتطلب مراجعة.
- من غير `revision` (الـ CLI مثلاً) الحفظ بيعدّي زي الأول.
- الاستيراد من ملف بقى بيعرض الأقسام اللي هتتغير قبل التنفيذ، وبيدمج القنوات بالـ id بدل ما يستبدل القائمة، فقناة مش موجودة في الملف ما بتتمسحش هي وسرّها.
- "اشرح لي" واختبار القناة ليهم مهلة أطول بين الـ web والـ agent (100 ثانية و 20 ثانية) بدل الـ 5 ثواني العامة.

## Alternatives

| البديل | ليه اترفض |
|---|---|
| الـ web process يكتب `/etc/vpswatch/config.yaml` | محتاج صلاحيات أعلى للـ web process، وهو اللي واجه الشبكة |
| CLI بس (`vpswatch config set`) | مش مناسب لغير التقني، والـ owner طلب الـ Dashboard صراحة |
| كل الإعدادات قابلة للتعديل ومنها الـ listener | session مسروقة تقدر تفتح port أو تعطّل TLS |
| تخزين الأسرار في الـ SQLite store | الـ store بيتقري من أدوات كتير وبيتعمله backup، وملف 0600 منفصل أوضح |
