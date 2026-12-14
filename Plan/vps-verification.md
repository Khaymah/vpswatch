# تجربة vpswatch على VPS حقيقي

الهدف إنك تقفل آخر بند في الخطة: incident صح من CPU burn، و budget الـ agent، والـ inventory والـ file audit والـ Telegram على سيرفر عليه cgroup v2 و systemd. التجربة بتاخد حوالي 20 دقيقة.

ابعتلي نتيجة كل خطوة (✅ / ❌ ومعاها الـ output لو فشلت).

## 0. قبل ما تبدأ (على السيرفر)

```bash
stat -fc %T /sys/fs/cgroup
```

المفروض يطلع `cgroup2fs`.

```bash
ls /proc/pressure
```

المفروض يطلع `cpu io memory`.

## 1. الـ build (على اللابتوب، من الـ repo على branch ‏`feat/happy-ritchie-h3cee9`)

```bash
make ui build-linux
```

```bash
make build
```

الأمر الأول بيطلّع binaries السيرفر في `bin/linux-amd64/` و `bin/linux-arm64/`. والتاني بيطلّع `bin/vpswatch` للابتوب نفسه. على Windows ابني الـ binary بتاع اللابتوب كده:

```bash
GOOS=windows GOARCH=amd64 go build -o bin/vpswatch.exe ./cmd/vpswatch
```

## 2. التثبيت (من اللابتوب)

```bash
ssh user@vps mkdir -p /tmp/vpswatch
```

```bash
scp -r bin deploy user@vps:/tmp/vpswatch/
```

```bash
ssh user@vps sudo sh /tmp/vpswatch/deploy/install.sh
```

بعد التثبيت اعمل logout وادخل تاني على السيرفر، علشان الـ group ‏`vpswatch` يتطبّق على الـ user بتاعك.

## 3. الـ services شغالة (على السيرفر)

```bash
systemctl status vpswatch-agent vpswatch-web --no-pager
```

```bash
vpswatch status
```

- [ ] الاتنين `active (running)`
- [ ] `vpswatch status` بيطلّع `has_cgroup_v2: true` و `has_store: true`

## 4. الفتح من اللابتوب

```bash
bin/vpswatch open user@vps
```

- [ ] المتصفح فتح على الـ Dashboard من غير ما يطلب login
- [ ] الـ header فيه الـ hostname والـ OS والـ kernel الصح
- [ ] الـ Disk KPI بيطلّع نفس نسبة `df -h` لأكتر mount مليان

لو الأمر فشل برسالة فيها forwarding أو unix socket (غالباً على Windows):

```bash
bin/vpswatch open --stdio user@vps
```

## 5. Budget الـ agent (على السيرفر، بعد 5 دقايق من التشغيل)

```bash
ps -o rss=,pcpu=,etimes= -C vpswatch-agent
```

- [ ] الـ RSS أقل من 30720 (يعني 30MB)
- [ ] الـ CPU أقل من 1%

نفس الأرقام ظاهرة كمان في صفحة System Health تحت "Agent self-usage".

## 6. CPU burn → incident (على السيرفر)

```bash
for i in $(seq "$(nproc)"); do timeout 40 sh -c 'while :; do :; done' & done; wait
```

- [ ] خلال حوالي 10 ثواني ظهر banner "Incident in progress" على الـ Dashboard
- [ ] الـ incident في CPU Forensics: الـ cause ‏`cpu`، وأول culprit هو الـ shell (‏`exe:/usr/bin/dash` أو `exe:/usr/bin/bash`)
- [ ] الـ incident اتقفل بعد ما الـ burn خلص بحوالي 10 ثواني
- [ ] ظهر event ‏`incident_opened` و `incident_closed` في صفحة Events

## 7. Inventory و Services (بعد دقيقة من التشغيل)

- [ ] صفحة Services فيها خدماتك الحقيقية (nginx و DB و apps) باسم الـ unit مش `exe:`
- [ ] صفحة Health: الـ failed units بيطابقوا `systemctl --failed`
- [ ] الـ timers والـ cron والـ vhosts أعدادهم مظبوطة

```bash
systemctl --failed --no-pager
```

## 8. File audit (بعد حوالي 3 دقايق من التشغيل)

- [ ] صفحة File Audit فيها paths وأحجام قريبة من `du -sh`
- [ ] الـ waste (لو موجود) منطقي: logs كبيرة، backups، node_modules

```bash
sudo du -sh /var/log /var/www /srv /opt 2>/dev/null
```

## 9. Change watch

```bash
sudo touch /var/www/.vpswatch-test && sudo rm /var/www/.vpswatch-test
```

- [ ] خلال حوالي 5 ثواني ظهر `file_changed` في صفحة Events

## 10. Telegram (اختياري)

1. اعمل bot من `@BotFather` وخد الـ chat id بتاعك.
2. حط الـ bot credential في ملف على السيرفر (مش في الـ config):

