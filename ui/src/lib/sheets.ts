import { useCallback, useMemo } from "react";
import { useNav } from "./router";

export interface SheetRef {
  kind: string;
  id: string;
}

export const SHEET_MAX = 3;

const KIND = /^[a-z][a-z0-9-]*$/;

function rawParam(search: string): string | null {
  const m = /(?:^\?|&)s=([^&]*)/.exec(search);
  return m ? m[1]! : null;
}

function decode(v: string): string | null {
  try {
    return decodeURIComponent(v);
  } catch {
    return null;
  }
}

export function parseSheets(search: string): SheetRef[] {
  const raw = rawParam(search);
  if (!raw) return [];
  const out: SheetRef[] = [];
  for (const part of raw.split(",")) {
    const at = part.indexOf(":");
    if (at <= 0) continue;
    const kind = part.slice(0, at);
    const id = decode(part.slice(at + 1));
    if (!KIND.test(kind) || !id) continue;
    out.push({ kind, id });
  }
  return out.slice(-SHEET_MAX);
}

export function sheetSearch(search: string, list: SheetRef[]): string {
  const rest = search
    .replace(/^\?/, "")
    .split("&")
    .filter((p) => p !== "" && !p.startsWith("s="));
  if (list.length > 0) rest.push(`s=${list.map((r) => `${r.kind}:${encodeURIComponent(r.id)}`).join(",")}`);
  return rest.length > 0 ? `?${rest.join("&")}` : "";
}

export function pushSheet(list: SheetRef[], ref: SheetRef): SheetRef[] {
  const top = list[list.length - 1];
  if (top && top.kind === ref.kind && top.id === ref.id) return list;
  return [...list, ref].slice(-SHEET_MAX);
}

export function sheetHref(path: string, ref: SheetRef): string {
  return `${path}${sheetSearch("", [ref])}`;
}

export function useSheets() {
  const { loc, navigate } = useNav();
  const stack = useMemo(() => parseSheets(loc.search), [loc.search]);
  const go = useCallback(
    (list: SheetRef[], replace: boolean) =>
      navigate(`${loc.path}${sheetSearch(loc.search, list)}${window.location.hash}`, { replace, keepScroll: true, state: replace ? null : { sheets: list.length } }),
    [loc.path, loc.search, navigate],
  );
  const open = useCallback((kind: string, id: string) => go(pushSheet(stack, { kind, id }), false), [go, stack]);
  const close = useCallback(() => {
    const pushed = (window.history.state as { sheets?: number } | null)?.sheets;
    if (pushed === stack.length && stack.length > 0) window.history.back();
    else go(stack.slice(0, -1), true);
  }, [go, stack]);
  const truncate = useCallback((n: number) => go(stack.slice(0, n), true), [go, stack]);
  const replace = useCallback((list: SheetRef[]) => go(list, true), [go]);
  return { stack, open, close, truncate, replace };
}
