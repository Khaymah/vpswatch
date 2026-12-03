import { describe, expect, it } from "vitest";
import { bucketize, bucketXY, niceCeil, niceMax } from "./series";
import type { CPUBreakdown, HostPoint } from "./types";

const cpu = (busy: number, iowait = 0, steal = 0): CPUBreakdown => ({
  user_pct: busy,
  nice_pct: 0,
  system_pct: 0,
  irq_pct: 0,
  softirq_pct: 0,
  iowait_pct: iowait,
  steal_pct: steal,
  idle_pct: 100 - busy - iowait - steal,
});

const point = (at: number, busy: number, extra: Partial<HostPoint> = {}): HostPoint => ({
  at: new Date(at).toISOString(),
  cpu: cpu(busy),
  mem_used_bytes: 0,
  load1: 0,
  ...extra,
});

describe("niceCeil", () => {
  it("rounds up to a nice step", () => {
    expect(niceCeil(0)).toBe(1);
    expect(niceCeil(-3)).toBe(1);
    expect(niceCeil(0.3)).toBe(0.5);
    expect(niceCeil(7)).toBe(10);
    expect(niceCeil(11)).toBe(20);
    expect(niceCeil(2.4)).toBe(2.5);
  });
  it("guards non-finite input", () => {
    expect(niceCeil(Number.NaN)).toBe(1);
    expect(niceCeil(Number.POSITIVE_INFINITY)).toBe(1);
  });
});

describe("niceMax", () => {
  it("steps and clamps at 100", () => {
    expect(niceMax(0)).toBe(10);
    expect(niceMax(10)).toBe(10);
    expect(niceMax(10.5)).toBe(25);
    expect(niceMax(100)).toBe(100);
    expect(niceMax(100.0000001)).toBe(100);
    expect(niceMax(Number.POSITIVE_INFINITY)).toBe(10);
    expect(niceMax(Number.NaN)).toBe(10);
  });
});

describe("bucketize", () => {
  it("returns nothing for empty input or bad span", () => {
    expect(bucketize([], 0, 1000, 10)).toEqual([]);
    expect(bucketize([point(500, 10)], 1000, 1000, 10)).toEqual([]);
    expect(bucketize([point(500, 10)], 0, 1000, 0)).toEqual([]);
  });
  it("ignores points outside the window", () => {
    const out = bucketize([point(-5, 10), point(2000, 10)], 0, 1000, 4);
    expect(out).toEqual([]);
  });
  it("averages busy and keeps the max", () => {
    const out = bucketize([point(10, 20, { max_active_pct: 30 }), point(20, 40, { max_active_pct: 90 })], 0, 1000, 1);
    expect(out).toHaveLength(1);
    expect(out[0]!.busy).toBe(30);
    expect(out[0]!.max).toBe(90);
  });
  it("places the last instant in the last bucket", () => {
    const out = bucketize([point(1000, 50)], 0, 1000, 4);
    expect(out).toHaveLength(1);
    expect(out[0]!.t).toBeCloseTo(875);
  });
});

describe("bucketXY", () => {
  it("skips empty buckets", () => {
    const out = bucketXY([{ t: 10, v: 2 }, { t: 990, v: 4 }], 0, 1000, 10);
    expect(out.map((p) => p.v)).toEqual([2, 4]);
  });
});
