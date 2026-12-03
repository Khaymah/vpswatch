import type { CPUBreakdown, Incident } from "./types";

const UNITS = ["B", "KiB", "MiB", "GiB", "TiB"];

export function bytes(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return "0 B";
  let i = 0;
  let v = n;
  while (v >= 1024 && i < UNITS.length - 1) {
    v /= 1024;
    i += 1;
  }
  const digitsFor = (x: number) => (i === 0 || x >= 100 ? 0 : x >= 10 ? 1 : 2);
  if (i < UNITS.length - 1 && Number(v.toFixed(digitsFor(v))) >= 1024) {
    v /= 1024;
    i += 1;
  }
  return `${v.toFixed(digitsFor(v))} ${UNITS[i]}`;
}

export function pct(n: number): string {
  return `${(Number.isFinite(n) ? n : 0).toFixed(1)}%`;
}

export function num(n: number, digits = 2): string {
  return (Number.isFinite(n) ? n : 0).toFixed(digits);
}

export function isZeroTime(iso: string | undefined): boolean {
  return !iso || iso.startsWith("0001-");
}

export function isOpen(i: Incident): boolean {
  return isZeroTime(i.ended_at);
}

export function relative(iso: string, now = Date.now()): string {
  if (isZeroTime(iso)) return "never";
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return "unknown";
  const s = Math.max(0, Math.round((now - t) / 1000));
  if (s < 5) return "just now";
  if (s < 60) return `${s}s ago`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ago`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}h ${m % 60}m ago`;
  return `${Math.floor(h / 24)}d ${h % 24}h ago`;
}

export function durationSec(totalSec: number): string {
  const s = Math.max(0, Math.round(totalSec));
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ${s % 60}s`;
  const h = Math.floor(m / 60);
  return `${h}h ${m % 60}m`;
}

export function incidentDuration(i: Incident): string {
  if (isOpen(i)) return "ongoing";
  return durationSec((new Date(i.ended_at).getTime() - new Date(i.started_at).getTime()) / 1000);
}

export function clock(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "–";
  return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" });
}

export function dateTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "–";
  return `${d.toLocaleDateString([], { month: "short", day: "numeric" })} ${d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hourCycle: "h23" })}`;
}

export function activePct(c: CPUBreakdown): number {
  return busyPct(c) + c.iowait_pct + c.steal_pct;
}

export function busyPct(c: CPUBreakdown): number {
  return c.user_pct + c.nice_pct + c.system_pct + c.irq_pct + c.softirq_pct;
}

export function cmdline(p: { cmdline?: string[] | null; comm: string }): string {
  return p.cmdline && p.cmdline.length > 0 ? p.cmdline.join(" ") : `[${p.comm}]`;
}

export function clamp(n: number, lo: number, hi: number): number {
  if (!Number.isFinite(n)) return lo;
  return Math.min(hi, Math.max(lo, n));
}

export function until(iso: string | undefined, now = Date.now()): string {
  if (isZeroTime(iso)) return "none";
  const t = new Date(iso as string).getTime();
  if (Number.isNaN(t)) return "unknown";
  const s = Math.round((t - now) / 1000);
  if (s <= 0) return "due";
  if (s < 60) return `in ${s}s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `in ${m}m`;
  const h = Math.floor(m / 60);
  if (h < 24) return `in ${h}h ${m % 60}m`;
  return `in ${Math.floor(h / 24)}d ${h % 24}h`;
}

export function uptime(iso: string): string {
  if (isZeroTime(iso)) return "unknown";
  const s = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000));
  const d = Math.floor(s / 86400);
  if (d >= 1) return `${d}d ${Math.floor((s % 86400) / 3600)}h`;
  return durationSec(s);
}

export function rate(n: number): string {
  return `${bytes(n)}/s`;
}

export function durNs(ns: number): string {
  if (!Number.isFinite(ns) || ns <= 0) return "0";
  if (ns < 1e6) return `${Math.round(ns / 1e3)}µs`;
  if (ns < 1e9) return `${Math.round(ns / 1e6)}ms`;
  const s = ns / 1e9;
  if (s < 60) return `${+s.toFixed(1)}s`;
  const m = s / 60;
  if (m < 60) return `${+m.toFixed(1)}m`;
  const h = m / 60;
  if (h < 48) return `${+h.toFixed(1)}h`;
  return `${+(h / 24).toFixed(1)}d`;
}

export function signedBytes(n: number): string {
  if (n === 0) return "0 B";
  return `${n > 0 ? "+" : "−"}${bytes(Math.abs(n))}`;
}
