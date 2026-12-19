# vpswatch

[English](README.en.md)

أداة مراقبة وتحليل لـ VPS لينكس واحد. بتقولك مين عمل الـ CPU spike، ومين ماسك الرام فعلاً، وإيه اللي شغال ومحدش بيستخدمه، والملفات تبع مين. الـ dashboard بيتفتح من اللابتوب عبر SSH من غير ما تفتح أي port على السيرفر، وفيه modes تانية للـ reverse proxy و VPN و HTTPS مباشر.

**الأداة بتقرّر وتوصي، وما بتعملش حاجة لوحدها.** عمرها ما بتعمل kill ولا renice ولا limit ولا delete لأي حاجة على السيرفر. الاستثناء الوحيد اختياري: الـ restart والـ reload اللي انت بنفسك بتكتبهم في `/etc/vpswatch/actions.yaml`، وكل واحد بيتنفّذ بس لما تضغط عليه في dashboard مفتوح عبر SSH (شوف [الإجراءات المسموحة](#الإجراءات-المسموحة-اختياري)).

الـ screenshots هتبقى في `docs/screenshots/` (لسه مفيش صور).

## بتعمل إيه

vpswatch بيقولك بالعربي البسيط: السيرفر بخير ولا لأ، إيه اللي محتاجك، ليه، وتعمل إيه. الأرقام والرسوم موجودة، بس كدليل تحت كل مشكلة.

- **المشاكل مرتبة بالأهمية:** مواقع في nginx من غير تطبيق شغال وراها، تطبيقات pm2 واقفة، خدمات فشلت وسبب فشلها، تسريب ذاكرة، قرص هيتملي إمتى، تطبيقات شغالة ومحدش بيستخدمها. كل مشكلة معاها السبب والخطوة والأمر الجاهز للنسخ.
- **التطبيق هو الوحدة:** كل تطبيق (pm2 أو systemd أو موقع) بدوميناته ومجلده والـ cron بتاعه: هل بيشتغل، هل حد بيستخدمه، بيستهلك قد إيه، **وفين بالضبط جواه** (شجرة الـ processes، نمط الاستهلاك على مدار الأسبوع، نمو الذاكرة، القرص، أبطأ الصفحات، أكتر الأخطاء تكراراً في الـ logs بتاعته وفي سجل أخطاء موقعه، وعدد الاستعلامات البطيئة في MySQL و PostgreSQL، وطلبات PHP البطيئة والدالة اللي واقفة عندها). ولو التطبيق واقف بيقول ليه: فشل، أو معطّل عمداً، أو ما اشتغلش من آخر تشغيل للسيرفر.
- **ليه حصل:** كل ارتفاع في الـ CPU معاه السبب المرجّح (مهمة مجدولة، نشر نسخة جديدة، ضغط زيارات، أو من جوه التطبيق) واللي اتغيّر قبله.
- **الأمان:** هل مواقعك بترد، الشهادات هتنتهي إمتى، إيه المفتوح على الشبكة، الدخول بكلمة السر، التحديثات الأمنية، النسخ الاحتياطية، وملفات ممكن تكشف أسرار.
- **الإشعارات:** Discord و Slack و Telegram و webhook. رسالة لما المشكلة تظهر ورسالة لما تتحل، وتقرير أسبوعي. لكل قناة أهمية ولغة وساعات هدوء.
- **الإعدادات من الـ Dashboard:** من غير تعديل ملفات ولا restart لأغلب الحاجات.
- **التقارير:** حصة كل تطبيق ومشروع من السيرفر على مدار شهر (CSV وصفحة للطباعة)، وعرض كل سيرفراتك في مكان واحد من جهازك.
- **عربي أولاً:** الواجهة مبنية من اليمين لليسار، والإنجليزي اختيار.

vpswatch **بيقرا بس**: ما بيوقفش خدمة ولا بيمسح ملف ولا بيغيّر أي حاجة في السيرفر لوحده. الأوامر بتتعرض كنص وإنت اللي تشغّلها. الاستثناء الوحيد هو [الإجراءات المسموحة](#الإجراءات-المسموحة-اختياري) اللي انت بتكتبها بنفسك.

## المتطلبات

- Linux على السيرفر، بـ systemd أو OpenRC (Alpine).
- cgroup v2. اتأكد إن الأمر ده بيطلّع `cgroup2fs`:

```bash
stat -fc %T /sys/fs/cgroup
```

- Kernel 4.20 أو أحدث علشان PSI (`/proc/pressure`). من غيره الـ pressure بيفضل صفر.
- معمارية amd64 أو arm64.

## البداية السريعة (من جهازك)

أمر واحد على جهازك، وبعده 3 أسئلة: عنوان السيرفر، واسم المستخدم، والـ port. الباقي بيتعمل لوحده: مفتاح SSH لو مش موجود، وتثبيت vpswatch على السيرفر، وفتح الـ Dashboard.

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/Khaymah/vpswatch/main/scripts/get.ps1 | iex
```

**macOS و Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/scripts/get.sh | sh
```

السكربت بيتأكد من توقيع الـ release ومن الـ sha256 قبل ما يثبّت أي حاجة. وعلى Windows كمان بيعمل اختصار `vpswatch` على الـ Desktop وفي الـ Start menu بيفتح السيرفر الافتراضي بضغطة (‏`VPSWATCH_NO_SHORTCUT=1` بيلغيه). وبعد كده:

```bash
vpswatch
```

بيفتح الـ Dashboard بتاع السيرفر الافتراضي. و `vpswatch setup` بيضيف سيرفر تاني، و `vpswatch servers` بيعرض المحفوظين، و `vpswatch open <الاسم>` بيفتح واحد منهم.

اللي هتحتاجه: عنوان السيرفر، وكلمة السر بتاعة الـ SSH (مرة واحدة بس) أو مفتاح SSH موجود.

## التثبيت اليدوي على السيرفر

### 1. سكربت واحد

بيعرف الـ arch والـ init، وبينزّل الـ tarball، وبيتأكد من الـ checksum قبل ما يثبّت.

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/deploy/install.sh | sudo sh
```

لو بتدير السيرفر من panel (زي aaPanel)، شغّل نفس السطر من الـ terminal بتاع الـ panel. وفي الآخر السكربت بيطبع الأمر اللي تشغّله على جهازك علشان تفتح الـ Dashboard.

ده الـ mode الـ default (`ssh`): مفيش أي port مفتوح. لباقي الـ modes مرّر الـ flags بعد `-s --`:

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/deploy/install.sh | sudo sh -s -- --mode proxy --public-url https://vps.example.com
```

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/deploy/install.sh | sudo sh -s -- --mode private --listen 100.64.1.2:8787
```

```bash
curl -fsSL https://raw.githubusercontent.com/Khaymah/vpswatch/main/deploy/install.sh | sudo sh -s -- --mode direct --public-url https://vps.example.com --acme-email you@example.com
```

الـ flags الكاملة: `--mode ssh|proxy|private|direct` و `--public-url` و `--listen HOST:PORT` و `--acme-email` و `--version vX.Y.Z`.

- الـ installer بيكتب قيم الـ mode في `/etc/vpswatch/config.yaml` لو الملف جديد بس. لو الملف موجود، بيطبع note وما بيغيّرش حاجة، وانت اللي تظبط `web.listen` و `web.public_url` بإيدك.
- لو شغّلته بـ `sudo` من user عادي، بيضيف الـ user ده لـ group ‏`vpswatch`. اعمل logout وlogin علشان يتطبّق.
- على systemd، الـ modes التانية غير `ssh` بتاخد drop-in في `/etc/systemd/system/vpswatch-web.service.d/remote.conf` بيشيل `PrivateNetwork=yes`.

### 2. ‏`.deb` أو `.rpm`

نزّل الحزمة المناسبة من صفحة الـ release (`https://github.com/Khaymah/vpswatch/releases`) وثبّتها (الأوامر دي untested):

```bash
sudo apt install ./vpswatch_*.deb
```

```bash
sudo dnf install ./vpswatch-*.rpm
```

الحزمة بتثبّت الـ binaries في `/usr/bin` وتشغّل الـ services. الـ mode الـ default هو `ssh`. للـ modes التانية:

1. عدّل `web.listen` و `web.public_url` (والـ `web.tls` لو `direct`) في `/etc/vpswatch/config.yaml`.
2. انسخ الـ drop-in من `/usr/share/vpswatch/systemd/`. استخدم `web-remote.conf` للـ `proxy` و `private`، و `web-direct.conf` للـ `direct` (بيضيف `CAP_NET_BIND_SERVICE` علشان port 443):

```bash
sudo install -D -m 0644 /usr/share/vpswatch/systemd/web-remote.conf /etc/systemd/system/vpswatch-web.service.d/remote.conf
```

```bash
sudo systemctl daemon-reload && sudo systemctl restart vpswatch-web
```

الحزمة بتدعم systemd بس. على OpenRC استخدم السكربت.

### 3. Docker compose

استثناء موثّق للمستخدمين اللي عايزينه. الـ deployment الموصى بيه هو الـ binary مع systemd.

الـ agent محتاج يشوف الـ host كله، فالـ compose بيشغّله بـ `pid: host` ويعمل mount لـ `/` على `/host` بـ `ro`، و `proc_root: /host` في الـ config. وبيشتغل بـ `network_mode: none`، يعني من غير أي network. لو عايز إشعارات أو فحص المواقع أو الشرح بالذكاء الاصطناعي امسح السطر ده. الـ web بيشتغل في container تاني بـ `network_mode: host` و mode `proxy`: بيسمع على `127.0.0.1:8787` في الـ host، وإنت اللي بتحط قدامه reverse proxy بـ TLS.

الـ `compose.yaml` و `config.yaml` موجودين في `deploy/docker/` جوه الـ tarball (أو الـ repo). حطهم جنب بعض، وعدّل `web.public_url` في `config.yaml` (لازم يبقى `https`)، وبعدين:

```bash
docker compose up -d
```

الـ login:

```bash
docker compose exec web vpswatch login
```

حدود لازم تعرفها:

- الـ inventory (systemd units و timers) **مش متاح** جوه container، لأن `systemctl` مش شايف systemd بتاع الـ host.
- الأرقام ممكن تبقى أقل دقة (الـ cgroup paths والـ mount namespace).
- الـ image بتتنشر على `ghcr.io/khaymah/vpswatch` بـ tags للـ version و `latest`.

### 4. يدوي من الـ tarball

نزّل `vpswatch_<ver>_linux_<arch>.tar.gz` و `checksums.txt` من الـ release. اتأكد من الـ checksum (راجع "التحقق من الـ releases") وبعدين:

```bash
tar -xzf vpswatch_<ver>_linux_<arch>.tar.gz
```

```bash
sudo sh vpswatch_<ver>_linux_<arch>/deploy/install.sh
```

السكربت لما بيلاقي الـ binaries جنبه بيثبّتها من غير ما ينزّل حاجة. فيه كمان `VPSWATCH_INIT=systemd|openrc` لو عايز تفرض الـ init، و `BIN_DIR` (الـ default ‏`/usr/local/bin`).

لو مفيش systemd ولا OpenRC، شغّل `vpswatch-agent` و `vpswatch web` بنفسك. الـ config من `--config` أو `VPSWATCH_CONFIG`، والـ default هو `/etc/vpswatch/config.yaml`.

## الوصول للـ dashboard

مفيش login form ولا passwords. الدخول دايماً بـ token لمرة واحدة.

| Mode | الـ config | الـ TLS | مناسب لـ |
|---|---|---|---|
| `ssh` (default) | مفيش `web.listen`. مفيش TCP port خالص | SSH | اللابتوب بس |
| `proxy` | `web.listen: "127.0.0.1:8787"` و `web.public_url: "https://vps.example.com"` و `web.trusted_proxies: [...]` | الـ reverse proxy (nginx أو Caddy أو Cloudflare Tunnel) | موقع عام ورا proxy |
| `private` | `web.listen: "100.64.1.2:8787"` و `web.public_url: "http://100.64.1.2:8787"` و `web.allow_plain_http: true` | WireGuard أو Tailscale | شبكة خاصة |
| `direct` | `web.listen: ":443"` و `web.public_url: "https://vps.example.com"` و `web.tls.acme_domain` (+ `acme_email`) أو `web.tls.cert_file` و `web.tls.key_file` | vpswatch نفسه (Let's Encrypt أو ملفات) | من غير proxy |

الـ web process **يرفض يبدأ** لو:

- `web.listen` متحدد و `web.public_url` ناقص أو مش `http(s)://host[:port]` من غير path. الـ host بتاعه هو الـ Host الوحيد المسموح (حماية من DNS rebinding).
- الـ listen على عنوان غير loopback من غير TLS، إلا لو كتبت `web.allow_plain_http: true` صراحة **و** الـ listen على عنوان private (`100.64.0.0/10` بتاع Tailscale، أو `10/8` أو `172.16/12` أو `192.168/16` أو `fc00::/7`). يعني `0.0.0.0` و `[::]` وأي IP عام مرفوضين.
- `public_url` بـ `http` من غير `allow_plain_http`. يعني في mode `proxy` لازم يبقى `https`.
- `web.tls` فيه `acme_domain` مع `cert_file`/`key_file` مع بعض، أو `cert_file` من غير `key_file`.
- `web.tls` متحدد و `public_url` مش `https`.
- `acme_domain` مع `listen` على غير port 443، أو host الـ `public_url` مش نفس `acme_domain`.
- `login_ttl` برّه من 30s لـ 1h، أو `session_max` أصغر من `session_idle` أو `remote_session_idle`.

وفيه: ‏`X-Forwarded-For` بيتقري بس لو الـ peer في `web.trusted_proxies` (IPs أو CIDRs). في mode `proxy`، لو القايمة فاضية، الـ loopback بيبقى trusted تلقائياً. الـ exchange endpoint عليه rate limit: 10 محاولات في الدقيقة لكل client.

### الـ login في الـ remote modes

على السيرفر (لازم تكون في group ‏`vpswatch`):

```bash
vpswatch login
```

بيطبع رابط زي `https://vps.example.com/?t=<token>`. الـ token صالح 10 دقايق (`web.login_ttl`) ويتستخدم مرة واحدة، والمتصفح بيبدّله بـ session cookie ‏(`__Host-vpswatch`, Secure, HttpOnly, SameSite=Strict). الـ session بتقفل بعد ساعة idle (`web.remote_session_idle`) أو 12 ساعة إجمالاً (`web.session_max`).

لو `web.listen` فاضي، الأمر بيرفض ويقولك تستخدم `vpswatch open`.

```bash
vpswatch sessions
```

بيعرض الـ sessions (ID و KIND و HOST و STARTED و LAST SEEN).

```bash
vpswatch sessions revoke
```

بيلغي كل الـ sessions.

### من اللابتوب عبر SSH (الـ mode الـ default)

نزّل الـ CLI للابتوب من صفحة الـ release: `vpswatch-cli_<ver>_<os>_<arch>` حيث `<os>` هو `linux` أو `darwin` أو `windows`، و `<arch>` هو `amd64` أو `arm64`. الامتداد `.tar.gz` (و `.zip` على Windows). فيه binary واحد اسمه `vpswatch`.

```bash
vpswatch open user@host
```

بيفتح SSH tunnel من port عشوائي على `127.0.0.1` للـ socket اللي على السيرفر، ويطلب launch token (صالح 60 ثانية ولمرة واحدة)، ويفتح المتصفح. لما تقفل الأمر (Ctrl+C) الـ session بتموت.

Flags (قبل الـ host): ‏`--ssh <binary>` و `--remote-cmd <path>` و `--remote-socket <path>` و `--stdio` و `--no-browser`. أي حاجة بعد `--` بتتمرّر لـ `ssh`. على Windows الـ `--stdio` هو الـ default، لأن الـ OpenSSH بتاع Windows مش بيعمل forwarding لـ unix socket (اتجرّب على سيرفر حقيقي). وعلى أي OS تاني، `open` بيجرّب الـ tunnel قبل ما يفتح المتصفح، ولو فشل بيحوّل لـ stdio لوحده. ولو عايز تحدده بنفسك:

```bash
vpswatch open --stdio user@host
```

**بديل من غير ما تنزّل حاجة على اللابتوب:** OpenSSH عادي بس. الأمر بيطبع سطر `token <token>`، وانت تفتح `http://127.0.0.1:8080/?t=<token>` في المتصفح وتسيب الـ ssh شغال:

```bash
ssh -t -L 127.0.0.1:8080:/run/vpswatch/web.sock user@host vpswatch launch --port 8080
```

## aaPanel ولوحات التحكم

الـ agent بيعرف aaPanel لوحده من وجود `/www/server/panel`، وبيعمل التالي:

- بيقرا الـ nginx vhosts من `/www/server/panel/vhost/nginx`، جنب `/etc/nginx/sites-enabled` و `conf.d`.
- بيضيف `/www/wwwroot` و `/www/wwwlogs` و `/www/backup` و `/www/server/data` للـ file audit.
- بيراقب تغييرات `/www/wwwroot` و `/www/server/panel/vhost`.

`vpswatch status` بيطلّع اسم الـ panel اللي اتعرف. لأي panel تاني أو layout مختلف، استخدم الـ config:

```yaml
inventory:
  panel: auto
  nginx_conf_dirs: [/etc/nginx/sites-enabled, /usr/local/lsws/conf/vhosts]
files:
  extra_roots: [/home/sites]
  watch_paths: [/etc, /var/www, /var/spool/cron, /home/sites]
```

القيم المتاحة لـ `inventory.panel` هي `auto` و `none` و `aapanel`. لو حددت `nginx_conf_dirs`، القايمة دي بتاخد مكان الـ defaults بالكامل.

## الإشعارات (Discord و Slack و Telegram و webhook)

الأسهل من الـ Dashboard: **الإعدادات ← قنوات الإشعارات ← أضف قناة**، وبعدين "أرسل رسالة تجريبية".

- **Discord:** إعدادات القناة ← Integrations ← Webhooks ← انسخ الرابط (بيبدأ بـ `https://discord.com/api/webhooks/`).
- **Slack:** أضف Incoming Webhook وانسخ الرابط (بيبدأ بـ `https://hooks.slack.com/services/`).
- **Telegram:** اعمل bot من `@BotFather`، وخد الـ chat id بتاعك.
- **Webhook عام:** أي رابط `https`، وبيوصله JSON فيه المشكلة بالعربي والإنجليزي.

اللي بيوصلك:

- رسالة واحدة لكل مشكلة جديدة (ماذا، لماذا، ما العمل)، ورسالة "تم الحل" لما تختفي.
- لكل قناة: أقل أهمية، وأنواع المشاكل، واللغة، وساعات الهدوء. المشاكل العاجلة بتتخطى ساعات الهدوء.
- تقرير أسبوعي في اليوم والساعة اللي تختارهم.
- لو قناة فشل الإرسال ليها، بتظهر كمشكلة في الرئيسية.

الروابط وبيانات الـ bot بتتخزّن في ملف `0600` ملك الـ agent، وما بترجعش في الواجهة ولا في الـ API بعد الحفظ.

لسه ينفع تظبط Telegram من ملف root زي الأول (`alerts.telegram` في `/etc/vpswatch/config.yaml` ومعاه `credential_file`).

## الإعدادات من الـ Dashboard

- اللي بيتغيّر من الواجهة: اللغة، الإشعارات، حدود اعتبار الحاجة مشكلة، مسارات الملفات والمراقبة، الفحوصات، المشاكل المتجاهَلة، المشاريع، قناة التحديث.
- اللي **ما بيتغيّرش** من الواجهة: عنوان الاستماع و TLS والـ sockets. دول في `/etc/vpswatch/config.yaml` وبـ root بس.
- التغييرات بتتحفظ في `/var/lib/vpswatch/settings.yaml`، وكل تغيير بيتسجّل في الأحداث.
- في الـ modes اللي ليها دخول من الشبكة، التعديل محتاج `vpswatch login` من أقل من 15 دقيقة.
- لتجاهل مشكلة إنت قابلها: زر "تجاهل" على المشكلة، أو من السيرفر:

```bash
vpswatch ignore --days 30 unused_apps
```

## الأمان والفحوصات

صفحة **الأمان** بتجاوب: هل مواقعي بترد؟ الشهادات هتنتهي إمتى؟ إيه المفتوح على الشبكة؟ هل الدخول بكلمة السر شغال؟ فيه تحديثات أمنية؟ فيه نسخ احتياطية حديثة؟ فيه ملفات ممكن تكشف أسرار؟

- فحص المواقع بيطلب الصفحة الرئيسية لكل دومين في nginx كل 5 دقايق **من السيرفر نفسه**، فهو مش فحص من الخارج. بيتقفل من الإعدادات (`checks.sites`).
- باقي الفحوصات بتقرا أسماء وصلاحيات وتواريخ وقيم إعداد محددة. محتوى `.env` ما بيتقريش أبداً.
- الـ firewall: بنعرف إنه مفعّل، ومش بنقرا قواعده.

## التقارير وأكتر من سيرفر

على السيرفر:

```bash
vpswatch report --days 30
```

```bash
vpswatch report --days 30 --csv > report.csv
```

ومن جهازك، لكل السيرفرات المحفوظة:

```bash
vpswatch overview
```

```bash
vpswatch overview --html
```

الأمر التاني بيكتب صفحة عربي على جهازك وبيفتحها. مفيش خدمة مركزية: الـ CLI بيسأل كل سيرفر عبر SSH.

علشان يتحسب نصيب كل مشروع من تكلفة السيرفر:

```bash
vpswatch servers cost mail 20 USD
```

## الشرح بالذكاء الاصطناعي (اختياري)

مقفول by default. لو فعّلته من **الإعدادات** وحطيت مفتاح Anthropic API بتاعك، بيظهر زر "اشرح لي" على كل مشكلة.

- بيتبعت المشكلة اللي ضغطت عليها بس، بعد شيل عناوين الـ IP والإيميلات وأي مسار تحدده كـ private.
- مفيش حاجة بتتبعت قبل ما تضغط، والتكلفة على حسابك عند Anthropic.
- الحد 10 شروحات في الساعة.

## الإجراءات المسموحة (اختياري)

مقفولة by default: لو مفيش `/etc/vpswatch/actions.yaml`، مفيش أي حاجة تتنفّذ. علشان تسمح بشوية إصلاحات من الـ dashboard، اكتب الملف كـ root:

```yaml
actions:
  - id: restart-shop
    verb: pm2_restart
    target: shop-api
    user: deploy
    pm2_bin: /home/deploy/.nvm/versions/node/v20.11.0/bin/pm2
  - id: restart-redis
    verb: unit_restart
    target: redis-server.service
  - id: reload-nginx
    verb: nginx_reload
```

وبعدين اتأكد منه:

```bash
sudo vpswatch actions
```

- فيه 3 أفعال بس: restart لتطبيق pm2، أو restart لـ `.service`، أو `nginx -t` وبعدها reload لو الاختبار نجح. مفيش shell حر.
- ‏nginx بيتختبر بـ `/etc/nginx/nginx.conf`. لو الملف عندك في مكان تاني (في aaPanel: ‏`/www/server/nginx/conf/nginx.conf`)، زوّد `conf: <المسار>` على فعل `nginx_reload`.
- الملف ملك root وما بيتعدّلش من الـ dashboard. وفيه executor ‏root منفصل (`vpswatch-act.socket`، على systemd بس) بيقرا الملف تاني قبل كل تنفيذ وبيشغّل أمر ثابت من غير shell.
- صفحة **الإجراءات** بتعرض الأمر بالظبط قبل ما تأكد. والمحادثة ممكن تقترح إجراء من القائمة في كارت، وما بيتنفّذش غير لما تضغط.
- التنفيذ من dashboard مفتوح عبر SSH بس. ولو `web.listen` متحدد، الإجراءات بتتقفل، إلا لو الملف فيه `allow_with_listener: true`.
- الحد 10 تنفيذات في الساعة، ودقيقتين بين كل تنفيذ والتاني لنفس الإجراء. وكل تنفيذ بيتسجّل وبيوصلك عليه إشعار.

التصميم والـ threat model في [ADR-0011](Plan/ADR/0011-allowlisted-actions.md).

## الترقية (تلقائية)

السكربت بيشغّل `vpswatch-update.timer` (أو سكربت يومي على OpenRC). مرة في اليوم، وفي وقت عشوائي، بيعمل التالي:

1. بيدوّر على release أحدث **في نفس القناة**: نسخة `-rc.N` بتتحدّث لـ rc أحدث بس، ونسخة `vX.Y.Z` لـ stable أحدث بس.
2. بيتأكد من توقيع `checksums.txt` بالمفتاح اللي جوه الـ binary، وبعدين من الـ sha256. لو أي حاجة فيهم مش سليمة، مش بيثبّت حاجة.
3. بيبدّل الـ binaries ويعمل restart.
4. لو الـ agent ما ردّش بالنسخة الجديدة خلال 60 ثانية، بيرجّع النسخة القديمة لوحده.

كل تحديث بيطلّع event ‏`agent_updated`، ولو Telegram مفعّل بيوصلك عليه.

```bash
vpswatch update
```

بيقولك فيه نسخة أحدث في قناتك ولا لأ. و `sudo vpswatch update --apply` بيحدّث حالاً. ولو عايز تقفل التحديث التلقائي:

```yaml
update:
  channel: off
```

أو ثبّت بـ `--no-auto-update`. القيم المتاحة: `auto` (القناة من النسخة المتثبتة)، و `stable`، و `rc`، و `off`.

التحديث التلقائي مش بيشتغل في 3 حالات: لو التثبيت بـ `.deb`/`.rpm` (حدّث بـ apt أو dnf)، ولو Docker (`docker compose pull && docker compose up -d`)، ولو build تطوير.

**على اللابتوب:** ‏`vpswatch` (أو `vpswatch open`) بيدوّر على نسخة أحدث في الخلفية مرة في اليوم بالكتير. لو لقى، بينزّلها ويتأكد من التوقيع، والنسخة الجديدة بتشتغل من المرة الجاية. ده بيحصل لو كنت مثبّت بـ `get.ps1` أو `get.sh` من غير sudo. ‏`vpswatch update` بيقولك فيه جديد ولا لأ، و `vpswatch update --apply` بيحدّث حالاً. ولو عايز تقفله، حط `"auto_update": false` في `servers.json`. النسخة بتاعة السيرفر واللابتوب ظاهرة في الـ header بتاع الـ Dashboard، ومنه تقدر تحدّث اللابتوب بضغطة. ولو نسختك على اللابتوب أقدم من rc.7، ثبّت مرة واحدة بإيدك بـ `get.ps1` أو `get.sh`، لأن التحديث الذاتي بدأ من rc.7.

## التحقق من الـ releases

كل release فيها `checksums.txt` موقّع مرتين: بمفتاح الـ release (`checksums.txt.sig`، توقيع SSH) وبـ cosign keyless (`checksums.txt.sigstore.json`). الـ `install.sh` و `get.sh` و `get.ps1` و `vpswatch setup` بيتأكدوا من التوقيع قبل أي تثبيت، ولو التحقق فشل أو مفيش أداة تحقق (‏`cosign` أو `ssh-keygen` من OpenSSH 8.1 أو أحدث) بيرفضوا يكمّلوا. لو عايز تكمّل بالـ sha256 بس وعلى مسؤوليتك: `--allow-unsigned` في `install.sh`، أو `VPSWATCH_ALLOW_UNSIGNED=1` في `get.sh` و `get.ps1`. للتأكد يدوياً:

```bash
cosign verify-blob --bundle checksums.txt.sigstore.json --certificate-identity-regexp 'https://github.com/Khaymah/vpswatch/.github/workflows/release.yml@refs/tags/v.*' --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
```

```bash
sha256sum --check --ignore-missing checksums.txt
```

## التطوير

محتاج Go 1.24 أو أحدث، و bun للـ UI، و golangci-lint v2. الـ release builds بـ `CGO_ENABLED=0`.

| الأمر | بيعمل إيه |
|---|---|
| `make build` | بيبني الـ binaries للجهاز الحالي في `bin/` |
| `make build-linux` | بيبني `vpswatch-agent` و `vpswatch` لـ amd64 و arm64 في `bin/linux-<arch>/` |
| `make ui` | بيبني الـ React SPA في `internal/web/dist` (Go بيعمله embed). شغّله قبل `make build` |
| `make ui-dev` | Vite dev server للـ UI |
| `make ui-test` | typecheck واختبارات الـ UI |
| `make test` | اختبارات Go بـ `-race` |
| `make lint` | ‏golangci-lint |
| `make dist` | بيبني الـ UI وبعدين الـ tarballs والـ zips والـ `checksums.txt` في `dist/` |

قبل أي PR: `make lint test ui-test`. القواعد في [CONTRIBUTING.md](CONTRIBUTING.md) و [docs/CONVENTIONS.md](docs/CONVENTIONS.md)، والمعمارية في [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). للإبلاغ عن ثغرة: [SECURITY.md](SECURITY.md).

الحالة: Phases 1 و 2 و 3 متنفذين ومتختبرين محلياً، ولسه محتاجين تجربة على VPS حقيقي (الخطوات في `Plan/vps-verification.md`).

## الرخصة

Apache-2.0. راجع [LICENSE](LICENSE).
