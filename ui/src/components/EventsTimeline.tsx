import { Async } from "./Async";
import { EventDetail, EventTarget, SeverityBadge, kindLabel } from "./EventParts";
import { useEvents } from "../lib/hooks";
import { relative } from "../lib/format";
import { t, tx } from "../i18n";
import type { VpsEvent } from "../lib/types";

export function TimelineList({ events, detail = true }: { events: VpsEvent[]; detail?: boolean }) {
  return (
    <ol className="timeline">
      {events.map((e) => {
        const kind = kindLabel(e.kind);
        const repeats = (tx(e.text) || e.detail).trim() === kind.trim();
        return (
          <li key={e.id} className="tl-item" data-sev={e.severity}>
            <span className="tl-dot" aria-hidden="true" />
            <div className="tl-body">
              <div className="tl-head">
                {e.severity !== "info" && <SeverityBadge severity={e.severity} />}
                <span className="tl-kind">{kind}</span>
                <span className="row-meta">{relative(e.at)}</span>
              </div>
              {detail && !repeats && <p className="tl-detail"><EventDetail e={e} /></p>}
              {(e.group_key || e.path) && <p className="row-meta"><EventTarget e={e} /></p>}
            </div>
          </li>
        );
      })}
    </ol>
  );
}

export function EventsTimeline({ limit = 8, detail = true, exclude = [] }: { limit?: number; detail?: boolean; exclude?: string[] }) {
  const events = useEvents("24h", 50);
  return (
    <Async state={events} isEmpty={(l) => l.every((e) => exclude.includes(e.kind))} emptyTitle={t("home.recentEmpty")} emptyHint={t("home.recentEmptyHint")} skeletonHeight={200}>
      {(list) => (
        <TimelineList
          detail={detail}
          events={list
            .filter((e) => !exclude.includes(e.kind))
            .sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime())
            .slice(0, limit)}
        />
      )}
    </Async>
  );
}
