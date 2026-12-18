import type { Key } from "../i18n";
import { isZeroTime } from "./format";
import type { BackupTarget, ExposedPort, Posture, SiteCheck } from "./types";

export type CardState = "ok" | "attention" | "pending" | "unknown";

export const CERT_WARN_DAYS = 14;
export const BACKUP_MAX_AGE_MS = 8 * 24 * 3600 * 1000;
export const EXPECTED_KINDS = ["web", "ssh", "mail", "dns", "panel"];
export const RISKY_KINDS = ["database", "cache", "admin"];

const SITE_ERRORS = ["dns", "not_public", "timeout", "refused", "tls", "connect", "http_5xx"];

export interface SiteView {
  ok: boolean;
  key: Key;
  params: Record<string, string | number>;
}

export function siteView(s: SiteCheck): SiteView {
  if (s.ok) return { ok: true, key: "sec.site.ok", params: { status: s.status } };
  const code = s.error ?? "";
  if (code === "http_5xx") return { ok: false, key: "sec.site.err.http_5xx", params: { status: s.status } };
  if (SITE_ERRORS.includes(code)) return { ok: false, key: `sec.site.err.${code}` as Key, params: {} };
  return { ok: false, key: "sec.site.err.other", params: {} };
}

export function certProblem(s: SiteCheck): string | null {
  const tls = s.tls;
  if (!tls) return null;
  if (tls.problem) return tls.problem;
  if (!isZeroTime(tls.not_after) && tls.days_left <= 0) return "expired";
  return null;
}

export function certNeedsAttention(s: SiteCheck): boolean {
  const tls = s.tls;
  if (!tls) return false;
  return certProblem(s) !== null || (!isZeroTime(tls.not_after) && tls.days_left <= CERT_WARN_DAYS);
}

export function sitesCard(p: Posture): CardState {
  const sites = p.sites ?? [];
  if (!p.sites_on) return "unknown";
  if (isZeroTime(p.sites_at)) return "pending";
  if (sites.length === 0) return "unknown";
  return sites.some((s) => !s.ok) ? "attention" : "ok";
}

export function certsCard(p: Posture): CardState {
  const withTls = (p.sites ?? []).filter((s) => s.tls);
  if (!p.sites_on) return "unknown";
  if (isZeroTime(p.sites_at)) return "pending";
  if (withTls.length === 0) return "unknown";
  return withTls.some(certNeedsAttention) ? "attention" : "ok";
}

export function exposureSplit(list: ExposedPort[]): { expected: ExposedPort[]; risky: ExposedPort[]; other: ExposedPort[] } {
  return {
    expected: list.filter((e) => EXPECTED_KINDS.includes(e.kind)),
    risky: list.filter((e) => RISKY_KINDS.includes(e.kind)),
    other: list.filter((e) => !EXPECTED_KINDS.includes(e.kind) && !RISKY_KINDS.includes(e.kind)),
  };
}

export function exposureCard(p: Posture): CardState {
  if (isZeroTime(p.at)) return "pending";
  return exposureSplit(p.exposed ?? []).risky.length > 0 ? "attention" : "ok";
}

export function accessCard(p: Posture): CardState {
  if (isZeroTime(p.at)) return "pending";
  const s = p.ssh;
  if (!s.config_known && !s.log_known) return "unknown";
  if ((s.config_known && (s.password_login || s.root_login === "yes")) || (s.new_logins ?? []).length > 0) return "attention";
  return "ok";
}

export function updatesCard(p: Posture): CardState {
  if (isZeroTime(p.at)) return "pending";
  const u = p.updates;
  if (!u.known && !u.eol_known && !u.reboot_required && !u.kernel_newer) return "unknown";
  const eolSoon = u.eol_known && new Date(u.eol).getTime() - Date.now() < 90 * 24 * 3600 * 1000;
  return (u.known && u.security > 0) || u.reboot_required || u.kernel_newer || eolSoon ? "attention" : "ok";
}

export function backupMissing(t: BackupTarget): boolean {
  return t.count === 0 || isZeroTime(t.last_at);
}

export function backupStale(t: BackupTarget, now = Date.now()): boolean {
  return !backupMissing(t) && now - new Date(t.last_at).getTime() > BACKUP_MAX_AGE_MS;
}

export function backupsCard(p: Posture, now = Date.now()): CardState {
  if (isZeroTime(p.at)) return "pending";
  const b = p.backups;
  const targets = b.targets ?? [];
  if (targets.length === 0 && b.files === 0 && (b.tools ?? []).length === 0) return "unknown";
  return targets.some((t) => backupMissing(t) || backupStale(t, now)) ? "attention" : "ok";
}

export function hygieneCard(p: Posture): CardState {
  if (isZeroTime(p.at)) return "pending";
  return (p.hygiene ?? []).length > 0 ? "attention" : "ok";
}

export function firstToOpen(states: [string, CardState][]): string {
  return (states.find(([, s]) => s === "attention") ?? states[0])?.[0] ?? "";
}
