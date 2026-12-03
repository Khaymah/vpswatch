import { useEffect, useRef, useState, type FocusEvent } from "react";
import { FindingBadge } from "./Parts";
import { Icon } from "./Icon";
import { Link } from "../lib/router";
import { dataOf } from "../lib/feed";
import { useFindings, useLive } from "../lib/hooks";
import { groupLink } from "../lib/nav";
import { pct, relative } from "../lib/format";

export function Bell() {
  const live = useLive();
  const findings = useFindings();
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const liveData = dataOf(live);
  const findingData = dataOf(findings);
  const incident = liveData?.open_incident;
  const list = findingData ?? [];
  const stale = live.status === "error" || findings.status === "error";
  const unknown = liveData === undefined && findingData === undefined;
  const count = list.length + (incident ? 1 : 0);

  useEffect(() => {
    if (!open) return;
    pop.current?.focus();
    const onDown = (e: MouseEvent) => {
      if (wrap.current && !wrap.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        btn.current?.focus();
      }
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const onBlur = (e: FocusEvent<HTMLDivElement>) => {
    if (open && !wrap.current?.contains(e.relatedTarget as Node | null)) setOpen(false);
  };

  const label = unknown ? "Notifications, status unknown" : `Notifications, ${count} open${stale ? ", may be out of date" : ""}`;

  return (
    <div className="bell-wrap" ref={wrap} onBlur={onBlur}>
      <button ref={btn} type="button" className="icon-btn bell-btn edge-light" aria-label={label} aria-expanded={open} aria-haspopup="dialog" onClick={() => setOpen((v) => !v)}>
        <Icon name="events" size={18} />
        {(unknown || count > 0) && <span className={`bell-count num ${stale ? "is-stale" : ""}`}>{unknown ? "?" : count > 99 ? "99+" : count}</span>}
      </button>
      {open && (
        <div className="bell-pop" ref={pop} tabIndex={-1} role="dialog" aria-label="Open findings and incidents">
          <div className="bell-title">Needs attention</div>
          {stale && (
            <div className="stale" role="status">
              <i className="dot bad" />
              {unknown ? "The agent is unreachable, so the status is unknown." : "The agent is unreachable. Showing the last data received."}
            </div>
          )}
          {unknown ? null : count === 0 ? (
            <div className="state">
              <strong>Nothing open</strong>
              <span>No open incident or finding.</span>
            </div>
          ) : (
            <div className="list">
              {incident && (
                <Link to={`/cpu?incident=${incident.id}`} className="row row-incident is-open" onClick={() => setOpen(false)}>
                  <div className="row-main">
                    <span className="row-title">Incident #{incident.id} in progress</span>
                    <span className="row-meta num">peak {pct(incident.peak_cpu_pct)} · started {relative(incident.started_at)}</span>
                  </div>
                  <div className="row-end"><span className="badge" data-tone="open">open</span></div>
                </Link>
              )}
              {list.slice(0, 8).map((f) => (
                <Link key={f.id} to={groupLink(f.group_key)} className="row row-incident" onClick={() => setOpen(false)}>
                  <div className="row-main">
                    <span className="row-title" title={f.group_key}>{f.group_key}</span>
                    <span className="row-meta">{f.rule} · {f.evidence}</span>
                  </div>
                  <div className="row-end"><FindingBadge f={f} /></div>
                </Link>
              ))}
              {list.length > 8 && <p className="card-sub">and {list.length - 8} more in Services</p>}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
