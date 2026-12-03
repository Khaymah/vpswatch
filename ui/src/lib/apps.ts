import type { App, AppState } from "./types";

export type Filter = "all" | "running" | "stopped" | "broken" | "unused";

export const FILTERS: Filter[] = ["all", "running", "stopped", "broken", "unused"];

export const RANK: Record<AppState, number> = { failed: 0, broken: 1, stopped: 2, unknown: 3, running: 4 };

export function matchesFilter(a: App, f: Filter): boolean {
  switch (f) {
    case "running":
      return a.state === "running";
    case "stopped":
      return a.state === "stopped" || a.state === "failed";
    case "broken":
      return a.kind === "site" && a.state === "broken";
    case "unused":
      return a.unused;
    default:
      return true;
  }
}

export function matchesQuery(a: App, q: string): boolean {
  const query = q.trim().toLowerCase();
  if (query === "") return true;
  return a.name.toLowerCase().includes(query) || (a.domains ?? []).some((d) => d.name.toLowerCase().includes(query));
}
