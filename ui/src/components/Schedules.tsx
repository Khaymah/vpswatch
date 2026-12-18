import { t } from "../i18n";
import { Ltr } from "./Ltr";
import { isZeroTime, relative, until } from "../lib/format";
import type { Inventory, JournalState } from "../lib/types";

export function Schedules({ inv, withCron = false, journal }: { inv: Inventory; withCron?: boolean; journal?: JournalState | null }) {
  const timers = inv.timers ?? [];
  const cron = inv.cron ?? [];
  const runs = new Map((journal?.cron_runs ?? []).map((r) => [`${r.user}|${r.schedule}|${r.command}`, r]));
  const lastRun = (c: { user: string; schedule: string; command: string }) => {
    if (!journal?.known) return <span className="muted">{t("logs.cronUnknown")}</span>;
    const r = runs.get(`${c.user}|${c.schedule}|${c.command}`);
    if (!r) return <span className="muted">{t(journal.cron_partial ? "logs.cronUnknown" : "logs.cronNotRun")}</span>;
    return <span title={t("logs.cronRuns", { n: r.runs_24h })}>{relative(r.last_run_at)} · {t("logs.cronRuns", { n: r.runs_24h })}</span>;
  };
  const incomplete = (inv.errors ?? []).length > 0;
  const show = (n: number) => (incomplete && n === 0 ? "?" : String(n));
  const counts = [
    { label: t("health.timers"), v: show(timers.length) },
    { label: t("health.cronEntries"), v: show(cron.length) },
    { label: t("health.pm2"), v: show((inv.pm2 ?? []).length) },
    { label: t("health.vhosts"), v: show((inv.vhosts ?? []).length) },
  ];
  return (
    <>
      <div className="detail-grid" style={{ gridTemplateColumns: "repeat(auto-fit, minmax(120px, 1fr))" }}>
        {counts.map((c) => (
          <div className="stat" key={c.label}>
            <span>{c.label}</span>
            <b className="num">{c.v}</b>
          </div>
        ))}
      </div>
      {incomplete && <p className="note"><b>{t("health.incomplete")}</b> {t("health.incompleteHint")}</p>}
      {withCron && (
        <>
          <h3 className="section-title">{t("health.cronEntries")}</h3>
          {cron.length === 0 ? (
            <p className="plain-sentence">{t("logs.cronNone")}</p>
          ) : (
            <div className="table-wrap">
              <table className="table cron-table">
                <thead>
                  <tr>
                    <th className="ct-when">{t("logs.schedule")}</th>
                    <th className="ct-user">{t("logs.user")}</th>
                    <th>{t("logs.command")}</th>
                    <th className="ct-last">{t("tech.last")}</th>
                  </tr>
                </thead>
                <tbody>
                  {cron.map((c, i) => (
                    <tr key={`${c.source}:${i}`}>
                      <td><Ltr className="mono">{c.schedule}</Ltr></td>
                      <td><span className="ev-clip">{c.user || "–"}</span></td>
                      <td><span className="ev-clip ltr-clip mono">{c.command}</span></td>
                      <td className="num"><span className="ev-clip">{lastRun(c)}</span></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {cron.length > 0 && <p className="row-meta">{journal && !journal.known ? t("logs.journalOff") : t("logs.cronNote")}{journal && journal.cron_unknown > 0 ? ` ${t("logs.cronForeign", { n: journal.cron_unknown })}` : ""}</p>}
          <h3 className="section-title">{t("health.timers")}</h3>
        </>
      )}
      {timers.length === 0 ? (
        <div className="state">
          <strong>{incomplete ? t("health.timersUnknown") : t("health.timersNone")}</strong>
          <span>{incomplete ? t("health.timersFail") : t("health.timersNoneHint")}</span>
        </div>
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>{t("tech.timer")}</th>
                <th>{t("tech.runs")}</th>
                <th>{t("tech.state")}</th>
                <th>{t("tech.next")}</th>
                <th>{t("tech.last")}</th>
              </tr>
            </thead>
            <tbody>
              {timers.map((tm) => (
                <tr key={tm.name}>
                  <td className="cell-key" title={tm.name}>{tm.name}</td>
                  <td className="cell-cmd">{tm.activates}</td>
                  <td>{tm.active_state}</td>
                  <td className="num">{until(tm.next_run_at)}</td>
                  <td className="num">{isZeroTime(tm.last_run_at) ? t("rel.never") : relative(tm.last_run_at as string)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
