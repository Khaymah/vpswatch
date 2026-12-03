import { useState } from "react";
import { Async } from "./Async";
import { RangeSelect } from "./RangeSelect";
import { SeriesChart } from "./SeriesChart";
import { bytes, pct } from "../lib/format";
import { RANGE_MS, resolutionNote, useGroupSeries, type Range } from "../lib/ranges";
import { t } from "../i18n";
import type { GroupSeries } from "../lib/types";

function Charts({ series, range }: { series: GroupSeries; range: Range }) {
  const pts = series.points ?? [];
  const to = pts.length > 0 ? new Date(pts[pts.length - 1]!.at).getTime() : Date.now();
  const cpu = pts.map((p) => ({ t: new Date(p.at).getTime(), v: p.cpu_pct }));
  const anon = pts.map((p) => ({ t: new Date(p.at).getTime(), v: p.mem.anon_bytes }));
  return (
    <>
      <h4 className="section-title">{t("app.historyCpu")}</h4>
      <SeriesChart lines={[{ key: "cpu", label: t("app.historyCpu"), color: "var(--cat-cpu)", data: cpu, area: true }]} windowMs={RANGE_MS[range]} to={to} format={(v) => pct(v)} height={140} label={t("app.historyCpu")} />
      <h4 className="section-title">{t("app.historyMem")}</h4>
      <SeriesChart lines={[{ key: "anon", label: t("app.historyMem"), color: "var(--cat-mem)", data: anon, area: true }]} windowMs={RANGE_MS[range]} to={to} format={bytes} height={140} fitY label={t("app.historyMem")} />
    </>
  );
}

export function GroupHistory({ groupKey, historyOff }: { groupKey: string; historyOff: boolean }) {
  const [range, setRange] = useState<Range>("1h");
  const series = useGroupSeries(groupKey, range);
  const note = series.status === "ok" ? resolutionNote(series.data.resolution_s) : null;
  return (
    <>
      <div className="toolbar">
        <RangeSelect value={range} onChange={setRange} />
        {note && <span className="res-note">{note}</span>}
      </div>
      {historyOff ? (
        <div className="state">
          <strong>{t("range.historyOff")}</strong>
        </div>
      ) : (
        <Async state={series} isEmpty={(s) => !s.points || s.points.length === 0} emptyTitle={t("app.noHistory")} emptyHint={t("app.historyEmpty")} skeletonHeight={300}>
          {(s) => <Charts series={s} range={range} />}
        </Async>
      )}
    </>
  );
}
