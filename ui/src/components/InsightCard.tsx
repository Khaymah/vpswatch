import { CopyLine } from "./CopyLine";
import { ExplainBlock, ExplainButton } from "./Explain";
import { IgnoreControl } from "./IgnoreControl";
import { Ltr } from "./Ltr";
import { useExplain } from "../lib/useExplain";
import { useSheets } from "../lib/sheets";
import { bytes, isZeroTime, relative } from "../lib/format";
import { t, tx } from "../i18n";
import type { Insight } from "../lib/types";

export function InsightCard({ insight, compact = false }: { insight: Insight; compact?: boolean }) {
  const items = insight.items ?? [];
  const commands = insight.commands ?? [];
  const technical = insight.technical ?? [];
  const ex = useExplain(insight.id);
  const sheets = useSheets();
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
                  <button type="button" className="link-btn inline" onClick={() => sheets.open("app", it.app_id!)}>
                    <Ltr>{it.subject}</Ltr>
                  </button>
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
      <details className="tech-details">
        <summary>{t("common.details")}</summary>
        {technical.length > 0 && (
          <ul dir="ltr" className="tech-list">
            {technical.map((line, i) => (
              <li key={i}>{line}</li>
            ))}
          </ul>
        )}
        <p className="insight-id">
          {t("insight.id")}: <Ltr className="mono">{insight.id}</Ltr>
        </p>
      </details>
      <div className="insight-tools">
        {!isZeroTime(insight.since) && <footer className="insight-since">{relative(insight.since)}</footer>}
        <ExplainButton ex={ex} />
        <IgnoreControl insightId={insight.id} />
      </div>
      <ExplainBlock ex={ex} />
    </article>
  );
}
