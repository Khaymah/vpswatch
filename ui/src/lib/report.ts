import type { Key } from "../i18n";
import type { ShareRow } from "./types";

export const PERIODS = [7, 30, 90] as const;
export type Period = (typeof PERIODS)[number];
export const DEFAULT_PERIOD: Period = 30;

export const isUnassigned = (name: string): boolean => name.trim() === "";

export const projectLabel = (name: string, unassigned: string): string => (isUnassigned(name) ? unassigned : name.trim());

export function showProjects(rows: ShareRow[]): boolean {
  return rows.length > 1 || rows.some((r) => !isUnassigned(r.name));
}

export const barWidth = (sharePct: number): number => (sharePct > 0 ? Math.min(100, Math.max(2, sharePct)) : 0);

const EXPLAIN_ERRORS: [string, Key][] = [
  ["turned off", "ai.err.off"],
  ["add your api key", "ai.err.noKey"],
  ["hourly limit", "ai.err.hourly"],
  ["key was rejected", "ai.err.keyRejected"],
  ["not available to this key", "ai.err.modelUnavailable"],
  ["rate limiting", "ai.err.rateLimited"],
  ["rejected the request", "ai.err.rejected"],
  ["took too long", "ai.err.timeout"],
  ["could not reach", "ai.err.unreachable"],
  ["declined to answer", "ai.err.refused"],
  ["returned no text", "ai.err.empty"],
  ["not found", "ai.err.gone"],
];

export function explainErrorKey(message: string): Key | null {
  const m = message.toLowerCase();
  return EXPLAIN_ERRORS.find(([fragment]) => m.includes(fragment))?.[1] ?? null;
}

export function paragraphs(text: string): string[] {
  return text
    .split(/\n[ \t]*\n+/)
    .map((p) => p.replace(/^\n+|\s+$/g, ""))
    .filter((p) => p.trim() !== "");
}