```bash
sudo install -m 0640 -o root -g vpswatch /dev/stdin /etc/vpswatch/telegram.secret
```

(الصق الـ credential واضغط Ctrl+D.)

3. في `/etc/vpswatch/config.yaml`: خلّي `alerts.telegram.enabled: true` وحط الـ `chat_id`. ولو عايز تجرّب أي event، غيّر `alerts.min_severity` لـ `info` مؤقتاً.

```bash
sudo systemctl restart vpswatch-agent
```

- [ ] وصلتك رسالة `agent started` (لو الـ severity على `info`)
- [ ] رجّع `min_severity` لـ `warning` بعد التجربة

## 11. قفل الـ tunnel

- [ ] اقفل `vpswatch open` (Ctrl+C) → الصفحة في المتصفح تقول "Session expired"

## اللي تبعتهولي

- نتيجة كل checkbox.
- output الخطوة 5 (الـ budget).
- أي finding طلع على Services أو Health وشكله غلط، علشان نظبط الـ thresholds.

---

# تجربة الإصدارات 0.2 إلى 0.5 على السيرفر الحقيقي

الهدف: نتأكد إن الكلام اللي بيطلع صح على بياناتك. أي مشكلة شكلها غلط أو مش مفهومة ابعتهالي بنصّها، وهتتحوّل لـ fixture وتصليح.

التجربة بتاخد حوالي 30 دقيقة، ونص ساعة انتظار قبلها علشان الفحوصات تلف أول لفة.

## 0. التثبيت

الـ repo لسه private، فأمر `curl` المباشر مش هيشتغل. استخدم الطريق ده (بعد ما الـ tag يتعمل والـ workflow ‏`Release` يخلص):

على اللابتوب:

```bash
gh release download v0.5.0-rc.1 -R Khaymah/vpswatch -p "vpswatch_0.5.0-rc.1_linux_amd64.tar.gz" -p "vpswatch-cli_0.5.0-rc.1_windows_amd64.zip"
```

```bash
scp vpswatch_0.5.0-rc.1_linux_amd64.tar.gz user@vps:/tmp/
```

على السيرفر:

```bash
tar -xzf /tmp/vpswatch_0.5.0-rc.1_linux_amd64.tar.gz -C /tmp
```

```bash
sudo sh /tmp/vpswatch_0.5.0-rc.1_linux_amd64/deploy/install.sh
```

لو السيرفر ARM (`uname -m` بيطلّع `aarch64`) استخدم ملف `arm64` بدل `amd64`. وعلى اللابتوب فك ملف الـ zip واستخدم `vpswatch.exe` اللي جوّاه.

بعد ما الـ repo يبقى public، الأمر ده لوحده يكفي:

```bash
curl -fsSL https://github.com/Khaymah/vpswatch/releases/download/<tag>/install.sh | sudo sh -s -- --version <tag>
```

```bash
vpswatch status
```

- [ ] الـ `version` هو الـ tag الجديد
- [ ] بعد 5 دقايق: `ps -o rss=,pcpu= -C vpswatch-agent` أقل من 30720 و 1%

## 1. الرئيسية (بعد دقيقتين)

- [ ] الواجهة عربي ومن اليمين لليسار من أول فتحة
- [ ] جملة الحالة فوق بتقول عدد المشاكل وأهم واحدة
- [ ] الـ 11 موقع اللي nginx بيوجّههم لمنافذ مفيش عليها حاجة ظاهرين في مشكلة واحدة بقايمة
- [ ] تطبيقات pm2 الواقفة ظاهرة بأسمائها واسم المستخدم (`sab` أو `www`)
- [ ] مفيش مشكلة مكررة مرتين

## 2. التطبيقات وصفحة التطبيق

- [ ] عدد التطبيقات قريب من اللي عندك (حوالي 20 pm2)
- [ ] افتح تطبيق شغال: "آخر استخدام" منطقي، والدومين المربوط بيه صح
- [ ] قسم "أين استهلاكه بالضبط؟": شجرة العمليات فيها الـ process الرئيسي وأولاده
- [ ] لو التطبيق عنده أخطاء في الـ log: الرسائل ظاهرة ومفيهاش إيميلات ولا أرقام ولا عناوين
- [ ] تطبيقين بنفس الاسم عند `sab` و `www` (لو موجودين) ظاهرين كاتنين مش واحد

## 3. الأمان (بعد 30 دقيقة من التشغيل)

- [ ] "هل مواقعي تعمل؟": المواقع الشغالة فعلاً مكتوب عليها "يعمل"
- [ ] الشهادات: عدد الأيام قريب من اللي في لوحة aaPanel
- [ ] "ما المفتوح على الشبكة؟": قارنه بـ:

```bash
sudo ss -ltnp | grep -v 127.0.0.1
```

- [ ] الدخول: `PasswordAuthentication` مطابق لـ:

