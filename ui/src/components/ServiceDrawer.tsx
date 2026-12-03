import { useEffect, useRef, useState } from "react";
import { Async } from "./Async";
import { KindTag, UsageBadge, VerdictBadge } from "./Parts";
import { RangeSelect } from "./RangeSelect";
import { SeriesChart } from "./SeriesChart";
import { bytes, pct, relative } from "../lib/format";
import { RANGE_MS, resolutionNote, useGroupSeries, type Range } from "../lib/ranges";
import type { GroupSeries, ServiceReport } from "../lib/types";

function GroupCharts({ series, range }: { series: GroupSeries; range: Range }) {
  const pts = series.points ?? [];
  const to = pts.length > 0 ? new Date(pts[pts.length - 1]!.at).getTime() : Date.now();
  const cpu = pts.map((p) => ({ t: new Date(p.at).getTime(), v: p.cpu_pct }));
  const anon = pts.map((p) => ({ t: new Date(p.at).getTime(), v: p.mem.anon_bytes }));
  return (
    <>
      <h4 className="section-title">CPU</h4>
      <SeriesChart lines={[{ key: "cpu", label: "CPU", color: "var(--cat-cpu)", data: cpu, area: true }]} windowMs={RANGE_MS[range]} to={to} format={(v) => pct(v)} height={140} label="Service CPU percent" />
      <h4 className="section-title">Anon memory</h4>
      <SeriesChart lines={[{ key: "anon", label: "Anon", color: "var(--cat-mem)", data: anon, area: true }]} windowMs={RANGE_MS[range]} to={to} format={bytes} height={140} label="Service anon memory" />
    </>
  );
}

export function ServiceDrawer({ svc, hasStore, onClose }: { svc: ServiceReport; hasStore: boolean | null; onClose: () => void }) {
  const [range, setRange] = useState<Range>("1h");
  const series = useGroupSeries(svc.group_key, range);
  const closeRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    closeRef.current?.focus();
    const on = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", on);
    return () => window.removeEventListener("keydown", on);
  }, [onClose]);

  const findings = svc.findings ?? [];
  const note = series.status === "ok" ? resolutionNote(series.data.resolution_s) : null;

  return (
    <>
      <div className="drawer-scrim" onClick={onClose} />
      <aside className="drawer" role="dialog" aria-modal="true" aria-label={`Service ${svc.group_key}`}>
        <div className="drawer-head">
          <h2>{svc.group_key}</h2>
          <button ref={closeRef} type="button" className="icon-btn" aria-label="Close details" onClick={onClose}>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" aria-hidden="true">
              <path d="M6 6l12 12M18 6L6 18" />
            </svg>
          </button>
        </div>
        <div className="badges">
          <KindTag kind={svc.kind} />
          <UsageBadge usage={svc.usage} />
          <VerdictBadge verdict={svc.verdict} />
          {!svc.running && <span className="badge" data-tone="dead">not running</span>}
        </div>
        <div className="note">
          <b>Usage:</b> {svc.usage_reason || "No reason recorded."}
        </div>
        <div className="detail-grid">
          <div className="stat"><span>CPU now</span><b className="num">{pct(svc.cpu_pct)}</b></div>
          <div className="stat"><span>CPU avg</span><b className="num">{pct(svc.avg_cpu_pct)}</b></div>
          <div className="stat"><span>CPU p95</span><b className="num">{pct(svc.p95_cpu_pct)}</b></div>
          <div className="stat"><span>Anon memory</span><b className="num">{bytes(svc.mem.anon_bytes)}</b></div>
          <div className="stat"><span>Processes</span><b className="num">{svc.proc_count}</b></div>
          <div className="stat"><span>Restarts</span><b className="num">{svc.n_restarts}</b><small>{svc.state ?? ""}</small></div>
        </div>

        <h3 className="section-title">Findings</h3>
        {findings.length === 0 ? (
          <div className="state">
            <strong>No findings</strong>
            <span>No rule has flagged this service.</span>
          </div>
        ) : (
          findings.map((f) => (
            <div className="finding" key={f.id}>
              <div className="finding-head">
                <VerdictBadge verdict={f.verdict} />
                <strong>{f.rule}</strong>
                <span className="row-meta">first seen {relative(f.first_seen)} · last seen {relative(f.last_seen)}</span>
              </div>
              <p>{f.evidence}</p>
              <p className="advice">{f.advice}</p>
            </div>
          ))
        )}

        {(svc.timers?.length ?? 0) > 0 && (
          <>
            <h3 className="section-title">Timers</h3>
            <div className="pill-list">{svc.timers?.map((t) => <span key={t}>{t}</span>)}</div>
          </>
        )}
        {(svc.vhosts?.length ?? 0) > 0 && (
          <>
            <h3 className="section-title">Virtual hosts</h3>
            <div className="pill-list">{svc.vhosts?.map((v) => <span key={v}>{v}</span>)}</div>
          </>
        )}
        {(svc.ports?.length ?? 0) > 0 && (
          <>
            <h3 className="section-title">Ports</h3>
            <div className="pill-list">{svc.ports?.map((p) => <span key={p} className="num">{p}</span>)}</div>
          </>
        )}

        <div className="toolbar">
          <h3 className="section-title" style={{ margin: 0 }}>History</h3>
          <RangeSelect value={range} onChange={setRange} label="Service history range" />
          {note && <span className="res-note">{note}</span>}
        </div>
        {hasStore === false ? (
          <div className="state">
            <strong>History is off</strong>
            <span>The agent runs without a store, so per-service history is not recorded.</span>
          </div>
        ) : (
          <Async state={series} isEmpty={(s) => !s.points || s.points.length === 0} emptyTitle="No history in this range" emptyHint="Nothing has been recorded for this service in this range." skeletonHeight={300}>
            {(s) => <GroupCharts series={s} range={range} />}
          </Async>
        )}
      </aside>
    </>
  );
}
