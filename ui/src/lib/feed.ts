import { useSyncExternalStore } from "react";

export type FeedState<T> =
  | { status: "loading" }
  | { status: "ok"; data: T; at: number }
  | { status: "error"; message: string; data?: T };

interface Feed {
  url: string;
  everyMs: number;
  state: FeedState<unknown>;
  listeners: Set<() => void>;
  timer: number | undefined;
  inflight: boolean;
  nullAs: unknown;
}

const feeds = new Map<string, Feed>();
const sessionListeners = new Set<() => void>();
let expired = false;

function markExpired() {
  if (expired) return;
  expired = true;
  for (const f of feeds.values()) stop(f);
  sessionListeners.forEach((l) => l());
}

function emit(f: Feed, state: FeedState<unknown>) {
  f.state = state;
  f.listeners.forEach((l) => l());
}

async function load(f: Feed) {
  if (f.inflight || expired) return;
  f.inflight = true;
  try {
    const res = await fetch(f.url, { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (res.status === 401) {
      markExpired();
      return;
    }
    if (res.status === 404) {
      emit(f, { status: "error", message: "Not found" });
      return;
    }
    if (!res.ok) {
      const prev = f.state.status === "ok" ? f.state.data : undefined;
      const msg = res.status === 502 ? "Agent unavailable" : `Request failed (${res.status})`;
      emit(f, { status: "error", message: msg, data: prev });
      return;
    }
    const parsed: unknown = await res.json();
    const data = parsed ?? f.nullAs;
    emit(f, { status: "ok", data, at: Date.now() });
  } catch {
    const prev = f.state.status === "ok" ? f.state.data : undefined;
    emit(f, { status: "error", message: "Cannot reach the server", data: prev });
  } finally {
    f.inflight = false;
  }
}

function start(f: Feed) {
  if (f.timer !== undefined || expired) return;
  void load(f);
  f.timer = window.setInterval(() => void load(f), f.everyMs);
}

function stop(f: Feed) {
  if (f.timer !== undefined) window.clearInterval(f.timer);
  f.timer = undefined;
}

function feedFor(url: string, everyMs: number, nullAs: unknown): Feed {
  let f = feeds.get(url);
  if (!f) {
    f = { url, everyMs, state: { status: "loading" }, listeners: new Set(), timer: undefined, inflight: false, nullAs };
    feeds.set(url, f);
  }
  return f;
}

const LOADING: FeedState<never> = { status: "loading" };

export function useFeed<T>(url: string | null, everyMs: number, nullAs: unknown = null): FeedState<T> {
  const f = url ? feedFor(url, everyMs, nullAs) : null;
  return useSyncExternalStore(
    (cb) => {
      if (!f) return () => undefined;
      f.listeners.add(cb);
      start(f);
      return () => {
        f.listeners.delete(cb);
        if (f.listeners.size === 0) stop(f);
      };
    },
    () => (f ? (f.state as FeedState<T>) : LOADING),
  );
}

export function useSessionExpired(): boolean {
  return useSyncExternalStore(
    (cb) => {
      sessionListeners.add(cb);
      return () => sessionListeners.delete(cb);
    },
    () => expired,
  );
}

export const FEEDS = {
  live: { url: "/api/live", everyMs: 2000 },
  history: { url: "/api/history?minutes=60", everyMs: 10000 },
  incidents: { url: "/api/incidents", everyMs: 5000 },
  memory: { url: "/api/memory", everyMs: 5000 },
} as const;
