import type { Key } from "../i18n";
import type { ChannelSettings, ChannelType, ProjectSettings, SettingsData, SettingsView, Severity } from "./types";

export const CHANNEL_TYPES: ChannelType[] = ["telegram", "discord", "slack", "webhook"];
export const SEVERITY_LIST: Severity[] = ["info", "warning", "critical"];
export const UPDATE_CHANNELS = ["auto", "stable", "rc", "off"] as const;
export const PANELS = ["auto", "aapanel", "none"] as const;

export const DEFAULTS = {
  language: "ar",
  minSeverity: "warning",
  cooldownMin: 30,
  maxPerHour: 20,
  digestEnabled: false,
  weekday: 0,
  hour: 9,
  thresholdPct: 80,
  minPct: 50,
  deltaPct: 30,
  hysteresisPct: 10,
  sustainSec: 5,
  recoverSec: 10,
  unusedDays: 14,
  auditMin: 360,
  updateChannel: "auto",
} as const;

const NS_SEC = 1e9;
const NS_MIN = 60e9;

export const nsToMin = (ns: number): number => Math.round(ns / NS_MIN);
export const minToNs = (m: number): number => Math.round(m * NS_MIN);
export const nsToSec = (ns: number): number => Math.round(ns / NS_SEC);
export const secToNs = (s: number): number => Math.round(s * NS_SEC);
export const keepNs = (original: number, shown: number, show: (ns: number) => number, back: (v: number) => number): number => (show(original) === shown ? original : back(shown));

const REQUIRED_KEY = "channel.err.secretRequired";

export function toLines(list: string[] | null | undefined): string {
  return (list ?? []).join("\n");
}

export function fromLines(text: string): string[] {
  const out: string[] = [];
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (line !== "" && !out.includes(line)) out.push(line);
  }
  return out;
}

export function cleanPath(p: string): boolean {
  if (!p.startsWith("/") || p.length > 256 || /[\u0000-\u001f\u007f]/.test(p)) return false;
  if (p === "/") return true;
  if (p.endsWith("/")) return false;
  return p
    .slice(1)
    .split("/")
    .every((seg) => seg !== "" && seg !== "." && seg !== "..");
}

export function parseNumber(text: string): number | null {
  const v = text.trim();
  if (v === "" || !/^-?\d+(\.\d+)?$/.test(v)) return null;
  return Number(v);
}

export function inRange(text: string, lo: number, hi: number, whole = false): number | null {
  const n = parseNumber(text);
  if (n === null || n < lo || n > hi || (whole && !Number.isInteger(n))) return null;
  return n;
}

export interface ChannelForm {
  id: string;
  type: ChannelType;
  name: string;
  enabled: boolean;
  min_severity: "" | Severity;
  kinds: string[];
  language: "" | "ar" | "en";
  quiet_from: string;
  quiet_to: string;
  chat_id: string;
  secret: string;
  secret_set: boolean;
  isNew: boolean;
}

export function suggestId(type: ChannelType, taken: string[]): string {
  for (let n = 1; n < 100; n += 1) {
    const id = n === 1 ? type : `${type}-${n}`;
    if (!taken.includes(id)) return id;
  }
  return `${type}-${taken.length + 1}`;
}

export function emptyChannel(type: ChannelType, taken: string[]): ChannelForm {
  return { id: suggestId(type, taken), type, name: "", enabled: true, min_severity: "", kinds: [], language: "", quiet_from: "", quiet_to: "", chat_id: "", secret: "", secret_set: false, isNew: true };
}

export function formFromChannel(c: ChannelSettings): ChannelForm {
  return {
    id: c.id,
    type: c.type,
    name: c.name ?? "",
    enabled: c.enabled,
    min_severity: c.min_severity ?? "",
    kinds: c.kinds ?? [],
    language: c.language ?? "",
    quiet_from: c.quiet_from ?? "",
    quiet_to: c.quiet_to ?? "",
    chat_id: c.chat_id ?? "",
    secret: "",
    secret_set: c.secret_set === true,
    isNew: false,
  };
}

