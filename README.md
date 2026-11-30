# vpswatch

> **English summary:** a lightweight, report-only monitor and analyzer for a single Linux VPS with
> a terminal UI: CPU spike forensics, per-service memory attribution, service inventory and file
> audit. Build with `make build-linux`; requires cgroup v2 and kernel 4.20+.

أداة خفيفة لمراقبة وتحليل VPS واحد، وليها terminal UI.

- **Spike forensics:** لما الـ CPU ينط من 20% لـ 80%، الأداة بتسجّل أنهي خدمة السبب، وإيه الـ processes اللي بدأت، وهل كان شغل حقيقي ولا disk wait ولا hypervisor steal.
- **Memory attribution:** الرام لكل خدمة متقسمة بين اللي ماسكاه فعلاً (anon) والـ page cache القابل للتحرير و tmpfs/shm والـ kernel والـ swap.
- **Service inventory** *(phase 2)*: ‏systemd units و timers و cron و ports و nginx vhosts، وأنهي منهم مستخدم فعلاً.
- **File audit** *(phase 3)*: كل directory تبع أنهي خدمة، وإيه اللي بيكبر، وإيه اللي محدش بيلمسه.

الأداة report وتوصيات فقط، عمرها ما بتغيّر حاجة على السيرفر.

## الحالة

‏Phase 1 شغالين فيها. التفاصيل في [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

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

## التطوير

```bash
make lint test
```

قواعد الكود في [docs/CONVENTIONS.md](docs/CONVENTIONS.md).