```bash
sudo sshd -T | grep -Ei 'passwordauthentication|permitrootlogin'
```

- [ ] التحديثات: العدد قريب من `apt list --upgradable 2>/dev/null | grep -c security`
- [ ] النسخ الاحتياطية: المواقع وقواعد البيانات اللي ليها نسخة في `/www/backup` ظاهرة بتاريخها الصح

## 4. الإشعارات

1. الإعدادات ← قنوات الإشعارات ← أضف قناة Discord (أو Slack أو Telegram).
2. "أرسل رسالة تجريبية".

- [ ] الرسالة وصلت بالعربي
- [ ] وقّف تطبيق pm2 مش مهم لمدة 3 دقايق: وصلت رسالة بالمشكلة
- [ ] شغّله تاني: بعد حوالي 3 دقايق وصلت "تم الحل"
- [ ] رابط القناة مش ظاهر في أي حتة في الواجهة بعد الحفظ

## 5. الإعدادات والتجاهل

- [ ] غيّر "أقل أهمية للإشعارات" واحفظ: الحدث "تغيّرت إعدادات vpswatch" ظهر في الأحداث
- [ ] اضغط "تجاهل" على مشكلة لمدة 7 أيام: اختفت من الرئيسية وظهرت في "المشاكل المتجاهَلة"
- [ ] `vpswatch ignore` على السيرفر بيعرض نفس القايمة

## 6. السبب

```bash
for i in $(seq "$(nproc)"); do timeout 40 sh -c 'while :; do :; done' & done; wait
```

- [ ] الـ incident ظهر، وفيه "السبب المرجّح" (المتوقع هنا: من جوه الـ shell نفسه)

## 7. التقرير وأكتر من سيرفر

على السيرفر:

```bash
vpswatch report --days 7
```

على جهازك:

```bash
vpswatch overview
```

- [ ] التقرير فيه التطبيقات بنسب منطقية (بعد أول ساعة تشغيل)
- [ ] `overview` بيعرض السيرفر وحالته

## 8. اللي اتضاف بعد المراجعات

- [ ] الإعدادات: الصفحة قصيرة (قنوات، إشعارات، لغة)، والباقي تحت "إعدادات متقدمة"
- [ ] افتح الإعدادات في تبويبين، احفظ من الأول ثم من التاني: التاني بيقول إن الإعدادات اتغيّرت وما بيحفظش
- [ ] استيراد ملف إعدادات: بيعرض الأقسام اللي هتتغير قبل التنفيذ، والقنوات اللي مش في الملف بتفضل
- [ ] قناة برابط غلط: رسالة الفشل جملة عربي فيها الخطوة الجاية، مش `status 404`
- [ ] "اشرح لي" (لو فعّلته): الرد بيوصل حتى لو خد أكتر من 5 ثواني
- [ ] خدمة أضفتها وموقفة: صفحتها بتقول السبب (معطّلة عمداً، أو لم تعمل منذ آخر تشغيل للسيرفر)
- [ ] صفحة تطبيق له موقع: "أخطاء متكررة من سجلاته" فيها أخطاء nginx/PHP من غير أي IP أو رابط
- [ ] لو صيغة الـ log فيها `request_time`: قسم "أبطأ الصفحات اليوم" ظاهر
- [ ] صفحة الملفات: "الاستعلامات البطيئة" بتعرض أرقام بس (لو `slow_query_log` مفعّل)

## 9. النواقص اللي اتكمّلت

- [ ] صفحة الملفات: قواعد PostgreSQL (لو موجودة) ظاهرة بأسمائها مش بأرقامها
- [ ] صفحة تطبيق: جنب "المفتوح من ملفات واتصالات" فيه تفصيل (اتصالات، ملفات، قنوات داخلية)
- [ ] صفحة تطبيق: تحت كل مسار في "القرص" أكبر المجلدات اللي جوّاه
- [ ] موقع PHP: لو فيه طلبات بطيئة، قسم "طلبات PHP البطيئة" بيقول الدالة اللي الطلب واقف عندها
- [ ] جرّب تحط `/etc` في "مسارات مراقبة التغيير" واحفظ: الرفض بيتقال بالعربي ومعاه السبب
- [ ] لو السيرفر مش Debian/Ubuntu: صفحة الأمان بتعرض عدد التحديثات، والأمر المقترح مناسب للنظام
- [ ] لو سجل الاستعلامات البطيئة فيه 10 أو أكتر في آخر يوم: مشكلة "استعلامات بطيئة" ظاهرة في الرئيسية بأرقام منطقية (بعد أول فحص ملفات)، وقولّي لو الحد 10 قليل أو كتير عندك

## اللي تبعتهولي

- نتيجة كل checkbox.
- screenshot للرئيسية ولصفحة الأمان.
- أي جملة عربي مش واضحة أو غلط، بنصّها.
