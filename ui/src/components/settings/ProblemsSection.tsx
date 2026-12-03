import { useState } from "react";
import { Field } from "./Field";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { buildProblems, problemsDraft, type ProblemsDraft } from "../../lib/settingsBuild";
import { DEFAULTS } from "../../lib/settings";
import { saveSettings } from "../../lib/write";
import { useWrite } from "../../lib/useWrite";
import { t, type Key } from "../../i18n";
import type { SettingsView } from "../../lib/types";

interface Spec {
  key: keyof ProblemsDraft;
  label: Key;
  help: Key;
  def: number;
  max: number;
}

const SPECS: Spec[] = [
  { key: "thresholdPct", label: "settings.thresholdLabel", help: "settings.thresholdHelp", def: DEFAULTS.thresholdPct, max: 100 },
  { key: "minPct", label: "settings.minPctLabel", help: "settings.minPctHelp", def: DEFAULTS.minPct, max: 100 },
  { key: "deltaPct", label: "settings.deltaLabel", help: "settings.deltaHelp", def: DEFAULTS.deltaPct, max: 100 },
  { key: "hysteresisPct", label: "settings.hysteresisLabel", help: "settings.hysteresisHelp", def: DEFAULTS.hysteresisPct, max: 50 },
  { key: "sustainSec", label: "settings.sustainLabel", help: "settings.sustainHelp", def: DEFAULTS.sustainSec, max: 600 },
  { key: "recoverSec", label: "settings.recoverLabel", help: "settings.recoverHelp", def: DEFAULTS.recoverSec, max: 600 },
  { key: "unusedDays", label: "settings.unusedLabel", help: "settings.unusedHelp", def: DEFAULTS.unusedDays, max: 365 },
];

export function ProblemsSection({ view }: { view: SettingsView }) {
  const latest = view.settings;
  const [d, setD] = useState<ProblemsDraft>(() => problemsDraft(latest));
  const w = useWrite();
  const dirty = JSON.stringify(d) !== JSON.stringify(problemsDraft(latest));
  const save = async () => {
    const b = buildProblems(latest, d);
    if (!b.ok) return w.reject(t(b.error));
    await w.run(saveSettings(b.settings));
  };
  return (
    <SetCard title={t("settings.problems")} icon="incident" help={t("settings.problemsHelp")}>
      <div className="form-grid">
        {SPECS.map((s) => (
          <Field key={s.key} label={t(s.label)} help={t(s.help)} def={String(s.def)}>
            {(p) => (
              <input
                {...p}
                className="input"
                type="number"
                inputMode="decimal"
                min={0}
                max={s.max}
                dir="ltr"
                value={d[s.key]}
                onChange={(e) => {
                  w.reset();
                  setD({ ...d, [s.key]: e.target.value });
                }}
              />
            )}
          </Field>
        ))}
      </div>
      <SaveBar w={w} dirty={dirty} onSave={() => void save()} />
    </SetCard>
  );
}
