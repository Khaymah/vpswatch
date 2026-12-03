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
export const pointDiskUsed = (p: HostPoint): number => p.disk_used_pct ?? 0;
export const pointNet = (p: HostPoint): number => (p.net_rx_bytes_per_sec ?? 0) + (p.net_tx_bytes_per_sec ?? 0);
export const pointDiskIo = (p: HostPoint): number => (p.disk_read_bytes_per_sec ?? 0) + (p.disk_write_bytes_per_sec ?? 0);

export function xy(points: HostPoint[], f: (p: HostPoint) => number): XY[] {
  return points.map((p) => ({ t: t(p), v: f(p) }));
}

export interface Change {
  text: string;
  dir: "up" | "down" | "flat";
  ago: string;
}

export function change(points: XY[], now: number, kind: "pct" | "rate"): Change | null {
  if (points.length < 3) return null;
  const head = points.slice(0, Math.min(10, points.length));
  const base = head.reduce((s, p) => s + p.v, 0) / head.length;
  const mins = Math.round((points[points.length - 1]!.t - points[0]!.t) / 60000);
  if (mins < 1) return null;
  const d = now - base;
  const flat = kind === "pct" ? Math.abs(d) < 0.05 : Math.abs(d) < 1;
  const text = kind === "pct" ? `${d >= 0 ? "+" : "−"}${Math.abs(d).toFixed(1)} pts` : signedBytes(d) + "/s";
  return { text: flat ? "no change" : text, dir: flat ? "flat" : d > 0 ? "up" : "down", ago: mins >= 55 ? "1h ago" : `${mins}m ago` };
}

export function signalValue(unit: string, v: number): string {
  if (unit === "%") return pct(v);
  if (unit === "B/s") return rate(v);
  return v.toFixed(2);
}
