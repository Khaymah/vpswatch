import type { HostPoint } from "./types";
import { locale } from "../i18n";
import { busyPct } from "./format";

export interface Bucket {
  t: number;
  busy: number;
  iowait: number;
  steal: number;
  max: number;
}

export interface XY {
  t: number;
  v: number;
}

export function bucketXY(data: XY[], from: number, to: number, count: number): XY[] {
  const span = to - from;
  if (span <= 0 || count < 1) return [];
  const sums = Array.from({ length: count }, () => ({ v: 0, n: 0 }));
  for (const d of data) {
    if (d.t < from || d.t > to) continue;
    const s = sums[Math.min(count - 1, Math.floor(((d.t - from) / span) * count))];
    if (!s) continue;
    s.v += d.v;
    s.n += 1;
  }
  const out: XY[] = [];
  sums.forEach((s, i) => {
    if (s.n > 0) out.push({ t: from + ((i + 0.5) / count) * span, v: s.v / s.n });
  });
  return out;
}

export function niceCeil(peak: number): number {
  if (!Number.isFinite(peak) || peak <= 0) return 1;
  const p = Math.pow(10, Math.floor(Math.log10(peak)));
  for (const m of [1, 2, 2.5, 5, 10]) if (peak <= m * p) return m * p;
  return 10 * p;
}

const STEPS_MIN = [5, 10, 15, 30, 60, 120, 360, 720, 1440, 2880];

export function timeTicks(from: number, to: number, plotW: number): { t: number; label: string }[] {
  const span = to - from;
  const want = Math.max(2, Math.floor(plotW / 80));
  const step = (STEPS_MIN.find((m) => span / (m * 60000) <= want) ?? 2880) * 60000;
  const daily = step >= 86400000;
  const multiDay = span > 86400000 * 1.2;
  const out: { t: number; label: string }[] = [];
  for (let t = Math.ceil(from / step) * step; t <= to; t += step) {
    const d = new Date(t);
    const hm = d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
    const label = daily ? d.toLocaleDateString(locale(), { month: "short", day: "numeric" }) : multiDay ? `${d.toLocaleDateString(locale(), { weekday: "short" })} ${hm}` : hm;
    out.push({ t, label });
  }
  return out;
}

export function bucketize(points: HostPoint[], from: number, to: number, count: number): Bucket[] {
  const span = to - from;
  if (span <= 0 || count < 1) return [];
  const sums = Array.from({ length: count }, () => ({ busy: 0, iowait: 0, steal: 0, max: 0, n: 0 }));
  for (const p of points) {
    const t = new Date(p.at).getTime();
    if (t < from || t > to) continue;
    const i = Math.min(count - 1, Math.floor(((t - from) / span) * count));
    const s = sums[i];
    if (!s) continue;
    s.busy += busyPct(p.cpu);
    s.iowait += p.cpu.iowait_pct;
    s.steal += p.cpu.steal_pct;
    s.max = Math.max(s.max, p.max_active_pct ?? busyPct(p.cpu) + p.cpu.iowait_pct + p.cpu.steal_pct);
    s.n += 1;
  }
  const out: Bucket[] = [];
  sums.forEach((s, i) => {
    if (s.n === 0) return;
    out.push({ t: from + ((i + 0.5) / count) * span, busy: s.busy / s.n, iowait: s.iowait / s.n, steal: s.steal / s.n, max: s.max });
  });
  return out;
}

export function niceMax(peak: number): number {
  if (!Number.isFinite(peak)) return 10;
  for (const m of [10, 25, 50, 100]) if (peak <= m) return m;
  return 100;
}
