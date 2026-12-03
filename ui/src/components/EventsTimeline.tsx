import { Async } from "./Async";
import { EventDetail, EventTarget, SeverityBadge, kindLabel } from "./EventParts";
import { useEvents } from "../lib/hooks";
import { relative } from "../lib/format";
import { t } from "../i18n";

export function EventsTimeline({ limit = 8, detail = true, exclude = [] }: { limit?: number; detail?: boolean; exclude?: string[] }) {
  const events = useEvents("24h", 50);
  return (
    <Async state={events} isEmpty={(l) => l.every((e) => exclude.includes(e.kind))} emptyTitle={t("home.recentEmpty")} emptyHint={t("home.recentEmptyHint")} skeletonHeight={200}>
      {(list) => (
        <ol className="timeline">
          {list
            .filter((e) => !exclude.includes(e.kind))
            .sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime())
            .slice(0, limit)
            .map((e) => (
              <li key={e.id} className="tl-item" data-sev={e.severity}>
                <span className="tl-dot" aria-hidden="true" />
                <div className="tl-body">
                  <div className="tl-head">
                    <SeverityBadge severity={e.severity} />
                    <span className="tl-kind">{kindLabel(e.kind)}</span>
                    <span className="row-meta">{relative(e.at)}</span>
                  </div>
                  {detail && <p className="tl-detail"><EventDetail e={e} /></p>}
                  {(e.group_key || e.path) && <p className="row-meta"><EventTarget e={e} /></p>}
                </div>
              </li>
            ))}
        </ol>
      )}
    </Async>
  );
}
