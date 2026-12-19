# متابعة مشروع (قراءة بس، بتنبيه)

> **English summary:** Owner-defined watch rules on an app or a project, for example "tell me if shop-api RAM goes over
> 1GB for 5 minutes". Rules live in settings (ADR-0005 write path). A pure `analyze` rule turns a breached watch into an
> `Insight`, so the existing dispatcher sends and closes the alert. The chat can propose a watch as a card that the owner
> saves with one button. Nothing runs on the server.

## الفكرة

«تابع `shop-api` ونبّهني لو الرام عدّت 1GB لمدة 5 دقايق».

- القاعدة بتتحفظ في الإعدادات.
- لما تتخطى، بتطلع `Insight` زي أي مشكلة تانية، فالتنبيه بيخرج من نظام التنبيهات الموجود (القنوات، والـ cooldown، والـ quiet hours)، وبيتقفل لوحده لما الرقم يرجع.
- مفيش أي أمر بيتنفذ. قراءة بس.

## قرارات الـ owner

| السؤال | القرار |
|---|---|
| المقاييس | الرام والمعالج والتوقف، وكمان الزيارات ونسبة أخطاء 5xx |
| منين تتعمل | من المحادثة (كارت بزرار حفظ) ومن صفحة التطبيق، والقائمة كلها في الإعدادات |

## الشكل في الإعدادات

```yaml
watches:
  - id: w1
    target: app:pm2:shop-api    # أو project:متجر
    metric: ram_bytes           # ram_bytes | cpu_pct | down | requests_24h | error_pct
    op: above                   # above | below، والـ down من غيره
    value: 1073741824
    for: 5m
    severity: warning
```

## التفاصيل

- **الرام** هي `AnonBytes` (نفس «الذاكرة المحجوزة» في صفحة التطبيق). **المعالج** هو `CPUPct` من السيرفر كله. في المشروع الأرقام بتتجمع.
- **الزيارات والأخطاء** من أرقام آخر 24 ساعة لمواقع التطبيق. نسبة الأخطاء ما بتتحسبش تحت 20 طلب.
- **التوقف** لو أي تطبيق في الهدف `stopped` أو `failed` أو `broken`. التطبيق اللي اختفى ما بيتحسبش.
- **المدة:** أول مرة الشرط يتحقق الساعة بتبدأ، والتنبيه بيطلع بعد `for`. أول ما الرقم يرجع الساعة بتتمسح، والـ dispatcher بيقفل التنبيه.
- **المحادثة:** أداة `propose_watch` بتتأكد من الاقتراح وبترجع block ‏`vpswatch-watch`، والموديل بينسخه في الرد. الـ UI بيعرضه كارت بزرار «احفظ المتابعة»، والحفظ بيعدّي على `POST /api/settings` بالـ guards بتاعته. الموديل ما يقدرش يحفظ لوحده.

## المسار

| الجزء | الملفات | اللي مش هيتغير |
|---|---|---|
| الموديل والإعدادات | `internal/model/watch.go`، و `internal/config/settings.go` (‏`ValidateWatch`، وحد 50 متابعة) | باقي الإعدادات |
| التحليل | `internal/analyze/watch.go` (pure) ← `Insight` بنصّين | الـ insights الحالية |
| الـ Agent | `cmd/vpswatch-agent/apps.go` (وقت البداية تحت `a.mu`)، و `chat.go` (‏`propose_watch`) | الـ dispatcher، وأدوات القراءة |
| الـ UI | `lib/watch.ts`، و `components/watch/`، وقسم «المتابعات» في الإعدادات، وزرار «تابِع هذا التطبيق» في الـ sheet | — |
