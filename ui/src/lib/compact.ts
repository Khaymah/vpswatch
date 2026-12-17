export interface Group<T> {
  key: string;
  items: T[];
}

export const ROW_PX = 40;
export const VIRTUAL_FROM = 200;

export function groupRepeats<T>(items: T[], keyOf: (item: T) => string): Group<T>[] {
  const byKey = new Map<string, Group<T>>();
  const out: Group<T>[] = [];
  for (const item of items) {
    const key = keyOf(item);
    const g = byKey.get(key);
    if (g) {
      g.items.push(item);
      continue;
    }
    const fresh = { key, items: [item] };
    byKey.set(key, fresh);
    out.push(fresh);
  }
  return out;
}

export function windowRange(total: number, scrollTop: number, viewPx: number, overscan = 8): { start: number; end: number } {
  if (total <= 0) return { start: 0, end: 0 };
  const first = Math.floor(Math.max(0, scrollTop) / ROW_PX);
  const visible = Math.ceil(Math.max(viewPx, ROW_PX) / ROW_PX);
  const start = Math.max(0, Math.min(first, total - 1) - overscan);
  const end = Math.min(total, first + visible + overscan);
  return { start, end: Math.max(end, start + 1) };
}
