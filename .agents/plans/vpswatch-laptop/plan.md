# vpswatch على اللابتوب: تثبيت بأمر واحد، تحديث تلقائي، وتبديل السيرفرات

> **English summary:** make the laptop side as easy as a desktop app without building one: a fixed install
> path with shortcuts, a self-updating CLI that reuses the signed-release checks of ADR-0003, and a server
> switcher in the dashboard. First fix the "latest release" lookup, which returns 404 while every release is
> an rc.

Status: in progress. الـ owner قال "نفّذ الخطة كلها بالترتيب" يوم 2026-12-16. البند 1 في Khaymah/vpswatch#16.

قرار الـ owner يوم 2026-12-16: "نكمّل الـ CLI مش desktop app". مفيش Wails ولا Tauri ولا cgo.

## الوضع الحالي

| الموضوع | الحالة |
|---|---|
| السيرفر بيتحدّث لوحده | ✅ ‏`vpswatch-update.timer` (ADR-0003)، واتأكدنا منه على السيرفر |
| حفظ أكتر من سيرفر | ✅ ‏`vpswatch setup` و `servers` و `open NAME` (`internal/profile`) |
| فتح الـ default بضغطة | ✅ ‏`vpswatch` من غير أوامر |
| تثبيت على Windows | ⚠️ ‏`scripts/get.ps1` بيحطّه في `%LOCALAPPDATA%\vpswatch` وفي الـ PATH، بس معطّل (البند 1) |
| تحديث الـ CLI على اللابتوب | ❌ ‏`updateBlocked` بيرفض أي OS غير Linux |
| تبديل السيرفر من الـ Dashboard | ❌ |

## المهام

### 1. إصلاح "آخر release" (bug، الأولوية الأولى)
- [x] ‏`get.ps1` و `get.sh` و `signedInstaller` في `cmd/vpswatch/setup.go` بيستخدموا `releases/latest`، ودي بترجّع 404 طول ما كل الـ releases rc.
  - **الحل:** نجيب القائمة من `update.DefaultAPI` ونختار بـ `update.Pick`، بنفس منطق الـ channel اللي بيستخدمه الـ server updater. وفي السكريبتات: أحدث tag بيطابق `^v\d+\.\d+\.\d+(-rc\.\d+)?$`، والـ stable بيكسب لو موجود.
  - **التحقق:** ‏`latest_release` جاب `v0.5.0-rc.1` من الـ API، وعدّى على fixtures، و shellcheck و `make lint test` نجحوا. و `get.ps1` اتجرّب على Windows مع rc.2 ونجح.
  - ‏`signedInstaller` ما اتغيّرش: الـ CLI بتاع أي release بيبعت الـ tag بتاعه، والـ fallback لـ `latest` بيحصل في الـ dev builds بس.

### 2. اختصارات Windows
- [x] ‏`get.ps1` يعمل اختصار `vpswatch` على الـ Desktop وفي الـ Start menu (`WScript.Shell`)، بيشغّل `vpswatch.exe` من غير args عشان يفتح الـ default. ويتلغي بـ `VPSWATCH_NO_SHORTCUT=1`.
  - **التحقق:** تشغيل يدوي على Windows من الـ owner، لأن الـ CI مفيهوش Windows.
  - اتنفّذ في Khaymah/vpswatch#18، والـ owner جرّبه على Windows يوم 2026-12-16 بـ rc.2: التثبيت نجح، والاختصار فتح السيرفر.

### 3. تحديث الـ CLI تلقائياً (تعديل على ADR-0003)
- [x] ‏ADR-0008 بعنوان "تحديث الـ CLI على اللابتوب" (رقم 0006 كان متاخد): نفس المفتاح ونفس الـ channels، ومن غير root، والتحديث للـ binary بتاع المستخدم نفسه بس. الـ owner وافق عليه يوم 2026-12-16.
- [ ] مع كل `open` (أو `vpswatch` من غير أوامر) بيتعمل check في الخلفية مرة في اليوم بالكتير، ونتيجته بتتسجّل في `UserConfigDir/vpswatch/update.json`. لو فيه نسخة أحدث، بتتنزّل وبتتأكد بـ `Updater.SignedAsset` (التوقيع والـ sha256)، وبعدها بتتبدّل:
  - Windows: ‏`vpswatch.exe` بيتعمله rename لـ `vpswatch.exe.old` (ويندوز بيسمح بده للملف اللي شغّال)، والنسخة الجديدة بتتحط مكانه، والـ `.old` بيتمسح في التشغيل الجاي.
  - macOS و Linux: ‏`rename` واحد.
  - التبديل بـ `rename` بيحصل فوراً بعد الـ self-test، والنسخة الجديدة بتشتغل من التشغيل الجاي (ADR-0008).
