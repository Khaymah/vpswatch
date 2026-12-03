import { Field } from "./Field";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { buildUpdate } from "../../lib/settingsBuild";
import { DEFAULTS, UPDATE_CHANNELS } from "../../lib/settings";
import { saveSettings } from "../../lib/write";
import { useDraft } from "../../lib/useDraft";
import { useWrite } from "../../lib/useWrite";
import { t, type Key } from "../../i18n";
import type { SettingsData, SettingsView } from "../../lib/types";

export function UpdatesSection({ view }: { view: SettingsView }) {
  const latest = view.settings;
  const [ch, setCh, dirty] = useDraft<SettingsData["update"]["channel"]>(latest.update.channel);
  const w = useWrite();
  return (
    <SetCard title={t("settings.updates")} icon="load" help={t("settings.updatesHelp")}>
      <div className="form-grid">
        <Field label={t("settings.updateChannel")} help={t(`update.help.${ch}` as Key)} def={t(`update.${DEFAULTS.updateChannel}` as Key)}>
          {(p) => (
            <select
              {...p}
              className="input"
              value={ch}
              onChange={(e) => {
                w.reset();
                setCh(e.target.value as typeof ch);
              }}
            >
              {UPDATE_CHANNELS.map((c) => (
                <option key={c} value={c}>
                  {t(`update.${c}` as Key)}
                </option>
              ))}
            </select>
          )}
        </Field>
      </div>
      <SaveBar w={w} dirty={dirty} onSave={() => void w.run(saveSettings(buildUpdate(latest, ch), view.revision))} />
    </SetCard>
  );
}
