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

export function setLang(next: Lang): void {
  lang = next;
  try {
    localStorage.setItem(STORAGE_KEY, next);
  } catch {
    lang = next;
  }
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

const LATIN_RUN = /[A-Za-z0-9/_@~][A-Za-z0-9/_.:@~%+-]*(?:[ ][A-Za-z0-9/_@~][A-Za-z0-9/_.:@~%+-]*)*/g;
const TRAILING = /[.:,;]+$/;

export function isolateLatin(s: string): string {
  return s.replace(LATIN_RUN, (run) => {
    const tail = TRAILING.exec(run)?.[0] ?? "";
    const core = tail ? run.slice(0, -tail.length) : run;
    return `${FSI}${core}${PDI}${tail}`;
  });
}

export function tx(text: Text | null | undefined): string {
  if (!text) return "";
  const raw = text[lang] || text.en || text.ar || "";
  return lang === "ar" ? isolateLatin(raw) : raw;
}

export type CountForm = "1" | "2" | "few" | "many";

export function countForm(n: number): CountForm {
  if (lang !== "ar") return n === 1 ? "1" : "many";
  if (n === 1) return "1";
  if (n === 2) return "2";
  if (n >= 3 && n <= 10) return "few";
  return "many";
}
