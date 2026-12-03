import { useSyncExternalStore } from "react";

export type FeedState<T> =
  | { status: "loading" }
  | { status: "ok"; data: T; at: number }
  | { status: "error"; message: string; data?: T };

export interface Feed {
  key: string;
  url: string;
  everyMs: number;
  nullAs: unknown;
  state: FeedState<unknown>;
  listeners: Set<() => void>;
  timer: ReturnType<typeof setInterval> | undefined;
  cleanup: ReturnType<typeof setTimeout> | undefined;
  inflight: boolean;
  dirty: boolean;
  gen: number;
  subscribe: (cb: () => void) => () => void;
  getSnapshot: () => FeedState<unknown>;
}

const IDLE_TTL_MS = 60_000;
const feeds = new Map<string, Feed>();
const sessionListeners = new Set<() => void>();
let expired = false;

export function isExpired(): boolean {
  return expired;
}

export function resetFeeds(): void {
  for (const f of feeds.values()) {
    stop(f);
    if (f.cleanup !== undefined) clearTimeout(f.cleanup);
  }
  feeds.clear();
  expired = false;
}

export function markExpired() {
  if (expired) return;
  expired = true;
  for (const f of feeds.values()) stop(f);
  sessionListeners.forEach((l) => l());
}

function emit(f: Feed, state: FeedState<unknown>) {
  f.state = state;
  f.listeners.forEach((l) => l());
}

function prevData(f: Feed): unknown {
  return f.state.status === "ok" || f.state.status === "error" ? f.state.data : undefined;
}

function fail(f: Feed, message: string) {
  emit(f, { status: "error", message, data: prevData(f) });
}

async function load(f: Feed) {
  if (f.inflight || expired) return;
  f.inflight = true;
  const gen = f.gen;
  const stale = () => gen !== f.gen;
  try {
    const res = await fetch(f.url, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
      signal: AbortSignal.timeout(Math.max(f.everyMs, 5000)),
    });
    if (res.status === 401) {
      markExpired();
      return;
    }
    if (stale()) return;
    if (res.status === 404) {
      fail(f, "Not found");
      return;
    }
    if (!res.ok) {
      fail(f, res.status === 502 ? "Agent unavailable" : `Request failed (${res.status})`);
      return;
    }
    let parsed: unknown;
    try {
      parsed = await res.json();
    } catch {
      if (!stale()) fail(f, "Invalid response from the server");
      return;
    }
    if (!stale()) emit(f, { status: "ok", data: parsed ?? f.nullAs, at: Date.now() });
  } catch {
    if (!stale()) fail(f, "Cannot reach the server");
  } finally {
    f.inflight = false;
    if (f.dirty) {
      f.dirty = false;
      void load(f);
    }
  }
}

export function refreshFeeds(match: (url: string) => boolean): void {
  for (const f of feeds.values()) {
    if (!match(f.url) || expired) continue;
    if (f.inflight) f.dirty = true;
    else void load(f);
  }
}

export function setFeedData(match: (url: string) => boolean, data: unknown): void {
  for (const f of feeds.values()) {
    if (!match(f.url)) continue;
    f.gen += 1;
    emit(f, { status: "ok", data, at: Date.now() });
  }
}

function start(f: Feed) {
  if (f.cleanup !== undefined) {
    clearTimeout(f.cleanup);
    f.cleanup = undefined;
  }
  if (f.timer !== undefined || expired) return;
  const fresh = f.state.status === "ok" && Date.now() - f.state.at < f.everyMs;
  if (!fresh) void load(f);
  f.timer = setInterval(() => void load(f), f.everyMs);
}

function stop(f: Feed) {
  if (f.timer !== undefined) clearInterval(f.timer);
  f.timer = undefined;
}

export function getFeed(url: string, everyMs: number, nullAs: unknown = null): Feed {
  const key = `${url}|${everyMs}|${JSON.stringify(nullAs)}`;
  const existing = feeds.get(key);
  if (existing) return existing;
  const f: Feed = {
    key,
    url,
    everyMs,
    nullAs,
    state: { status: "loading" },
    listeners: new Set(),
    timer: undefined,
    cleanup: undefined,
    inflight: false,
    dirty: false,
    gen: 0,
    subscribe: (cb) => {
      f.listeners.add(cb);
      start(f);
      return () => {
        f.listeners.delete(cb);
        if (f.listeners.size > 0) return;
        stop(f);
        f.cleanup = setTimeout(() => {
          if (f.listeners.size === 0 && feeds.get(key) === f) feeds.delete(key);
        }, IDLE_TTL_MS);
      };
    },
    getSnapshot: () => f.state,
  };
  feeds.set(key, f);
  return f;
}

const LOADING: FeedState<never> = { status: "loading" };
const NOOP = () => () => undefined;

export function useFeed<T>(url: string | null, everyMs: number, nullAs: unknown = null): FeedState<T> {
  const f = url ? getFeed(url, everyMs, nullAs) : null;
  return useSyncExternalStore(f ? f.subscribe : NOOP, f ? f.getSnapshot : () => LOADING) as FeedState<T>;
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

export function dataOf<T>(s: FeedState<T>): T | undefined {
  return s.status === "ok" ? s.data : s.status === "error" ? s.data : undefined;
}
