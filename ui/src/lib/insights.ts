import type { Insight } from "./types";

export const attentionInsights = (list: Insight[]): Insight[] => list.filter((i) => i.severity === "warning" || i.severity === "critical");

export const infoInsights = (list: Insight[]): Insight[] => list.filter((i) => i.severity === "info");

export const cleanupInsights = (list: Insight[]): Insight[] => list.filter((i) => (i.saves_ram_bytes ?? 0) > 0 || (i.saves_disk_bytes ?? 0) > 0);

export const insightsForApp = (list: Insight[], appId: string): Insight[] => list.filter((i) => (i.items ?? []).some((it) => it.app_id === appId));
