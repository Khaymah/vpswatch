# vpswatch

> **English summary:** a lightweight, report-only monitor and analyzer for a single Linux VPS with
> a web UI reached only over SSH: CPU spike forensics, per-service memory attribution, service
> inventory and verdicts, file audit, change watch and Telegram alerts. Build with
> `make build-linux`; requires cgroup v2 and kernel 4.20+.

أداة خفيفة لمراقبة وتحليل VPS واحد، وليها web UI بتتفتح من اللابتوب عبر SSH بس (مفيش port مفتوح على السيرفر).

- **Spike forensics:** لما الـ CPU ينط من 20% لـ 80%، الأداة بتسجّل أنهي خدمة السبب، وإيه الـ processes اللي بدأت، وهل كان شغل حقيقي ولا disk wait ولا hypervisor steal.
- **Memory attribution:** الرام لكل خدمة متقسمة بين اللي ماسكاه فعلاً (anon) والـ page cache القابل للتحرير و tmpfs/shm والـ kernel والـ swap.
- **Service inventory:** ‏systemd units و timers و cron و pm2 و ports و nginx vhosts، وأنهي منهم مستخدم فعلاً (Active / Idle / Orphan / Dead)، و findings زي memory leak و crash loop.
- **File audit:** كل directory تبع أنهي خدمة، وإيه اللي بيكبر، وإيه اللي محدش بيلمسه، والـ waste (logs من غير rotation، backups، node_modules، ملفات ممسوحة لسه مفتوحة، duplicates).
- **Events + alerts:** تغييرات `/etc` و `/var/www` و cron، والـ incidents والـ findings والـ units اللي وقعت، و Telegram alerts بـ rate limit.

الأداة report وتوصيات فقط، عمرها ما بتغيّر حاجة على السيرفر.

## الحالة

‏Phases 1 و 2 و 3 متنفذين ومتختبرين محلياً؛ لسه محتاجين تجربة على VPS حقيقي. التفاصيل في [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## الـ Build

محتاج Go 1.24 أو أحدث.

```bash
make build-linux
```

الـ binaries بتطلع في `bin/linux-amd64/` و `bin/linux-arm64/`: ‏`vpswatch-agent` (الـ daemon) و `vpswatch` (‏`web` على السيرفر و `open` على اللابتوب).

## متطلبات السيرفر

- ‏Linux عليه cgroup v2 (الـ default في systemd من حوالي 2021). اتأكد بالأمر ده، والمفروض يطلع `cgroup2fs`:

```bash
stat -fc %T /sys/fs/cgroup
```

- ‏Kernel 4.20 أو أحدث علشان PSI (`/proc/pressure`).

## التثبيت على السيرفر

```bash
make ui build-linux
```

```bash
ssh user@vps mkdir -p /tmp/vpswatch
```

```bash
scp -r bin deploy user@vps:/tmp/vpswatch/
```

```bash
ssh user@vps sudo sh /tmp/vpswatch/deploy/install.sh
```

الـ config في `/etc/vpswatch/config.yaml` (مثال في `deploy/config.example.yaml`). علشان Telegram alerts: حط الـ bot credential في `/etc/vpswatch/telegram.secret` (‏`0640 root:vpswatch`)، وفعّل `alerts.telegram` مع `chat_id`.

## الفتح من اللابتوب

```bash
vpswatch open user@vps
```

بيفتح SSH tunnel على port عشوائي ويفتح المتصفح. لو الـ SSH client مش بيدعم unix socket forwarding، استخدم `--stdio`.

## التطوير

```bash
make lint test
```

قواعد الكود في [docs/CONVENTIONS.md](docs/CONVENTIONS.md).
