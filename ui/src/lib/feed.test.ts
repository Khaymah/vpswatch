import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getFeed, isExpired, resetFeeds, setFeedData } from "./feed";

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  vi.useFakeTimers();
  resetFeeds();
});

afterEach(() => {
  resetFeeds();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("feed", () => {
  it("marks the session expired on 401", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => json({}, 401)));
    const f = getFeed("/api/x", 1000);
    f.subscribe(() => undefined);
    await vi.advanceTimersByTimeAsync(10);
    expect(isExpired()).toBe(true);
  });

  it("keeps stale data across consecutive 502s", async () => {
    let n = 0;
    vi.stubGlobal("fetch", vi.fn(async () => (n++ === 0 ? json({ v: 1 }) : json({ error: "agent unavailable" }, 502))));
    const f = getFeed("/api/x", 1000);
    f.subscribe(() => undefined);
    await vi.advanceTimersByTimeAsync(10);
    expect(f.getSnapshot()).toMatchObject({ status: "ok", data: { v: 1 } });
    await vi.advanceTimersByTimeAsync(1000);
    expect(f.getSnapshot()).toMatchObject({ status: "error", message: "Agent unavailable", data: { v: 1 } });
    await vi.advanceTimersByTimeAsync(1000);
    expect(f.getSnapshot()).toMatchObject({ status: "error", data: { v: 1 } });
  });

  it("keeps stale data on 404 and non-JSON bodies", async () => {
    const replies = [json({ v: 2 }), json({}, 404), new Response("<html>", { status: 200 })];
    vi.stubGlobal("fetch", vi.fn(async () => replies.shift() ?? json({}, 500)));
    const f = getFeed("/api/x", 1000);
    f.subscribe(() => undefined);
    await vi.advanceTimersByTimeAsync(10);
    await vi.advanceTimersByTimeAsync(1000);
    expect(f.getSnapshot()).toMatchObject({ status: "error", message: "Not found", data: { v: 2 } });
    await vi.advanceTimersByTimeAsync(1000);
    expect(f.getSnapshot()).toMatchObject({ status: "error", message: "Invalid response from the server", data: { v: 2 } });
  });

  it("uses nullAs for a null body", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => json(null)));
    const f = getFeed("/api/list", 1000, []);
    f.subscribe(() => undefined);
    await vi.advanceTimersByTimeAsync(10);
    expect(f.getSnapshot()).toMatchObject({ status: "ok", data: [] });
  });

  it("does not refetch on re-render or re-subscribe within the interval", async () => {
    const fetchMock = vi.fn(async () => json({ v: 1 }));
    vi.stubGlobal("fetch", fetchMock);
    const first = getFeed("/api/x", 2000);
    const un = first.subscribe(() => undefined);
    await vi.advanceTimersByTimeAsync(10);
    const again = getFeed("/api/x", 2000);
    expect(again).toBe(first);
    expect(again.subscribe).toBe(first.subscribe);
    again.subscribe(() => undefined);
    un();
    first.subscribe(() => undefined);
    await vi.advanceTimersByTimeAsync(1500);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(600);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("keys feeds by interval and fallback", () => {
    expect(getFeed("/api/x", 1000)).not.toBe(getFeed("/api/x", 2000));
    expect(getFeed("/api/x", 1000, [])).not.toBe(getFeed("/api/x", 1000, null));
  });

  it("stops polling and drops idle feeds", async () => {
    const fetchMock = vi.fn(async () => json({ v: 1 }));
    vi.stubGlobal("fetch", fetchMock);
    const f = getFeed("/api/x", 1000);
    const un = f.subscribe(() => undefined);
    await vi.advanceTimersByTimeAsync(10);
    un();
    await vi.advanceTimersByTimeAsync(5000);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(61_000);
    expect(getFeed("/api/x", 1000)).not.toBe(f);
  });

  it("drops a response that started before newer data was published", async () => {
    let release: (r: Response) => void = () => undefined;
    vi.stubGlobal("fetch", vi.fn(() => new Promise<Response>((resolve) => (release = resolve))));
    const f = getFeed("/api/settings", 30_000);
    f.subscribe(() => undefined);
    await vi.advanceTimersByTimeAsync(1);
    setFeedData((u) => u === "/api/settings", { revision: "new" });
    release(json({ revision: "old" }));
    await vi.advanceTimersByTimeAsync(1);
    expect(f.getSnapshot()).toMatchObject({ status: "ok", data: { revision: "new" } });
  });
});
