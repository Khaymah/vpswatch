# إعادة تصميم المحادثة (قبل merge الـ PR 46)

> **English summary:** The owner found the chat UI weak on four points: the space, waiting with no feedback, how
> replies look, and the empty start. Plan: a full `/chat` page with a conversation list, live progress through
> polling (no IPC protocol change), a small in-house Markdown renderer with no new dependency, and starter questions.
> After that come project watches (read-only alerts) and then ADR-0011 (allowlisted execution with approval).

## اللي الـ owner قاله

| المشكلة | الحل |
|---|---|
| المكان ضيق | صفحة كاملة `/chat`: قائمة المحادثات على الجنب (بتتقفل على الموبايل)، والمحادثة في النص، والخانة تحت ثابتة |
| الانتظار من غير ما يبان حاجة | تقدّم حي: «بيقرا التطبيقات… بيقرا الارتفاع رقم 12…»، والنص بيظهر وهو بيتكتب |
| شكل الرد ضعيف | Markdown: عناوين، وقوايم، وجداول، و**bold**، وأوامر في كروت عليها «اقتراح آلي». وأسماء التطبيقات بتبقى لينك بيفتح الـ sheet بتاعها |
| البداية فاضية | أسئلة جاهزة حسب الصفحة اللي جاي منها، وحسب حالة السيرفر (لو فيه مشكلة مفتوحة: «اشرحلي المشكلة دي») |

## القرار التقني: التقدّم الحي بالـ polling

| | Polling (توصيتي) | Streaming حقيقي |
|---|---|---|
| التغيير | الـ agent بيستخدم streaming من الـ SDK جوه، ويحفظ حالة الطلب الجاري (المرحلة، والأدوات، والنص لحد دلوقتي). الـ UI بيسأل `GET /api/chat/progress` كل ثانية | ‏IPC stream جديد، و SSE في الـ web، و flush في الـ opener |
| البروتوكول | من غير تغيير | تغيير في الـ IPC وفي الـ opener |
| proxy mode (nginx) | شغال زي ما هو | محتاج `proxy_buffering off` عند المستخدم، وإلا مش هيبان حاجة |
| الإحساس | تأخير ثانية بالكتير | فوري |

الإرسال نفسه بيفضل request واحد زي ما هو. التقدّم قراءة بس، وبيرجع للـ session اللي بعتت.

## الـ Markdown

مفيش مكتبة جديدة. هنكتب renderer صغير في `ui/src/lib/markdown.ts`: بيحوّل النص لـ blocks (عنوان، فقرة، قايمة، جدول، كود)، والعرض كله React elements. ممنوع `dangerouslySetInnerHTML`، فمفيش XSS. وعليه اختبارات.

## الملفات

| الجزء | الملفات | اللي مش هيتغير |
|---|---|---|
| الـ Agent | `internal/chat/chat.go` (streaming داخلي + callback للتقدّم)، و `cmd/vpswatch-agent/chat.go` (حالة الطلب الجاري، و `chat.progress`) | الأدوات والـ scopes والتخزين |
| الـ Web | `internal/web/api.go`: ‏`GET /api/chat/progress` | مسارات الكتابة والـ guards |
| الـ UI | صفحة `pages/Chat.tsx`، و `lib/markdown.ts`، والـ sidebar، والـ header بيودّي للصفحة | قسم «المحادثة» في الإعدادات |

## بعد كده (بالترتيب، كل واحدة PR لوحدها)

1. **متابعة مشروع:** «تابع shop-api ونبّهني لو الرام عدّت 1GB». الـ AI بيقترح المتابعة، وانت بتحفظها بزرار. الإشعار بيخرج من نظام التنبيهات الموجود. قراءة بس.
2. **ADR-0011:** تنفيذ أوامر من allowlist ثابتة بعد موافقتك بزرار، ومع سجل. محتاج ADR وموافقة قبل الكود.
3. **برا vpswatch:** الـ deploy واختبارات الضغط (السبب في الرد على الـ owner).
