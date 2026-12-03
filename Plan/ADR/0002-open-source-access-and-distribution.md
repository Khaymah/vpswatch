# ADR-0002: ‏vpswatch مشروع open source بأكتر من طريقة للوصول والتثبيت، والدخول دايماً بـ token لمرة واحدة من الـ terminal

- **Status:** Accepted
- **Date:** 2026-12-03
- **Deciders:** Sabry Dawood
- **Project:** vpswatch
- **Tags:** security, auth, network, distribution
- **Extends:** ADR-0001. الـ SSH tunnel بيفضل الـ default ومفيش فيه أي تغيير.

## Context

- الـ owner قرر إن vpswatch هيبقى **open source**، وكل واحد بيوصل للسيرفر بطريقة مختلفة: SSH، أو reverse proxy، أو Tailscale/WireGuard، أو HTTPS مباشر.
- الأداة **شايفة كل حاجة على السيرفر**: processes وcmdlines متعمول لها redaction وpaths وتغييرات الملفات. فأي port مفتوح معناه إن داتا حساسة بقت ورا login.
- فكرة الـ owner للدخول: "مفتاح يتولد على السيرفر من التيرمينال بأمر تابع للمشروع، ويشتغل مرة واحدة". وده نفس الـ launch token بتاع ADR-0001.
- التثبيت المطلوب: سكربت واحد لكل الـ distros، و ‏`.deb`/`.rpm`، و Docker image، و binary يدوي.
- القيد: الـ owner solo، فكل طريقة هي code path محتاج صيانة.

## Decision

### 1. الوصول: listener واحد اختياري جنب الـ unix socket

