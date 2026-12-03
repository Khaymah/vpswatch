import { Check, Field } from "./Field";
import { Ltr } from "../Ltr";
import { t, type Key } from "../../i18n";
import type { App, ProjectSettings } from "../../lib/types";

export function ProjectsEditor({ value, apps, onChange }: { value: ProjectSettings[]; apps: App[]; onChange: (v: ProjectSettings[]) => void }) {
  const sorted = [...apps].sort((a, b) => Number(a.system) - Number(b.system) || a.name.localeCompare(b.name));
  const patch = (n: number, p: Partial<ProjectSettings>) => onChange(value.map((x, i) => (i === n ? { ...x, ...p } : x)));
  const toggle = (n: number, id: string, on: boolean) => {
    const cur = value[n]?.apps ?? [];
    patch(n, { apps: on ? [...cur, id] : cur.filter((x) => x !== id) });
  };
  return (
    <div className="stack-v">
      {value.length === 0 && (
        <div className="state">
          <strong>{t("project.empty")}</strong>
          <span>{t("project.emptyHint")}</span>
        </div>
      )}
      <ul className="project-list">
        {value.map((p, n) => (
          <li key={n} className="project-item">
            <Field label={t("project.name")}>
              {(c) => <input {...c} className="input" maxLength={64} value={p.name} onChange={(e) => patch(n, { name: e.target.value })} />}
            </Field>
            <fieldset>
              <legend className="field-label">{t("project.apps")}</legend>
              {sorted.length === 0 ? (
                <p className="row-meta">{t("project.noApps")}</p>
              ) : (
                <div className="app-pick checks">
                  {sorted.map((a) => (
                    <Check key={a.id} checked={(p.apps ?? []).includes(a.id)} onChange={(on) => toggle(n, a.id, on)}>
                      <Ltr>{a.name}</Ltr> <span className="row-meta">{t(`kind.${a.kind}` as Key)}</span>
                    </Check>
                  ))}
                </div>
              )}
            </fieldset>
            <div>
              <button type="button" className="btn btn-danger edge-light btn-sm" onClick={() => onChange(value.filter((_, i) => i !== n))}>
                {t("project.remove")}
              </button>
            </div>
          </li>
        ))}
      </ul>
      <div>
        <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={() => onChange([...value, { name: "", apps: [] }])}>
          {t("project.add")}
        </button>
      </div>
    </div>
  );
}
