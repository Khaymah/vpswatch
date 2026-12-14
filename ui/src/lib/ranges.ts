import { t } from "../i18n";
import { FEEDS, useFeed, type FeedState } from "./feed";
import type { GroupSeries, HostPoint, HostSeries } from "./types";

export type Range = "1h" | "6h" | "24h" | "7d";

export const RANGES: Range[] = ["1h", "6h", "24h", "7d"];

export const RANGE_MS: Record<Range, number> = {
  "1h": 3600_000,
  "6h": 6 * 3600_000,
  "24h": 24 * 3600_000,
  "7d": 7 * 24 * 3600_000,
};

const EVERY: Record<Range, number> = { "1h": 10_000, "6h": 30_000, "24h": 60_000, "7d": 60_000 };

export function useHostSeries(range: Range): FeedState<HostSeries> {
  const live = useFeed<HostPoint[]>(range === "1h" ? FEEDS.history.url : null, EVERY["1h"], []);
  const ranged = useFeed<HostSeries>(range === "1h" ? null : `/api/history/range?range=${range}`, EVERY[range]);
  if (range !== "1h") return ranged;
  if (live.status === "ok") return { status: "ok", at: live.at, data: { resolution_s: 0, points: live.data } };
  if (live.status === "error") return { status: "error", message: live.message, data: live.data ? { resolution_s: 0, points: live.data } : undefined };
  return live;
}

export function useGroupSeries(key: string | null, range: Range): FeedState<GroupSeries> {
  const url = key === null ? null : `/api/groups/${encodeURIComponent(key)}/history?range=${range}`;
  return useFeed<GroupSeries>(url, EVERY[range]);
}

export function resolutionNote(res: number): string | null {
  if (res <= 0) return null;
  return res >= 3600 ? t("res.hour") : t("res.min");
}
