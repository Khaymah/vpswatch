import { useEffect, useRef, useState } from "react";
import { Icon } from "./Icon";
import { VerdictBadge } from "./Parts";
import { Link } from "../lib/router";
import { useFindings, useLive } from "../lib/hooks";
import { groupLink } from "../lib/nav";
import { pct, relative } from "../lib/format";

export function Bell() {
  const live = useLive();
  const findings = useFindings();
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const incident = live.status === "ok" ? live.data.open_incident : undefined;
  const list = findings.status === "ok" ? findings.data : findings.status === "error" ? (findings.data ?? []) : [];
  const count = list.length + (incident ? 1 : 0);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (wrap.current && !wrap.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  return (
    <div className="bell-wrap" ref={wrap}>
      <button type="button" className="icon-btn bell-btn edge-light" aria-label={`Notifications, ${count} open`} aria-expanded={open} aria-haspopup="true" onClick={() => setOpen((v) => !v)}>
        <Icon name="events" size={18} />
        {count > 0 && <span className="bell-count num">{count > 99 ? "99+" : count}</span>}
      </button>
      {open && (
        <div className="bell-pop" role="region" aria-label="Open findings and incidents">
          <div className="bell-title">Needs attention</div>
          {count === 0 ? (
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
                  <div className="row-end"><VerdictBadge verdict={f.verdict} /></div>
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
