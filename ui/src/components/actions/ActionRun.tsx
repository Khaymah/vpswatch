import { useState } from "react";
import { Icon } from "../Icon";
import { Ltr } from "../Ltr";
import { WriteNotice } from "../settings/WriteNotice";
import { blockedKey, commandLine, prepareAction, runAction } from "../../lib/actions";
import { useWrite } from "../../lib/useWrite";
import { t } from "../../i18n";
import type { ActionItem, ActionPrepared, ActionRecord, ActionsView } from "../../lib/types";

export function ActionResult({ r }: { r: ActionRecord }) {
  const secs = (r.duration_ms / 1000).toFixed(1);
  return (
    <div className="action-result" data-ok={r.ok} role="status">
      <p>
        <Icon name={r.ok ? "check" : "alert"} size={14} />
        {r.ok ? t("actions.ok", { s: secs }) : r.exit_code > 0 ? t("actions.failedCode", { n: String(r.exit_code) }) : t("actions.failed")}
      </p>
      {r.error && (
        <p className="muted">
          <Ltr>{r.error.replace(/^act: /, "")}</Ltr>
        </p>
      )}
      {r.output && (
        <pre className="action-output" dir="ltr">
          {r.output}
        </pre>
      )}
    </div>
  );
}

export function ActionRun({ item, view, source }: { item: ActionItem; view: ActionsView; source: "dashboard" | "chat" }) {
  const w = useWrite();
  const [prep, setPrep] = useState<ActionPrepared | null>(null);
  const [rec, setRec] = useState<ActionRecord | null>(null);
  const blocked = blockedKey(view);
  if (blocked) return <p className="action-blocked">{t(blocked)}</p>;

  const ask = async () => {
    setRec(null);
    const r = await w.run(prepareAction(item.id));
    if (r.kind === "ok") setPrep(r.data);
  };
  const confirm = async () => {
    if (!prep) return;
    const nonce = prep.nonce;
    setPrep(null);
    const r = await w.run(runAction(item.id, nonce, source));
    if (r.kind === "ok") setRec(r.data);
  };

  return (
    <div className="action-run">
      {prep ? (
        <div className="notice action-confirm" data-tone="warn" role="alertdialog" aria-label={t("actions.confirmTitle")}>
          <p>
            <b>{t("actions.confirmTitle")}</b>
          </p>
          <p className="action-cmd">
            <Ltr className="mono">{commandLine(prep.steps)}</Ltr>
          </p>
          {item.user && <p className="muted">{t("actions.asUser", { u: item.user })}</p>}
          <div className="action-buttons">
            <button type="button" className="btn btn-danger btn-sm" onClick={() => void confirm()}>
              {t("actions.confirm")}
            </button>
            <button type="button" className="btn btn-sm" onClick={() => setPrep(null)}>
              {t("actions.cancel")}
            </button>
          </div>
        </div>
      ) : (
        <button type="button" className="btn btn-sm" disabled={w.busy} aria-busy={w.busy} onClick={() => void ask()}>
          {w.busy ? t("actions.running") : t("actions.run")}
        </button>
      )}
      {rec && <ActionResult r={rec} />}
      <WriteNotice fail={w.fail} />
    </div>
  );
}
