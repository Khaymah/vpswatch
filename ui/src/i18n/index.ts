import { useSyncExternalStore } from "react";
import { ar } from "./ar";
import { en } from "./en";

export type Lang = "ar" | "en";
export type Key = keyof typeof ar;

export interface Text {
  ar: string;
  en: string;
}

const STORAGE_KEY = "vpswatch.lang";
const FSI = "\u2068";
const PDI = "\u2069";

function readStored(): Lang {
  try {
    const v = localStorage.getItem(STORAGE_KEY);
    if (v === "ar" || v === "en") return v;
  } catch {
    return "ar";
  }
  return "ar";
}

let lang: Lang = readStored();
const listeners = new Set<() => void>();

function apply() {
  if (typeof document === "undefined") return;
  document.documentElement.lang = lang;
  document.documentElement.dir = lang === "ar" ? "rtl" : "ltr";
}

apply();

export function getLang(): Lang {
  return lang;
}

function remember(next: Lang): void {
  try {
    localStorage.setItem(STORAGE_KEY, next);
  } catch {
    return;
  }
}

export function locale(): string {
  return lang === "ar" ? "ar-EG-u-nu-latn" : "en";
}

export function setLang(next: Lang): void {
  lang = next;
  remember(next);
  apply();
  listeners.forEach((l) => l());
}

export function useLang(): Lang {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    () => lang,
  );
}

export function iso(s: string): string {
  return lang === "ar" ? `${FSI}${s}${PDI}` : s;
}

export function t(key: Key, params?: Record<string, string | number>): string {
  const table: Record<string, string> = lang === "ar" ? ar : en;
  const raw = table[key] ?? (en as Record<string, string>)[key] ?? key;
  if (!params) return raw;
  return raw.replace(/\{(\w+)\}/g, (_m, name: string) => {
    const v = params[name];
    return v === undefined ? "" : iso(String(v));
  });
}

const LATIN_RUN = /(?:\.(?=[A-Za-z0-9]))?[A-Za-z0-9/_@~][A-Za-z0-9/_.:@~%+-]*(?:[ ](?:\.(?=[A-Za-z0-9]))?[A-Za-z0-9/_@~][A-Za-z0-9/_.:@~%+-]*)*/g;

export function isolateLatin(s: string): string {
  return s.replace(LATIN_RUN, (run) => {
    let end = run.length;
    while (end > 1 && (run[end - 1] === "." || run[end - 1] === ":")) end -= 1;
    return `${FSI}${run.slice(0, end)}${PDI}${run.slice(end)}`;
  });
}

export function tx(text: Text | string | null | undefined): string {
  if (!text) return "";
  if (typeof text === "string") return lang === "ar" ? isolateLatin(text) : text;
  const raw = text[lang] || text.en || text.ar || "";
  return lang === "ar" ? isolateLatin(raw) : raw;
}

export type CountForm = "1" | "2" | "few" | "many";

const arPlural = new Intl.PluralRules("ar");

export function countForm(n: number): CountForm {
  if (lang !== "ar") return n === 1 ? "1" : "many";
  switch (arPlural.select(n)) {
    case "one":
      return "1";
    case "two":
      return "2";
    case "few":
      return "few";
    default:
      return "many";
  }
}
