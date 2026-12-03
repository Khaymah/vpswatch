import { t, type Key } from "../i18n";
import { useMemo, useState } from "react";
import { Async } from "../components/Async";
import { Card } from "../components/Card";
import { EVENT_KIND_IDS, EventDetail, EventTarget, SEVERITIES, SeverityBadge, kindLabel } from "../components/EventParts";
import { RangeSelect } from "../components/RangeSelect";
import { useEvents } from "../lib/hooks";
import { dateTime, relative } from "../lib/format";
import type { Range } from "../lib/ranges";
import type { Severity } from "../lib/types";

export function Events() {
  const [range, setRange] = useState<Range>("24h");
  const [kind, setKind] = useState<string>("");
  const [severity, setSeverity] = useState<Severity | null>(null);
  const [query, setQuery] = useState("");
  const events = useEvents(range, 500);

  const all = events.status === "loading" ? [] : (events.status === "ok" ? events.data : (events.data ?? []));
  const rows = useMemo(() => {
    const q = query.trim().toLowerCase();
    return all
      .filter((e) => (kind ? e.kind === kind : true))
      .filter((e) => (severity ? e.severity === severity : true))
      .filter((e) => (q ? `${e.kind} ${e.group_key ?? ""} ${e.path ?? ""} ${e.detail}`.toLowerCase().includes(q) : true))
      .sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime());
  }, [all, kind, severity, query]);

  return (
    <>
      <div className="page-head">
        <p>{t("ev.intro")}</p>
      </div>
      <div className="toolbar">
        <RangeSelect value={range} onChange={setRange} label={t("ev.rangeLabel")} />
        <input className="search" type="search" placeholder={t("ev.search")} aria-label={t("ev.searchLabel")} value={query} onChange={(e) => setQuery(e.target.value)} />
        <label className="chips">
          <span className="chips-label">{t("ev.kind")}</span>
          <select className="search" style={{ flex: "none", height: 34, padding: "0 12px", maxWidth: 200 }} value={kind} onChange={(e) => setKind(e.target.value)} aria-label={t("ev.kindLabel")}>
            <option value="">{t("ev.allKinds")}</option>
            {EVENT_KIND_IDS.map((k) => (
              <option key={k} value={k}>{kindLabel(k)}</option>
            ))}
          </select>
        </label>
        <div className="chips" role="group" aria-label={t("ev.severity")}>
          <span className="chips-label">{t("ev.severity")}</span>
          {SEVERITIES.map((s) => (
            <button key={s} type="button" className="chip" aria-pressed={s === severity} onClick={() => setSeverity(s === severity ? null : s)}>
              {t(`sev.${s}` as Key)}
            </button>
          ))}
        </div>
      </div>
      {all.length >= 500 && (
        <p className="note">{t("ev.limit")}</p>
      )}
      <Card title={t("ev.title")} icon="events" sub={all.length > 0 ? t("tech.ofN", { a: rows.length, b: all.length }) : undefined}>
        <Async state={events} isEmpty={(l) => l.length === 0} emptyTitle={t("ev.empty")} emptyHint={t("ev.emptyHint")} skeletonHeight={300}>
          {() =>
            rows.length === 0 ? (
              <div className="state">
                <strong>{t("ev.noMatch")}</strong>
                <span>{t("ev.noMatchHint")}</span>
              </div>
            ) : (
              <div className="table-wrap">
                <table className="table" style={{ minWidth: 720 }}>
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
                        <td className="num" title={dateTime(e.at)}>
                          {dateTime(e.at)}
                          <span className="cell-sub">{relative(e.at)}</span>
                        </td>
                        <td><SeverityBadge severity={e.severity} /></td>
                        <td>{kindLabel(e.kind)}</td>
                        <td className="wrap-cell"><EventDetail e={e} /></td>
                        <td className="wrap-cell"><EventTarget e={e} />{!e.group_key && !e.path && <span className="muted">–</span>}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )
          }
        </Async>
      </Card>
    </>
  );
}
