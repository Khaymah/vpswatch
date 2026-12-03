import { t } from "../i18n";
import { useMemo, useState, type PointerEvent } from "react";
import { bucketXY, niceCeil, timeTicks, type XY } from "../lib/series";
import { useWidth } from "../lib/useWidth";
import { clock, dateTime } from "../lib/format";

export interface Line {
  key: string;
  label: string;
  color: string;
  data: XY[];
  area?: boolean;
  axis?: "left" | "right";
}

export interface Win {
  id: number;
  start: number;
  end: number;
}

interface Props {
  lines: Line[];
  windowMs: number;
  to: number;
  format: (v: number) => string;
  formatRight?: (v: number) => string;
  height?: number;
  fixedMax?: number;
  minMax?: number;
  minMaxRight?: number;
  fitY?: boolean;
  label: string;
  guide?: { value: number; label: string };
  windows?: Win[];
}

export function SeriesChart({ lines, windowMs, to, format, formatRight, height = 170, fixedMax, minMax = 0, minMaxRight = 0, fitY = false, label, guide, windows = [] }: Props) {
  const [ref, width] = useWidth();
  const [hover, setHover] = useState<number | null>(null);
  const hasRight = lines.some((l) => l.axis === "right");
  const hasLeft = lines.some((l) => l.axis !== "right");
  const M = { l: hasLeft ? 58 : 8, r: hasRight ? 56 : 8, t: 8, b: 22 };
  const from = to - windowMs;
  const plotW = Math.max(0, width - M.l - M.r);
  const plotH = height - M.t - M.b;

  const series = useMemo(() => lines.map((l) => ({ ...l, b: bucketXY(l.data, from, to, Math.max(1, Math.floor(plotW / 3))) })), [lines, from, to, plotW]);
  const peakOf = (side: "left" | "right") => series.filter((s) => (s.axis === "right") === (side === "right")).reduce((m, s) => Math.max(m, ...s.b.map((p) => p.v)), side === "left" ? (guide?.value ?? 0) : 0);
  const peakL = peakOf("left");
  const peakR = peakOf("right");
  const lowL = Math.min(...series.filter((s) => s.axis !== "right").flatMap((s) => s.b.map((p) => p.v)), peakL);
  const spread = peakL - lowL;
  const pad = spread > 0 ? spread * 0.1 : peakL * 0.1 || 1;
  const minL = fitY ? Math.max(0, lowL - pad) : 0;
  const maxL = fitY ? peakL + pad : (fixedMax ?? Math.max(minMax, niceCeil(peakL * 1.05)));
  const maxR = Math.max(minMaxRight, niceCeil(peakR * 1.05));
  const fmtR = formatRight ?? format;
  const x = (tm: number) => M.l + ((tm - from) / windowMs) * plotW;
  const yL = (v: number) => M.t + plotH - ((Math.min(Math.max(v, minL), maxL) - minL) / (maxL - minL)) * plotH;
  const tickL = (f: number) => minL + (maxL - minL) * f;
  const yR = (v: number) => M.t + plotH - (Math.min(v, maxR) / maxR) * plotH;
  const yFor = (axis?: "left" | "right") => (axis === "right" ? yR : yL);
  const ticks = timeTicks(from, to, plotW);
  const ref0 = series[0]?.b ?? [];
  const fmtT = (tm: number) => (windowMs > 86400000 * 1.2 ? dateTime(new Date(tm).toISOString()) : clock(new Date(tm).toISOString()));

  const nearest = (b: XY[], tm: number) => b.reduce<XY | undefined>((best, p) => (!best || Math.abs(p.t - tm) < Math.abs(best.t - tm) ? p : best), undefined);
  const hovered = hover !== null ? ref0[hover] : undefined;
  const ht = hovered ? hovered.t : ref0[ref0.length - 1]?.t;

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

  const peakText = [hasLeft ? format(peakL) : null, hasRight ? fmtR(peakR) : null].filter(Boolean).join(" and ");

  return (
    <>
      <div className="chart-readout">
        {ht !== undefined ? (
          <>
            <b className="num">{fmtT(ht)}</b>
            {series.map((s) => {
              const p = nearest(s.b, ht);
              const f = s.axis === "right" ? fmtR : format;
              return (
                <span key={s.key} className="num" style={{ color: s.color }}>
                  <em className="legend-text">{s.label}</em> <b>{p ? f(p.v) : "–"}</b>
                </span>
              );
            })}
          </>
        ) : (
          <span>{lines.length === 0 ? t("chart.noSeries") : t("chart.noData")}</span>
        )}
      </div>
      <div className="chart-wrap" ref={ref} style={{ minHeight: height }} dir="ltr">
        {width > 0 && (
          <svg viewBox={`0 0 ${width} ${height}`} style={{ height }} role="img" aria-label={`${label}, peak ${peakText}`}>
            <g className="chart-grid">
              {[0, 0.5, 1].map((f) => (
                <line key={f} x1={M.l} x2={M.l + plotW} y1={yL(tickL(f))} y2={yL(tickL(f))} />
              ))}
            </g>
            {windows.map((w) => {
              const x1 = Math.max(M.l, x(w.start));
              const x2 = Math.min(M.l + plotW, x(w.end));
              if (x2 < M.l || x1 > M.l + plotW) return null;
              return (
                <g key={w.id}>
                  <rect x={x1} y={M.t} width={Math.max(2, x2 - x1)} height={plotH} fill="var(--accent-coral)" opacity={0.14} />
                  <rect x={x1} y={M.t} width={Math.max(2, x2 - x1)} height={2} fill="var(--accent-coral)" />
                </g>
              );
            })}
            {guide && hasLeft && (
              <g>
                <line x1={M.l} x2={M.l + plotW} y1={yL(guide.value)} y2={yL(guide.value)} stroke="var(--accent-coral)" strokeDasharray="4 4" opacity={0.7} />
                <text x={M.l + plotW} y={yL(guide.value) - 4} textAnchor="end" fill="var(--accent-coral)" fontSize={10}>{guide.label}</text>
              </g>
            )}
            {series.map((s) => {
              if (s.b.length < 1) return null;
              const y = yFor(s.axis);
              const pts = s.b.map((p) => `${x(p.t).toFixed(1)},${y(p.v).toFixed(1)}`);
              const base = s.axis === "right" ? 0 : minL;
              const first = s.b[0]!;
              const lastP = s.b[s.b.length - 1]!;
              return (
                <g key={s.key}>
                  {s.area && s.b.length > 1 && <path d={`M${pts.join("L")}L${x(lastP.t).toFixed(1)},${y(base)}L${x(first.t).toFixed(1)},${y(base)}Z`} fill={s.color} opacity={0.2} />}
                  {s.b.length > 1 ? <path d={`M${pts.join("L")}`} fill="none" stroke={s.color} strokeWidth={1.6} /> : <circle cx={x(first.t)} cy={y(first.v)} r={2.5} fill={s.color} />}
                </g>
              );
            })}
            <g className="chart-axis">
              {hasLeft &&
                [0, 0.5, 1].map((f) => (
                  <text key={`l${f}`} x={M.l - 6} y={yL(tickL(f)) + 3} textAnchor="end">{format(tickL(f))}</text>
                ))}
              {hasRight &&
                [0, 0.5, 1].map((f) => (
                  <text key={`r${f}`} x={M.l + plotW + 6} y={yR(maxR * f) + 3} textAnchor="start">{fmtR(maxR * f)}</text>
                ))}
              {ticks.filter((tk) => x(tk.t) < M.l + plotW - 44).map((tk) => (
                <text key={tk.t} x={x(tk.t)} y={height - 6} textAnchor="middle">{tk.label}</text>
              ))}
              <text x={M.l + plotW} y={height - 6} textAnchor="end">{t("chart.now")}</text>
            </g>
            {hovered && ht !== undefined && <line x1={x(ht)} x2={x(ht)} y1={M.t} y2={M.t + plotH} stroke="var(--text-secondary)" strokeDasharray="3 3" />}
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
