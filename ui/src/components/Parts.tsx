import type { Cause } from "../lib/types";
import { clamp, pct } from "../lib/format";

export function Track({ value, color, label }: { value: number; color: string; label?: string }) {
  return (
    <div className="track" style={{ color }} role="img" aria-label={label ?? pct(value)}>
      <i style={{ width: `${clamp(value, 0, 100)}%` }} />
    </div>
  );
}

export interface Segment {
  label: string;
  value: number;
  color: string;
}

export function StackBar({ segments, total }: { segments: Segment[]; total: number }) {
  const sum = total > 0 ? total : 1;
  return (
    <div className="stack" role="img" aria-label={segments.map((s) => `${s.label} ${pct((s.value / sum) * 100)}`).join(", ")}>
      {segments.map((s) => (
        <i key={s.label} style={{ width: `${clamp((s.value / sum) * 100, 0, 100)}%`, color: s.color }} />
      ))}
    </div>
  );
}

export function CauseBadge({ cause }: { cause: Cause }) {
  return (
    <span className="badge" data-tone={cause === "unknown" ? "plain" : cause}>
      {cause}
    </span>
  );
}

export function KindTag({ kind }: { kind: string }) {
  return <span className="kind">{kind}</span>;
}

export function Skeleton({ height }: { height: number }) {
  return <div className="skeleton" style={{ height }} role="status" aria-label="Loading" />;
}
