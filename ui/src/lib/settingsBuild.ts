import type { Key } from "../i18n";
import { cleanPath, cleanProjects, fromLines, inRange, keepNs, minToNs, nsToMin, nsToSec, projectError, secToNs, toLines } from "./settings";
import type { ProjectSettings, SettingsData, Severity } from "./types";

export type Built = { ok: true; settings: SettingsData } | { ok: false; error: Key };

const fail = (error: Key): Built => ({ ok: false, error });

export interface NotifyDraft {
  minSeverity: Severity;
  cooldownMin: string;
  maxPerHour: string;
  digestEnabled: boolean;
  weekday: string;
  hour: string;
}

export const notifyDraft = (s: SettingsData): NotifyDraft => ({
  minSeverity: s.alerts.min_severity,
  cooldownMin: String(nsToMin(s.alerts.cooldown_ns)),
  maxPerHour: String(s.alerts.max_per_hour),
  digestEnabled: s.alerts.digest.enabled,
  weekday: String(s.alerts.digest.weekday),
  hour: String(s.alerts.digest.hour),
});

export function buildNotify(latest: SettingsData, d: NotifyDraft): Built {
  const cooldown = inRange(d.cooldownMin, 1, 1440, true);
  if (cooldown === null) return fail("settings.err.cooldown");
  const perHour = inRange(d.maxPerHour, 1, 1000, true);
  if (perHour === null) return fail("settings.err.maxPerHour");
  const weekday = inRange(d.weekday, 0, 6, true);
  const hour = inRange(d.hour, 0, 23, true);
  if (weekday === null || hour === null) return fail("settings.err.digest");
  return {
    ok: true,
    settings: { ...latest, alerts: { ...latest.alerts, min_severity: d.minSeverity, cooldown_ns: keepNs(latest.alerts.cooldown_ns, cooldown, nsToMin, minToNs), max_per_hour: perHour, digest: { enabled: d.digestEnabled, weekday, hour } } },
  };
}

export interface ProblemsDraft {
  thresholdPct: string;
  minPct: string;
  deltaPct: string;
  hysteresisPct: string;
  sustainSec: string;
  recoverSec: string;
  unusedDays: string;
}

export const problemsDraft = (s: SettingsData): ProblemsDraft => ({
  thresholdPct: String(s.spike.threshold_pct),
  minPct: String(s.spike.min_pct),
  deltaPct: String(s.spike.delta_pct),
  hysteresisPct: String(s.spike.hysteresis_pct),
  sustainSec: String(nsToSec(s.spike.sustain_ns)),
  recoverSec: String(nsToSec(s.spike.recover_ns)),
  unusedDays: String(s.insights.unused_after_days),
});

export function buildProblems(latest: SettingsData, d: ProblemsDraft): Built {
  const threshold = inRange(d.thresholdPct, 0.1, 100);
  const min = inRange(d.minPct, 0, 100);
  const delta = inRange(d.deltaPct, 0, 100);
  const hyst = inRange(d.hysteresisPct, 0, 50);
  if (threshold === null || min === null || delta === null || hyst === null) return fail("settings.err.spikePct");
  const sustain = inRange(d.sustainSec, 1, 600, true);
  const recover = inRange(d.recoverSec, 1, 600, true);
  if (sustain === null || recover === null) return fail("settings.err.spikeSeconds");
  const days = inRange(d.unusedDays, 1, 365, true);
  if (days === null) return fail("settings.err.unusedDays");
  return {
    ok: true,
    settings: {
      ...latest,
      spike: { threshold_pct: threshold, min_pct: min, delta_pct: delta, hysteresis_pct: hyst, sustain_ns: keepNs(latest.spike.sustain_ns, sustain, nsToSec, secToNs), recover_ns: keepNs(latest.spike.recover_ns, recover, nsToSec, secToNs) },
      insights: { ...latest.insights, unused_after_days: days },
    },
  };
}

export interface FilesDraft {
  extraRoots: string;
  watchPaths: string;
  auditMin: string;
}

export const filesDraft = (s: SettingsData): FilesDraft => ({ extraRoots: toLines(s.files.extra_roots), watchPaths: toLines(s.files.watch_paths), auditMin: String(nsToMin(s.files.audit_every_ns)) });

export function buildFiles(latest: SettingsData, d: FilesDraft): Built {
  const roots = fromLines(d.extraRoots);
  const watch = fromLines(d.watchPaths);
  if (roots.length > 32 || watch.length > 32) return fail("settings.err.pathsCount");
  if (![...roots, ...watch].every(cleanPath)) return fail("settings.err.path");
  const audit = inRange(d.auditMin, 10, 100000, true);
  if (audit === null) return fail("settings.err.audit");
  return { ok: true, settings: { ...latest, files: { extra_roots: roots, watch_paths: watch, audit_every_ns: keepNs(latest.files.audit_every_ns, audit, nsToMin, minToNs) } } };
}

export interface ChecksDraft {
  sites: boolean;
  backupDirs: string;
}

export const checksDraft = (s: SettingsData): ChecksDraft => ({ sites: s.checks.sites, backupDirs: toLines(s.checks.backup_dirs) });

export function buildChecks(latest: SettingsData, d: ChecksDraft): Built {
  const dirs = fromLines(d.backupDirs);
  if (dirs.length > 32) return fail("settings.err.pathsCount");
  if (!dirs.every(cleanPath)) return fail("settings.err.path");
  return { ok: true, settings: { ...latest, checks: { sites: d.sites, backup_dirs: dirs } } };
}

export function buildProjects(latest: SettingsData, list: ProjectSettings[]): Built {
  const err = projectError(list);
  if (err) return fail(err);
  const projects = cleanProjects(list);
  if (projects.length > 100) return fail("project.err.count");
  return { ok: true, settings: { ...latest, projects } };
}

export const buildLanguage = (latest: SettingsData, language: "ar" | "en"): SettingsData => ({ ...latest, language });
export const buildUpdate = (latest: SettingsData, channel: SettingsData["update"]["channel"]): SettingsData => ({ ...latest, update: { channel } });
export const markOnboarded = (latest: SettingsData): SettingsData => ({ ...latest, onboarded: true });

export interface AIDraft {
  enabled: boolean;
  key: string;
  model: string;
  privatePaths: string;
}

export const AI_DEFAULT_MODEL = "claude-opus-5-5";
const AI_KEY = /^sk-ant-[A-Za-z0-9_-]{20,300}$/;
const AI_MODEL = /^claude-[a-z0-9-]{3,60}$/;

export const aiDraft = (s: SettingsData): AIDraft => ({
  enabled: s.ai.enabled,
  key: "",
  model: s.ai.model || AI_DEFAULT_MODEL,
  privatePaths: toLines(s.ai.private_paths),
});

export function buildAI(latest: SettingsData, d: AIDraft): Built {
  const key = d.key.trim();
  const model = d.model.trim() || AI_DEFAULT_MODEL;
  const paths = fromLines(d.privatePaths);
  if (key !== "" && !AI_KEY.test(key)) return fail("ai.err.key");
  if (!AI_MODEL.test(model)) return fail("ai.err.model");
  if (paths.length > 32) return fail("settings.err.pathsCount");
  if (!paths.every(cleanPath)) return fail("settings.err.path");
  const ai = { enabled: d.enabled, model, private_paths: paths, chat_scopes: latest.ai.chat_scopes, key_set: latest.ai.key_set, ...(key === "" ? {} : { key }) };
  return { ok: true, settings: { ...latest, ai } };
}

export const clearKey = (d: AIDraft): AIDraft => ({ ...d, key: "" });