| Mode | الـ config | الـ TLS |
|---|---|---|
| `ssh` (default) | مفيش TCP خالص، زي ADR-0001 | ‏SSH |
| `proxy` | ‏`web.listen: 127.0.0.1:8787` و `web.public_url: https://vps.example.com` | الـ reverse proxy (nginx أو Caddy أو Cloudflare Tunnel) |
| `private` | ‏`web.listen: 100.64.1.2:8787` (الـ IP بتاع الـ VPN interface) | ‏WireGuard/Tailscale |
| `direct` | ‏`web.listen: :443` و `web.tls.acme_domain` أو `cert_file`/`key_file` | ‏vpswatch نفسه (Let's Encrypt أو ملفات) |

**Guardrails (الـ web process يرفض يبدأ لو):**
- الـ listen على عنوان غير loopback من غير TLS، إلا لو `web.allow_plain_http: true` اتكتبت صراحة (لـ Tailscale)، وساعتها بيطلع warning.
- ‏`web.public_url` مش متحدد لأي mode غير `ssh`. الـ host بتاعه هو الـ Host الوحيد المسموح (حماية من DNS rebinding).
- ‏`X-Forwarded-*` بيتقري بس لو الـ peer في `web.trusted_proxies`.

### 2. الدخول: token لمرة واحدة من الـ terminal، في كل الـ modes

- ‏`vpswatch login` على السيرفر (لازم تكون في group ‏`vpswatch`) بيكلم `launch.sock` وبيطبع رابط: `https://vps.example.com/?t=<token>`.
- الـ token: ‏128-bit، صالح **10 دقايق** (`web.login_ttl`)، ويتستخدم **مرة واحدة**، وبيتخزّن في الرام كـ hash.
- بيتبدّل بـ session cookie: ‏`__Host-vpswatch` (Secure و HttpOnly و SameSite=Strict). الـ session: ‏idle 1h و absolute 12h، وكلاهما configurable.
- ‏`vpswatch sessions` بيعرض الـ sessions، و `vpswatch sessions revoke` بيلغيها.
- مفيش passwords متخزّنة، ومفيش login form ينفع يتعمل عليه brute force. الـ exchange endpoint عليه rate limit (10 لكل IP في الدقيقة) وكل محاولة فاشلة بتتسجّل.
- ‏`vpswatch open` (الـ SSH mode) شغّال زي ما هو.

### 3. التثبيت والتوزيع

- **Release CI** (GitHub Actions على `v*` tags): الـ UI بـ bun، و `scripts/dist.sh` (`make dist`) بيطلّع archives لـ linux amd64/arm64 (الـ agent والـ CLI) وللابتوب (darwin و windows و linux)، و `.deb`/`.rpm` بـ nfpm، و image على `ghcr.io`، و `checksums.txt` موقّع بـ cosign keyless. اخترنا `dist.sh` بدل GoReleaser علشان الـ build يبقى قابل للتشغيل محلياً من غير أداة إضافية.
- **‏`install.sh`:** بيعرف الـ distro والـ arch والـ init (systemd، أو OpenRC لـ Alpine)، وبينزّل الـ tarball، وبيتأكد من الـ checksum، وبيثبّت. وفيه flags للـ modes: `--mode proxy --public-url …`.
- **‏`vpswatch update`:** بيقارن الـ version بآخر release ويطبع أمر الترقية (إعادة تشغيل `install.sh`، وده بيحافظ على الـ config). الأداة مش بتبدّل نفسها ولا بتعمل restart لأي service من جوه الـ binary، علشان تفضل report-only.
- **Docker:** استثناء موثّق من قاعدة "ممنوع Docker"، علشان توزيع الـ open source بس. التشغيل بـ `pid: host` و `-v /:/host:ro,rslave` و `proc_root: /host` (`deploy/docker/compose.yaml`)، والـ inventory عن طريق `systemctl` مش متاح جوه الـ container. الـ deployment الافتراضي والموصى بيه هو الـ binary مع systemd.

### 4. الـ open source

- الـ README والـ docs **بالعربي أساسي** (`README.md`) ومعاهم نسخة **English** (`README.en.md`)، والـ Plan و ADR بالعربي.
- ‏`LICENSE` (Apache-2.0) و `SECURITY.md` (إزاي تبلّغ عن ثغرة) و `CONTRIBUTING.md`.

## Consequences

- ✅ أي حد يقدر يشغّل vpswatch بالطريقة اللي تناسب بنيته، والـ SSH بيفضل الـ default الآمن.
- ✅ طريقة دخول واحدة في كل الـ modes، ومن غير passwords. اللي ما عندوش shell على السيرفر ما يقدرش يطلّع token.
- ⚠️ الـ web process في modes ‏`proxy` و `private` و `direct` محتاج network. الـ installer بيكتب systemd drop-in بيشيل `PrivateNetwork=yes` للـ mode ده بس.
- ⚠️ ‏`direct` بيضيف `golang.org/x/crypto/acme/autocert` (pure Go، فالـ `CGO_ENABLED=0` لسه شغّال).
- ⚠️ Docker بيكسر قاعدة في CLAUDE.md، فلازم القاعدة تتعدّل: "ممنوع Docker للـ deployment بتاعنا، والـ image موجودة للمستخدمين بس".
- ⚠️ الأرقام جوه container ممكن تكون أقل دقة (الـ cgroup paths والـ mount namespace)، والـ docs لازم تقول كده.
- ⚠️ مسؤولية الأمان بتكبر: issues من ناس غريبة، وCVEs في الـ dependencies، ولازم الـ releases تبقى موقّعة.

## Accepted risks

- **‏`allow_plain_http` على VPN:** الـ token والـ cookie بيعدّوا من غير TLS جوه الـ VPN. العلاج المكمّل: الـ listen لازم يكون على عنوان private (‏`100.64/10` أو RFC1918 أو `fc00::/7`)، و `0.0.0.0` و `[::]` مرفوضين.
- **OpenRC أضعف من systemd:** مفيش sandbox زي `ProtectSystem` و `PrivateNetwork`. الـ capability بتاعة `cap_net_bind_service` بتتحط في mode ‏`direct` بس.
- **Docker:** الـ web container بيشتغل كـ root من غير capabilities (`cap_drop: ALL` و `read_only` و `no-new-privileges`). والـ agent بـ `network_mode: none` by default.
- **Link previews:** أي bot بيفتح رابط الـ login هيستهلك الـ token. الحل إنك تبعت الرابط لنفسك بس، ولو اتستهلك تطلّع واحد جديد.

## Alternatives

| البديل | ليه اترفض |
|---|---|
| Password + login form | ‏brute force وإعادة استخدام الـ passwords، وتخزين hashes، و reset flow. الـ token من الـ terminal أبسط وأأمن |
| Basic auth في الـ reverse proxy بس | بيعتمد على إعدادات المستخدم، وما ينفعش مع `direct` ولا `private` |
| OAuth/OIDC (GitHub login) | ‏dependency على مزوّد خارجي، وكتير على أداة لسيرفر واحد. ممكن ييجي بعدين |
| Docker كطريقة أساسية | الـ agent محتاج الـ host كله، فالـ container مش بيضيف عزل حقيقي، وبيقلل الدقة |
