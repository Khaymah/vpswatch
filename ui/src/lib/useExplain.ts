import { useCallback, useState } from "react";
import { dataOf } from "./feed";
import { useSettingsView } from "./hooks";
import type { ExplainResult } from "./types";
import { explainInsight } from "./write";
import { useWrite, type WriteState } from "./useWrite";
import { getLang } from "../i18n";

export interface ExplainState {
  available: boolean;
  w: WriteState;
  result: ExplainResult | null;
  ask: () => void;
  close: () => void;
}

export function useExplain(id: string): ExplainState {
  const ai = dataOf(useSettingsView())?.settings.ai;
  const w = useWrite();
  const [result, setResult] = useState<ExplainResult | null>(null);
  const { busy, run, reset } = w;
  const ask = useCallback(() => {
    if (busy) return;
    setResult(null);
    void run(explainInsight(id, getLang())).then((r) => {
      if (r.kind === "ok") setResult(r.data);
    });
  }, [busy, id, run]);
  const close = useCallback(() => {
    setResult(null);
    reset();
  }, [reset]);
  return { available: Boolean(ai?.enabled && ai.key_set), w, result, ask, close };
}
