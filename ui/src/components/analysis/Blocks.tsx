import { Ltr } from "../Ltr";
import { TimelineList } from "../EventsTimeline";
import { bytes, futureSpan, hourLabel, isZeroTime, relative, signedBytes, count } from "../../lib/format";
import { largestShare } from "../../lib/heatmap";
import { wasteLabel } from "../../lib/waste";
import { t, tx } from "../../i18n";
import type { AppAnalysis, AppDisk, LogErrorGroup, MemoryTrend, VpsEvent } from "../../lib/types";

export function MemoryBlock({ m }: { m: MemoryTrend }) {
  const days = m.days_until_pressure;
  return (
    <>
      <p className="plain-sentence">{tx(m.text)}</p>
      {m.growing && <p className="plain-sentence">{t("an.memGrowth", { size: bytes(m.growth_bytes_per_day) })}</p>}
      {m.growing && Number.isFinite(days) && days > 0 && <p className="plain-sentence">{t("an.memDays", { span: futureSpan(days * 86400) })}</p>}
    </>
  );
}

function growthSentence(d: AppDisk): string | null {
  if (!d.has_growth) return null;
  if (d.growth_bytes_7d > 0) return t("an.diskGrew", { size: bytes(d.growth_bytes_7d) });
  if (d.growth_bytes_7d < 0) return t("an.diskShrank", { size: bytes(-d.growth_bytes_7d) });
  return t("an.diskSteady");
}

export function DiskBlock({ d }: { d: AppDisk }) {
  const paths = [...(d.paths ?? [])].sort((a, b) => b.bytes - a.bytes);
  const waste = [...(d.waste ?? [])].sort((a, b) => b.bytes - a.bytes);
  if (d.total_bytes <= 0 && paths.length === 0) return <p className="row-meta">{t("an.diskNone")}</p>;
  const growth = growthSentence(d);
  return (
    <>
      <p className="plain-sentence">
        {t("an.diskUses", { size: bytes(d.total_bytes) })}
        {growth ? ` ${growth}` : ""}
      </p>
      {paths.length > 0 && (
        <>
          <h4 className="section-title">{t("an.diskPaths")}</h4>
          <ul className="plain-list">
            {paths.map((p) => (
              <li key={p.path} className="disk-path">
                <span className="disk-path-head">
                  <Ltr className="mono wrap-text">{p.path}</Ltr>
                  <span className="num">
                    {bytes(p.bytes)}
                    {p.has_growth && p.growth_bytes_7d !== 0 ? ` · ${signedBytes(p.growth_bytes_7d)}` : ""}
                  </span>
                </span>
                {(p.top ?? []).length > 0 && (
                  <ul className="disk-subs" aria-label={t("an.diskSubs")}>
                    {(p.top ?? []).map((s) => (
                      <li key={s.name}>
                        <Ltr className="mono">{s.name}/</Ltr>
                        <span className="num">{bytes(s.bytes)}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
      {waste.length > 0 && (
        <>
          <h4 className="section-title">{t("an.diskWaste")}</h4>
          <ul className="plain-list">
            {waste.map((w, i) => (
              <li key={`${w.kind}:${w.path}:${i}`}>
                <span className="waste-main">
                  <span className="badge" data-tone="idle">{wasteLabel(w.kind)}</span>
                  <Ltr className="mono wrap-text">{w.path}</Ltr>
                </span>
                <span className="num">{bytes(w.bytes)}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  );
}

function ErrorHours({ hours }: { hours: { at: string; count: number }[] }) {
  const total = hours.reduce((n, h) => n + h.count, 0);
  const peak = largestShare(hours, (h) => h.count);
  if (total === 0 || !peak) return null;
  return <p className="plain-sentence">{t("an.logHours", { n: count(total), hour: hourLabel(new Date(peak.at).getHours()), m: count(peak.count) })}</p>;
}

export function LogErrors({ groups, hours, none }: { groups: LogErrorGroup[]; hours: { at: string; count: number }[]; none?: string }) {
  if (groups.length === 0) return <p className="row-meta">{none ?? t("an.logsNone")}</p>;
  return (
    <>
      <ErrorHours hours={hours} />
      <ul className="log-errors">
        {groups.map((g, i) => (
          <li key={`${g.source}:${i}`}>
            <span className="badge" data-tone="bad">{t("an.logCount", { n: count(g.count) })}</span>
            <Ltr className="mono log-msg">{g.message}</Ltr>
            <span className="row-meta">
              <Ltr className="mono">{g.source}</Ltr>
              {!isZeroTime(g.last_at) && ` · ${t("an.logLast", { t: relative(g.last_at) })}`}
            </span>
          </li>
        ))}
      </ul>
      <p className="note">{t("an.logsNote")}</p>
    </>
  );
}

export function PHPSlow({ slow }: { slow: NonNullable<AppAnalysis["php_slow"]> }) {
  const top = slow.top ?? [];
  return (
    <>
      <p className="plain-sentence">{t("an.phpSlow", { n: count(slow.count_24h) })}</p>
      {top.length > 0 && (
        <ul className="plain-list">
          {top.map((f) => (
            <li key={f.function}>
              <Ltr className="mono">{f.function}</Ltr>
              <span className="num">{t("an.logCount", { n: count(f.count) })}</span>
            </li>
          ))}
        </ul>
      )}
      <p className="row-meta">{t("an.phpSlowNote")}</p>
    </>
  );
}

export function AppTimeline({ events }: { events: VpsEvent[] }) {
  if (events.length === 0) return <p className="row-meta">{t("an.timelineNone")}</p>;
  const sorted = [...events].sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime());
  return <TimelineList events={sorted} />;
}
