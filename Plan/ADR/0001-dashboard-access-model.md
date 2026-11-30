# ADR-0001: الوصول للـ dashboard عن طريق SSH بس، بـ unix socket و launch token يتستخدم مرة واحدة

- **Status:** Accepted
- **Date:** 2026-11-30
- **Deciders:** Sabry Dawood
- **Project:** vpswatch
- **Tags:** security, auth, network

## Context

- الـ dashboard بقى web UI (مش TUI). الوصول **من اللابتوب بس**، ومفيش احتياج لموبايل ولا لـ remote access عام.
- الأداة **شايفة كل حاجة على السيرفر**: processes وcmdlines (ممكن يكون فيها passwords) وpaths وتغييرات `.env`.
- الاقتراح الأصلي من الـ owner: مفتاح بيتولد على السيرفر ويتستخدم مرة واحدة.
- القيود: solo وما عندوش وقت، والأداة report-only.

## Decision

1. **مفيش TCP port خالص على السيرفر**، ولا حتى على `127.0.0.1`. الـ web server بيسمع على unix socket ‏`/run/vpswatch/web.sock` بصلاحية `0660` لـ group ‏`vpswatch`.
2. **الدخول بيحصل بأمر `vpswatch open` بس، من اللابتوب:**
   1. بيفتح SSH tunnel من port عشوائي على `127.0.0.1` في اللابتوب للـ socket اللي على السيرفر.
   2. بيطلب من السيرفر عبر نفس الـ SSH **launch token**: ‏128-bit، صالح 60 ثانية، ويتستخدم مرة واحدة.
   3. بيفتح المتصفح على `http://127.0.0.1:<port>/?t=<token>`، والسيرفر بيبدّل الـ token بـ session cookie (HttpOnly و SameSite=Strict)، والـ token بيتحرق.
   4. لما الـ tunnel يتقفل، الـ session بتموت.
3. **Host header allowlist** (`127.0.0.1:<port>` بس) علشان يحمي من DNS rebinding.
4. **Redaction** للـ secrets في الـ cmdlines، والأداة عمرها ما تقرا محتوى `.env`.
5. الـ web process بيشتغل كـ user منفصل من غير صلاحيات، والـ API read-only.

## Consequences

- ✅ سطح الهجوم من الإنترنت **صفر**: مفيش port، ومفيش login page، والثقة كلها في مفتاح SSH اللي معاك أصلاً.
- ✅ مفيش passkeys ولا certificates ولا VPN. الشغل حوالي نص يوم.
- ✅ الـ launch token بيحمي من أي موقع أو process تاني على اللابتوب بيحاول يوصل للـ port المحلي.
- ⚠️ لازم نتأكد إن OpenSSH client على Windows بيدعم forwarding لـ remote unix socket. لو لأ، الـ fallback هو TCP على `127.0.0.1` في السيرفر.
- ⚠️ مفيش وصول من غير SSH، وده مقصود.

## Alternatives

| البديل | ليه اترفض |
|---|---|
| Public + one-time key في كل login | قابل للـ phishing في الوقت الحقيقي، والـ endpoint مكشوف، ومفيش سبب يخلينا نكشفه |
| WireGuard + passkeys | قوي، لكنه معمول للموبايل والـ remote access، ومفيش احتياج ليهم |
| SSH tunnel على TCP من غير token | أي process أو موقع على اللابتوب يقدر يقرا الـ port المحلي (DNS rebinding) |
