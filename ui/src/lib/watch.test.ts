import { describe, expect, it } from "vitest";
import { buildWatches, describeWatch, newWatchId, parseProposal, watchError } from "./watch";
import type { SettingsData, Watch } from "./types";

const ok: Watch = { id: "w1", target: "app:pm2:api", metric: "ram_bytes", op: "above", value: 1 << 30, for_ns: 5 * 60e9, severity: "warning" };

describe("watchError", () => {
  it("matches the server rules", () => {
    expect(watchError(ok)).toBeNull();
    expect(watchError({ ...ok, target: "pm2:api" })).toBe("watch.err.target");
    expect(watchError({ ...ok, target: "app:" })).toBe("watch.err.target");
    expect(watchError({ ...ok, metric: "cpu_pct", value: 101 })).toBe("watch.err.value");
    expect(watchError({ ...ok, op: "" })).toBe("watch.err.op");
    expect(watchError({ ...ok, metric: "down", op: "", value: 0 })).toBeNull();
    expect(watchError({ ...ok, for_ns: 25 * 3600e9 })).toBe("watch.err.for");
    expect(watchError({ ...ok, for_ns: 30e9 })).toBe("watch.err.for");
    expect(watchError({ ...ok, for_ns: NaN })).toBe("watch.err.for");
    expect(watchError({ ...ok, metric: "down", op: "above", value: 0 })).toBe("watch.err.op");
    expect(watchError({ ...ok, severity: "loud" as Watch["severity"] })).toBe("watch.err.severity");
  });
});

describe("parseProposal", () => {
  it("accepts a valid block and rejects anything else", () => {
    expect(parseProposal(JSON.stringify({ target: "project:shop", metric: "down", op: "above", value: 9, for_ns: 0, severity: "critical" }))).toEqual({
      target: "project:shop",
      metric: "down",
      op: "",
      value: 0,
      for_ns: 0,
      severity: "critical",
    });
    expect(parseProposal("{not json")).toBeNull();
    expect(parseProposal(JSON.stringify({ ...ok, metric: "disk" }))).toBeNull();
    expect(parseProposal("null")).toBeNull();
  });
});

describe("watches in settings", () => {
  it("adds a unique id and caps the list", () => {
    expect(newWatchId([{ ...ok, id: `w${(10).toString(36)}` }], 10)).toBe(`w${(11).toString(36)}`);
    const latest = { watches: null } as unknown as SettingsData;
    const r = buildWatches(latest, [ok]);
    expect(r.ok && r.settings.watches).toEqual([ok]);
    expect(buildWatches(latest, [ok, { ...ok, id: "w2" }])).toEqual({ ok: false, error: "watch.err.twice" });
    expect(buildWatches(latest, Array.from({ length: 51 }, (_, i) => ({ ...ok, id: `w${i}` })))).toEqual({ ok: false, error: "watch.err.count" });
  });

  it("describes a watch with the app name", () => {
    expect(describeWatch(ok, () => "api")).toContain("api");
  });
});
