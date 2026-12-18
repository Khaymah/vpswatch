import { createContext, useContext, type ReactNode } from "react";
import { t, type Key } from "../../i18n";
import type { CardState } from "../../lib/posture";

const TONE: Record<CardState, string> = { ok: "ok", attention: "warn", pending: "dead", unknown: "dead" };

export type PostureMode = { mode: "row" | "full"; selected: string; select: (id: string) => void };

export const PostureView = createContext<PostureMode | null>(null);

export function StateBadge({ state }: { state: CardState }) {
  return (
    <span className="badge" data-tone={TONE[state]}>
      {t(`sec.state.${state}` as Key)}
    </span>
  );
}

export function PostureCard({ id, title, state, sentence, children }: { id: string; title: string; state: CardState; sentence: string; children?: ReactNode }) {
  const view = useContext(PostureView);
  if (view?.mode === "row") {
    return (
      <li>
        <button type="button" className="sec-check" data-state={state} aria-current={view.selected === id ? "true" : undefined} aria-controls={`${id}-card`} onClick={() => view.select(id)}>
          <span className="sec-check-head">
            <b>{title}</b>
            <StateBadge state={state} />
          </span>
          <span className="sec-check-sentence">{sentence}</span>
        </button>
      </li>
    );
  }
  if (view && view.selected !== id) return null;
  return (
    <section className="sec-card surface-card" id={`${id}-card`} data-state={state} aria-labelledby={id}>
      <div className="sec-head">
        <h2 id={id}>{title}</h2>
        <StateBadge state={state} />
      </div>
      <p className="sec-sentence">{sentence}</p>
      {children}
    </section>
  );
}
