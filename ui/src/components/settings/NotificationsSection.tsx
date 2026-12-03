import { useState } from "react";
import { Field } from "./Field";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { DigestFields } from "./DigestFields";
import { buildNotify, notifyDraft, type NotifyDraft } from "../../lib/settingsBuild";
import { DEFAULTS, SEVERITY_LIST } from "../../lib/settings";
import { saveSettings } from "../../lib/write";
import { useWrite } from "../../lib/useWrite";
import { t, type Key } from "../../i18n";
import type { SettingsView, Severity } from "../../lib/types";

export function NotificationsSection({ view }: { view: SettingsView }) {
  const latest = view.settings;
  const [d, setD] = useState<NotifyDraft>(() => notifyDraft(latest));
  const w = useWrite();
  const dirty = JSON.stringify(d) !== JSON.stringify(notifyDraft(latest));
  const set = (p: Partial<NotifyDraft>) => {
    w.reset();
    setD({ ...d, ...p });
  };
  const save = async () => {
    const b = buildNotify(latest, d);
    if (!b.ok) return w.reject(t(b.error));
    await w.run(saveSettings(b.settings));
  };
  return (
    <SetCard title={t("settings.notify")} icon="events" help={t("settings.notifyHelp")}>
      <div className="form-grid">
        <Field label={t("settings.minSeverityLabel")} help={t("settings.minSeverityHelp")} def={t(`sev.${DEFAULTS.minSeverity}` as Key)}>
          {(p) => (
            <select {...p} className="input" value={d.minSeverity} onChange={(e) => set({ minSeverity: e.target.value as Severity })}>
              {SEVERITY_LIST.map((s) => (
                <option key={s} value={s}>
                  {t(`sev.${s}` as Key)}
                </option>
              ))}
            </select>
          )}
        </Field>
        <Field label={t("settings.cooldownLabel")} help={t("settings.cooldownHelp")} def={String(DEFAULTS.cooldownMin)}>
          {(p) => <input {...p} className="input" type="number" inputMode="numeric" min={1} max={1440} dir="ltr" value={d.cooldownMin} onChange={(e) => set({ cooldownMin: e.target.value })} />}
        </Field>
        <Field label={t("settings.maxPerHourLabel")} help={t("settings.maxPerHourHelp")} def={String(DEFAULTS.maxPerHour)}>
          {(p) => <input {...p} className="input" type="number" inputMode="numeric" min={1} max={1000} dir="ltr" value={d.maxPerHour} onChange={(e) => set({ maxPerHour: e.target.value })} />}
        </Field>
      </div>
      <h3 className="set-sub">{t("settings.digest")}</h3>
      <DigestFields value={d} onChange={set} />
      <SaveBar w={w} dirty={dirty} onSave={() => void save()} />
    </SetCard>
  );
}
