import { useMemo, useState } from "react";
import { Async } from "../components/Async";
import { Card } from "../components/Card";
import { EVENT_KINDS, EventDetail, EventTarget, SEVERITIES, SeverityBadge } from "../components/EventParts";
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
        <p>Everything the agent noticed: incidents, findings, failed units and file changes.</p>
      </div>
      <div className="toolbar">
        <RangeSelect value={range} onChange={setRange} label="Events range" />
        <input className="search" type="search" placeholder="Search detail, service or path" aria-label="Search events" value={query} onChange={(e) => setQuery(e.target.value)} />
        <label className="chips">
          <span className="chips-label">Kind</span>
          <select className="search" style={{ flex: "none", height: 34, padding: "0 12px", maxWidth: 200 }} value={kind} onChange={(e) => setKind(e.target.value)} aria-label="Filter by kind">
            <option value="">All kinds</option>
            {Object.entries(EVENT_KINDS).map(([k, l]) => (
              <option key={k} value={k}>{l}</option>
            ))}
          </select>
        </label>
        <div className="chips" role="group" aria-label="Severity">
          <span className="chips-label">Severity</span>
          {SEVERITIES.map((s) => (
            <button key={s} type="button" className="chip" aria-pressed={s === severity} onClick={() => setSeverity(s === severity ? null : s)}>
              {s}
            </button>
          ))}
        </div>
      </div>
      {all.length >= 500 && (
        <p className="note">Showing the newest 500 events. Choose a shorter range or filter to see older ones.</p>
      )}
      <Card title="Events" icon="events" sub={all.length > 0 ? `${rows.length} of ${all.length}` : undefined}>
        <Async state={events} isEmpty={(l) => l.length === 0} emptyTitle="No events in this range" emptyHint="Try a longer range. Events appear when incidents, findings, failed units or file changes happen." skeletonHeight={300}>
          {() =>
            rows.length === 0 ? (
              <div className="state">
                <strong>No event matches</strong>
                <span>Clear the search or filters to see all events.</span>
              </div>
            ) : (
              <div className="table-wrap">
                <table className="table" style={{ minWidth: 720 }}>
                  <thead>
                    <tr>
                      <th>When</th>
                      <th>Severity</th>
                      <th>Kind</th>
                      <th>Detail</th>
                      <th>Target</th>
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
                        <td>{EVENT_KINDS[e.kind] ?? e.kind}</td>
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
