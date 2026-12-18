import type { Key } from "../i18n";
import { iso, t } from "../i18n";
import { bytes, durationSec } from "./format";
import type { Built } from "./settingsBuild";
import type { SettingsData, Severity, Watch, WatchMetric } from "./types";

export const WATCH_METRICS: readonly WatchMetric[] = ["ram_bytes", "cpu_pct", "down", "requests_24h", "error_pct"];

export type WatchDraft = Omit<Watch, "id">;

export const WATCH_MAX = 50;
const MB = 1 << 20;
const MIN_NS = 60e9;
const LIMIT: Record<WatchMetric, number> = { ram_bytes: 2 ** 50, cpu_pct: 100, down: 0, requests_24h: 1e9, error_pct: 100 };
const SEVERITIES: Severity[] = ["info", "warning", "critical"];
const PLAIN = /^[^\u0000-\u001f\u007f]+$/;

const plain = (s: unknown, limit: number): s is string => typeof s === "string" && s !== "" && s.length <= limit && PLAIN.test(s);

export function watchError(w: Partial<WatchDraft>): Key | null {
  const target = typeof w.target === "string" ? w.target.replace(/^(app|project):/, "") : "";
  if (!plain(w.target, 300) || target === w.target || !plain(target, 256)) return "watch.err.target";
  if (!WATCH_METRICS.includes(w.metric as WatchMetric)) return "watch.err.metric";
  const metric = w.metric as WatchMetric;
  if (metric !== "down") {
    if (w.op !== "above" && w.op !== "below") return "watch.err.op";
    if (typeof w.value !== "number" || !Number.isFinite(w.value) || w.value < 0 || w.value > LIMIT[metric]) return "watch.err.value";
  }
  if (metric === "down" && (w.op !== "" || w.value !== 0)) return "watch.err.op";
  if (typeof w.for_ns !== "number" || !Number.isInteger(w.for_ns / MIN_NS) || w.for_ns < 0 || w.for_ns > 24 * 60 * MIN_NS) return "watch.err.for";
  if (!SEVERITIES.includes(w.severity as Severity)) return "watch.err.severity";
  return null;
}

export function parseProposal(text: string): WatchDraft | null {
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return null;
  }
  if (!raw || typeof raw !== "object") return null;
  const r = raw as Record<string, unknown>;
  const d: WatchDraft = {
    target: String(r.target ?? ""),
    metric: r.metric as WatchMetric,
    op: r.metric === "down" ? "" : (r.op as Watch["op"]),
    value: r.metric === "down" ? 0 : Number(r.value),
    for_ns: Number(r.for_ns ?? 0),
    severity: r.severity as Severity,
  };
  return watchError(d) ? null : d;
}

export function newWatchId(list: Watch[], now = Date.now()): string {
  const used = new Set(list.map((w) => w.id));
  let n = now;
  while (used.has(`w${n.toString(36)}`)) n++;
  return `w${n.toString(36)}`;
}

export function buildWatches(latest: SettingsData, list: Watch[]): Built {
  if (list.length > WATCH_MAX) return { ok: false, error: "watch.err.count" };
  const seen = new Set<string>();
  for (const w of list) {
    const err = watchError(w);
    if (err) return { ok: false, error: err };
    const rule = JSON.stringify([w.target, w.metric, w.op, w.value, w.for_ns, w.severity]);
    if (seen.has(rule)) return { ok: false, error: "watch.err.twice" };
    seen.add(rule);
  }
  return { ok: true, settings: { ...latest, watches: list } };
}

export const toUnit = (metric: WatchMetric, value: number): number => (metric === "ram_bytes" ? Math.round(value / MB) : value);
export const fromUnit = (metric: WatchMetric, value: number): number => (metric === "ram_bytes" ? value * MB : value);
export const forMinutes = (ns: number): number => Math.round(ns / MIN_NS);
export const minutesToNs = (min: number): number => Math.round(min) * MIN_NS;

export function watchValue(metric: WatchMetric, value: number): string {
  if (metric === "ram_bytes") return bytes(value);
  if (metric === "cpu_pct" || metric === "error_pct") return `${value}%`;
  return String(value);
}

export function targetName(target: string, appName: (id: string) => string | null): string {
  if (target.startsWith("app:")) return appName(target.slice(4)) ?? target.slice(4);
  return target.replace(/^project:/, "");
}

export function describeWatch(w: WatchDraft, appName: (id: string) => string | null): string {
  const name = iso(targetName(w.target, appName));
  const min = forMinutes(w.for_ns);
  const when = min > 0 ? t("watch.for", { d: durationSec(min * 60) }) : "";
  if (w.metric === "down") return t("watch.desc.down", { name, when });
  return t("watch.desc", { name, metric: t(`watch.metric.${w.metric}` as Key), op: t(w.op === "below" ? "watch.below" : "watch.above"), value: iso(watchValue(w.metric, w.value)), when });
}
