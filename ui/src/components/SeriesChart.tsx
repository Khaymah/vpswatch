import { useMemo, useState, type PointerEvent } from "react";
import { bucketXY, niceCeil, timeTicks, type XY } from "../lib/series";
import { useWidth } from "../lib/useWidth";
import { clock, dateTime } from "../lib/format";

const M = { l: 44, r: 8, t: 8, b: 22 };

export interface Line {
  key: string;
  label: string;
  color: string;
  data: XY[];
  area?: boolean;
}

interface Props {
  lines: Line[];
  windowMs: number;
  to: number;
  format: (v: number) => string;
  height?: number;
  fixedMax?: number;
  minMax?: number;
  label: string;
  guide?: { value: number; label: string };
}

export function SeriesChart({ lines, windowMs, to, format, height = 170, fixedMax, minMax = 0, label, guide }: Props) {
  const [ref, width] = useWidth();
  const [hover, setHover] = useState<number | null>(null);
  const from = to - windowMs;
  const plotW = Math.max(0, width - M.l - M.r);
  const plotH = height - M.t - M.b;

  const series = useMemo(() => lines.map((l) => ({ ...l, b: bucketXY(l.data, from, to, Math.max(1, Math.floor(plotW / 3))) })), [lines, from, to, plotW]);
  const peak = series.reduce((m, s) => Math.max(m, ...s.b.map((p) => p.v)), guide?.value ?? 0);
  const yMax = fixedMax ?? Math.max(minMax, niceCeil(peak * 1.05));
  const x = (t: number) => M.l + ((t - from) / windowMs) * plotW;
  const y = (v: number) => M.t + plotH - (Math.min(v, yMax) / yMax) * plotH;
  const ticks = timeTicks(from, to, plotW);
  const ref0 = series[0]?.b ?? [];
  const fmtT = (t: number) => (windowMs > 86400000 * 1.2 ? dateTime(new Date(t).toISOString()) : clock(new Date(t).toISOString()));

  const nearest = (b: XY[], t: number) => b.reduce<XY | undefined>((best, p) => (!best || Math.abs(p.t - t) < Math.abs(best.t - t) ? p : best), undefined);
  const ht = hover !== null ? ref0[hover]?.t : ref0[ref0.length - 1]?.t;

  const onMove = (e: PointerEvent<SVGRectElement>) => {
    if (ref0.length === 0) return;
    const px = e.clientX - e.currentTarget.getBoundingClientRect().left + M.l;
    let best = 0;
    let bd = Infinity;
    ref0.forEach((p, i) => {
      const d = Math.abs(x(p.t) - px);
      if (d < bd) {
        bd = d;
        best = i;
      }
    });
    setHover(best);
  };

  return (
    <>
      <div className="chart-readout">
        {ht !== undefined ? (
          <>
            <b className="num">{fmtT(ht)}</b>
            {series.map((s) => {
              const p = nearest(s.b, ht);
              return (
                <span key={s.key} className="num" style={{ color: s.color }}>
                  <em className="legend-text">{s.label}</em> <b>{p ? format(p.v) : "–"}</b>
                </span>
              );
            })}
          </>
        ) : (
          <span>No data in this range</span>
        )}
      </div>
      <div className="chart-wrap" ref={ref} style={{ minHeight: height }}>
        {width > 0 && (
          <svg viewBox={`0 0 ${width} ${height}`} style={{ height }} role="img" aria-label={`${label}, peak ${format(peak)}`}>
            <g className="chart-grid">
              {[0, yMax / 2, yMax].map((v) => (
                <line key={v} x1={M.l} x2={M.l + plotW} y1={y(v)} y2={y(v)} />
              ))}
            </g>
            {guide && (
              <g>
                <line x1={M.l} x2={M.l + plotW} y1={y(guide.value)} y2={y(guide.value)} stroke="var(--accent-coral)" strokeDasharray="4 4" opacity={0.7} />
                <text x={M.l + plotW} y={y(guide.value) - 4} textAnchor="end" fill="var(--accent-coral)" fontSize={10}>{guide.label}</text>
              </g>
            )}
            {series.map((s) => {
              if (s.b.length < 1) return null;
              const pts = s.b.map((p) => `${x(p.t).toFixed(1)},${y(p.v).toFixed(1)}`);
              const first = s.b[0]!;
              const lastP = s.b[s.b.length - 1]!;
              return (
                <g key={s.key}>
                  {s.area && s.b.length > 1 && <path d={`M${pts.join("L")}L${x(lastP.t).toFixed(1)},${y(0)}L${x(first.t).toFixed(1)},${y(0)}Z`} fill={s.color} opacity={0.25} />}
                  {s.b.length > 1 ? <path d={`M${pts.join("L")}`} fill="none" stroke={s.color} strokeWidth={1.6} /> : <circle cx={x(first.t)} cy={y(first.v)} r={2.5} fill={s.color} />}
                </g>
              );
            })}
            <g className="chart-axis">
              {[0, yMax / 2, yMax].map((v) => (
                <text key={v} x={M.l - 6} y={y(v) + 3} textAnchor="end">{format(v)}</text>
              ))}
              {ticks.map((t) => (
                <text key={t.t} x={x(t.t)} y={height - 6} textAnchor="middle">{t.label}</text>
              ))}
            </g>
            {hover !== null && ht !== undefined && <line x1={x(ht)} x2={x(ht)} y1={M.t} y2={M.t + plotH} stroke="var(--text-secondary)" strokeDasharray="3 3" />}
            <rect x={M.l} y={M.t} width={plotW} height={plotH} fill="transparent" onPointerMove={onMove} onPointerLeave={() => setHover(null)} />
          </svg>
        )}
      </div>
      {series.length > 1 && (
        <div className="legend">
          {series.map((s) => (
            <span key={s.key} style={{ color: s.color }}>
              <i />
              <em className="legend-text">{s.label}</em>
            </span>
          ))}
        </div>
      )}
    </>
  );
}
