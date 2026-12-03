import { Async } from "../components/Async";
import { Card, Kpi } from "../components/Card";
import { CpuHistoryCard } from "../components/CpuHistoryCard";
import { Icon } from "../components/Icon";
import { CauseBadge, KindTag, StackBar, Track, VerdictBadge, VERDICT_RANK } from "../components/Parts";
import { Link } from "../lib/router";
import { EVENT_KINDS, EventDetail, EventTarget, SEVERITY_RANK, SeverityBadge } from "../components/EventParts";
import { useEvents, useFindings, useIncidents, useLive, useMemory } from "../lib/hooks";
import { activePct, busyPct, bytes, incidentDuration, isOpen, isZeroTime, num, pct, relative } from "../lib/format";
import type { Incident, Live } from "../lib/types";

const waiting = (l: Live) => isZeroTime(l.at);

function Banner({ incident }: { incident: Incident }) {
  const top = incident.culprits?.[0];
  return (
    <div className="banner" role="alert">
      <span className="icon-well">
        <Icon name="alert" size={16} />
      </span>
      <div className="banner-text">
        <strong>Incident in progress</strong>
        <span className="num">
          Started {relative(incident.started_at)} · peak {pct(incident.peak_cpu_pct)} · cause {incident.cause}
          {top ? ` · top culprit ${top.group_key}` : ""}
        </span>
      </div>
      <Link to={`/cpu?incident=${incident.id}`} className="btn btn-aurora">
        Investigate
      </Link>
    </div>
  );
}

function Kpis({ live }: { live: Live }) {
  const h = live.host;
  const active = activePct(h.cpu);
  const total = h.mem.total_bytes;
  const used = Math.max(0, total - h.mem.available_bytes);
  const usedPct = total > 0 ? (used / total) * 100 : 0;
  const perCpu = h.cpu_count > 0 ? h.load.load1 / h.cpu_count : 0;
  const psi = [
    { label: "CPU", value: h.pressure.cpu.some_avg10_pct, color: "var(--cat-cpu)" },
    { label: "Mem", value: h.pressure.memory.some_avg10_pct, color: "var(--cat-mem)" },
    { label: "I/O", value: h.pressure.io.some_avg10_pct, color: "var(--cat-iowait)" },
  ];
  return (
    <div className="grid grid-kpi">
      <Kpi title="CPU active" icon="cpu" accent="blue">
        <div className="kpi-value num">{pct(active)}</div>
        <StackBar
          total={100}
          segments={[
            { label: "Busy", value: busyPct(h.cpu), color: "var(--cat-cpu)" },
            { label: "I/O wait", value: h.cpu.iowait_pct, color: "var(--cat-iowait)" },
            { label: "Steal", value: h.cpu.steal_pct, color: "var(--cat-steal)" },
          ]}
        />
        <div className="kpi-foot num">
          <span>Busy <b>{pct(busyPct(h.cpu))}</b></span>
          <span>I/O wait <b>{pct(h.cpu.iowait_pct)}</b></span>
          <span>Steal <b>{pct(h.cpu.steal_pct)}</b></span>
        </div>
      </Kpi>
      <Kpi title="Memory" icon="memory" accent="violet">
        <div className="kpi-value num">
          {bytes(used)}
          <small>/ {bytes(total)}</small>
        </div>
        <Track value={usedPct} color="var(--cat-mem)" label={`Memory used ${pct(usedPct)}`} />
        <div className="kpi-foot num">
          <span>Used <b>{pct(usedPct)}</b></span>
          <span>Available <b>{bytes(h.mem.available_bytes)}</b></span>
        </div>
      </Kpi>
      <Kpi title="Load average" icon="load" accent="blue">
        <div className="kpi-value num">
          {num(h.load.load1)}
          <small>1m</small>
        </div>
        <Track value={perCpu * 100} color={perCpu > 1 ? "var(--cat-steal)" : "var(--cat-cpu)"} label={`Load per CPU ${num(perCpu)}`} />
        <div className="kpi-foot num">
          <span>5m <b>{num(h.load.load5)}</b></span>
          <span>15m <b>{num(h.load.load15)}</b></span>
          <span>{h.cpu_count} CPU{h.cpu_count === 1 ? "" : "s"}</span>
        </div>
      </Kpi>
      <Kpi title="Pressure (10s)" icon="pressure" accent="amber">
        <div>
          {psi.map((p) => (
            <div className="meter" key={p.label}>
              <span>{p.label}</span>
              <Track value={p.value} color={p.color} label={`${p.label} pressure ${pct(p.value)}`} />
              <output className="num">{pct(p.value)}</output>
            </div>
          ))}
        </div>
        <div className="kpi-foot">Share of time tasks stalled (PSI some).</div>
      </Kpi>
    </div>
  );
}

