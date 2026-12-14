import { Field } from "./Field";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { buildFiles, filesDraft, type FilesDraft } from "../../lib/settingsBuild";
import { DEFAULTS } from "../../lib/settings";
import { saveSettings } from "../../lib/write";
import { useDraft } from "../../lib/useDraft";
import { useWrite } from "../../lib/useWrite";
import { t } from "../../i18n";
import type { SettingsView } from "../../lib/types";

export function FilesSection({ view }: { view: SettingsView }) {
  const latest = view.settings;
  const [d, setD, dirty] = useDraft<FilesDraft>(filesDraft(latest));
  const w = useWrite();
  const set = (p: Partial<FilesDraft>) => {
    w.reset();
    setD((cur) => ({ ...cur, ...p }));
  };
  const save = async () => {
    const b = buildFiles(latest, d);
    if (!b.ok) return w.reject(t(b.error));
    await w.run(saveSettings(b.settings, view.revision));
  };
  return (
    <SetCard title={t("settings.filesTitle")} icon="files" help={t("settings.filesHelp")} note={t("settings.needsRestart")}>
      <div className="form-grid">
        <Field label={t("settings.extraRoots")} help={t("settings.extraRootsHelp")}>
          {(p) => <textarea {...p} className="input" dir="ltr" rows={4} spellCheck={false} value={d.extraRoots} onChange={(e) => set({ extraRoots: e.target.value })} />}
        </Field>
        <Field label={t("settings.watchPathsLabel")} help={t("settings.watchPathsHelp")}>
          {(p) => <textarea {...p} className="input" dir="ltr" rows={4} spellCheck={false} value={d.watchPaths} onChange={(e) => set({ watchPaths: e.target.value })} />}
        </Field>
        <Field label={t("settings.auditLabel")} help={t("settings.auditHelp")} def={String(DEFAULTS.auditMin)}>
          {(p) => <input {...p} className="input" type="number" inputMode="numeric" min={10} dir="ltr" value={d.auditMin} onChange={(e) => set({ auditMin: e.target.value })} />}
        </Field>
      </div>
      <SaveBar w={w} dirty={dirty} onSave={() => void save()} />
    </SetCard>
  );
}
