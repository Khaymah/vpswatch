import { useStatus } from "../lib/hooks";
import { RANGES, type Range } from "../lib/ranges";
import { t, type Key } from "../i18n";

export function RangeSelect({ value, onChange, label }: { value: Range; onChange: (r: Range) => void; label?: string }) {
  const status = useStatus();
  const historyOff = status.status === "ok" && !status.data.has_store;
  return (
    <div className="seg" role="group" aria-label={label ?? t("range.label")}>
      {RANGES.map((r) => {
        const disabled = historyOff && r !== "1h";
        return (
          <button key={r} type="button" className="seg-btn" aria-pressed={r === value} disabled={disabled} title={disabled ? t("range.historyOff") : undefined} onClick={() => onChange(r)}>
            {t(`range.${r}` as Key)}
          </button>
        );
      })}
    </div>
  );
}
