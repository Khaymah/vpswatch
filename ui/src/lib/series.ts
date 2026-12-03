import type { HostPoint } from "./types";
import { busyPct } from "./format";

export interface Bucket {
  t: number;
  busy: number;
  iowait: number;
  steal: number;
}

export function bucketize(points: HostPoint[], from: number, to: number, count: number): Bucket[] {
  const span = to - from;
  if (span <= 0 || count < 1) return [];
  const sums = Array.from({ length: count }, () => ({ busy: 0, iowait: 0, steal: 0, n: 0 }));
  for (const p of points) {
    const t = new Date(p.at).getTime();
    if (t < from || t > to) continue;
    const i = Math.min(count - 1, Math.floor(((t - from) / span) * count));
    const s = sums[i];
    if (!s) continue;
    s.busy += busyPct(p.cpu);
    s.iowait += p.cpu.iowait_pct;
    s.steal += p.cpu.steal_pct;
    s.n += 1;
  }
  const out: Bucket[] = [];
  sums.forEach((s, i) => {
    if (s.n === 0) return;
    out.push({ t: from + ((i + 0.5) / count) * span, busy: s.busy / s.n, iowait: s.iowait / s.n, steal: s.steal / s.n });
  });
  return out;
}

export function niceMax(peak: number): number {
  for (const m of [10, 25, 50, 100]) if (peak <= m) return m;
  return Math.ceil(peak / 50) * 50;
}
