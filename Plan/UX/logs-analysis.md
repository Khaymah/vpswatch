# تحليل: متابعة السجلات (Logs)

> **English summary:** coverage of the owner's seven log types against what vpswatch already collects, the gaps, and three options. Recommended: one "Logs" page built on existing data, plus a small ADR-0004 amendment for journal-derived counts (cron outcomes, unit error lines masked, kernel OOM/segfault, sudo counts). A raw log viewer is rejected: it breaks ADR-0004 and leaks secrets.

## الطلب

Operation، و Run، و Cron، و Website، و Security، و SSH، و Soft (DB slow، crashes).

## اللي موجود فعلاً مقابل الناقص

| النوع | موجود النهارده | الناقص |
|---|---|---|
| Operation | أحداث `settings_changed` و `agent_updated` و `agent_started` في صفحة الأحداث | مفيش صفحة بتجمعها كـ «سجل العمليات» |
| Run (الخدمات) | حالة الوحدة، وعدد مرات إعادة التشغيل، وسبب الفشل (`unit_failed`، exit code، OOM، core-dump) | آخر رسائل الخطأ للوحدة الفاشلة (`journalctl -u X -p err`) |
| Cron | الجدول والأمر لكل مهمة (`inventory/cron.go`) | هل المهمة اشتغلت؟ ونجحت ولا فشلت؟ وامتى آخر مرة؟ |
| Website | access logs (أرقام مجمّعة)، و nginx error log (الرسائل المتكررة بعد `applog.Mask`) | مكانهم جوه شيت التطبيق بس، ومفيش عرض موحّد |
| Security | تغيّر الملفات الحساسة، والـ firewall، وإعدادات SSH، والحزم | استخدام `sudo` وإضافة مستخدمين جدد |
| SSH | محاولات الدخول الفاشلة والناجحة آخر 24 ساعة (عدد ومصادر) من الـ journal | مفيش، بس معروض في الأمان |
| Soft | الاستعلامات البطيئة MySQL و PostgreSQL (أرقام)، و php-fpm slow (اسم الدالة وعدد) | الـ crashes على مستوى الـ kernel: OOM killer و segfault |

يعني حوالي 60% من المطلوب موجود، بس متفرّق بين صفحات.

## الخيارات

| | الخيار | التكلفة | الخصوصية |
|---|---|---|---|
| **A** | صفحة «السجلات» بتبويب لكل نوع، فوق البيانات الموجودة، ومعاها Amendment 4 لـ ADR-0004 يضيف أرقام بس من الـ journal: نتيجة كل cron (نجح أو فشل، والوقت)، ورسائل الخطأ المتكررة للوحدة الفاشلة بعد `applog.Mask`، و OOM و segfault من `journalctl -k` (اسم العملية وعدد)، و `sudo` (المستخدم وعدد، من غير الأمر) | متوسطة (مرحلة) | مضبوطة: نفس قواعد applog |
| B | عارض سجلات خام (tail لأي ملف) | قليلة | **مرفوض**: بيكسر ADR-0004، وبيطلّع أسرار و IPs زوار |
| C | صفحة «السجلات» فوق البيانات الموجودة بس، من غير جمع جديد | قليلة | من غير تغيير |

**التوصية: A**. ونبدأ بـ C كخطوة أولى جواها: الصفحة على البيانات الموجودة، وبعدها الأنواع الجديدة واحد واحد، وكل نوع بـ fixtures في `internal/analyze`.

## قيود ثابتة على أي اختيار

- ممنوع تخزين سطور خام، وممنوع عنوان زائر أو query string أو نص استعلام.
- أي نص من سجل بيعدّي على `applog.Mask`، وأي cmdline بيعدّي على `redact`.
- القراءة عند الطلب، بآخر 256KiB أو نافذة 24 ساعة، زي applog.
- report only: مفيش زرار بيعمل أي إجراء من صفحة السجلات.
