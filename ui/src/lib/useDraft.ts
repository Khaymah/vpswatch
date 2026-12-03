import { useState, type Dispatch, type SetStateAction } from "react";

export function useDraft<T>(fresh: T): [T, Dispatch<SetStateAction<T>>, boolean] {
  const key = JSON.stringify(fresh);
  const [base, setBase] = useState(key);
  const [draft, setDraft] = useState(fresh);
  if (base !== key) {
    setBase(key);
    if (JSON.stringify(draft) === base) {
      setDraft(fresh);
      return [fresh, setDraft, false];
    }
  }
  return [draft, setDraft, JSON.stringify(draft) !== key];
}
