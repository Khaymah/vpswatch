import { useMemo } from "react";
import { FEEDS, dataOf, useFeed, type FeedState } from "./feed";
import { ACTIONS_EVERY_MS, ACTIONS_URL } from "./actions";
import type { ActionsView, AppAnalysis, ChatConversation, Posture, SettingsView, AgentStatus, Report, App, AppConfig, Overview, FileAudit, VpsEvent, Finding, HostPoint, Incident, Inventory, Live, MemReport, ServiceReport, ServiceErrors } from "./types";

export const useLive = (): FeedState<Live> => useFeed<Live>(FEEDS.live.url, FEEDS.live.everyMs);
export const useHistory = (): FeedState<HostPoint[]> => useFeed<HostPoint[]>(FEEDS.history.url, FEEDS.history.everyMs, []);
export const useIncidents = (): FeedState<Incident[]> => useFeed<Incident[]>(FEEDS.incidents.url, FEEDS.incidents.everyMs, []);
export const useMemory = (): FeedState<MemReport> => useFeed<MemReport>(FEEDS.memory.url, FEEDS.memory.everyMs);
export const useIncident = (id: number | null): FeedState<Incident> => useFeed<Incident>(id === null ? null : `/api/incidents/${id}`, 5000);
export const useServices = (): FeedState<ServiceReport[]> => useFeed<ServiceReport[]>("/api/services", 30_000, []);
export function useServiceKeys(): Set<string> {
  const services = dataOf(useServices());
  return useMemo(() => new Set((services ?? []).map((s) => s.group_key)), [services]);
}
export const useFindings = (): FeedState<Finding[]> => useFeed<Finding[]>("/api/findings", 30_000, []);
export const useInventory = (): FeedState<Inventory> => useFeed<Inventory>("/api/inventory", 30_000);
export const useStatus = (): FeedState<AgentStatus> => useFeed<AgentStatus>("/api/status", 10_000);

export const useFileAudit = (): FeedState<FileAudit> => useFeed<FileAudit>("/api/files", 30_000);
export const useConfig = (): FeedState<AppConfig> => useFeed<AppConfig>("/api/config", 60_000);
export const useEvents = (range: string, limit: number): FeedState<VpsEvent[]> => useFeed<VpsEvent[]>(`/api/events?range=${range}&limit=${limit}`, 15_000, []);

export const useOverview = (): FeedState<Overview> => useFeed<Overview>("/api/overview", 10_000);
export const useApps = (): FeedState<App[]> => useFeed<App[]>("/api/apps", 10_000, []);
export const useApp = (id: string | null): FeedState<App> => useFeed<App>(id === null ? null : `/api/app?id=${encodeURIComponent(id)}`, 5_000);
export const useSettingsView = (): FeedState<SettingsView> => useFeed<SettingsView>("/api/settings", 30_000);
export const useAnalysis = (id: string | null): FeedState<AppAnalysis> => useFeed<AppAnalysis>(id === null ? null : `/api/app/analysis?id=${encodeURIComponent(id)}`, 60_000);
export const useServiceErrors = (unit: string | null): FeedState<ServiceErrors> => useFeed<ServiceErrors>(unit === null ? null : `/api/service/errors?id=${encodeURIComponent(unit)}`, 60_000);
export const usePosture = (): FeedState<Posture> => useFeed<Posture>("/api/posture", 60_000);
export const useReport = (days: number): FeedState<Report> => useFeed<Report>(`/api/report?days=${days}`, 60_000);
export const useActions = (): FeedState<ActionsView> => useFeed<ActionsView>(ACTIONS_URL, ACTIONS_EVERY_MS);
export const CHATS_URL = "/api/chats";
export const CHAT_EVERY_MS = 300_000;
export const chatUrl = (id: number) => `${CHATS_URL}/${id}`;
export const useChats = (on: boolean): FeedState<ChatConversation[]> => useFeed<ChatConversation[]>(on ? CHATS_URL : null, CHAT_EVERY_MS, []);
export const useChat = (id: number | null): FeedState<ChatConversation> => useFeed<ChatConversation>(id === null ? null : chatUrl(id), CHAT_EVERY_MS);
