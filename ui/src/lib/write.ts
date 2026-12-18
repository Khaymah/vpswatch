import { markExpired, refreshFeeds, setFeedData } from "./feed";
import type { ExplainResult, SettingsData, SettingsView } from "./types";

export type WriteResult<T> =
  | { kind: "ok"; data: T }
  | { kind: "invalid"; message: string }
  | { kind: "reauth" }
  | { kind: "limited" }
  | { kind: "conflict" }
  | { kind: "unsure" }
  | { kind: "expired" }
  | { kind: "down" };

export type WriteFailure = Exclude<WriteResult<never>, { kind: "ok" }>;

export const REAUTH_COMMAND = "vpswatch login";

async function errorText(res: Response): Promise<string> {
  try {
    const body: unknown = await res.json();
    if (body && typeof body === "object" && "error" in body && typeof body.error === "string") return body.error;
  } catch {
    return "";
  }
  return "";
}

export async function postJSON<T>(path: string, body: unknown, timeoutMs = 20_000): Promise<WriteResult<T>> {
  let res: Response;
  try {
    res = await fetch(path, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Vpswatch-Write": "1", Accept: "application/json" },
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(timeoutMs),
    });
  } catch (e) {
    return { kind: e instanceof DOMException && e.name === "TimeoutError" ? "unsure" : "down" };
  }
  return readWrite<T>(res);
}

export async function readWrite<T>(res: Response): Promise<WriteResult<T>> {
  if (res.status === 401) {
    markExpired();
    return { kind: "expired" };
  }
  if (res.status === 429) return { kind: "limited" };
  if (res.status === 409) return { kind: "conflict" };
  if (res.status === 403) {
    const message = await errorText(res);
    return message === "reauth_required" ? { kind: "reauth" } : { kind: "invalid", message };
  }
  if (res.status >= 500) return { kind: "down" };
  if (!res.ok) return { kind: "invalid", message: await errorText(res) };
  try {
    return { kind: "ok", data: (await res.json()) as T };
  } catch {
    return { kind: "down" };
  }
}

const isSettingsUrl = (url: string) => url.startsWith("/api/settings");
const isOverviewData = (url: string) => url.startsWith("/api/overview") || url.startsWith("/api/apps") || url.startsWith("/api/events");

export function publishView(view: SettingsView): void {
  setFeedData(isSettingsUrl, view);
  refreshFeeds(isOverviewData);
}

async function viewWrite(path: string, body: unknown): Promise<WriteResult<SettingsView>> {
  const r = await postJSON<SettingsView>(path, body);
  if (r.kind === "ok") publishView(r.data);
  else if (r.kind === "conflict" || r.kind === "unsure") refreshFeeds(isSettingsUrl);
  return r;
}

export const saveSettings = (settings: SettingsData, revision: string) => viewWrite("/api/settings", { settings, revision });
export const resetSettings = () => viewWrite("/api/settings/reset", {});
export const ignoreInsight = (id: string, days: number, note: string) => viewWrite("/api/insights/ignore", { id, days, note, remove: false });
export const unignoreInsight = (id: string) => viewWrite("/api/insights/ignore", { id, days: 0, note: "", remove: true });
export async function testChannel(id: string): Promise<WriteResult<{ ok: boolean; error?: string }>> {
  const r = await postJSON<{ ok: boolean; error?: string }>("/api/settings/test", { id });
  if (r.kind === "ok") refreshFeeds(isSettingsUrl);
  return r;
}

export const EXPLAIN_TIMEOUT_MS = 115_000;
export const explainInsight = (id: string, lang: "ar" | "en") => postJSON<ExplainResult>("/api/insights/explain", { id, lang }, EXPLAIN_TIMEOUT_MS);
