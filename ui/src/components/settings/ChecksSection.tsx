import { useState } from "react";
import { Check, Field } from "./Field";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { buildChecks, checksDraft, type ChecksDraft } from "../../lib/settingsBuild";
import { saveSettings } from "../../lib/write";
import { useWrite } from "../../lib/useWrite";
import { t } from "../../i18n";
import type { SettingsView } from "../../lib/types";

export function ChecksSection({ view }: { view: SettingsView }) {
  const latest = view.settings;
  const [d, setD] = useState<ChecksDraft>(() => checksDraft(latest));
  const w = useWrite();
  const dirty = JSON.stringify(d) !== JSON.stringify(checksDraft(latest));
  const set = (p: Partial<ChecksDraft>) => {
    w.reset();
    setD({ ...d, ...p });
  };
  const save = async () => {
    const b = buildChecks(latest, d);
    if (!b.ok) return w.reject(t(b.error));
    await w.run(saveSettings(b.settings));
  };
  return (
    <SetCard title={t("settings.checksTitle")} icon="eye" help={t("settings.checksHelp")}>
      <div className="form-grid">
        <div className="field">
          <Check checked={d.sites} onChange={(v) => set({ sites: v })}>
            {t("settings.checksSitesOn")}
          </Check>
          <span className="field-help">{t("settings.checksSitesHelp")}</span>
        </div>
        <Field label={t("settings.backupDirs")} help={t("settings.backupDirsHelp")}>
          {(p) => <textarea {...p} className="input" dir="ltr" rows={3} spellCheck={false} value={d.backupDirs} onChange={(e) => set({ backupDirs: e.target.value })} />}
        </Field>
      </div>
      <SaveBar w={w} dirty={dirty} onSave={() => void save()} />
    </SetCard>
  );
}
