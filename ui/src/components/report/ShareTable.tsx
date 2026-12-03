import { Ltr } from "../Ltr";
import { barWidth, isUnassigned, projectLabel } from "../../lib/report";
import { bytes, count, pct } from "../../lib/format";
import { t } from "../../i18n";
import type { ShareRow } from "../../lib/types";

function Overall({ row, name }: { row: ShareRow; name: string }) {
  return (
    <div className="share">
      <div className="track" role="img" aria-label={t("report.shareOf", { name, pct: pct(row.share_pct) })} style={{ color: "var(--accent-blue)" }}>
        <i style={{ width: `${barWidth(row.share_pct)}%` }} />
      </div>
      <output className="num">{pct(row.share_pct)}</output>
    </div>
  );
}

export function ShareTable({ rows, byProject }: { rows: ShareRow[]; byProject: boolean }) {
  return (
    <div className="table-wrap report-table-wrap">
      <table className="table report-table">
        <thead>
          <tr>
            <th>{t("report.col.name")}</th>
            <th>{t(byProject ? "report.col.apps" : "report.col.project")}</th>
            <th>{t("report.col.share")}</th>
            <th className="r">{t("report.col.cpu")}</th>
            <th className="r">{t("report.col.mem")}</th>
            <th className="r">{t("report.col.disk")}</th>
            <th className="r">{t("report.col.requests")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const name = byProject ? projectLabel(r.name, t("report.noProject")) : r.name;
            return (
            <tr key={`${r.id}:${r.name}`}>
              <th scope="row" className="rt-name" data-label={t("report.col.name")}>
                {byProject ? <bdi>{name}</bdi> : <Ltr>{name}</Ltr>}
              </th>
              <td className="rt-project" data-label={t(byProject ? "report.col.apps" : "report.col.project")}>
                {byProject ? <span className="num">{count(r.apps)}</span> : isUnassigned(r.project) ? <span className="muted">{t("report.noProject")}</span> : <bdi className="proj-chip">{r.project}</bdi>}
              </td>
              <td className="rt-share" data-label={t("report.col.share")}>
                <Overall row={r} name={name} />
              </td>
              <td className="r num" data-label={t("report.col.cpu")}>
                {pct(r.cpu_share_pct)}
                <span className="cell-sub">{t("report.avgCpu", { v: pct(r.avg_cpu_pct) })}</span>
              </td>
              <td className="r num" data-label={t("report.col.mem")}>
                {pct(r.mem_share_pct)}
                <span className="cell-sub">{bytes(r.avg_mem_bytes)}</span>
              </td>
              <td className="r num" data-label={t("report.col.disk")}>
                {pct(r.disk_share_pct)}
                <span className="cell-sub">{bytes(r.disk_bytes)}</span>
              </td>
              <td className="r num" data-label={t("report.col.requests")}>
                {count(r.requests)}
                <span className="cell-sub">{t("report.requestsShare", { pct: pct(r.traffic_share_pct) })}</span>
              </td>
            </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
