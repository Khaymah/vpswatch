import { describe, expect, it } from "vitest";
import { ROW_PX, groupRepeats, windowRange } from "./compact";

describe("groupRepeats", () => {
  it("folds repeats under their first occurrence and keeps the original order", () => {
    const rows = ["cron", "nginx", "cron", "php", "cron"].map((g, i) => ({ g, i }));
    const groups = groupRepeats(rows, (r) => r.g);
    expect(groups.map((g) => [g.key, g.items.map((r) => r.i)])).toEqual([
      ["cron", [0, 2, 4]],
      ["nginx", [1]],
      ["php", [3]],
    ]);
  });

  it("returns nothing for an empty list", () => {
    expect(groupRepeats([], String)).toEqual([]);
  });
});

describe("windowRange", () => {
  it("covers the visible rows plus the overscan on both sides", () => {
    expect(windowRange(1000, 0, 400)).toEqual({ start: 0, end: 18 });
    expect(windowRange(1000, ROW_PX * 100, 400)).toEqual({ start: 92, end: 118 });
  });

  it("stays inside the list when scrolled past the end or with a tiny viewport", () => {
    expect(windowRange(250, ROW_PX * 1000, 400)).toEqual({ start: 241, end: 250 });
    expect(windowRange(5, 0, 0, 0)).toEqual({ start: 0, end: 1 });
    expect(windowRange(0, 0, 400)).toEqual({ start: 0, end: 0 });
  });
});
