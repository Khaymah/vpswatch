import { useState } from "react";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { buildLanguage } from "../../lib/settingsBuild";
import { saveSettings } from "../../lib/write";
import { useWrite } from "../../lib/useWrite";
import { setLang, t, useLang, type Lang } from "../../i18n";
import type { SettingsView } from "../../lib/types";

const OPTIONS: Lang[] = ["ar", "en"];

export function Seg({ value, onChange, label, disabled }: { value: Lang; onChange: (l: Lang) => void; label: string; disabled?: boolean }) {
  return (
    <div className="seg" role="group" aria-label={label} style={{ alignSelf: "flex-start" }}>
      {OPTIONS.map((o) => (
        <button key={o} type="button" className="seg-btn lang-opt" lang={o} disabled={disabled} aria-pressed={o === value} onClick={() => onChange(o)}>
          {t(`settings.${o}`)}
        </button>
      ))}
    </div>
  );
}

export function LanguageSection({ view, readOnly }: { view: SettingsView; readOnly: boolean }) {
  const ui = useLang();
  const latest = view.settings;
  const [lang, setL] = useState<Lang>(latest.language);
  const w = useWrite();
  const dirty = lang !== latest.language;
  return (
    <SetCard title={t("settings.language")} icon="eye" help={t("settings.languageIntro")}>
      <div className="field">
        <span className="field-label">{t("settings.uiLanguage")}</span>
        <Seg value={ui} onChange={setLang} label={t("settings.uiLanguage")} />
        <span className="field-help">{t("settings.uiLanguageHelp")}</span>
      </div>
      <div className="field">
        <span className="field-label">{t("settings.reportLanguage")}</span>
        <Seg
          value={lang}
          onChange={(l) => {
            w.reset();
            setL(l);
          }}
          label={t("settings.reportLanguage")}
          disabled={readOnly}
        />
        <span className="field-help">{t("settings.reportLanguageHelp")}</span>
      </div>
      {!readOnly && <SaveBar w={w} dirty={dirty} onSave={() => void w.run(saveSettings(buildLanguage(latest, lang)))} />}
    </SetCard>
  );
}
