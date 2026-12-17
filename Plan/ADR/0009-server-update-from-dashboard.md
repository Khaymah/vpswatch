# ADR-0009: تحديث السيرفر بضغطة زر من الـ Dashboard

- **Status:** Proposed (مستني موافقة الـ owner)
- **Date:** 2026-12-17
- **Deciders:** Sabry Dawood
- **Project:** vpswatch
- **Tags:** distribution, security, write-api
- **Amends:** ADR-0005 (الكتابة من الـ Dashboard كانت لإعدادات vpswatch بس)

> **English summary:** add one write action to the dashboard: "update the server now". It does not grant the
> web or agent processes any new privilege. The agent (user `vpswatch`) only drops a request file in its own
> state directory; a systemd path unit starts the existing root `vpswatch-update.service`, which runs the same
> signed, health-checked, rolled-back `vpswatch update --apply` the daily timer runs (ADR-0003). It goes through
> every ADR-0005 write guard plus its own rate limit. OpenRC and Docker hide the button.

## Context

- السيرفر بيتحدّث لوحده مرة في اليوم بـ `vpswatch-update.timer` (ADR-0003)، وده بيشغّل `vpswatch update --apply` كـ root.
- من rc.9، كل تشغيل للتحديث بيسجّل حالته في `<agent.state_dir>/update.json`، والـ header بيعرض «متاح vX». لكن مفيش طريقة تثبّته من الـ Dashboard، فالـ owner بيستنى لحد 24 ساعة أو يدخل SSH.
- الـ agent شغّال بـ `User=vpswatch`، والـ web بـ `User=vpswatch-web`. ولا واحد فيهم يقدر يبدّل binaries أو يعمل restart، وده مقصود.
- ‏ADR-0005 بيحصر الكتابة من الـ API في إعدادات vpswatch، بالـ guards بتاعة `internal/web/write.go`.

## Decision

1. **endpoint واحد جديد:** ‏`POST /api/update/apply` في `internal/web/write.go`، من غير body. بيعدّي على كل guards الكتابة الموجودة:
   - header ‏`X-Vpswatch-Write`؛
   - `Origin` مطابق؛
   - session حديثة في الـ remote modes؛
   - الـ rate limit العام.
   وفوقهم limit خاص بيه: طلب واحد كل 10 دقايق.
2. **الـ agent ما بيكتسبش أي صلاحية:**
   - الـ web بيبعت `MethodRequestUpdate` عبر `internal/ipc`.
   - الـ agent بيكتب ملف فاضي اسمه `<state_dir>/update.request` (بـ `O_EXCL`، ولو موجود بيرجّع «طلب سابق لسه ما اتنفّذش»).
   - الملف ده بس. مفيش أي argument ولا version ولا URL بيعدّي من الـ API للعملية اللي شغّالة كـ root.
3. **التنفيذ بنفس مسار ADR-0003:**
   - ‏`deploy/systemd/vpswatch-update.path` بـ `PathExists=/var/lib/vpswatch/update.request`، وبيشغّل `vpswatch-update.service` الموجودة.
   - ‏`vpswatch update --apply` بيمسح الملف في أوله، وبعدين بيمشي بنفس الخطوات بالظبط: الـ channel من الإعدادات، والتوقيع، والـ self-test، والـ health check، والـ rollback، وملف `failed`.
   - ‏`StartLimitIntervalSec` و `StartLimitBurst` على الـ service بيقفلوا أي تكرار، حتى لو حد قدر يكتب الملف من برا الـ API.
4. **الحالة في الـ UI:**
   - ‏`update.json` بياخد `requested_at` و `running`.
   - الـ chip بيعرض «جارٍ التحديث…»، وبعد الـ restart الـ agent بيرجع بالنسخة الجديدة، أو بـ «فشل تحديث vX وأُعيدت النسخة السابقة».
5. **الزرار بيختفي** في الحالات دي:
   - ‏`update.channel: off`؛
   - Docker؛
   - OpenRC، لأن مفيش path units. ممكن بعدين نضيف cron كل 5 دقايق بيبص على الملف؛
   - لو الـ path unit مش مفعّلة. الـ agent بيقول ده في `/api/status`.

## Consequences

- ✅ تحديث السيرفر بقى ضغطة زر بدل SSH أو استنى 24 ساعة.
- ✅ مفيش صلاحية جديدة لأي process. أقصى حاجة الـ API يقدر يعملها إنه يقدّم التحديث اليومي، لنفس release موقّعة كان هيتثبّت كده كده.
- ⚠️ **سطح جديد في الـ write API.** أي حد معاه session صالحة يقدر يعمل restart للـ agent والـ web لما يكون فيه release أحدث. ده بيقطع الـ Dashboard ثواني بس.
- ⚠️ **ملف جديد في التثبيت** (`vpswatch-update.path`)، ومحتاج `install.sh` و `setup` يفعّلوه، والتثبيتات القديمة تاخده مع التحديث.
- ⚠️ **التحديث نفسه ممكن يفشل.** ساعتها بيعمل rollback زي ADR-0003 بالظبط، والـ UI بيعرض الفشل.

## Alternatives

| البديل | ليه اترفض |
|---|---|
| الـ agent يشتغل كـ root، أو `sudo` | بيكسر قاعدة report-only وفصل الصلاحيات كله |
| الـ web يكلّم systemd بـ polkit rule | قواعد polkit معقّدة، ومش موجودة على كل التوزيعات، وبتدّي `vpswatch-web` صلاحية مباشرة على unit |
| socket جديد كـ root بيسمع طلبات التحديث | daemon زيادة كـ root، وسطح هجوم أكبر من ملف فاضي |
| نسيب التايمر اليومي بس | ده الوضع الحالي، والـ owner طلب زرار |

## التحقق (لما يتنفّذ)

- tests للـ endpoint: كل guard بيرفض، والـ limit الخاص، والطلب المكرر بيرجّع 409، وإن الـ agent بيكتب الملف بس.
- test لـ `cmdUpdate` إنه بيمسح الملف.
- تجربة حقيقية على السيرفر: نضغط الزرار على rc.N، ونستنى rc.N+1، ونتأكد من `journalctl -u vpswatch-update`.
