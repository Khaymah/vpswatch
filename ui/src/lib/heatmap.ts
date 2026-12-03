import type { Lang } from "../i18n";

export const LEVELS = 5;

export function weekdayOrder(lang: Lang): number[] {
  return lang === "ar" ? [6, 0, 1, 2, 3, 4, 5] : [0, 1, 2, 3, 4, 5, 6];
}

export interface Cell {
  day: number;
  hour: number;
  value: number;
  samples: number;
  level: number | null;
}

export function heatmapRange(values: number[][], samples: number[][]): { min: number; max: number; any: boolean } {
  let min = Infinity;
  let max = -Infinity;
  for (let d = 0; d < 7; d += 1) {
    for (let h = 0; h < 24; h += 1) {
      if ((samples[d]?.[h] ?? 0) <= 0) continue;
      const v = values[d]?.[h] ?? 0;
      if (v < min) min = v;
      if (v > max) max = v;
    }
  }
  return max < min ? { min: 0, max: 0, any: false } : { min, max, any: true };
}

export function levelOf(value: number, min: number, max: number): number {
  if (max <= min) return 0;
  const f = (value - min) / (max - min);
  return Math.min(LEVELS - 1, Math.max(0, Math.floor(f * LEVELS)));
}

export function heatmapRows(values: number[][], samples: number[][], lang: Lang): { day: number; cells: Cell[] }[] {
  const { min, max } = heatmapRange(values, samples);
  return weekdayOrder(lang).map((day) => ({
    day,
    cells: Array.from({ length: 24 }, (_, hour) => {
      const n = samples[day]?.[hour] ?? 0;
      const v = values[day]?.[hour] ?? 0;
      return { day, hour, value: v, samples: n, level: n > 0 ? levelOf(v, min, max) : null };
    }),
  }));
}

export function largestShare<T>(rows: T[], by: (r: T) => number): T | undefined {
  return rows.reduce<T | undefined>((best, r) => (best === undefined || by(r) > by(best) ? r : best), undefined);
}
