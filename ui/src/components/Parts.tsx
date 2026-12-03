import type { Cause, Finding, SignalLevel, Usage, Verdict } from "../lib/types";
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

const USAGE_TONE: Record<Usage, string> = { active: "ok", idle: "idle", orphan: "bad", dead: "dead", unknown: "plain" };
const VERDICT_TONE: Record<Verdict, string> = { ok: "ok", wasteful: "idle", leaking: "bad", starved: "idle", unstable: "bad", unknown: "plain" };

export function UsageBadge({ usage }: { usage: Usage }) {
  return (
    <span className="badge" data-tone={USAGE_TONE[usage]}>
      {usage}
    </span>
  );
}

export function VerdictBadge({ verdict }: { verdict: Verdict }) {
  return (
    <span className="badge" data-tone={VERDICT_TONE[verdict]}>
      {verdict}
    </span>
  );
}

export const VERDICT_RANK: Record<Verdict, number> = { leaking: 0, unstable: 1, starved: 2, wasteful: 3, unknown: 4, ok: 5 };

const LEVEL_TONE: Record<SignalLevel, string> = { normal: "ok", warning: "idle", critical: "bad", unknown: "plain" };

export function LevelBadge({ level }: { level: SignalLevel }) {
  return (
    <span className="badge" data-tone={LEVEL_TONE[level] ?? "plain"}>
      {level}
    </span>
  );
}

export function FindingBadge({ f }: { f: Finding }) {
  if (f.group_key.startsWith("host:")) {
    return (
      <span className="badge" data-tone="bad">
        {f.rule.replace(/_/g, " ")}
      </span>
    );
  }
  return <VerdictBadge verdict={f.verdict} />;
}