- [ ] ‏`vpswatch update` على اللابتوب يطبع النسخة الحالية والجديدة، و `--apply` يحدّث فوراً. وفيه مفتاح `auto_update: false` في `servers.json` بيقفله.
- [ ] ‏Helpers نعيد استخدامها: `update.FetchReleases` و `Pick` و `ResolveChannel` و `ParseTrustedKeys` و `Updater.SignedAsset` و `SafeClient`. مفيش منطق تحقق جديد.
  - **التحقق:** unit tests بـ `httptest` (توقيع صح، توقيع بمفتاح تاني، sha مش مطابق، rename على Windows-style path)، وبعدها release rc حقيقي يتحدّث على لابتوب الـ owner.
  - اتنفّذ في Khaymah/vpswatch#26. الـ tests عدّت، واتجرّب على Linux بمستخدم عادي ضد الـ release الحقيقي: من rc.5 لـ rc.6، مرة بـ `update --apply` ومرة بالـ check اللي في الخلفية من `open`. البنود دي هتتعلّم بعد ما rc.7 يتحدّث على Windows عند الـ owner.

### 4. تبديل السيرفر من الـ Dashboard
- [ ] الـ opener (`internal/opener`) يفتح local endpoint (على loopback وبالـ launch token) يرجّع قائمة السيرفرات المحفوظة من غير الـ SSH args، ويستقبل "افتح سيرفر X". الـ endpoint ده بيفتح tunnel جديد ويحوّل التاب. القائمة بتيجي من `profile.Book` بس، ومفيش أي target حر من الـ browser.
- [ ] الـ UI: قائمة سيرفرات في الـ header (بالعربي، RTL)، والسيرفر الحالي معلّم.
  - **التحقق:** tests للـ endpoint (رفض اسم مش محفوظ، ورفض لو الـ Origin غلط)، و `make ui-test`، وتجربة يدوية على سيرفرين.
  - اتنفّذ في `feat/server-switcher`: الـ opener بقى front proxy على نفس الـ port (مش endpoint على port تاني). الـ tests عدّت، و `make ui-test` عدّى، واتجرّب end-to-end بـ ssh مزيّف وسيرفرين (`alpha` ثم `beta`). البنود هتتعلّم بعد التجربة اليدوية على سيرفرين حقيقيين.

### 5. Docs
- [ ] الـ README (قسم Windows)، و `docs/ARCHITECTURE.md` (السطر 245 قديم، وكمان الـ cosign في مقابل ssh-sig)، وسجل اليوم في `Plan/Progress/`.

### 6. النسخ والتحديث في الـ Dashboard (طلب الـ owner في 2026-12-17)
- [ ] مرحلة أ (rc.9): chip في الـ header فيه نسخة السيرفر ونسخة اللابتوب، وتنبيه لو فيه تحديث (من `update.json` على الناحيتين)، وزرار «تحقّق/حدّث» للابتوب عن طريق `POST /__opener/update`.
  - اتنفّذ في `feat/update-visibility`: الـ tests عدّت، وفيه screenshot بـ mock data. هيتعلّم بعد ما rc.9 يتجرّب على Windows والسيرفر.
- [ ] مرحلة ب: زرار تحديث السيرفر (ADR-0009، Proposed). التنفيذ بعد موافقة الـ owner.

## برا الـ scope
- Desktop app أو tray icon (قرار الـ owner).
- auto-update لحزم `.deb` و `.rpm`: ثغرة معروفة، ومحتاجة قرار منفصل.
- macOS app bundle.

## الترتيب
1، بعدها 2، بعدها 3، بعدها 4، بعدها 5. البند 1 لوحده PR صغير يتعمله merge بسرعة، والبنود 2 و 3 و 4 كل واحد في PR.
