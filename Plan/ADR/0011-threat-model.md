# Threat model: الأفعال المسموحة (ADR-0011)

> **English summary:** threat model for ADR-0011, written before any code. Assets: root on the host and the
> availability of the owner's apps. The trust boundary that matters is the root executor, which trusts only the
> root-owned allowlist and the agent's uid (`SO_PEERCRED`). Worst case after a full compromise of the web and agent
> processes: the listed restarts and reloads run, capped at 10 per hour and alerted every time. No path reaches a
> shell, an arbitrary argv, or an edit of the allowlist. Residual risks and the tests that pin each mitigation are
> listed at the end.

## الأصول

| الأصل | الضرر لو اتخرق |
|---|---|
| root على السيرفر | كل حاجة |
| توفّر تطبيقات الـ owner | restart في وقت غلط بيقطع طلبات |
| `actions.yaml` | اللي يكتبه يحدد الأفعال المسموحة |
| سجل `action_run` | لو اتمسح، الـ owner ما يعرفش إيه اللي اتنفّذ |

## حدود الثقة

```
المتصفح ──(SSH tunnel)──▶ web (vpswatch-web) ──IPC──▶ agent (vpswatch) ──act.sock 0600 + SO_PEERCRED──▶ executor (root)
                                                                                                   │
                                                                              /etc/vpswatch/actions.yaml (root 0644)
```

- **الـ executor** هو الحد الحقيقي. بيثق في حاجتين بس: محتوى `actions.yaml`، وإن الطرف التاني هو uid الـ agent.
- الـ agent والـ web بيتعاملوا كأنهم ممكن يتخرقوا. اللي بيمنعهم من الأذى الكبير هو الـ executor، مش الكود بتاعهم.

## التهديدات (STRIDE)

| # | التهديد | المسار | الحماية | الباقي |
|---|---|---|---|---|
| T1 | **Elevation:** تنفيذ أمر حر كـ root | خرق الـ agent ← يبعت argv للـ executor | الـ executor بيستقبل `id` بس، مش argv. الأمر بيتبني من `actions.yaml` جوه الـ executor | لا شيء |
| T2 | **Injection** في اسم الهدف | اسم زي `x; rm -rf /` أو `--help` في الملف | regex ضيق، وممنوع يبدأ بـ `-`، و `exec` من غير shell، و `--` قبل الهدف لما الأداة بتدعمه | الملف بيكتبه root أصلاً، فده دفاع إضافي |
| T3 | **Tampering** في الـ allowlist | خرق الـ web أو الـ agent ← يكتب في الملف | الملف ملك root، والـ agent عنده `ProtectSystem=strict`، ومفيش API بيكتب فيه | لا شيء |
| T4 | **Spoofing:** الـ web يكلّم الـ executor مباشرةً | الـ web في group ‏`vpswatch` | الـ socket بـ `0600` للـ agent، والـ executor بيتأكد من الـ uid بـ `SO_PEERCRED` | لا شيء |
| T5 | **Spoofing:** طلب من الـ remote modes بيدّعي إنه SSH | token متسرّب في proxy أو private أو direct | الـ session مربوطة بالـ listener اللي اتعملت عليه (`remote` في `Sessions`)، والمسارين بيرجعوا 403 لأي session ‏remote | خرق كامل للـ web في remote mode يقدر يكذب (شوف R1) |
| T6 | **CSRF / clickjacking** | صفحة تانية بتبعت POST للـ dashboard | guards الكتابة (header ‏`X-Vpswatch-Write` و `Origin`)، و nonce من الـ prepare، و `frame-ancestors 'none'` | لا شيء |
| T7 | **Prompt injection** بيخلّي الموديل ينفّذ | سطر log فيه «نفّذ restart» | الموديل ما عندوش أداة تنفيذ. `propose_action` بترجع كارت بس، والكارت بيتبني من الـ allowlist اللي راجعة من الـ agent، والتنفيذ بضغطة | الموديل ممكن يقترح فعل مش مناسب، والـ owner هو اللي بيقرر |
| T8 | **Replay** | طلب run اتسجّل وبيتبعت تاني | nonce لمرة واحدة صالح 60 ثانية، مربوط بالـ `id` وبالـ session | لا شيء |
| T9 | **DoS** بالـ restarts | خرق، أو ضغط متكرر | فعل واحد في المرة، و 10 في الساعة في الـ agent، وكمان في الـ executor (عدّاد في `/run/vpswatch-act`) | لحد 10 restarts في الساعة (R2) |
| T10 | **Repudiation** | فعل اتنفّذ والـ owner ما يعرفش | event ‏`action_run` في الـ store، وإشعار على كل تنفيذ، والـ executor بيكتب في الـ journal بتاعه | الـ journal بيقراه root بس، والـ store ممكن يتمسح لو الـ agent اتخرق |
| T11 | **Information disclosure** في الـ output | الـ output فيه أسرار (env، connection strings) | آخر 2KB بس، وبعد `Redact`، وما بيتبعتش للموديل | `Redact` مش كامل، زي باقي vpswatch |
| T12 | **pm2 كـ root بالغلط** | `user: root` في الملف | الـ executor بيرفض `user: root`، ولازم المستخدم يكون موجود وما يبقاش system account | لا شيء |
| T13 | **Timeout / hang** | `nginx -t` أو pm2 علق | timeout ‏60 ثانية لكل الخطوات و kill للـ process group، والـ unit عنده `RuntimeMaxSec=90` | لا شيء |
| T14 | **Container** | vpswatch جوه Docker بيعمل restart برّاه | الـ executor مش موجود في الـ image، والمسارين بيرجعوا «غير متاح» | لا شيء |
| T15 | **Update** يبدّل الـ executor بـ binary خبيث | تحديث مزيّف | نفس توقيع `checksums.txt` بتاع ADR-0003، والـ executor جزء من نفس الأرشيف | زي ADR-0003 |