export function channelFromForm(f: ChannelForm): ChannelSettings {
  const out: ChannelSettings = {
    id: f.id,
    type: f.type,
    name: f.name.trim(),
    enabled: f.enabled,
    min_severity: f.min_severity,
    kinds: f.kinds,
    language: f.language,
    quiet_from: f.quiet_from,
    quiet_to: f.quiet_to,
    chat_id: f.type === "telegram" ? f.chat_id.trim() : "",
    secret_set: f.secret_set,
  };
  const secret = f.secret.trim();
  if (secret !== "") out.secret = secret;
  return out;
}

export function upsertChannel(s: SettingsData, f: ChannelForm): SettingsData {
  const list = s.alerts.channels ?? [];
  const next = channelFromForm(f);
  const channels = list.some((c) => c.id === f.id) ? list.map((c) => (c.id === f.id ? next : c)) : [...list, next];
  return { ...s, alerts: { ...s.alerts, channels } };
}

export function removeChannel(s: SettingsData, id: string): SettingsData {
  return { ...s, alerts: { ...s.alerts, channels: (s.alerts.channels ?? []).filter((c) => c.id !== id) } };
}

export const CHANNEL_ID_RE = /^[a-z0-9][a-z0-9-]{0,31}$/;
export const CLOCK_RE = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;
export const CHAT_ID_RE = /^-?[0-9]{1,20}$|^@[A-Za-z0-9_]{5,32}$/;
const TELEGRAM_SECRET_RE = /^[0-9]{5,15}:[A-Za-z0-9_-]{20,64}$/;

export type ChannelField = "id" | "name" | "quiet" | "chat_id" | "secret";
export type ChannelErrors = Partial<Record<ChannelField, Key>>;

const hasControl = (s: string) => /[\u0000-\u001f\u007f]/.test(s);
const byteLength = (s: string) => new TextEncoder().encode(s).length;

export function secretError(type: ChannelType, secret: string): Key | null {
  if (secret === "") return null;
  if (secret.length > 512 || hasControl(secret) || /[ \t]/.test(secret)) return "channel.err.secretShape";
  if (type === "telegram") return TELEGRAM_SECRET_RE.test(secret) ? null : "channel.err.secretTelegram";
  let u: URL;
  try {
    u = new URL(secret);
  } catch {
    return "channel.err.secretUrl";
  }
  if (u.protocol !== "https:" || u.host === "" || u.username !== "" || u.password !== "" || u.hash !== "" || secret.includes("#")) return "channel.err.secretUrl";
  const host = u.hostname.toLowerCase();
  if (type === "discord" && ((host !== "discord.com" && host !== "discordapp.com") || !u.pathname.startsWith("/api/webhooks/") || u.port !== "")) return "channel.err.secretDiscord";
  if (type === "slack" && (host !== "hooks.slack.com" || !u.pathname.startsWith("/services/") || u.port !== "")) return "channel.err.secretSlack";
  return null;
}

export function validateChannel(f: ChannelForm, takenIds: string[]): ChannelErrors {
  const e: ChannelErrors = {};
  if (!CHANNEL_ID_RE.test(f.id)) e.id = "channel.err.id";
  else if (f.isNew && takenIds.includes(f.id)) e.id = "channel.err.idTaken";
  const name = f.name.trim();
  if (name !== "" && (byteLength(name) > 64 || hasControl(name))) e.name = "channel.err.name";
  const from = f.quiet_from.trim();
  const to = f.quiet_to.trim();
  if ((from === "") !== (to === "")) e.quiet = "channel.err.quietPair";
  else if (from !== "" && (!CLOCK_RE.test(from) || !CLOCK_RE.test(to))) e.quiet = "channel.err.quietFormat";
  if (f.type === "telegram" && f.enabled && !CHAT_ID_RE.test(f.chat_id.trim())) e.chat_id = "channel.err.chatId";
  const secret = f.secret.trim();
  const se = secretError(f.type, secret);
  if (se) e.secret = se;
  else if (secret === "" && f.isNew) e.secret = REQUIRED_KEY;
  return e;
}

export function hasErrors(e: object): boolean {
  return Object.keys(e).length > 0;
}

