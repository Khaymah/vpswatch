import { useCallback, useState } from "react";
import type { WriteFailure, WriteResult } from "./write";

export interface WriteState {
  busy: boolean;
  fail: WriteFailure | null;
  done: boolean;
  run: <T>(p: Promise<WriteResult<T>>) => Promise<WriteResult<T>>;
  reject: (message: string) => void;
  reset: () => void;
}

export function useWrite(): WriteState {
  const [busy, setBusy] = useState(false);
  const [fail, setFail] = useState<WriteFailure | null>(null);
  const [done, setDone] = useState(false);
  const run = useCallback(async <T,>(p: Promise<WriteResult<T>>): Promise<WriteResult<T>> => {
    setBusy(true);
    setFail(null);
    setDone(false);
    const r = await p;
    setBusy(false);
    if (r.kind === "ok") setDone(true);
    else setFail(r);
    return r;
  }, []);
  const reject = useCallback((message: string) => {
    setDone(false);
    setFail({ kind: "invalid", message });
  }, []);
  const reset = useCallback(() => {
    setFail(null);
    setDone(false);
  }, []);
  return { busy, fail, done, run, reject, reset };
}
