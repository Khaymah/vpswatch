import type { ReactNode } from "react";
import { count } from "../lib/format";

export interface SegOption {
  key: string;
  label: ReactNode;
  n?: number;
}

export function FilterSeg({ label, options, value, onChange }: { label: string; options: SegOption[]; value: string; onChange: (key: string) => void }) {
  return (
    <div className="seg" role="group" aria-label={label}>
      {options.map((o) => (
        <button key={o.key} type="button" className="seg-btn" data-empty={o.n === 0 || undefined} aria-pressed={o.key === value} onClick={() => onChange(o.key)}>
          {o.label}
          {o.n !== undefined && <span className="num"> {count(o.n)}</span>}
        </button>
      ))}
    </div>
  );
}
