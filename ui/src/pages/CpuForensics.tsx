import { Async } from "../components/Async";
import { Card } from "../components/Card";
import { CpuHistoryCard } from "../components/CpuHistoryCard";
import { CauseBadge, KindTag, StackBar, Track } from "../components/Parts";
import { useNav, useSearchParam } from "../lib/router";
import { useIncident, useIncidents, useLive } from "../lib/hooks";
import { bytes, cmdline, dateTime, incidentDuration, isOpen, pct, relative } from "../lib/format";
import type { Cause, Incident, Live } from "../lib/types";

const CAUSE_COLOR: Record<Cause, string> = {
  cpu: "var(--cat-cpu)",
  iowait: "var(--cat-iowait)",
  steal: "var(--cat-steal)",
  unknown: "var(--text-tertiary)",
};

function IncidentList({ list, selected }: { list: Incident[]; selected: number | null }) {
  const { navigate } = useNav();
  return (
    <div className="list" role="list">
      {list.map((i) => {
        const open = isOpen(i);
        const top = i.culprits?.[0];
        return (
          <button
            key={i.id}
            type="button"
            role="listitem"
            className={`row row-incident-list ${open ? "is-open" : ""}`}
            aria-current={i.id === selected ? "true" : undefined}
            onClick={() => navigate(`/cpu?incident=${i.id}`, { replace: true })}
          >
            <div className="row-main">
              <span className="row-title">{top ? top.group_key : "No culprit identified"}</span>
              <span className="row-meta num">
                #{i.id} · {dateTime(i.started_at)} · {incidentDuration(i)}
              </span>
              <span className="row-meta">
                {open ? <span className="badge" data-tone="open">open</span> : null} <CauseBadge cause={i.cause} />
              </span>
            </div>
            <div className="row-end">
              <span className="row-val num">{pct(i.peak_cpu_pct)}</span>
              <span className="row-meta">peak</span>
            </div>
          </button>
        );
      })}
    </div>
  );
}

function PeakBreakdown({ incident }: { incident: Incident }) {
  const c = incident.at_peak;
  const user = c.user_pct;
  const system = c.system_pct;
  const other = c.nice_pct + c.irq_pct + c.softirq_pct;
  const segments = [
    { label: "User", value: user, color: "var(--accent-blue)" },
    { label: "System", value: system, color: "var(--accent-blue-soft)" },
    { label: "Other busy", value: other, color: "var(--accent-blue-strong)" },
    { label: "I/O wait", value: c.iowait_pct, color: "var(--cat-iowait)" },
    { label: "Steal", value: c.steal_pct, color: "var(--cat-steal)" },
  ];
  return (
    <>
      <StackBar segments={segments} total={100} />
      <div className="legend num">
        {segments.map((s) => (
          <span key={s.label} style={{ color: s.color }}>
            <i />
            <em style={{ color: "var(--text-secondary)", fontStyle: "normal" }}>
              {s.label} {pct(s.value)}
            </em>
          </span>
        ))}
        <span style={{ color: "var(--color-track)" }}>
          <i />
          <em style={{ color: "var(--text-secondary)", fontStyle: "normal" }}>Idle {pct(c.idle_pct)}</em>
        </span>
      </div>
    </>
  );
}

