import { t } from "../i18n";
import { bucketXY, type XY } from "../lib/series";

const W = 200;
const H = 40;

export function Spark({ data, color, label, domain }: { data: XY[]; color: string; label: string; domain?: [number, number] }) {
  if (data.length < 2) return <div className="spark spark-empty" role="img" aria-label={t("spark.collecting", { label })} />;
  const from = data[0]!.t;
  const to = data[data.length - 1]!.t;
  const b = bucketXY(data, from, to + 1, 60);
  if (b.length < 2) return <div className="spark spark-empty" role="img" aria-label={t("spark.collecting", { label })} />;
  const hi = Math.max(...b.map((p) => p.v), 1e-9);
  const lo = Math.min(...b.map((p) => p.v));
  const max = domain ? domain[1] : hi;
  const min = domain ? domain[0] : lo;
  const span = max - min || 1;
  const x = (i: number) => (i / (b.length - 1)) * W;
  const y = (v: number) => H - 3 - ((v - min) / span) * (H - 8);
  const line = b.map((p, i) => `${x(i).toFixed(1)},${y(p.v).toFixed(1)}`).join("L");
  return (
    <svg className="spark" viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={t("spark.range", { label, min: lo.toFixed(1), max: hi.toFixed(1) })}>
      <path d={`M${line}L${W},${H}L0,${H}Z`} fill={color} opacity={0.12} />
      <path d={`M${line}`} fill="none" stroke={color} strokeWidth={1.5} vectorEffect="non-scaling-stroke" />
    </svg>
  );
}