function TopMemory() {
  const mem = useMemory();
  return (
    <Card title="Top memory services" icon="memory" linkTo="/memory" linkLabel="Memory">
      <Async state={mem} isEmpty={(m) => m.total_bytes === 0 || !m.groups || m.groups.length === 0} emptyTitle="No memory data yet" emptyHint="Waiting for the first memory report." skeletonHeight={220}>
        {(m) => {
          const rows = [...(m.groups ?? [])].sort((a, b) => b.mem.anon_bytes - a.mem.anon_bytes).slice(0, 6);
          const max = rows[0]?.mem.anon_bytes || 1;
          return (
            <div className="list">
              {rows.map((g) => (
                <div className="row row-mem" key={g.group_key}>
                  <div className="row-main">
                    <span className="row-title" title={g.group_key}>{g.group_key}</span>
                    <span className="row-meta"><KindTag kind={g.kind} /></span>
                  </div>
                  <div className="row-end">
                    <span className="row-val num">{bytes(g.mem.anon_bytes)}</span>
                    <span className="row-meta num">{pct(g.share_pct)}</span>
                  </div>
                  <Track value={(g.mem.anon_bytes / max) * 100} color="var(--cat-mem)" label={`${g.group_key} anon ${bytes(g.mem.anon_bytes)}`} />
                </div>
              ))}
            </div>
          );
        }}
      </Async>
    </Card>
  );
}

