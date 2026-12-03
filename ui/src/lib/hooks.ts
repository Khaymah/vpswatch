import { FEEDS, useFeed, type FeedState } from "./feed";
import type { AgentStatus, AppConfig, FileAudit, VpsEvent, Finding, HostPoint, Incident, Inventory, Live, MemReport, ServiceReport } from "./types";

export const useLive = (): FeedState<Live> => useFeed<Live>(FEEDS.live.url, FEEDS.live.everyMs);
export const useHistory = (): FeedState<HostPoint[]> => useFeed<HostPoint[]>(FEEDS.history.url, FEEDS.history.everyMs, []);
export const useIncidents = (): FeedState<Incident[]> => useFeed<Incident[]>(FEEDS.incidents.url, FEEDS.incidents.everyMs, []);
export const useMemory = (): FeedState<MemReport> => useFeed<MemReport>(FEEDS.memory.url, FEEDS.memory.everyMs);
export const useIncident = (id: number | null): FeedState<Incident> => useFeed<Incident>(id === null ? null : `/api/incidents/${id}`, 5000);
export const useServices = (): FeedState<ServiceReport[]> => useFeed<ServiceReport[]>("/api/services", 30_000, []);
export const useFindings = (): FeedState<Finding[]> => useFeed<Finding[]>("/api/findings", 30_000, []);
export const useInventory = (): FeedState<Inventory> => useFeed<Inventory>("/api/inventory", 30_000);
export const useStatus = (): FeedState<AgentStatus> => useFeed<AgentStatus>("/api/status", 10_000);

export const useFileAudit = (): FeedState<FileAudit> => useFeed<FileAudit>("/api/files", 30_000);
export const useConfig = (): FeedState<AppConfig> => useFeed<AppConfig>("/api/config", 60_000);
export const useEvents = (range: string, limit: number): FeedState<VpsEvent[]> => useFeed<VpsEvent[]>(`/api/events?range=${range}&limit=${limit}`, 15_000, []);
