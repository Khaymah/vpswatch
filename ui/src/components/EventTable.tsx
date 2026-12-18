import { t } from "../i18n";
import { EventDetail, EventTarget, SeverityBadge, eventTime, kindLabel } from "./EventParts";
import type { VpsEvent } from "../lib/types";

export function EventTable({ rows }: { rows: VpsEvent[] }) {
  return (
    <div className="table-wrap">
      <table className="table ev-table">
        <thead>
          <tr>
            <th>{t("tech.when")}</th>
            <th>{t("tech.severity")}</th>
            <th>{t("tech.kind")}</th>
            <th>{t("tech.detail")}</th>
            <th>{t("tech.target")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((e) => (
            <tr key={e.id}>
              <td className="num ev-when">{eventTime(e.at, false)}</td>
              <td><SeverityBadge severity={e.severity} /></td>
              <td><span className="ev-clip">{kindLabel(e.kind)}</span></td>
              <td><span className="ev-clip"><EventDetail e={e} /></span></td>
              <td><span className="ev-clip">{e.group_key || e.path ? <EventTarget e={e} /> : <span className="muted">–</span>}</span></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
