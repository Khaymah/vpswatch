import { countForm, locale, t, type Key } from "../i18n";

const ALIASES: Record<string, string> = {
  "@hourly": "0 * * * *",
  "@daily": "0 0 * * *",
  "@weekly": "0 0 * * 0",
  "@monthly": "0 0 1 * *",
};

const WHOLE = /^\d{1,2}$/;
const STEP = /^\*\/(\d{1,2})$/;

function whole(field: string, lo: number, hi: number): number | null {
  if (!WHOLE.test(field)) return null;
  const n = Number(field);
  return n >= lo && n <= hi ? n : null;
}

function weekday(n: number): string {
  return new Date(Date.UTC(2024, 0, 7 + (n % 7))).toLocaleDateString(locale(), { weekday: "long", timeZone: "UTC" });
}

function minutes(n: number): string {
  return t(`rel.cron.min.${countForm(n)}` as Key, { n });
}

export function describeCron(spec: string): string | null {
  const trimmed = spec.trim();
  if (trimmed === "@reboot") return t("cron.reboot");
  const fields = (ALIASES[trimmed] ?? trimmed).split(/\s+/);
  if (fields.length !== 5) return null;
  const [min, hour, dom, mon, dow] = fields as [string, string, string, string, string];
  if (mon !== "*") return null;
  const step = STEP.exec(min);
  if (step && hour === "*" && dom === "*" && dow === "*") {
    const n = Number(step[1]);
    return n >= 1 && n <= 59 ? minutes(n) : null;
  }
  if (min === "*" && hour === "*" && dom === "*" && dow === "*") return minutes(1);
  const m = whole(min, 0, 59);
  if (m === null) return null;
  if (hour === "*" && dom === "*" && dow === "*") return m === 0 ? t("cron.hourly") : t("cron.hourlyAt", { m });
  const h = whole(hour, 0, 23);
  if (h === null) return null;
  const time = `${h}:${String(m).padStart(2, "0")}`;
  if (dom === "*" && dow === "*") return t("cron.daily", { time });
  if (dom === "*") {
    const d = whole(dow, 0, 7);
    return d === null ? null : t("cron.weekly", { day: weekday(d), time });
  }
  if (dow !== "*") return null;
  const day = whole(dom, 1, 31);
  if (day === null) return null;
  return day === 1 ? t("cron.monthlyFirst", { time }) : t("cron.monthly", { d: day, time });
}
