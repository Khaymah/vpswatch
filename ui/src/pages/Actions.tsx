import { Async } from "../components/Async";
import { Panel } from "../components/Card";
import { CopyLine } from "../components/CopyLine";
import { Ltr } from "../components/Ltr";
import { ActionRun } from "../components/actions/ActionRun";
import { ACTIONS_FILE, VERB_KEY, blockedKey, commandLine } from "../lib/actions";
import { useActions } from "../lib/hooks";
import { relative } from "../lib/format";
import { t } from "../i18n";
import type { ActionRecord, ActionsView } from "../lib/types";

const EXAMPLE = `actions:
  - id: restart-shop
    verb: pm2_restart
    target: shop-api
    user: deploy
    pm2_bin: /home/deploy/.nvm/versions/node/v20.11.0/bin/pm2
  - id: restart-redis
    verb: unit_restart
    target: redis-server.service
  - id: reload-nginx
    verb: nginx_reload`;

function Setup({ v }: { v: ActionsView }) {
  return (
    <Panel title={t("actions.setupTitle")} icon="settings">
      <p>{t("actions.setupBody", { f: ACTIONS_FILE })}</p>
      {v.reason === "invalid" && v.error && (
        <p className="notice" data-tone="bad" role="alert">
          <Ltr>{v.error}</Ltr>
        </p>
      )}
      <pre className="action-output" dir="ltr">
        {EXAMPLE}
      </pre>
      <p>{t("actions.setupCheck")}</p>
      <CopyLine text="sudo vpswatch actions" />
    </Panel>
  );
}

function History({ rows }: { rows: ActionRecord[] }) {
  if (rows.length === 0) {
    return (
      <div className="state">
        <strong>{t("actions.noHistory")}</strong>
      </div>
    );
  }
  return (
    <div className="table-wrap">
      <table className="table">
        <thead>
          <tr>
            <th>{t("actions.colWhen")}</th>
            <th>{t("actions.colAction")}</th>
            <th>{t("actions.colSource")}</th>
            <th>{t("actions.colResult")}</th>
          </tr>
        </thead>
        <tbody>
          {[...rows].reverse().map((r) => (
            <tr key={r.run_id || `${r.id}:${r.start}`}>
              <td className="num">{relative(r.start)}</td>
              <td className="wrap-cell">
                <Ltr className="mono">{r.id}</Ltr>
                {r.target && (
                  <span className="cell-sub">
                    <Ltr>{r.target}</Ltr>
                  </span>
                )}
              </td>
              <td>{t(r.source === "chat" ? "actions.fromChat" : "actions.fromDashboard")}</td>
              <td>
                <span className="badge" data-tone={r.ok ? "ok" : "bad"}>
                  {r.ok ? t("actions.resultOk") : t("actions.resultFail")}
                </span>
                {r.error && (
                  <span className="cell-sub">
                    <Ltr>{r.error.replace(/^act: /, "")}</Ltr>
                  </span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Body({ v }: { v: ActionsView }) {
  const blocked = blockedKey(v);
  return (
    <div className="page-fit actions-page">
      <section className="status-card surface-card" data-level={blocked ? "warning" : "normal"}>
        <p className="status-sentence">{t("actions.intro")}</p>
        {blocked && <p className="status-counts">{t(blocked)}</p>}
      </section>
      {(v.reason === "no_file" || v.reason === "invalid") && <Setup v={v} />}
      {v.items.length > 0 && (
        <Panel title={t("actions.listTitle")} icon="load" sub={t("actions.listSub", { f: ACTIONS_FILE })}>
          <ul className="action-list">
            {v.items.map((a) => (
              <li key={a.id}>
                <div className="action-head">
                  <b>{t(VERB_KEY[a.verb])}</b>
                  {a.target && <Ltr className="mono">{a.target}</Ltr>}
                  <span className="muted mono">
                    <Ltr>{a.id}</Ltr>
                  </span>
                </div>
                <p className="action-cmd">
                  <Ltr className="mono">{commandLine(a.steps)}</Ltr>
                </p>
                <ActionRun item={a} view={v} source="dashboard" />
              </li>
            ))}
          </ul>
        </Panel>
      )}
      <Panel title={t("actions.historyTitle")} icon="events">
        <History rows={v.history} />
      </Panel>
    </div>
  );
}

export function Actions() {
  const state = useActions();
  return (
    <Async state={state} skeletonHeight={300}>
      {(v) => <Body v={v} />}
    </Async>
  );
}
