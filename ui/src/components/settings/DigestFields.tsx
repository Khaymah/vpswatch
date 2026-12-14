import { Check, Field } from "./Field";
import { DEFAULTS } from "../../lib/settings";
import { hourLabel, weekdayName } from "../../lib/format";
import { t } from "../../i18n";

interface Digest {
  digestEnabled: boolean;
  weekday: string;
  hour: string;
}

const DAYS = [0, 1, 2, 3, 4, 5, 6];
const HOURS = Array.from({ length: 24 }, (_, i) => i);

export function DigestFields({ value, onChange }: { value: Digest; onChange: (p: Partial<Digest>) => void }) {
  return (
    <div className="form-grid">
      <div className="field span-2">
        <Check checked={value.digestEnabled} onChange={(v) => onChange({ digestEnabled: v })}>
          {t("settings.digestOn")}
        </Check>
        <span className="field-help">{t("settings.digestHelp")}</span>
      </div>
      <Field label={t("settings.digestDay")} def={weekdayName(DEFAULTS.weekday)}>
        {(p) => (
          <select {...p} className="input" value={value.weekday} disabled={!value.digestEnabled} onChange={(e) => onChange({ weekday: e.target.value })}>
            {DAYS.map((n) => (
              <option key={n} value={n}>
                {weekdayName(n)}
              </option>
            ))}
          </select>
        )}
      </Field>
      <Field label={t("settings.digestHour")} def={hourLabel(DEFAULTS.hour)}>
        {(p) => (
          <select {...p} className="input" dir="ltr" value={value.hour} disabled={!value.digestEnabled} onChange={(e) => onChange({ hour: e.target.value })}>
            {HOURS.map((n) => (
              <option key={n} value={n}>
                {hourLabel(n)}
              </option>
            ))}
          </select>
        )}
      </Field>
    </div>
  );
}
