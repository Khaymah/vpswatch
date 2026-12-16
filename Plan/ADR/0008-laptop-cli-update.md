# ADR-0008: تحديث الـ CLI على اللابتوب

- **Status:** Accepted (الـ owner وافق يوم 2026-12-16)
- **Date:** 2026-12-16
- **Deciders:** Sabry Dawood
- **Project:** vpswatch
- **Tags:** distribution, security, laptop
- **Amends:** ADR-0003 (كان بيقصر التحديث على السيرفر و root)

> **English summary:** the laptop `vpswatch` updates itself with the same signed `checksums.txt` and embedded
> key as the server (ADR-0003), on the same channel, without root and only when the running binary sits in a
> directory the user owns. A check runs in the background at most once a day from `vpswatch` / `open`; a
> verified binary is self-tested and swapped by rename, and takes effect on the next launch. The server path
> (root, timer, restart, health check) is unchanged.

## Context

- السيرفر بيتحدّث لوحده من ADR-0003. أما على اللابتوب، فالـ owner لسه بينزّل النسخة الجديدة بإيده من `get.ps1`.
- ‏`updateBlocked` بيرفض أي OS غير Linux، وأي تشغيل من غير root.
- كل release بيطلّع أرشيف للابتوب لكل OS ومعمارية: `vpswatch-cli_<ver>_<os>_<arch>.tar.gz`، وعلى Windows ‏`.zip`. وجوه الأرشيف binary واحد بس: `vpswatch` أو `vpswatch.exe`. والأرشيفات دي داخلة في `checksums.txt` المتوقّع.
- قرار الـ owner: نكمّل بالـ CLI، من غير desktop app (خطة `vpswatch-laptop`).

## Decision

1. **نفس الثقة اللي في ADR-0003:** `Updater.SignedAsset`، يعني توقيع `checksums.txt` بالمفتاح المتضمّن في الـ binary، وبعده sha256 الأرشيف. مفيش منطق تحقق جديد، ولا cosign.
2. **نفس الـ channel:** ‏`ResolveChannel` من الـ version المتثبت. يعني rc بيتابع rc، و stable بيتابع stable.
3. **مين يتحدّث:**
   - ‏`vpswatch update` لو اشتغل كـ root على Linux، بيمشي في مسار السيرفر زي ما هو في ADR-0003.
   - أي حالة تانية بتمشي في مسار اللابتوب.
   - مسار اللابتوب بيبدّل **الـ binary اللي شغّال بس**، وبشرط إن المجلد بتاعه ملك المستخدم الحالي، وإن group و others ما يقدروش يكتبوا فيه:
     - على Windows: المجلد لازم يكون تحت `%LOCALAPPDATA%`.
     - على Linux و macOS: نفس شرط الملكية.
   - **مفيش تحديث في الحالات دي:**
     - build تطوير.
     - تثبيت من package manager، زي `/usr/bin` أو Homebrew أو Scoop أو `.deb` أو `.rpm`.
     - مجلد ملك root، يعني `vpswatch` اللي على السيرفر نفسه.
4. **إمتى:**
   - ‏`vpswatch` من غير أوامر، و `open`، بيعملوا check في الخلفية مرة في اليوم بالكتير. الـ check ده ما بيأخرش فتح الـ Dashboard.
   - نتيجته بتتحفظ في `UserConfigDir/vpswatch/update.json`، وفيها: آخر check، وآخر نسخة اتشافت، وآخر فشل.
   - ‏`vpswatch update` بيطبع الحالة، و `vpswatch update --apply` بيحدّث فوراً.
   - المفتاح `auto_update: false` في `servers.json` بيقفل الـ check اللي في الخلفية.
5. **التبديل:**
   1. ينزّل الأرشيف ويتأكد منه.
   2. يفك الـ binary في مجلد staging جنب الـ binary الحالي، على نفس الـ volume.
   3. ‏self-test: الـ binary الجديد لازم يرجّع الـ tag المتوقع من `version`.
   4. الـ binary الحالي بيتعمله `rename` لـ `<name>.old`. ويندوز بيسمح بده للـ exe وهو شغّال.
   5. الجديد بيتعمله `rename` مكانه.
   6. لو الخطوة 5 فشلت، الـ `.old` بيرجع مكانه.
   - النسخة الجديدة بتشتغل من التشغيل الجاي، والـ tunnel اللي شغّال ما بيتأثرش.
   - الـ `.old` بيتمسح في أول تشغيل بعد كده.
6. **رؤية:** بعد التبديل بيطبع سطر واحد: `vpswatch updated to vX (takes effect next launch)`. والفشل بيتسجّل في `update.json`، ومش بيوقف الـ Dashboard. ونفس النسخة اللي فشلت ما بتتجرّبش تاني قبل 24 ساعة.
7. **Default:** شغّال. وأي installer بيحط الـ binary في مكان ملك المستخدم (`get.ps1` و `get.sh` من غير sudo) بيتحدّث لوحده.

## Consequences

- ✅ اللابتوب بيلحق السيرفر من غير خطوات يدوي. وده نفس اللي الـ owner طلبه من الـ desktop app، بس من غير ما نبني desktop app.
- ✅ مفيش root، ومفيش service، ومفيش scheduled task. الـ check بيحصل بس لما المستخدم يفتح الأداة.
- ✅ نفس الحماية من الـ release المعدّل أو الـ mirror المزيّف اللي في ADR-0003.
- ⚠️ نفس حدود الثقة اللي في ADR-0003: أي release اتوقّع في الـ CI بتاعنا هيتثبّت. بس هنا بصلاحية المستخدم، مش root.
- ⚠️ لابتوب ما بيفتحش الأداة ما بيتحدّثش. وده مقبول، لأن النسخة القديمة لسه شغّالة مع السيرفر.
- ⚠️ لو حصل تعارض في الـ protocol بين CLI قديم و agent جديد، اللابتوب هيحتاج يتحدّث الأول. والـ check في الخلفية بيقفل الفجوة دي في نفس اليوم.

## Alternatives

| البديل | ليه اترفض |
|---|---|
| Desktop app فيها updater (Wails أو Tauri) | قرار الـ owner. وكمان محتاج cgo أو WebView، و signing لكل OS |
| Scheduled task أو launchd agent بيحدّث في الخلفية | صلاحيات وملفات زيادة على جهاز المستخدم، وفايدته قليلة لأداة بتتفتح عند الحاجة |
| تنبيه بس ("فيه نسخة جديدة") | الـ owner طلب تحديث لوحده |
| التبديل بعد ما الـ Dashboard يتقفل | الـ `rename` آمن والـ binary شغّال، فمفيش داعي نأجّل |
