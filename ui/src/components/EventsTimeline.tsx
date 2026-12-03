import { Async } from "./Async";
import { Card } from "./Card";
import { EVENT_KINDS, EventDetail, EventTarget, SeverityBadge } from "./EventParts";
import { useEvents } from "../lib/hooks";
import { relative } from "../lib/format";

export function EventsTimeline() {
  const events = useEvents("24h", 50);
  return (
    <Card title="Recent events" icon="events" linkTo="/events" linkLabel="View all">
      <Async state={events} isEmpty={(l) => l.length === 0} emptyTitle="No events in the last 24h" emptyHint="Incidents, findings, failed units and file changes show up here." skeletonHeight={200}>
        {(list) => (
          <ol className="timeline">
            {[...list]
              .sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime())
              .slice(0, 6)
              .map((e) => (
                <li key={e.id} className="tl-item" data-sev={e.severity}>
                  <span className="tl-dot" aria-hidden="true" />
                  <div className="tl-body">
                    <div className="tl-head">
                      <SeverityBadge severity={e.severity} />
                      <span className="tl-kind">{EVENT_KINDS[e.kind] ?? e.kind}</span>
                      <span className="row-meta num">{relative(e.at)}</span>
                    </div>
                    <p className="tl-detail"><EventDetail e={e} /></p>
                    {(e.group_key || e.path) && <p className="row-meta"><EventTarget e={e} /></p>}
                  </div>
                </li>
              ))}
          </ol>
        )}
      </Async>
    </Card>
  );
}
