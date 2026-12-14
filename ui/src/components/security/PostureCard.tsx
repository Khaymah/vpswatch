import type { ReactNode } from "react";
import { t, type Key } from "../../i18n";
import type { CardState } from "../../lib/posture";

const TONE: Record<CardState, string> = { ok: "ok", attention: "warn", pending: "dead", unknown: "dead" };

export function StateBadge({ state }: { state: CardState }) {
  return (
    <span className="badge" data-tone={TONE[state]}>
      {t(`sec.state.${state}` as Key)}
    </span>
  );
}

export function PostureCard({ id, title, state, sentence, children }: { id: string; title: string; state: CardState; sentence: string; children?: ReactNode }) {
  return (
    <section className="sec-card surface-card" data-state={state} aria-labelledby={id}>
      <div className="sec-head">
        <h2 id={id}>{title}</h2>
        <StateBadge state={state} />
      </div>
      <p className="sec-sentence">{sentence}</p>
      {children}
    </section>
  );
}
