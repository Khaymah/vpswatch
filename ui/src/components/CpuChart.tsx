import { useEffect, useMemo, useRef, useState, type PointerEvent } from "react";
import type { HostPoint, Incident } from "../lib/types";
import { bucketize, niceMax, type Bucket } from "../lib/series";
import { clock, isOpen, pct } from "../lib/format";

const HEIGHT = 220;
const M = { l: 34, r: 8, t: 8, b: 22 };
const WINDOW_MS = 60 * 60 * 1000;

function useWidth() {
  const ref = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(0);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    setW(el.clientWidth);
    const ro = new ResizeObserver(() => setW(el.clientWidth));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return [ref, w] as const;
}

interface Layer {
  key: "busy" | "iowait" | "steal";
  label: string;
  color: string;
}

const LAYERS: Layer[] = [
  { key: "busy", label: "Busy", color: "var(--cat-cpu)" },
  { key: "iowait", label: "I/O wait", color: "var(--cat-iowait)" },
  { key: "steal", label: "Steal", color: "var(--cat-steal)" },
];

export function CpuChart({ points, incidents }: { points: HostPoint[]; incidents: Incident[] }) {
  const [ref, width] = useWidth();
  const [hover, setHover] = useState<number | null>(null);

  const last = points.length > 0 ? new Date(points[points.length - 1]!.at).getTime() : Date.now();
  const from = last - WINDOW_MS;
  const plotW = Math.max(0, width - M.l - M.r);
  const plotH = HEIGHT - M.t - M.b;

  const buckets = useMemo(() => bucketize(points, from, last, Math.max(1, Math.floor(plotW / 3))), [points, from, last, plotW]);
  const peak = buckets.reduce((m, b) => Math.max(m, b.busy + b.iowait + b.steal), 0);
  const yMax = niceMax(peak);

  const x = (t: number) => M.l + ((t - from) / WINDOW_MS) * plotW;
  const y = (v: number) => M.t + plotH - (v / yMax) * plotH;

  const areas = LAYERS.map((layer, li) => {
    const lower = (b: Bucket) => LAYERS.slice(0, li).reduce((s, l) => s + b[l.key], 0);
    if (buckets.length < 2) return { layer, d: "" };
    const top = buckets.map((b) => `${x(b.t).toFixed(1)},${y(lower(b) + b[layer.key]).toFixed(1)}`);
    const bottom = [...buckets].reverse().map((b) => `${x(b.t).toFixed(1)},${y(lower(b)).toFixed(1)}`);
    return { layer, d: `M${top.join("L")}L${bottom.join("L")}Z` };
  });

  const stepMin = plotW < 480 ? 20 : 10;
  const ticks: number[] = [];
  const firstTick = Math.ceil(from / (stepMin * 60000)) * stepMin * 60000;
  for (let t = firstTick; t <= last; t += stepMin * 60000) ticks.push(t);

  const windows = incidents.flatMap((i) => {
    const s = new Date(i.started_at).getTime();
    const e = isOpen(i) ? last : new Date(i.ended_at).getTime();
    if (e < from || s > last) return [];
    return [{ id: i.id, x1: Math.max(M.l, x(s)), x2: Math.min(M.l + plotW, x(e)) }];
  });

  const shown = hover !== null ? buckets[hover] : buckets[buckets.length - 1];

  const onMove = (e: PointerEvent<SVGRectElement>) => {
    if (buckets.length === 0) return;
    const rect = e.currentTarget.getBoundingClientRect();
    const px = e.clientX - rect.left + M.l;
    let best = 0;
    let bd = Infinity;
    buckets.forEach((b, i) => {
      const d = Math.abs(x(b.t) - px);
      if (d < bd) {
        bd = d;
        best = i;
      }
    });
    setHover(best);
  };

  const hb = hover !== null ? buckets[hover] : undefined;

  return (
    <>
      <div className="chart-readout" aria-live="off">
        {shown ? (
          <>
            <b className="num">{clock(new Date(shown.t).toISOString())}</b>
            <span className="num">Active <b>{pct(shown.busy + shown.iowait + shown.steal)}</b></span>
            <span className="num">Busy {pct(shown.busy)}</span>
            <span className="num">I/O wait {pct(shown.iowait)}</span>
            <span className="num">Steal {pct(shown.steal)}</span>
          </>
        ) : (
          <span>Hover the chart for values</span>
        )}
      </div>
      <div className="chart-wrap" ref={ref}>
        {width > 0 && (
          <svg viewBox={`0 0 ${width} ${HEIGHT}`} role="img" aria-label={`CPU active percent over the last 60 minutes, peak ${pct(peak)}`}>
            <g className="chart-grid">
              {[0, yMax / 2, yMax].map((v) => (
                <line key={v} x1={M.l} x2={M.l + plotW} y1={y(v)} y2={y(v)} />
              ))}
            </g>
            {windows.map((w) => (
              <g key={w.id}>
                <rect x={w.x1} y={M.t} width={Math.max(2, w.x2 - w.x1)} height={plotH} fill="var(--accent-coral)" opacity={0.16} />
                <rect x={w.x1} y={M.t} width={Math.max(2, w.x2 - w.x1)} height={2} fill="var(--accent-coral)" />
              </g>
            ))}
            {areas.map((a) => a.d && <path key={a.layer.key} d={a.d} fill={a.layer.color} opacity={0.85} />)}
            <g className="chart-axis">
              {[0, yMax / 2, yMax].map((v) => (
                <text key={v} x={M.l - 6} y={y(v) + 3} textAnchor="end">{`${Math.round(v)}%`}</text>
              ))}
              {ticks.map((t) => (
                <text key={t} x={x(t)} y={HEIGHT - 6} textAnchor="middle">{clock(new Date(t).toISOString()).slice(0, 5)}</text>
              ))}
            </g>
            {hb && <line x1={x(hb.t)} x2={x(hb.t)} y1={M.t} y2={M.t + plotH} stroke="var(--text-secondary)" strokeDasharray="3 3" />}
            <rect x={M.l} y={M.t} width={plotW} height={plotH} fill="transparent" onPointerMove={onMove} onPointerLeave={() => setHover(null)} />
          </svg>
        )}
      </div>
      <div className="legend">
        {LAYERS.map((l) => (
          <span key={l.key} style={{ color: l.color }}>
            <i />
            <em style={{ color: "var(--text-secondary)", fontStyle: "normal" }}>{l.label}</em>
          </span>
        ))}
        <span style={{ color: "var(--accent-coral)" }}>
          <i style={{ opacity: 0.4 }} />
          <em style={{ color: "var(--text-secondary)", fontStyle: "normal" }}>Incident</em>
        </span>
      </div>
    </>
  );
}