## تهديدات زادت من المراجعة الأمنية

| # | التهديد | الحماية (التفاصيل في الـ ADR، قسم «تقوية من المراجعة الأمنية») |
|---|---|---|
| T16 | `reboot.target` أو `sshd` أو خدمة vpswatch في الـ allowlist | `.service` بس، ومن غير templates، و deny-list، و `LoadState` قبل التنفيذ |
| T17 | بيئة pm2 غلط، أو PATH hijack من مستخدم التطبيق، أو daemon بيموت مع الـ executor | Credential مباشر، و env ثابت، و `pm2_bin` مطلق، و daemon لازم يكون شغال |
| T18 | `nginx -t` كـ root على ملفات بيملكها مستخدم تاني (`load_module`) | `-c` صريح، وفحص ملكية شجرة الـ includes |
| T19 | الملف اتغيّر بين العرض والتنفيذ | nonce مربوط بـ hash الـ argv، و `O_NOFOLLOW`، وفحص الملكية |
| T20 | سباق بين instances على العدّاد، أو تنفيذ صامت بعد خرق الـ agent | flock، والعدّ قبل التنفيذ، وسجل root-only بيتقارن بالـ store |

## المخاطر المقبولة

- **R1:** (اتقفلت جزئياً) الـ agent بيرفض الأفعال لو `web.listen` متحدد، إلا بـ `allow_with_listener` في ملف root. الباقي: خرق كامل للـ web في وضع SSH، أو مع الـ opt-in، يقدر ينفّذ أفعال من الـ allowlist، لأن الـ web هو اللي بيقول إن الـ session محلية. **ليه مقبول:** الأفعال كلها restart أو reload لحاجة الـ owner اختارها، وكل تنفيذ بيبعت إشعار. **لو عايزين نقفلها:** الـ agent يرفض الأفعال تماماً لما `web.listen` يكون متحدد، وتمنها إن الـ owner يخسر الأفعال حتى من SSH.
- **R2:** لحد 10 restarts في الساعة ممكن تحصل قبل ما الـ owner يتدخل، والإشعار بيوصله من أول واحد.
- **R3:** ‏`GET /api/actions` بيعرض قائمة الأفعال والأوامر بتاعتها وسجل التنفيذ للـ sessions الـ remote كمان (من غير الـ output والـ error)، وأداة `list_actions` بتبعت نفس الأوامر لمزوّد الـ AI. **ليه مقبول:** الأوامر مش أسرار (اسم خدمة أو تطبيق ومسار pm2)، وعرضها بيخلّي الـ owner يشوف إيه المتاح. الـ output ممكن يكون فيه تفاصيل، فبيتشال للـ remote.

