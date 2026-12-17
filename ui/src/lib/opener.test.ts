import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchServers, switchServer, updateCLI } from "./opener";

const reply = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

afterEach(() => vi.unstubAllGlobals());

describe("fetchServers", () => {
  it("returns the saved servers from the opener", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => reply({ current: "a", servers: [{ name: "a" }, { name: "b" }] })));
    expect(await fetchServers()).toEqual({ current: "a", servers: [{ name: "a" }, { name: "b" }] });
  });

  it("is null outside the opener: html fallback, 404, 403, bad shape or network error", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response("<html>", { headers: { "Content-Type": "text/html" } })));
    expect(await fetchServers()).toBeNull();
    vi.stubGlobal("fetch", vi.fn(async () => reply({}, 404)));
    expect(await fetchServers()).toBeNull();
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "forbidden" }, 403)));
    expect(await fetchServers()).toBeNull();
    vi.stubGlobal("fetch", vi.fn(async () => reply({ current: "a", servers: [{}] })));
    expect(await fetchServers()).toBeNull();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new TypeError("down"))));
    expect(await fetchServers()).toBeNull();
  });
});

describe("switchServer", () => {
  it("posts the name with the write header and returns the local url", async () => {
    const f = vi.fn(async () => reply({ url: "/?t=abc" }));
    vi.stubGlobal("fetch", f);
    expect(await switchServer("b")).toEqual({ kind: "ok", url: "/?t=abc" });
    const [url, init] = f.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/__opener/switch");
    expect(init.headers).toMatchObject({ "X-Vpswatch-Write": "1" });
    expect(init.body).toBe('{"name":"b"}');
  });

  it("refuses urls that leave the page origin and maps errors", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => reply({ url: "//evil.example/" })));
    expect(await switchServer("b")).toEqual({ kind: "failed" });
    vi.stubGlobal("fetch", vi.fn(async () => reply({ url: "https://evil.example/" })));
    expect(await switchServer("b")).toEqual({ kind: "failed" });
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "switch in progress" }, 409)));
    expect(await switchServer("b")).toEqual({ kind: "busy" });
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "could not connect" }, 502)));
    expect(await switchServer("b")).toEqual({ kind: "failed" });
  });
});

describe("updateCLI", () => {
  it("posts with the write header and returns the new status", async () => {
    const f = vi.fn(async () => reply({ status: { version: "v1", installed: "v2", checked_at: "" } }));
    vi.stubGlobal("fetch", f);
    expect(await updateCLI()).toEqual({ kind: "ok", status: { version: "v1", installed: "v2", checked_at: "" } });
    const [url, init] = f.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/__opener/update");
    expect(init.method).toBe("POST");
    expect(init.headers).toMatchObject({ "X-Vpswatch-Write": "1" });
  });

  it("maps 409 to busy and failures to failed with the status when present", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "update in progress" }, 409)));
    expect(await updateCLI()).toEqual({ kind: "busy" });
    vi.stubGlobal("fetch", vi.fn(async () => reply({ error: "x", status: { version: "v1", blocked: "development build", checked_at: "" } }, 502)));
    expect(await updateCLI()).toEqual({ kind: "failed", status: { version: "v1", blocked: "development build", checked_at: "" } });
  });
});
