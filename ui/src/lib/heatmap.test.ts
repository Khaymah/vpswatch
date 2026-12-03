import { describe, expect, it } from "vitest";
import { heatmapRange, heatmapRows, levelOf, weekdayOrder } from "./heatmap";

const grid = (fill: number) => Array.from({ length: 7 }, () => Array.from({ length: 24 }, () => fill));

describe("weekday order", () => {
  it("starts on Saturday for Arabic and Sunday for English", () => {
    expect(weekdayOrder("ar")).toEqual([6, 0, 1, 2, 3, 4, 5]);
    expect(weekdayOrder("en")).toEqual([0, 1, 2, 3, 4, 5, 6]);
  });
});

describe("heatmap cells", () => {
  const values = grid(0);
  const samples = grid(0);
  values[0]![9] = 10;
  samples[0]![9] = 3;
  values[6]![23] = 40;
  samples[6]![23] = 5;
  values[2]![4] = 0;
  samples[2]![4] = 2;

  it("keeps cells without samples as no data, not as zero", () => {
    const rows = heatmapRows(values, samples, "en");
    expect(rows[1]!.cells[0]!.level).toBeNull();
    expect(rows[2]!.cells[4]!.level).toBe(0);
    expect(rows[2]!.cells[4]!.samples).toBe(2);
  });
  it("maps the data index to the language's row order", () => {
    const ar = heatmapRows(values, samples, "ar");
    expect(ar[0]!.day).toBe(6);
    expect(ar[0]!.cells[23]!.value).toBe(40);
    expect(ar[1]!.day).toBe(0);
    const en = heatmapRows(values, samples, "en");
    expect(en[0]!.day).toBe(0);
    expect(en[0]!.cells[9]!.value).toBe(10);
    expect(en[6]!.cells[23]!.level).toBe(4);
  });
  it("takes the legend range from cells that have samples only", () => {
    expect(heatmapRange(values, samples)).toEqual({ min: 0, max: 40, any: true });
    expect(heatmapRange(grid(5), grid(0))).toEqual({ min: 0, max: 0, any: false });
  });
  it("buckets values into five steps and survives a flat range", () => {
    expect([0, 9, 20, 30, 40].map((v) => levelOf(v, 0, 40))).toEqual([0, 1, 2, 3, 4]);
    expect(levelOf(7, 7, 7)).toBe(0);
  });
});
