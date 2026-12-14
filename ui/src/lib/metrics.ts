import type { DiskUsage, Host, HostPoint } from "./types";
import { activePct, pct, rate, signedBytes } from "./format";
import type { XY } from "./series";

export const t = (p: { at: string }): number => new Date(p.at).getTime();

export function diskPct(d: DiskUsage): number {
  const denom = d.used_bytes + d.avail_bytes;
  return denom > 0 ? (d.used_bytes / denom) * 100 : 0;
}

export function inodePct(d: DiskUsage): number {
  return d.inodes_total > 0 ? (d.inodes_used / d.inodes_total) * 100 : 0;
}

export function fullestDisk(h: Host): DiskUsage | null {
  const disks = h.disks ?? [];
  let best: DiskUsage | null = null;
  for (const d of disks) if (!best || diskPct(d) > diskPct(best)) best = d;
  return best;
}

export function memUsedPct(h: Host): number {
  const total = h.mem.total_bytes;
  return total > 0 ? ((total - h.mem.available_bytes) / total) * 100 : 0;
}

export const netTotal = (h: Host): number => (h.net?.rx_bytes_per_sec ?? 0) + (h.net?.tx_bytes_per_sec ?? 0);
export const diskIoTotal = (h: Host): number => (h.disk_io?.read_bytes_per_sec ?? 0) + (h.disk_io?.write_bytes_per_sec ?? 0);

export const pointActive = (p: HostPoint): number => activePct(p.cpu);
export const pointMemPct = (p: HostPoint, total: number): number => (total > 0 ? (p.mem_used_bytes / total) * 100 : 0);
export const pointNet = (p: HostPoint): number => (p.net_rx_bytes_per_sec ?? 0) + (p.net_tx_bytes_per_sec ?? 0);
export const pointDiskIo = (p: HostPoint): number => (p.disk_read_bytes_per_sec ?? 0) + (p.disk_write_bytes_per_sec ?? 0);

export function xy(points: HostPoint[], f: (p: HostPoint) => number): XY[] {
  return points.map((p) => ({ t: t(p), v: f(p) }));
}

export function xyDefined(points: HostPoint[], f: (p: HostPoint) => number | undefined): XY[] {
  const out: XY[] = [];
  for (const p of points) {
    const v = f(p);
    if (v !== undefined && Number.isFinite(v)) out.push({ t: t(p), v });
  }
  return out;
}

export interface Change {
  text: string;
  dir: "up" | "down" | "flat";
  ago: string;
}

const BASE_WINDOW_MS = 30_000;
const ONE_HOUR_MS = 3_600_000;

export function change(points: XY[], now: number, kind: "pct" | "rate"): Change | null {
  if (points.length < 3) return null;
  const last = points[points.length - 1]!.t;
  const target = last - ONE_HOUR_MS;
  let anchor = points[0]!;
  for (const p of points) if (Math.abs(p.t - target) < Math.abs(anchor.t - target)) anchor = p;
  const ageMs = last - anchor.t;
  if (ageMs < 60_000) return null;
  const near = points.filter((p) => Math.abs(p.t - anchor.t) <= BASE_WINDOW_MS);
  const base = near.reduce((sum, p) => sum + p.v, 0) / near.length;
  const d = now - base;
  const flat = kind === "pct" ? Math.abs(d) < 0.05 : Math.abs(d) < 1;
  const text = kind === "pct" ? `${d >= 0 ? "+" : "−"}${Math.abs(d).toFixed(1)} pts` : `${signedBytes(d)}/s`;
  const mins = Math.round(ageMs / 60_000);
  return { text: flat ? "no change" : text, dir: flat ? "flat" : d > 0 ? "up" : "down", ago: ageMs >= 55 * 60_000 ? "1h ago" : `${mins}m ago` };
}

export function signalValue(unit: string, v: number): string {
  if (unit === "%") return pct(v);
  if (unit === "B/s") return rate(v);
  return v.toFixed(2);
}
