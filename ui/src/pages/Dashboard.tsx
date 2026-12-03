import { Async } from "../components/Async";
import { Card } from "../components/Card";
import { EventsTimeline } from "../components/EventsTimeline";
import { Icon } from "../components/Icon";
import { KpiRow } from "../components/KpiRow";
import { OverviewCard } from "../components/OverviewCard";
import { CauseBadge, FindingBadge, VERDICT_RANK } from "../components/Parts";
import { PerformanceCard } from "../components/PerformanceCard";
import { TopServicesCard } from "../components/TopServicesCard";
import { Link } from "../lib/router";
import { dataOf } from "../lib/feed";
import { useFindings, useIncidents, useLive } from "../lib/hooks";
import { groupLink } from "../lib/nav";
import { incidentDuration, isOpen, isZeroTime, pct, relative } from "../lib/format";
import type { Incident, Live } from "../lib/types";

const waiting = (l: Live) => isZeroTime(l.at);

function Banner({ incident, stale }: { incident: Incident; stale: boolean }) {
  const top = incident.culprits?.[0];
  return (
    <div className="banner" role="alert">
      <span className="icon-well">
        <Icon name="alert" size={16} />
      </span>
      <div className="banner-text">
        <strong>Incident in progress{stale ? " (last known, agent unreachable)" : ""}</strong>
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
                <Link key={f.id} to={groupLink(f.group_key)} className="row row-incident">
                  <div className="row-main">
                    <span className="row-title" title={f.group_key}>{f.group_key}</span>
                    <span className="row-meta">{f.rule} · {f.evidence}</span>
                  </div>
                  <div className="row-end">
                    <FindingBadge f={f} />
                  </div>
                </Link>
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
      {dataOf(live)?.open_incident && <Banner incident={dataOf(live)!.open_incident!} stale={live.status === "error"} />}
      <Async state={live} isEmpty={waiting} emptyTitle="Waiting for the first sample" emptyHint="The agent has not reported yet." skeletonHeight={190}>
        {(l) => <KpiRow live={l} />}
      </Async>
      <div className="grid grid-2-1">
        <PerformanceCard memTotal={(live.status === "ok" ? live.data : live.status === "error" ? live.data : undefined)?.host.mem.total_bytes ?? 0} />
        <div className="col">
          <Async state={live} isEmpty={waiting} emptyTitle="Waiting for the first sample" skeletonHeight={300}>
            {(l) => <OverviewCard live={l} />}
          </Async>
        </div>
      </div>
      <div className="grid grid-3-2">
        <div className="col">
          <Async state={live} isEmpty={waiting} emptyTitle="Waiting for the first sample" skeletonHeight={260}>
            {(l) => <TopServicesCard live={l} />}
          </Async>
        </div>
        <EventsTimeline />
      </div>
      <div className="grid grid-2">
        <RecentIncidents />
        <Findings />
      </div>
    </>
  );
}
