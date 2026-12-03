import { describe, expect, it } from "vitest";
import { change, diskPct, memUsedPct } from "./metrics";
import type { DiskUsage, Host } from "./types";

const disk = (used: number, avail: number): DiskUsage => ({ mount: "/", device: "/dev/x", fs_type: "ext4", total_bytes: used + avail, used_bytes: used, avail_bytes: avail, inodes_total: 0, inodes_used: 0 });

describe("diskPct", () => {
  it("is zero when nothing is reported", () => {
    expect(diskPct(disk(0, 0))).toBe(0);
  });
  it("uses used over used plus available", () => {
    expect(diskPct(disk(50, 50))).toBe(50);
    expect(diskPct(disk(93, 7))).toBe(93);
  });
});

describe("memUsedPct", () => {
  const host = (total: number, available: number) => ({ mem: { total_bytes: total, available_bytes: available } }) as Host;
  it("is zero with a zero total", () => {
    expect(memUsedPct(host(0, 0))).toBe(0);
  });
  it("computes used share", () => {
    expect(memUsedPct(host(1000, 250))).toBe(75);
  });
});

const MIN = 60_000;
const series = (minutes: number, v: (i: number) => number) => Array.from({ length: minutes + 1 }, (_, i) => ({ t: i * MIN, v: v(i) }));

describe("change", () => {
  it("needs at least three points", () => {
    expect(change([], 10, "pct")).toBeNull();
    expect(change([{ t: 0, v: 1 }, { t: MIN, v: 2 }], 10, "pct")).toBeNull();
  });
  it("needs a baseline at least a minute old", () => {
    const pts = [{ t: 0, v: 1 }, { t: 10_000, v: 1 }, { t: 20_000, v: 1 }];
    expect(change(pts, 5, "pct")).toBeNull();
  });
  it("labels a short history honestly", () => {
    const c = change(series(20, () => 10), 15, "pct");
    expect(c?.ago).toBe("20m ago");
    expect(c?.text).toBe("+5.0 pts");
    expect(c?.dir).toBe("up");
  });
  it("switches to 1h ago at the 55 minute boundary", () => {
    expect(change(series(54, () => 10), 10, "pct")?.ago).toBe("54m ago");
    expect(change(series(55, () => 10), 10, "pct")?.ago).toBe("1h ago");
    expect(change(series(90, () => 10), 10, "pct")?.ago).toBe("1h ago");
  });
  it("anchors on the point nearest one hour back", () => {
    const c = change(series(120, (i) => (i <= 60 ? 20 : 50)), 50, "pct");
    expect(c?.text).toBe("+30.0 pts");
  });
  it("reports decreases and no change", () => {
    const down = change(series(30, () => 80), 60, "pct");
    expect(down?.dir).toBe("down");
    expect(down?.text).toBe("−20.0 pts");
    expect(change(series(30, () => 40), 40.01, "pct")?.dir).toBe("flat");
  });
  it("formats rates", () => {
    const c = change(series(30, () => 1024), 3072, "rate");
    expect(c?.text).toBe("+2.00 KiB/s");
  });
});
