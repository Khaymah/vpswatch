import { RANGES, type Range } from "../lib/ranges";

export function RangeSelect({ value, onChange, label = "Time range" }: { value: Range; onChange: (r: Range) => void; label?: string }) {
  return (
    <div className="seg" role="group" aria-label={label}>
      {RANGES.map((r) => (
        <button key={r} type="button" className="seg-btn" aria-pressed={r === value} onClick={() => onChange(r)}>
          {r}
        </button>
      ))}
    </div>
  );
}
