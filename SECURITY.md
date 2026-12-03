# Security policy

## Reporting a vulnerability

Report it privately. Do not open a public issue.

1. Open the **Security** tab of https://github.com/Khaymah/vpswatch.
2. Choose **Report a vulnerability** (GitHub private vulnerability reporting).

There is no email address for reports. Include the version (`vpswatch version`), the access mode, and steps to reproduce. Remove real secrets, tokens and hostnames from anything you attach.

## Supported versions

Only the latest minor release gets security fixes. Upgrade first, then report if the problem remains.

## What to know when assessing a report

- The agent runs as a service user with `CAP_SYS_PTRACE` and `CAP_DAC_READ_SEARCH`. It sees every process on the host.
- Command lines are redacted (`-p…`, `--password=`, `--token=`, `*_KEY=`) before they leave the agent. File contents, including `.env`, are never read; only metadata.
- The API is read-only. vpswatch never changes the host.
- The web process is unprivileged and talks to the agent only through a unix socket.
- Default `ssh` mode opens no TCP port. Access depends on your SSH keys.
- Remote modes (`proxy`, `private`, `direct`) rely on one-time login tokens (128-bit, 10 minutes by default, stored only as a hash in memory) and a session cookie. The token exchange endpoint is rate limited. A Host allowlist (from `web.public_url`) protects against DNS rebinding.
- Releases are verified with a signed `checksums.txt` (SSH signature with the release key, and cosign). The installers refuse an unverified release unless told otherwise. Instructions are in the README.

Reports about a misconfigured reverse proxy, an exposed `web.allow_plain_http` listener, or a stolen SSH key are usually out of scope. Reports about bypassing redaction, the token or session logic, or the read-only guarantee are in scope.

## بالعربي

لو لقيت ثغرة، **ما تفتحش issue عام.** افتح تبويب **Security** في الـ repo واختار **Report a vulnerability**. مفيش email للإبلاغ. اكتب الـ version والـ access mode وخطوات إعادة المشكلة، وشيل أي secrets حقيقية من اللي بتبعته. الإصلاحات الأمنية بتنزل على آخر minor release بس.
