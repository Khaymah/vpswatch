# ADR-0003: تحديث تلقائي موقّع، وكل قناة بتتحدّث من نفسها بس

- **Status:** Accepted
- **Date:** 2026-12-03
- **Deciders:** Sabry Dawood
- **Project:** vpswatch
- **Tags:** distribution, security, operations
- **Amends:** ADR-0002 (`vpswatch update` كان بيطبع الأمر بس)

## Context

- كل ترقية كانت 4 خطوات يدوي (tag ثم download ثم scp ثم install). الـ owner طلب تحديث تلقائي، بشرط إن الـ rc يتحدّث لـ rc بس، والـ stable لـ stable بس.
- التحديث التلقائي معناه إن أي release بيتنشر هيتشغّل بصلاحية root على كل السيرفرات اللي عليها الأداة. فالثقة لازم تكون في مفتاح الـ owner، مش في GitHub لوحده.
- الـ repo هيبقى public، فمحتاجش token.

## Decision

1. **Updater منفصل عن الـ agent:** فيه `vpswatch-update.timer`، بيشتغل مرة في اليوم في وقت عشوائي (`RandomizedDelaySec=6h`). الـ timer ده بيشغّل `vpswatch update --apply` كـ root. الـ agent بيفضل report-only. والـ updater هو الحاجة الوحيدة المسموح لها تعمل restart، ولخدمات vpswatch نفسها بس.
2. **القنوات:** القناة بتتحدد من الـ version المتثبت. ‏`vX.Y.Z-rc.N` بيتابع الـ rc بس، و `vX.Y.Z` بيتابع الـ stable بس. وتقدر تغيّرها من `update.channel: auto|stable|rc|off`.
3. **الثقة:** الـ release workflow بيوقّع `checksums.txt` بـ `ssh-keygen -Y sign` (namespace ‏`vpswatch-release`)، والمفتاح الخاص متخزّن secret اسمه `RELEASE_SIGNING_KEY`. والـ public key متضمّن جوه الـ binary (`internal/update/keys.go`). الـ updater **بيرفض** أي release من غير توقيع صحيح، أو متوقّع بمفتاح تاني، أو الـ sha256 بتاعه مش مطابق.
4. **التبديل:**
   1. ينزّل ويتأكد من التوقيع والـ sha256.
   2. يفك الـ binaries في مجلد staging جنب الـ binaries الحالية.
   3. يعمل self-test: كل binary لازم يرجّع نفس الـ tag.
   4. يبدّل بـ `rename` (الـ binary القديم بيتحفظ باسم `.prev`).
   5. يعمل restart، وبعدين health check: الـ `agent.status` لازم يرجّع الـ version الجديد، والـ `web.sock` لازم يرد، والاتنين خلال 60 ثانية.
   6. لو حاجة فشلت، بيرجّع الـ `.prev` ويعمل restart تاني.
5. **حالات مستثناة:** مش بيحدّث لو مثبت من package manager (`/usr/bin`)، أو جوه container، أو build تطوير.
6. **رؤية:** الـ agent بيطلّع event ‏`agent_updated` (warning، فبيوصل Telegram) لما الـ version يتغيّر بين تشغيلين.
7. **Default:** شغّال. والـ installer فيه `--no-auto-update` بيقفله.

## Consequences

- ✅ مفيش خطوات يدوي بعد أول تثبيت.
- ✅ الـ repo أو الـ workflow لو اتخرقوا مش كفاية: لازم كمان المفتاح الخاص بتاع الـ owner.
- ⚠️ لو المفتاح الخاص ضاع أو اتسرّب، لازم release جديد فيه key جديد يتثبّت يدوي على كل السيرفرات. فالمفتاح لازم يتحفظ offline.
- ⚠️ السيرفرات اللي عليها rc.1 لحد rc.3 مفيهاش updater، فلازم تتثبّت يدوي مرة واحدة.
- ⚠️ الـ updater بيشتغل كـ root، علشان كده عليه sandbox بتاع systemd، بس ده أخف من الـ agent.

## Alternatives

| البديل | ليه اترفض |
|---|---|
| ‏sha256 بس | الـ checksums جاية من نفس الـ release، فاللي يقدر يغيّر الـ release يقدر يغيّرها هي كمان |
| ‏cosign keyless | محتاج Sigstore في وقت التحقق ومكتبة كبيرة. الـ SSH signatures شغّالة بـ `x/crypto/ssh` اللي عندنا أصلاً |
| الـ agent يحدّث نفسه | بيكسر report-only، وبيدّي الـ agent صلاحيات أكبر من اللي محتاجها |
| تنبيه بس من غير تحديث | الـ owner طلب تحديث تلقائي |