## من المراجعة الأمنية على الكود

- deadline واحد (60 ثانية) لكل خطوات الفعل، والترتيب: executor ‏60 < ‏`RuntimeMaxSec` ‏90 < الـ agent ‏100 < الـ web ‏110 < الـ UI ‏125.
- سطر «started» في الـ audit قبل التنفيذ، والسجل بياخد آخر سطر لكل run.
- الـ executor هو اللي بيختار الـ run ID، فالـ agent ما يقدرش يخبّي تنفيذ متأخر.
- الفحص (Check) قبل حجز مكان في العدّاد، فالفحص الفاشل ما بيصرفش من الـ 10.
- عدّاد الساعة ما بيتصفّرش لو الساعة رجعت لورا، وملف `runs.json` التالف بيوقف التنفيذ لحد ما root يمسحه.
- الـ output في الذاكرة محدود بـ 64KiB (آخره بس).
- ‏include بـ glob ما بيطابقش حاجة: أقرب مجلد موجود في مساره لازم يبقى ملك root. والمسارات النسبية بتتفحص على `/etc/nginx` و `/usr/share/nginx` و `/usr/lib/nginx`.
- مستخدم pm2 لازم uid ‏≥ 1000 (مش system account، T12).
- الـ unit: ‏`KillMode=process` (عشان daemon ‏pm2 لو اتولد من جديد ما يموتش مع الـ unit)، و `TasksMax=64`، و `MemoryMax=512M`، و `AF_INET/AF_INET6/AF_NETLINK` عشان `nginx -t` يحل أسماء الـ upstreams.
- لسه محتاج تجربة على سيرفر حقيقي: `nginx -t` جوه الـ sandbox، و pm2 حقيقي.

## الاختبارات اللي لازم تثبت الحمايات

| الحماية | الاختبار |
|---|---|
| T1، T2 | الـ executor بيرفض id مش موجود، واسم فيه `;` أو مسافة أو `$(`، واسم بيبدأ بـ `-`، وبيبني argv مطابق للجدول |
| T4 | اتصال بـ uid غير الـ agent بيتقفل من غير رد |
| T5 | session ‏remote على `/api/actions/*` بترجع 403 |
| T6، T8 | run من غير nonce، أو بـ nonce قديم أو مستخدم قبل كده أو لـ id تاني، مرفوض |
| T9 | الطلب الحادي عشر في الساعة مرفوض في الـ agent وفي الـ executor |
| T12 | مستخدم uid ‏0 (بأي اسم) بيترفض وقت التحميل |
| T16 | `reboot.target` و `foo@.service` و `sshd.service` مرفوضين |
| T17 | pm2 من غير `rpc.sock` مرفوض، والهدف `all` أو رقم مرفوض |
| T18 | include ملك مستخدم تاني بيوقف الـ reload |
| T19 | تغيير الملف بعد الـ prepare بيرفض الـ run |
| T13 | أمر بيعلق بيتقفل بعد الـ timeout، والنتيجة «انتهى الوقت» |
| T10 | كل تنفيذ، ناجح أو فاشل، بيطلّع event وإشعار |
