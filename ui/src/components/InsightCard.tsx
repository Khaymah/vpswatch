import { CopyLine } from "./CopyLine";
import { Ltr } from "./Ltr";
import { Link } from "../lib/router";
import { appLink } from "../lib/nav";
import { bytes, isZeroTime, relative } from "../lib/format";
import { t, tx } from "../i18n";
import type { Insight } from "../lib/types";

export function InsightCard({ insight, compact = false }: { insight: Insight; compact?: boolean }) {
  const items = insight.items ?? [];
  const commands = insight.commands ?? [];
  const technical = insight.technical ?? [];
  return (
    <article className="insight surface-card" data-sev={insight.severity}>
      <header className="insight-head">
        <span className="insight-sev">{t(`insight.severity.${insight.severity}`)}</span>
        <h3>{tx(insight.title)}</h3>
      </header>
      {!compact && tx(insight.why) && <p className="insight-why">{tx(insight.why)}</p>}
      {tx(insight.action) && (
        <p className="insight-action">
          <b>{t("insight.action")}:</b> {tx(insight.action)}
        </p>
      )}
      {items.length > 0 && (
        <ul className="insight-items" aria-label={t("insight.items")}>
          {items.map((it, i) => (
            <li key={`${it.subject}:${i}`}>
              <span className="item-subject">
                {it.app_id ? (
                  <Link to={appLink(it.app_id)} className="inline-link">
                    <Ltr>{it.subject}</Ltr>
                  </Link>
                ) : (
                  <Ltr>{it.subject}</Ltr>
                )}
              </span>
              <span className="item-detail">{tx(it.detail)}</span>
              {(it.bytes ?? 0) > 0 && <span className="item-bytes num">{bytes(it.bytes ?? 0)}</span>}
            </li>
          ))}
        </ul>
      )}
      {commands.length > 0 && (
        <div className="insight-cmds" aria-label={t("insight.commands")}>
          {commands.map((c, i) => (
            <CopyLine key={`${i}:${c}`} text={c} />
          ))}
        </div>
      )}
      {technical.length > 0 && (
        <details className="tech-details">
          <summary>{t("common.details")}</summary>
          <ul dir="ltr" className="tech-list">
            {technical.map((line, i) => (
              <li key={i}>{line}</li>
            ))}
          </ul>
        </details>
      )}
      {!isZeroTime(insight.since) && <footer className="insight-since">{relative(insight.since)}</footer>}
    </article>
  );
}
