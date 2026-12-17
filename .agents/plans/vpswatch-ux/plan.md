# vpswatch: إعادة تجربة الاستخدام (UX)، وتحليل أذكى، و AI Panel

> **English summary:** the owner finds the dashboard visually good but tiring to use: long page scrolls, lists
> drawn at full height, detail that navigates to new pages, a crowded top bar, colours that do not follow the
> kit's 60-30-10 rule, and insights that repeat without patterns, give generic advice, miss root causes and show
> numbers that are hard to trust. The plan: a UX spec first, then foundations (colour tokens, a stacked sheet
> system, viewport-filling panels, a slim top bar), then page by page, then smarter insights, then an AI panel in
> two stages (read-only suggestions, then owner-allowlisted actions under a new ADR).

- **المصدر:** ملاحظات الـ owner يوم 2026-12-17، ومعاها صور من صفحة «تحليل المعالج».
- **الترتيب** (قرار الـ owner): UX الأول، وبعده التحليل، وبعده الـ AI.
- **حدود الـ AI** (قرار الـ owner): على مرحلتين. الأولى بتقترح بس، والتانية بتنفّذ من allowlist هو اللي بيحددها.

## المبادئ (مقاسة، مش رأي)

1. **Viewport واحد:** على شاشة 1366×768، كل صفحة بتبان كلها من غير scroll للصفحة. أي لوحة فيها قايمة بتاخد ارتفاع ثابت، وبيبقى فيها scroll جواها هي بس.
2. **Sheets مش صفحات:**
   - الضغط على أي عنصر (تطبيق، خدمة، ارتفاع، مشكلة) بيفتح sheet من الجنب فيه أهم التفاصيل.
   - الضغط على حاجة جوه الـ sheet بيفتح sheet تاني فوقه (stack). `Esc` أو «رجوع» بيقفل اللي فوق بس.
   - الـ stack بيتسجّل في الـ URL، فزرار الـ back في المتصفح بيشتغل، والرابط ممكن يتشارك.
   - الصفحة الكاملة بتفضل موجودة للي عايز كل حاجة، عن طريق «افتح كصفحة» جوه الـ sheet.
3. **صف واحد بدل كارت:** القوايم بتبقى صفوف مضغوطة (‏36 إلى 44px)، والعناصر المتكررة بتتجمّع (`cron.service` ×6، آخرها الساعة 17:17).
4. **60-30-10:**
   - 60%: خلفية graphite.
   - 30%: السطوح والحدود والنص الثانوي.
   - 10%: accent واحد بس، للفعل الأساسي والحالة اللي محتاجة انتباه.
   - ألوان الحالة (ok/warn/bad) بتظهر كنقطة أو رقم بس، مش كخلفيات.
   - الـ aurora gradient مكانه حاجة واحدة: الـ AI.
5. **كل رقم ليه معنى ظاهر:** الوحدة والمرجع (من core ولا من السيرفر كله) والفترة، وكلها في tooltip أو في الـ sheet.

## المراحل

### 0. ‏Spec وصور قبل/بعد (بوابة موافقة)
- [x] ‏`Plan/UX/spec.md`: لكل صفحة (الرئيسية، التطبيقات، الأمان، الملفات، التقرير، الإعدادات، المعالج، الذاكرة، الخدمات، صحة النظام، الأحداث):
  - اللي بيظهر في الـ viewport؛
  - اللي بيروح sheet؛
  - اللي بيتجمّع؛
  - اللي بيتشال.
- [x] الـ Top Bar الجديد:
  - العنوان؛
  - dropdown للسيرفر، فيه الاسم والـ switcher والمواصفات والنسخ والتحديث؛
  - البحث؛
  - الجرس؛
  - نقطة الحالة.
  - الساعة واللغة يروحوا الـ sidebar أو الإعدادات.
- [x] ‏palette ‏60-30-10 بـ skill ‏`color-palette`، ومعاها فحص التباين.
- [x] صور قبل وبعد (mockups بـ mock data) لصفحة المعالج والرئيسية والـ Top Bar.
  - **التحقق:** موافقة الـ owner على الـ spec والصور قبل أي كود.
  - اتكتب: `Plan/UX/spec.md`، و `before-*.png` (اتقاست على الـ stack الحقيقي)، و `after-cpu.png` و `after-home.png` و `after-stack.png` (من `mockups.html`)، و `palette-preview.png`. مستني موافقة الـ owner.

