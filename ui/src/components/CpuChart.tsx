import { t, type Key } from "../i18n";
import { useMemo, useState, type PointerEvent } from "react";
import type { HostPoint, Incident } from "../lib/types";
import { bucketize, niceMax, timeTicks, type Bucket } from "../lib/series";
import { useWidth } from "../lib/useWidth";
import { clock, dateTime, isOpen, pct } from "../lib/format";

const M = { l: 34, r: 8, t: 8, b: 22 };

interface Layer {
  key: "busy" | "iowait" | "steal";
  label: Key;
  color: string;
}

const LAYERS: Layer[] = [
  { key: "busy", label: "chart.busy", color: "var(--cat-cpu)" },
  { key: "iowait", label: "chart.iowait", color: "var(--cat-iowait)" },
  { key: "steal", label: "chart.steal", color: "var(--cat-steal)" },
];

interface Props {
  points: HostPoint[];
  incidents: Incident[];
  windowMs: number;
  resolution: number;
  height?: number;
}

export function CpuChart({ points, incidents, windowMs, resolution, height: HEIGHT = 220 }: Props) {
  const [ref, width] = useWidth();
  const [hover, setHover] = useState<number | null>(null);

  const last = points.length > 0 ? new Date(points[points.length - 1]!.at).getTime() : Date.now();
  const from = last - windowMs;
  const plotW = Math.max(0, width - M.l - M.r);
  const plotH = HEIGHT - M.t - M.b;

  const buckets = useMemo(() => bucketize(points, from, last, Math.max(1, Math.floor(plotW / 3))), [points, from, last, plotW]);
  const showMax = resolution > 0;
  const peak = buckets.reduce((m, b) => Math.max(m, b.busy + b.iowait + b.steal, showMax ? b.max : 0), 0);
  const yMax = niceMax(peak);

  const x = (t: number) => M.l + ((t - from) / windowMs) * plotW;
  const y = (v: number) => M.t + plotH - (v / yMax) * plotH;

  const areas = LAYERS.map((layer, li) => {
    const lower = (b: Bucket) => LAYERS.slice(0, li).reduce((s, l) => s + b[l.key], 0);
    if (buckets.length < 2) return { layer, d: "" };
    const top = buckets.map((b) => `${x(b.t).toFixed(1)},${y(lower(b) + b[layer.key]).toFixed(1)}`);
    const bottom = [...buckets].reverse().map((b) => `${x(b.t).toFixed(1)},${y(lower(b)).toFixed(1)}`);
    return { layer, d: `M${top.join("L")}L${bottom.join("L")}Z` };
  });

  const maxLine = showMax && buckets.length > 1 ? `M${buckets.map((b) => `${x(b.t).toFixed(1)},${y(b.max).toFixed(1)}`).join("L")}` : "";
  const ticks = timeTicks(from, last, plotW);

  const windows = incidents.flatMap((i) => {
    const s = new Date(i.started_at).getTime();
    const e = isOpen(i) ? last : new Date(i.ended_at).getTime();
    if (e < from || s > last) return [];
    return [{ id: i.id, x1: Math.max(M.l, x(s)), x2: Math.min(M.l + plotW, x(e)) }];
  });

  const hb = hover !== null ? buckets[hover] : undefined;
  const shown = hb ?? buckets[buckets.length - 1];
  const fmt = (ms: number) => (windowMs > 86400000 * 1.2 ? dateTime(new Date(ms).toISOString()) : clock(new Date(ms).toISOString()));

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

  const rangeLabel = windowMs >= 86400000 ? t("chart.days", { n: Math.round(windowMs / 86400000) }) : t("chart.hours", { n: Math.round(windowMs / 3600000) });

  return (
    <>
      <div className="chart-readout" aria-live="off">
        {shown ? (
          <>
            <b className="num">{fmt(shown.t)}</b>
            <span className="num">{t("chart.active")} <b>{pct(shown.busy + shown.iowait + shown.steal)}</b></span>
            <span className="num">{t("chart.busy")} {pct(shown.busy)}</span>
            <span className="num">{t("chart.iowait")} {pct(shown.iowait)}</span>
            <span className="num">{t("chart.steal")} {pct(shown.steal)}</span>
            {showMax && <span className="num">{t("chart.max")} {pct(shown.max)}</span>}
          </>
        ) : (
          <span>{t("chart.hover")}</span>
        )}
      </div>
      <div className="chart-wrap" ref={ref} dir="ltr" style={{ minHeight: HEIGHT }}>
        {width > 0 && (
          <svg viewBox={`0 0 ${width} ${HEIGHT}`} style={{ height: HEIGHT }} role="img" aria-label={t("chart.cpuAria", { range: rangeLabel, peak: pct(peak) })}>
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
            {maxLine && <path d={maxLine} fill="none" stroke="var(--text-primary)" strokeWidth={1} opacity={0.4} />}
            <g className="chart-axis">
              {[0, yMax / 2, yMax].map((v) => (
                <text key={v} x={M.l - 6} y={y(v) + 3} textAnchor="end">{`${Math.round(v)}%`}</text>
              ))}
              {ticks.filter((tick) => x(tick.t) < M.l + plotW - 44).map((tick) => (
                <text key={tick.t} x={x(tick.t)} y={HEIGHT - 6} textAnchor="middle">{tick.label}</text>
              ))}
              <text x={M.l + plotW} y={HEIGHT - 6} textAnchor="end">{t("chart.now")}</text>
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
            <em className="legend-text">{t(l.label)}</em>
          </span>
        ))}
        {showMax && (
          <span style={{ color: "var(--text-primary)" }}>
            <i style={{ opacity: 0.4, height: 2, borderRadius: 0 }} />
            <em className="legend-text">{t("chart.maxLegend")}</em>
          </span>
        )}
        <span style={{ color: "var(--accent-coral)" }}>
          <i style={{ opacity: 0.4 }} />
          <em className="legend-text">{t("chart.incident")}</em>
        </span>
      </div>
    </>
  );
}