function ServicesSummary({ live }: { live: Live }) {
  const groups = [...(live.groups ?? [])].sort((a, b) => b.cpu_pct - a.cpu_pct).slice(0, 8);
  if (groups.length === 0) {
    return (
      <div className="state">
        <strong>No services detected</strong>
        <span>The agent has not grouped any processes yet.</span>
      </div>
    );
  }
  return (
    <div className="table-wrap">
      <table className="table">
        <thead>
          <tr>
            <th>Service</th>
            <th>Type</th>
            <th className="r">CPU</th>
            <th className="r">Anon memory</th>
            <th>Ports</th>
          </tr>
        </thead>
        <tbody>
          {groups.map((g) => (
            <tr key={g.key}>
              <td className="cell-key" title={g.key}>{g.key}</td>
              <td><KindTag kind={g.kind} /></td>
              <td className="r num">{pct(g.cpu_pct)}</td>
              <td className="r num">{bytes(g.mem.anon_bytes)}</td>
              <td className="num">{g.ports && g.ports.length > 0 ? g.ports.slice(0, 4).join(", ") + (g.ports.length > 4 ? ` +${g.ports.length - 4}` : "") : "–"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function RecentIncidents() {
  const incidents = useIncidents();
  return (
    <Card title="Recent incidents" icon="incident" linkTo="/cpu" linkLabel="CPU Forensics">
      <Async state={incidents} isEmpty={(l) => l.length === 0} emptyTitle="No incidents recorded" emptyHint="CPU has stayed below the detection threshold." skeletonHeight={200}>
        {(list) => (
          <div className="list">
            {list.slice(0, 5).map((i) => {
              const open = isOpen(i);
              const top = i.culprits?.[0];
              return (
                <Link key={i.id} to={`/cpu?incident=${i.id}`} className={`row row-incident ${open ? "is-open" : ""}`}>
                  <div className="row-main">
                    <span className="row-title">{top ? top.group_key : "No culprit identified"}</span>
                    <span className="row-meta num">
                      {relative(i.started_at)} · {incidentDuration(i)}
                    </span>
                  </div>
                  <div className="row-end">
                    <span className="row-val num">{pct(i.peak_cpu_pct)}</span>
                    <span>
                      {open ? <span className="badge" data-tone="open">open</span> : <CauseBadge cause={i.cause} />}
                    </span>
                  </div>
                </Link>
              );
            })}
          </div>
        )}
      </Async>
    </Card>
  );
}

function Findings() {
  const findings = useFindings();
  return (
    <Card title="Findings" icon="alert" linkTo="/services" linkLabel="Services">
      <Async state={findings} isEmpty={(l) => l.length === 0} emptyTitle="No open findings" emptyHint="Nothing needs attention right now. Findings refresh every few minutes." skeletonHeight={160}>
        {(list) => (
          <div className="list">
            {[...list]
              .sort((a, b) => VERDICT_RANK[a.verdict] - VERDICT_RANK[b.verdict])
              .slice(0, 5)
              .map((f) => (
                <Link key={f.id} to={`/services?key=${encodeURIComponent(f.group_key)}`} className="row row-incident">
                  <div className="row-main">
                    <span className="row-title" title={f.group_key}>{f.group_key}</span>
                    <span className="row-meta">{f.rule} · {f.evidence}</span>
                  </div>
                  <div className="row-end">
                    <VerdictBadge verdict={f.verdict} />
                  </div>
                </Link>
              ))}
          </div>
        )}
      </Async>
    </Card>
  );
}

function RecentEvents() {
  const events = useEvents("24h", 50);
  return (
    <Card title="Recent events" icon="events" linkTo="/events" linkLabel="Events">
      <Async state={events} isEmpty={(l) => l.length === 0} emptyTitle="No events in the last 24h" emptyHint="Incidents, findings, failed units and file changes show up here." skeletonHeight={160}>
        {(list) => (
          <div className="list">
            {[...list]
              .sort((a, b) => SEVERITY_RANK[b.severity] - SEVERITY_RANK[a.severity] || new Date(b.at).getTime() - new Date(a.at).getTime())
              .slice(0, 8)
              .map((e) => (
                <div key={e.id} className="row row-event">
                  <div className="row-main">
                    <span className="row-title"><EventDetail e={e} /></span>
                    <span className="row-meta">
                      {EVENT_KINDS[e.kind] ?? e.kind} · {relative(e.at)}
                      {e.group_key || e.path ? " · " : ""}
                      <EventTarget e={e} />
                    </span>
                  </div>
                  <div className="row-end">
                    <SeverityBadge severity={e.severity} />
                  </div>
                </div>
              ))}
          </div>
        )}
      </Async>
    </Card>
  );
}

export function Dashboard() {
  const live = useLive();
  return (
    <>
      {live.status === "ok" && live.data.open_incident && <Banner incident={live.data.open_incident} />}
      <Async state={live} isEmpty={waiting} emptyTitle="Waiting for the first sample" emptyHint="The agent has not reported yet." skeletonHeight={170}>
        {(l) => <Kpis live={l} />}
      </Async>
      <div className="grid grid-2-1">
        <CpuHistoryCard />
        <TopMemory />
      </div>
      <div className="grid grid-3-2">
        <Card title="Services by CPU" icon="services" sub="top 8">
          <Async state={live} isEmpty={waiting} emptyTitle="Waiting for the first sample" skeletonHeight={200}>
            {(l) => <ServicesSummary live={l} />}
          </Async>
        </Card>
        <div className="col">
          <RecentIncidents />
          <Findings />
          <RecentEvents />
        </div>
      </div>
    </>
  );
}
