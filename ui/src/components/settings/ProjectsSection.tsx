import { ProjectsEditor } from "./ProjectsEditor";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { Async } from "../Async";
import { buildProjects } from "../../lib/settingsBuild";
import { useApps } from "../../lib/hooks";
import { saveSettings } from "../../lib/write";
import { useDraft } from "../../lib/useDraft";
import { useWrite } from "../../lib/useWrite";
import { t } from "../../i18n";
import type { ProjectSettings, SettingsView } from "../../lib/types";

const fromView = (v: SettingsView): ProjectSettings[] => (v.settings.projects ?? []).map((p) => ({ name: p.name, apps: p.apps ?? [] }));

export function ProjectsSection({ view }: { view: SettingsView }) {
  const apps = useApps();
  const [list, setList, dirty] = useDraft<ProjectSettings[]>(fromView(view));
  const w = useWrite();
  const save = async () => {
    const b = buildProjects(view.settings, list);
    if (!b.ok) return w.reject(t(b.error));
    await w.run(saveSettings(b.settings, view.revision));
  };
  return (
    <SetCard title={t("settings.projects")} icon="dashboard" help={t("settings.projectsHelp")}>
      <Async state={apps} skeletonHeight={80}>
        {(a) => (
          <ProjectsEditor
            value={list}
            apps={a}
            onChange={(v) => {
              w.reset();
              setList(v);
            }}
          />
        )}
      </Async>
      <SaveBar w={w} dirty={dirty} onSave={() => void save()} />
    </SetCard>
  );
}