export function isPlainObject(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

const IMPORT_SHAPE = {
  language: "string",
  spike: "object",
  alerts: "object",
  files: "object",
  inventory: "object",
  insights: "object",
  projects: "list",
  update: "object",
  checks: "object",
  ai: "object",
} as const;

export type ImportKey = keyof typeof IMPORT_SHAPE;
export type ImportResult = { ok: true; settings: SettingsData; changed: ImportKey[] } | { ok: false; reason: "json" | "shape" };

const IMPORT_KEYS = Object.keys(IMPORT_SHAPE) as ImportKey[];

function fits(key: ImportKey, v: unknown): boolean {
  const kind = IMPORT_SHAPE[key];
  if (kind === "string") return typeof v === "string";
  if (kind === "list") return v === null || Array.isArray(v);
  return isPlainObject(v);
}

function mergeChannels(current: ChannelSettings[], incoming: unknown): ChannelSettings[] | null {
  if (incoming === null || incoming === undefined) return current;
  if (!Array.isArray(incoming)) return null;
  const out = [...current];
  for (const raw of incoming as unknown[]) {
    if (!isPlainObject(raw) || typeof raw.id !== "string") return null;
    const { secret_set: _flag, ...rest } = raw;
    const at = out.findIndex((c) => c.id === raw.id);
    const known = out[at];
    if (known) out[at] = { ...known, ...rest } as ChannelSettings;
    else out.push({ ...rest, secret_set: false } as ChannelSettings);
  }
  return out;
}

function mergeKey(key: ImportKey, current: SettingsData, v: unknown): unknown {
  if (!isPlainObject(v)) return v;
  if (key === "alerts") {
    const channels = mergeChannels(current.alerts.channels ?? [], v.channels);
    if (channels === null) return null;
    const digest = isPlainObject(v.digest) ? { ...current.alerts.digest, ...v.digest } : current.alerts.digest;
    return { ...current.alerts, ...v, channels, digest };
  }
  if (key === "ai") return { ...current.ai, ...v, key_set: current.ai.key_set };
  return { ...(current[key] as object), ...v };
}

export function parseImport(text: string, current: SettingsData): ImportResult {
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return { ok: false, reason: "json" };
  }
  if (!isPlainObject(raw)) return { ok: false, reason: "shape" };
  const body = isPlainObject(raw.settings) && Object.keys(raw).length === 1 ? raw.settings : raw;
  const next: Record<string, unknown> = { ...current };
  const changed: ImportKey[] = [];
  for (const key of IMPORT_KEYS) {
    if (!(key in body)) continue;
    if (!fits(key, body[key])) return { ok: false, reason: "shape" };
    const merged = mergeKey(key, current, body[key]);
    if (merged === null && IMPORT_SHAPE[key] === "object") return { ok: false, reason: "shape" };
    next[key] = merged;
    if (JSON.stringify(merged) !== JSON.stringify(current[key])) changed.push(key);
  }
  return { ok: true, settings: next as unknown as SettingsData, changed };
}

export function exportText(s: SettingsData): string {
  const channels = (s.alerts.channels ?? []).map(({ secret: _secret, ...rest }) => rest);
  const { key: _key, ...ai } = s.ai;
  return `${JSON.stringify({ ...s, alerts: { ...s.alerts, channels }, ai }, null, 2)}\n`;
}

export function projectsByApp(projects: ProjectSettings[] | null | undefined): Map<string, string[]> {
  const out = new Map<string, string[]>();
  for (const p of projects ?? []) for (const id of p.apps ?? []) out.set(id, [...(out.get(id) ?? []), p.name]);
  return out;
}

export function cleanProjects(list: ProjectSettings[]): ProjectSettings[] {
  return list.map((p) => ({ name: p.name.trim(), apps: p.apps ?? [] })).filter((p) => p.name !== "");
}

export function projectError(list: ProjectSettings[]): Key | null {
  const seen = new Set<string>();
  for (const p of list) {
    const name = p.name.trim();
    if (name === "") continue;
    if (byteLength(name) > 64 || hasControl(name)) return "project.err.name";
    if (seen.has(name)) return "project.err.dup";
    seen.add(name);
  }
  return null;
}

export function needsOnboarding(v: SettingsView | undefined): boolean {
  return v !== undefined && v.writable && !v.settings.onboarded;
}
