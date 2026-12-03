import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getFeed, resetFeeds } from "./feed";
import { ignoreInsight, postJSON, saveSettings, testChannel } from "./write";
import type { SettingsData } from "./types";

const reply = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => resetFeeds());
afterEach(() => {
  resetFeeds();
  vi.unstubAllGlobals();
});

describe("postJSON", () => {
  it("sends the write headers and a JSON body", async () => {
    const f = vi.fn(async () => reply({ a: 1 }));
    vi.stubGlobal("fetch", f);
    const r = await postJSON("/api/x", { k: "v" });
    expect(r).toEqual({ kind: "ok", data: { a: 1 } });
    const [url, init] = f.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/api/x");
    expect(init.method).toBe("POST");
    expect(init.headers).toMatchObject({ "Content-Type": "application/json", "X-Vpswatch-Write": "1" });
    expect(init.body).toBe('{"k":"v"}');
  });

  it("maps 400 to invalid with the server message", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "language must be ar or en" }, 400)));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "invalid", message: "language must be ar or en" });
  });

  it("maps 403 reauth_required to reauth and other 403 to invalid", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "reauth_required" }, 403)));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "reauth" });
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "cross-origin write refused" }, 403)));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "invalid", message: "cross-origin write refused" });
  });

  it("maps 429 to limited and 502, 500 and network errors to down", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => reply({}, 429)));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "limited" });
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "agent unavailable" }, 502)));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "down" });
    vi.stubGlobal("fetch", vi.fn(async () => reply({}, 500)));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "down" });
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new TypeError("offline"))));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "down" });
  });

  it("maps 409 to conflict, 401 to expired and a timeout to unsure", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "settings_changed" }, 409)));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "conflict" });
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "unauthorized" }, 401)));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "expired" });
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new DOMException("timed out", "TimeoutError"))));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "unsure" });
  });

  it("treats an unreadable success body as down", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response("<html>", { status: 200 })));
    expect(await postJSON("/api/x", {})).toEqual({ kind: "down" });
  });
});

describe("settings writes", () => {
  it("publishes the returned view to the settings feed after saving", async () => {
    const view = { settings: { language: "en" }, writable: true };
    const calls: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        calls.push(`${init?.method ?? "GET"} ${url}`);
        if (init?.method === "POST") return reply(view);
        return reply({ settings: { language: "ar" } });
      }),
    );
    const feed = getFeed("/api/settings", 30_000);
    feed.subscribe(() => undefined);
    await new Promise((r) => setTimeout(r, 10));
    const r = await saveSettings({ language: "en" } as SettingsData, "r7");
    expect(r.kind).toBe("ok");
    expect(feed.getSnapshot()).toMatchObject({ status: "ok", data: { settings: { language: "en" } } });
  });

  it("refreshes the overview feed after ignoring an insight", async () => {
    let overviewLoads = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        if (init?.method === "POST") return reply({ settings: {} });
        if (url === "/api/overview") overviewLoads += 1;
        return reply({});
      }),
    );
    const feed = getFeed("/api/overview", 10_000);
    feed.subscribe(() => undefined);
    await new Promise((r) => setTimeout(r, 10));
    expect(overviewLoads).toBe(1);
    await ignoreInsight("unused_apps", 7, "");
    await new Promise((r) => setTimeout(r, 10));
    expect(overviewLoads).toBe(2);
  });

  it("sends the revision the settings were built on and reloads them after a conflict", async () => {
    let loads = 0;
    const bodies: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (_url: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          bodies.push(String(init.body));
          return reply({ error: "settings_changed" }, 409);
        }
        loads += 1;
        return reply({ settings: { language: "ar" }, revision: "r8" });
      }),
    );
    const feed = getFeed("/api/settings", 30_000);
    feed.subscribe(() => undefined);
    await new Promise((r) => setTimeout(r, 10));
    const r = await saveSettings({ language: "en" } as SettingsData, "r7");
    await new Promise((r) => setTimeout(r, 10));
    expect(r.kind).toBe("conflict");
    expect(JSON.parse(bodies[0] ?? "{}")).toEqual({ settings: { language: "en" }, revision: "r7" });
    expect(loads).toBe(2);
  });

  it("does not publish anything when a write fails", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "reauth_required" }, 403)));
    expect((await testChannel("x")).kind).toBe("reauth");
    expect((await saveSettings({} as SettingsData, "")).kind).toBe("reauth");
  });
});