function Detail({ incident }: { incident: Incident }) {
  const open = isOpen(incident);
  const culprits = incident.culprits ?? [];
  const procs = incident.new_procs ?? [];
  const color = CAUSE_COLOR[incident.cause];
  const compare = [
    { label: "Baseline", value: incident.base_cpu_pct, color: "var(--text-tertiary)" },
    { label: "Average", value: incident.avg_cpu_pct, color: "var(--accent-blue)" },
    { label: "Peak", value: incident.peak_cpu_pct, color },
  ];
  return (
    <>
      <div className="page-head">
        <div className="row-main">
          <span className="row-val">Incident #{incident.id}</span>
          <span className="row-meta num">
            {dateTime(incident.started_at)} → {open ? "now" : dateTime(incident.ended_at)} · {incidentDuration(incident)}
          </span>
        </div>
        <span style={{ flex: 1 }} />
        {open && <span className="badge" data-tone="open">open</span>}
        <CauseBadge cause={incident.cause} />
      </div>
      <div className="detail-grid">
        {compare.map((c) => (
          <div className="stat" key={c.label}>
            <span>{c.label}</span>
            <b className="num">{pct(c.value)}</b>
            <Track value={c.value} color={c.color} label={`${c.label} ${pct(c.value)}`} />
          </div>
        ))}
      </div>
      <h3 className="section-title">CPU breakdown at peak</h3>
      <PeakBreakdown incident={incident} />
      <h3 className="section-title">Culprits</h3>
      {culprits.length === 0 ? (
        <div className="state">
          <strong>No culprit identified</strong>
          <span>{incident.cause === "iowait" || incident.cause === "steal" ? "This incident was driven by the host, not by a process." : "No service stood out during this window."}</span>
        </div>
      ) : (
        <div className="culprit-list">
          {culprits.map((c) => (
            <div className="culprit" key={c.group_key}>
              <span className="name" title={c.group_key}>
                {c.group_key} <KindTag kind={c.kind} />
              </span>
              <output className="num">{pct(c.cpu_pct)}</output>
              <output className="num">{pct(c.share_pct)}</output>
              <Track value={c.share_pct} color={color} label={`${c.group_key} share ${pct(c.share_pct)}`} />
            </div>
          ))}
        </div>
      )}
      <h3 className="section-title">New processes in this window</h3>
      {procs.length === 0 ? (
        <div className="state">
          <strong>No new processes recorded</strong>
          <span>Nothing was started during the incident, or it has already been cleaned up.</span>
        </div>
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>PID</th>
                <th>Command</th>
                <th>Started</th>
                <th className="r">CPU</th>
                <th className="r">RSS</th>
              </tr>
            </thead>
            <tbody>
              {procs.map((p) => (
                <tr key={`${p.key.pid}@${p.key.start_time}`}>
                  <td className="num">{p.key.pid}</td>
                  <td>
                    <span className="cell-key">{p.comm}</span>
                    <span className="cell-cmd" style={{ display: "block" }} title={cmdline(p)}>{cmdline(p)}</span>
                  </td>
                  <td className="num">{dateTime(p.started_at)}</td>
                  <td className="r num">{pct(p.cpu_pct)}</td>
                  <td className="r num">{bytes(p.rss_bytes)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

function DetailPanel({ id }: { id: number | null }) {
  const state = useIncident(id);
  if (id === null) {
    return (
      <div className="state">
        <strong>Select an incident</strong>
        <span>Pick one from the list to see its culprits and new processes.</span>
      </div>
    );
  }
  return (
    <Async state={state} skeletonHeight={320}>
      {(i) => <Detail incident={i} />}
    </Async>
  );
}

function LiveProcs({ live }: { live: Live }) {
  const procs = [...(live.procs ?? [])].sort((a, b) => b.cpu_pct - a.cpu_pct).slice(0, 15);
  if (procs.length === 0) {
    return (
      <div className="state">
        <strong>No processes reported</strong>
        <span>Waiting for the next sample.</span>
      </div>
    );
  }
  return (
    <div className="table-wrap">
      <table className="table">
        <thead>
          <tr>
            <th>PID</th>
            <th>Command</th>
            <th>Started</th>
            <th className="r">CPU</th>
            <th className="r">RSS</th>
          </tr>
        </thead>
        <tbody>
          {procs.map((p) => (
            <tr key={`${p.key.pid}@${p.key.start_time}`}>
              <td className="num">{p.key.pid}</td>
              <td>
                <span className="cell-key">{p.comm}</span>
                <span className="cell-cmd" style={{ display: "block" }} title={cmdline(p)}>{cmdline(p)}</span>
              </td>
              <td className="num">{relative(p.started_at)}</td>
              <td className="r num">{pct(p.cpu_pct)}</td>
              <td className="r num">{bytes(p.rss_bytes)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function CpuForensics() {
  const incidents = useIncidents();
  const live = useLive();
  const param = useSearchParam("incident");
  const parsed = param && /^\d+$/.test(param) ? Number.parseInt(param, 10) : NaN;
  const list = incidents.status === "ok" ? incidents.data : incidents.status === "error" ? (incidents.data ?? []) : [];
  const selected = Number.isFinite(parsed) && parsed > 0 ? parsed : (list[0]?.id ?? null);

  return (
    <>
      <div className="page-head">
        <p>Each incident is a CPU spike the agent recorded. Busy time, I/O wait and steal are separated, so you can tell a process burning CPU from a slow disk or a noisy neighbour.</p>
      </div>
      <CpuHistoryCard />
      <div className="grid grid-1-2">
        <Card title="Incidents" icon="incident" sub={list.length > 0 ? `${list.length} recorded` : undefined}>
          <Async state={incidents} isEmpty={(l) => l.length === 0} emptyTitle="No incidents recorded" emptyHint="Nothing has pushed CPU above the detection threshold." skeletonHeight={240}>
            {(l) => <IncidentList list={l} selected={selected} />}
          </Async>
        </Card>
        <Card title="Incident detail" icon="cpu">
          <DetailPanel id={selected} />
        </Card>
      </div>
      <Card title="Top processes now" icon="load" sub="by CPU, live">
        <Async state={live} isEmpty={(l) => l.procs === null || l.procs.length === 0} emptyTitle="No processes reported" skeletonHeight={240}>
          {(l) => <LiveProcs live={l} />}
        </Async>
      </Card>
    </>
  );
}

