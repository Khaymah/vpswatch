import { Ltr } from "./Ltr";
import { WriteNotice } from "./settings/WriteNotice";
import { explainErrorKey, paragraphs } from "../lib/report";
import type { ExplainState } from "../lib/useExplain";
import { t } from "../i18n";

export function ExplainButton({ ex }: { ex: ExplainState }) {
  if (!ex.available) return null;
  return (
    <button type="button" className="btn btn-ghost edge-light btn-sm" disabled={ex.w.busy} aria-busy={ex.w.busy} onClick={ex.ask}>
      {ex.w.busy ? t("ai.explaining") : t("ai.explain")}
    </button>
  );
}

function ExplainError({ ex }: { ex: ExplainState }) {
  const fail = ex.w.fail;
  const key = fail?.kind === "invalid" ? explainErrorKey(fail.message) : null;
  if (!fail) return null;
  if (!key) return <WriteNotice fail={fail} />;
  return (
    <div className="notice" data-tone="bad" role="alert">
      <p>{t(key)}</p>
    </div>
  );
}

export function ExplainBlock({ ex }: { ex: ExplainState }) {
  if (!ex.available) return null;
  const { result } = ex;
  return (
    <div className="explain-slot" aria-live="polite">
      {ex.w.busy && (
        <p className="explain-busy" role="status">
          {t("ai.explaining")}
        </p>
      )}
      <ExplainError ex={ex} />
      {result && (
        <section className="explain" aria-label={t("ai.blockLabel")}>
          <header className="explain-head">
            <b>{t("ai.disclaimer")}</b>
            {result.cached && (
              <span className="badge" data-tone="idle" title={t("ai.cachedHint")}>
                {t("ai.cached")}
              </span>
            )}
            <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={ex.close}>
              {t("ai.close")}
            </button>
          </header>
          <div className="explain-body" dir="auto">
            {paragraphs(result.text).map((p, i) => (
              <p key={i}>{p}</p>
            ))}
          </div>
          <details className="tech-details">
            <summary>{t("common.details")}</summary>
            <p className="insight-id">
              {t("ai.model")}: <Ltr className="mono">{result.model}</Ltr>
            </p>
          </details>
        </section>
      )}
    </div>
  );
}
