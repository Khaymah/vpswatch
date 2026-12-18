import { countForm, getLang, iso, locale, t, type Key } from "../i18n";
import type { CPUBreakdown, Incident } from "./types";

const UNITS = ["B", "KiB", "MiB", "GiB", "TiB"];

export function bytes(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return iso("0 B");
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
  return iso(`${v.toFixed(digitsFor(v))} ${UNITS[i]}`);
}

export function pct(n: number): string {
  return iso(`${(Number.isFinite(n) ? n : 0).toFixed(1)}%`);
}

export function ofOneCore(pctOfServer: number, cores: number): number | null {
  if (!Number.isFinite(pctOfServer) || !Number.isInteger(cores) || cores < 2) return null;
  return pctOfServer * cores;
}

export function num(n: number, digits = 2): string {
  return iso((Number.isFinite(n) ? n : 0).toFixed(digits));
}

const counters = new Map<string, Intl.NumberFormat>();

export function count(n: number): string {
  const key = locale();
  let f = counters.get(key);
  if (!f) {
    f = new Intl.NumberFormat(key, { maximumFractionDigits: 0 });
    counters.set(key, f);
  }
  return iso(f.format(Number.isFinite(n) ? n : 0));
}

export function isZeroTime(iso: string | undefined): boolean {
  return !iso || iso.startsWith("0001-");
}

export function isOpen(i: Incident): boolean {
  return isZeroTime(i.ended_at);
}

type Unit = "second" | "minute" | "hour" | "day";

function span(dir: "past" | "future", unit: Unit, n: number): string {
  return t(`rel.${dir}.${unit}.${countForm(n)}` as Key, { n });
}

function spanOf(dir: "past" | "future", s: number): string {
  if (s < 60) return span(dir, "second", s);
  const m = Math.floor(s / 60);
  if (m < 60) return span(dir, "minute", m);
  const h = Math.floor(m / 60);
  if (h < 24) return span(dir, "hour", h);
  return span(dir, "day", Math.floor(h / 24));
}

export function relative(isoTime: string, now = Date.now()): string {
  if (isZeroTime(isoTime)) return t("rel.never");
  const ts = new Date(isoTime).getTime();
  if (Number.isNaN(ts)) return t("rel.unknown");
  const s = Math.max(0, Math.round((now - ts) / 1000));
  if (s < 5) return t("rel.now");
  return spanOf("past", s);
}

function longDuration(s: number): string {
  const parts: [number, string][] = [
    [Math.floor(s / 3600), "hour"],
    [Math.floor((s % 3600) / 60), "minute"],
    [s % 60, "second"],
  ];
  const first = parts.findIndex(([n]) => n > 0);
  const shown = first < 0 ? parts.slice(2) : parts.slice(first, first + 2).filter(([n]) => n > 0);
  const words = shown.map(([n, unit]) => new Intl.NumberFormat(locale(), { style: "unit", unit, unitDisplay: "long" }).format(n));
  return new Intl.ListFormat(locale(), { style: "long", type: "unit" }).format(words);
}

export function durationSec(totalSec: number): string {
  const s = Math.max(0, Math.round(totalSec));
  if (getLang() === "ar") return longDuration(s);
  if (s < 60) return iso(`${s}s`);
  const m = Math.floor(s / 60);
  if (m < 60) return iso(`${m}m ${s % 60}s`);
  const h = Math.floor(m / 60);
  return iso(`${h}h ${m % 60}m`);
}

export function incidentDuration(i: Incident): string {
  if (isOpen(i)) return t("common.ongoing");
  return durationSec((new Date(i.ended_at).getTime() - new Date(i.started_at).getTime()) / 1000);
}

export function clock(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "–";
  return d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" });
}

export function dateTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "–";
  return `${d.toLocaleDateString(locale(), { month: "short", day: "numeric" })} ${d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit", hourCycle: "h23" })}`;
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

export function futureSpan(seconds: number): string {
  return spanOf("future", Math.max(1, Math.round(seconds)));
}

export function until(iso: string | undefined, now = Date.now()): string {
  if (isZeroTime(iso)) return t("rel.none");
  const ts = new Date(iso as string).getTime();
  if (Number.isNaN(ts)) return t("rel.unknown");
  const s = Math.round((ts - now) / 1000);
  if (s <= 0) return t("rel.due");
  return spanOf("future", s);
}

export function uptime(isoTime: string): string {
  if (isZeroTime(isoTime)) return t("rel.unknown");
  const s = Math.max(0, Math.round((Date.now() - new Date(isoTime).getTime()) / 1000));
  const d = Math.floor(s / 86400);
  if (d < 1) return durationSec(s);
  const h = Math.floor((s % 86400) / 3600);
  const days = t(`rel.uptime.day.${countForm(d)}` as Key, { n: d });
  if (h === 0 && getLang() === "ar") return days;
  return `${days}${t("rel.uptime.and")}${t(`rel.uptime.hour.${countForm(h)}` as Key, { n: h })}`;
}

export function since(isoTime: string, exact: boolean, now = Date.now()): string {
  if (isZeroTime(isoTime)) return t("rel.unknown");
  const ts = new Date(isoTime).getTime();
  if (Number.isNaN(ts)) return t("rel.unknown");
  const s = Math.max(0, Math.round((now - ts) / 1000));
  const base = s < 5 ? t("rel.now") : spanOf("past", s);
  return exact ? base : t("rel.atleast", { span: base });
}

export function rate(n: number): string {
  return iso(`${bytes(n).replace(/[\u2068\u2069]/g, "")}/s`);
}

export function durNs(ns: number): string {
  if (!Number.isFinite(ns) || ns <= 0) return "0";
  if (ns < 1e6) return iso(`${Math.round(ns / 1e3)}µs`);
  if (ns < 1e9) return iso(`${Math.round(ns / 1e6)}ms`);
  const s = ns / 1e9;
  if (s < 60) return iso(`${+s.toFixed(1)}s`);
  const m = s / 60;
  if (m < 60) return iso(`${+m.toFixed(1)}m`);
  const h = m / 60;
  if (h < 48) return iso(`${+h.toFixed(1)}h`);
  return iso(`${+(h / 24).toFixed(1)}d`);
}

export function signedBytes(n: number): string {
  if (n === 0) return bytes(0);
  const plain = bytes(Math.abs(n)).replace(/[\u2068\u2069]/g, "");
  return iso(`${n > 0 ? "+" : "−"}${plain}`);
}

export function weekdayName(n: number): string {
  return new Intl.DateTimeFormat(locale(), { weekday: "long", timeZone: "UTC" }).format(new Date(Date.UTC(2024, 0, 7 + n)));
}

export function hourLabel(h: number): string {
  return `${String(h).padStart(2, "0")}:00`;
}

export function dateOnly(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "–";
  return d.toLocaleDateString(locale(), { year: "numeric", month: "long", day: "numeric" });
}
