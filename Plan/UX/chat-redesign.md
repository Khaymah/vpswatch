# إعادة تصميم المحادثة (قبل merge الـ PR 46)

> **English summary:** The owner found the chat UI weak on four points: the space, waiting with no feedback, how
> replies look, and the empty start. Plan: a full `/chat` page with a conversation list, live progress through
> true streaming (IPC event frames, NDJSON from the web, chosen by the owner), a small in-house Markdown renderer with no new dependency, and starter questions.
> After that come project watches (read-only alerts) and then ADR-0011 (allowlisted execution with approval).

## اللي الـ owner قاله

| المشكلة | الحل |
|---|---|
| المكان ضيق | صفحة كاملة `/chat`: قائمة المحادثات على الجنب (بتتقفل على الموبايل)، والمحادثة في النص، والخانة تحت ثابتة |
| الانتظار من غير ما يبان حاجة | تقدّم حي: «بيقرا التطبيقات… بيقرا الارتفاع رقم 12…»، والنص بيظهر وهو بيتكتب |
| شكل الرد ضعيف | Markdown: عناوين، وقوايم، وجداول، و**bold**، وأوامر في كروت عليها «اقتراح آلي». وأسماء التطبيقات بتبقى لينك بيفتح الـ sheet بتاعها |
| البداية فاضية | أسئلة جاهزة حسب الصفحة اللي جاي منها، وحسب حالة السيرفر (لو فيه مشكلة مفتوحة: «اشرحلي المشكلة دي») |

## القرار التقني: Streaming حقيقي (قرار الـ owner)

اتعرض الاختياران (polling أو streaming)، والـ owner اختار **Streaming حقيقي**.

- **الـ Agent:** ‏`chat.Ask` بيستخدم `NewStreaming` من الـ SDK، وبيطلّع event لكل أداة بتتنفذ، ولكل جزء نص بيتكتب.
- **الـ IPC:** الـ `Response` بقى فيه `Event`. الـ handler بيبعت events بـ `ipc.Emit(ctx, v)` قبل الرد الأخير، والـ client بيسلّمها لـ `ipc.WithEvents`. الطلبات القديمة ما اتغيرتش.
- **الـ Web:** ‏`POST /api/chat/send` بيرجع `application/x-ndjson`: سطور `{"event":…}` وبعدها `{"result":…}` أو `{"error":…}`. أي خطأ قبل أول event بيرجع HTTP error عادي. الـ header ‏`X-Accel-Buffering: no` بيخلي nginx ما يعملش buffering في الـ proxy mode، والـ opener أصلاً بيعمل flush فوري.
- **الـ fallback:** لو الموديل اتبدل في نص الرد، الأدوات اللي قبل الحد ما بتتنفذش، والنص بس اللي بيتساب.
- **جواب واحد في المرة:** طلب تاني وقت ما فيه جواب بيتكتب بيرجع «استنى».

## الـ Markdown

مفيش مكتبة جديدة. هنكتب renderer صغير في `ui/src/lib/markdown.ts`: بيحوّل النص لـ blocks (عنوان، فقرة، قايمة، جدول، كود)، والعرض كله React elements. ممنوع `dangerouslySetInnerHTML`، فمفيش XSS. وعليه اختبارات.

## الملفات

| الجزء | الملفات | اللي مش هيتغير |
|---|---|---|
| الـ IPC | `internal/ipc` (‏`Event` و `Emit` و `WithEvents`) | باقي الـ methods |
| الـ Agent | `internal/chat/chat.go` (streaming + events)، و `cmd/vpswatch-agent/chat.go` (يبعت الـ events، وجواب واحد في المرة) | الأدوات والـ scopes والتخزين |
| الـ Web | `internal/web/write.go`: ‏`/api/chat/send` بيرجع NDJSON | الـ guards |
| الـ UI | صفحة `pages/Chat.tsx` بدل الـ sheet، و `lib/markdown.ts` و `components/chat/Markdown.tsx`، والـ sidebar، والـ header بيودّي للصفحة | قسم «المحادثة» في الإعدادات |

## بعد كده (بالترتيب، كل واحدة PR لوحدها)

1. **متابعة مشروع:** «تابع shop-api ونبّهني لو الرام عدّت 1GB». الـ AI بيقترح المتابعة، وانت بتحفظها بزرار. الإشعار بيخرج من نظام التنبيهات الموجود. قراءة بس.
2. **ADR-0011:** تنفيذ أوامر من allowlist ثابتة بعد موافقتك بزرار، ومع سجل. محتاج ADR وموافقة قبل الكود.
3. **برا vpswatch:** الـ deploy واختبارات الضغط (السبب في الرد على الـ owner).
