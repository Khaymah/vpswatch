import { Ltr } from "../Ltr";
import { count, dateTime } from "../../lib/format";
import { t } from "../../i18n";
import type { HourTraffic } from "../../lib/types";

export const TRAFFIC_HOURS = 48;

export function lastHours(list: HourTraffic[]): HourTraffic[] {
  return list.slice(-TRAFFIC_HOURS);
}

export function Traffic({ traffic, bursts }: { traffic: HourTraffic[]; bursts: HourTraffic[] }) {
  const rows = lastHours(traffic);
  const total = rows.reduce((n, r) => n + r.requests, 0);
  const errors = rows.reduce((n, r) => n + r.errors_5xx, 0);
  if (total === 0) return <p className="row-meta">{t("an.trafficNone")}</p>;
  const max = Math.max(1, ...rows.map((r) => r.requests));
  return (
    <>
      <p className="plain-sentence">{t("an.trafficSentence", { n: count(total), e: count(errors) })}</p>
      <div className="tbars" dir="ltr" role="img" aria-label={t("an.trafficSentence", { n: count(total), e: count(errors) })}>
        {rows.map((r) => (
          <i
            key={r.at}
            className="tbar"
            data-err={r.errors_5xx > 0 ? "1" : undefined}
            style={{ height: `${Math.max(r.requests > 0 ? 4 : 0, (r.requests / max) * 100)}%` }}
            title={t("an.trafficBar", { time: dateTime(r.at), n: count(r.requests), e: count(r.errors_5xx) })}
          />
        ))}
      </div>
      <div className="tbars-axis" dir="ltr" aria-hidden="true">
        <span className="num">{dateTime(rows[0]!.at)}</span>
        <span className="num">{dateTime(rows[rows.length - 1]!.at)}</span>
      </div>
      <div className="legend">
        <span style={{ color: "var(--accent-blue)" }}><i /><em className="legend-text">{t("an.legend.req")}</em></span>
        <span style={{ color: "var(--accent-coral)" }}><i /><em className="legend-text">{t("an.legend.err")}</em></span>
      </div>
      {bursts.length > 0 && (
        <>
          <h4 className="section-title">{t("an.bursts")}</h4>
          <ul className="plain-list">
            {bursts.map((b) => (
              <li key={b.at}>
                <span>{t("an.burst", { time: dateTime(b.at), e: count(b.errors_5xx), n: count(b.requests) })}</span>
                <Ltr className="row-meta">{b.errors_5xx}/{b.requests}</Ltr>
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  );
}
