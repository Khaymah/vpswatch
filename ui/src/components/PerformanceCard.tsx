import { useState } from "react";
import { Async } from "./Async";
import { Card } from "./Card";
import { RangeSelect } from "./RangeSelect";
import { SeriesChart, type Line, type Win } from "./SeriesChart";
import { useIncidents } from "../lib/hooks";
import { isOpen, pct, rate } from "../lib/format";
import { pointActive, pointDiskIo, pointMemPct, pointNet, t, xy } from "../lib/metrics";
import { RANGE_MS, resolutionNote, useHostSeries, type Range } from "../lib/ranges";
import type { HostSeries } from "../lib/types";

type Key = "cpu" | "mem" | "disk" | "net";

const SERIES: { key: Key; label: string; color: string; axis: "left" | "right"; unit: string }[] = [
  { key: "cpu", label: "CPU %", color: "var(--accent-blue)", axis: "left", unit: "%" },
  { key: "mem", label: "Memory %", color: "var(--accent-violet-soft)", axis: "left", unit: "%" },
  { key: "disk", label: "Disk I/O", color: "var(--accent-amber)", axis: "right", unit: "bytes/s" },
  { key: "net", label: "Network", color: "var(--accent-green)", axis: "right", unit: "bytes/s" },
];

function Chart({ series, range, memTotal, on, windows }: { series: HostSeries; range: Range; memTotal: number; on: Set<Key>; windows: Win[] }) {
  const pts = series.points ?? [];
  const to = pts.length > 0 ? t(pts[pts.length - 1]!) : Date.now();
  const data: Record<Key, Line["data"]> = {
    cpu: xy(pts, pointActive),
    mem: xy(pts, (p) => pointMemPct(p, memTotal)),
    disk: xy(pts, pointDiskIo),
    net: xy(pts, pointNet),
  };
  const lines: Line[] = SERIES.filter((s) => on.has(s.key)).map((s) => ({ key: s.key, label: s.label, color: s.color, axis: s.axis, data: data[s.key], area: s.key === "cpu" }));
  return <SeriesChart lines={lines} windowMs={RANGE_MS[range]} to={to} format={(v) => pct(v)} formatRight={rate} fixedMax={100} minMaxRight={1024} height={240} label="Performance" windows={windows} />;
}

export function PerformanceCard({ memTotal }: { memTotal: number }) {
  const [range, setRange] = useState<Range>("1h");
  const [on, setOn] = useState<Set<Key>>(new Set(["cpu", "mem", "disk", "net"]));
  const series = useHostSeries(range);
  const incidents = useIncidents();
  const list = incidents.status === "ok" ? incidents.data : incidents.status === "error" ? (incidents.data ?? []) : [];
  const note = series.status === "ok" ? resolutionNote(series.data.resolution_s) : null;
  const windows: Win[] = list.map((i) => ({ id: i.id, start: new Date(i.started_at).getTime(), end: isOpen(i) ? Date.now() : new Date(i.ended_at).getTime() }));
  const toggle = (k: Key) =>
    setOn((prev) => {
      const next = new Set(prev);
      if (next.has(k)) next.delete(k);
      else next.add(k);
      return next;
    });
  return (
    <Card title="Performance" icon="load">
      <div className="toolbar">
        <RangeSelect value={range} onChange={setRange} label="Performance range" />
        {note && <span className="res-note">{note}</span>}
        <div className="chips" role="group" aria-label="Series">
          {SERIES.map((s) => (
            <button key={s.key} type="button" className="chip chip-series" style={{ color: s.color }} aria-pressed={on.has(s.key)} onClick={() => toggle(s.key)}>
              <i className="dot" />
              <span>{s.label}</span>
            </button>
          ))}
        </div>
      </div>
      <p className="card-sub">
        Left axis: percent (CPU, memory). Right axis: bytes per second (disk read + write, network rx + tx). Shaded bands are incidents.
      </p>
      <Async state={series} isEmpty={(s) => !s.points || s.points.length === 0} emptyTitle="Collecting samples" emptyHint="The chart fills in as the agent records history." skeletonHeight={300}>
        {(s) => <Chart series={s} range={range} memTotal={memTotal} on={on} windows={windows} />}
      </Async>
    </Card>
  );
}