### 1. الأساسات
- [x] ‏`SheetStack`: مكوّن واحد للـ sheets فوق بعض، مربوط بالـ URL، وفيه focus trap و `Esc` و RTL. ‏`ServiceDrawer` الحالي بيتنقل عليه.
- [x] ‏`Panel`: لوحة بتملا المساحة المتاحة، وفيها scroll داخلي و header ثابت.
- [x] ‏`CompactList`: صفوف مضغوطة، وتجميع للمتكرر، و virtualization لو القايمة أكبر من 200 صف.
- [x] tokens الألوان الجديدة، وشيل أي لون hard-coded.
- [x] الـ Top Bar الجديد، والـ chip بتاع النسخ (PR 34) بيتنقل جوه dropdown السيرفر.
  - **التحقق:** `make ui-test`، وصور على 1366×768 و 1920×1080 والموبايل، وفحص التباين.
  - اتعمل: `make ui-test` (‏169)، وتجربة Playwright على الـ stack الحقيقي (فتح وتراكب و `Esc` و «رجوع» وزرار back وتنضيف الأنواع المجهولة، ومفيش console errors)، والصور `Plan/UX/phase1-*.png`.
  - ‏`Panel` اتعمل كـ `panel` prop على `Card` (مكوّن واحد بدل اتنين)، والخدمات أول صفحة عليه. و`CompactList` جاهز ومتختبر، وأول استخدام ليه في المرحلة 2.
  - ‏`/services?key=` القديم بقى `?s=service:`. أي bookmark قديم هيفتح الصفحة من غير التفاصيل.

### 2. صفحة صفحة
- [ ] المعالج: الرسم والقايمة المجمّعة وتفاصيل الارتفاع في viewport واحد، والتفاصيل في sheet.
- [ ] الرئيسية، والتطبيقات وتفاصيل التطبيق (sheet بدل صفحة)، والخدمات، والذاكرة، والملفات، والأمان، وصحة النظام، والأحداث، والتقرير، والإعدادات.
  - **التحقق:** لكل صفحة، screenshot على 1366×768 ومفيش scroll للصفحة، و `make ui-test`.

### 3. تحليل أذكى
- [ ] **التكرار:** الارتفاعات لنفس الـ Group بتتجمّع في نمط («كل ساعة الدقيقة 17، 6 مرات النهارده»). ده في `internal/analyze/spike.go`، وبيتختبر بـ fixtures.
- [ ] **السبب الجذري:** الـ sheet بيعرض سلسلة: إيه اللي اشتغل (الـ process اللي في القمة بالـ cmdline بعد `redact`)، وامتى، وإيه اللي اتأثر.
  - تحديد أنهي cron job بالظبط محتاج نقرا `crontab`، وده محتوى ملف، فمحتاج استثناء في ADR-0004 أو ADR جديد. القرار للـ owner.
- [ ] **اقتراحات محددة:** كل Insight بيطلع بحل محدد وأمر جاهز (نص بس، مش بيتنفّذ)، بدل الكلام العام.
- [ ] **الثقة في الأرقام:** كل نسبة بتقول مرجعها (core ولا السيرفر)، والعدّاد «200 مسجّل» بيتشرح.
  - مستنيين أمثلة من الـ owner على الأرقام اللي شاكك فيها.
  - **التحقق:** fixtures من بيانات السيرفر الحقيقي (cron.service الـ 6 مرات)، وتجربة على السيرفر.

### 4. ‏AI Panel
- [ ] **ADR-0010 (المرحلة 1): chat يقرا ويقترح.**
  - بيتبني على ADR-0007 (مفتاح الـ owner، ومقفول by default).
  - بيتفتح في sheet، وأدواته read-only على API الـ agent.
  - بيقترح أوامر، لكن ما بينفّذهاش.
- [ ] **ADR-0011 (المرحلة 2): تنفيذ من allowlist.**
  - الـ owner بيحدد الأفعال المسموحة من الإعدادات، زي restart لخدمة معيّنة أو مسح cache معيّن.
  - كل أمر بموافقة منه.
  - فيه audit log، وعملية منفصلة بصلاحيات محدودة.
  - ده بيعدّل قاعدة «Report فقط»، فلازم يتكتب في `CLAUDE.md` و ARCHITECTURE.
  - **التحقق:** threat model ومراجعة أمنية قبل التنفيذ.

## برا الـ scope دلوقتي
- تغيير الـ stack بتاع الـ UI (React SPA زي ما هو).
- الموبايل كـ هدف أساسي. الـ owner بيستخدم لابتوب بس، والتصميم responsive من غير ما يتعمل له تحسين خاص.
