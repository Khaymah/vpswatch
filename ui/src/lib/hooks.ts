import { FEEDS, useFeed, type FeedState } from "./feed";
import type { HostPoint, Incident, Live, MemReport } from "./types";

export const useLive = (): FeedState<Live> => useFeed<Live>(FEEDS.live.url, FEEDS.live.everyMs);
export const useHistory = (): FeedState<HostPoint[]> => useFeed<HostPoint[]>(FEEDS.history.url, FEEDS.history.everyMs);
export const useIncidents = (): FeedState<Incident[]> => useFeed<Incident[]>(FEEDS.incidents.url, FEEDS.incidents.everyMs);
export const useMemory = (): FeedState<MemReport> => useFeed<MemReport>(FEEDS.memory.url, FEEDS.memory.everyMs);
export const useIncident = (id: number | null): FeedState<Incident> => useFeed<Incident>(id === null ? null : `/api/incidents/${id}`, 5000);
