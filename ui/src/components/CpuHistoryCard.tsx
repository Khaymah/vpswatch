import { t, type Key } from "../i18n";
import { useState } from "react";
import { Async } from "./Async";
import { Card } from "./Card";
import { CpuChart } from "./CpuChart";
import { useCores } from "./CpuPct";
import { RangeSelect } from "./RangeSelect";
import { useIncidents } from "../lib/hooks";
import { RANGE_MS, resolutionNote, useHostSeries, type Range } from "../lib/ranges";

export function CpuHistoryCard({ link = false, compact = false }: { link?: boolean; compact?: boolean }) {
  const [range, setRange] = useState<Range>("1h");
  const series = useHostSeries(range);
  const incidents = useIncidents();
  const list = incidents.status === "ok" ? incidents.data : incidents.status === "error" ? (incidents.data ?? []) : [];
  const cores = useCores();
  const scale = cores > 1 ? t("cpu.scaleNote", { n: cores }) : null;
  const note = series.status === "ok" ? resolutionNote(series.data.resolution_s) : null;
  return (
    <Card
      title={t("cpu.historyTitle", { range: t(`range.${range}` as Key) })}
      icon="cpu"
      accent="blue"
      linkTo={link ? "/cpu" : undefined}
      linkLabel={t("nav.cpu")}
      sub={compact ? [t("cpu.historySub"), scale, note].filter(Boolean).join(" · ") : undefined}
      actions={compact ? <RangeSelect value={range} onChange={setRange} label={t("cpu.rangeLabel")} /> : undefined}
    >
      {!compact && (
        <div className="toolbar">
          <RangeSelect value={range} onChange={setRange} label={t("cpu.rangeLabel")} />
          {note && <span className="res-note">{note}</span>}
          <span className="card-sub">{[t("cpu.historySub"), scale].filter(Boolean).join(" · ")}</span>
        </div>
      )}
      <Async state={series} isEmpty={(s) => !s.points || s.points.length === 0} emptyTitle={t("cpu.collecting")} emptyHint={t("cpu.collectingHint")} skeletonHeight={compact ? 150 : 260}>
        {(s) => <CpuChart points={s.points ?? []} incidents={list} windowMs={RANGE_MS[range]} resolution={s.resolution_s} height={compact ? 150 : 220} />}
      </Async>
    </Card>
  );
}
