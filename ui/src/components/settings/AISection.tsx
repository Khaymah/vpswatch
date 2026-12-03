import { useState } from "react";
import { Check, Field } from "./Field";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { aiDraft, buildAI, clearKey, AI_DEFAULT_MODEL, type AIDraft } from "../../lib/settingsBuild";
import { saveSettings } from "../../lib/write";
import { useWrite } from "../../lib/useWrite";
import { t, type Key } from "../../i18n";
import type { SettingsView } from "../../lib/types";

const SENT: Key[] = ["ai.sent1", "ai.sent2", "ai.sent3", "ai.sent4", "ai.sent5"];

export function AISection({ view }: { view: SettingsView }) {
  const latest = view.settings;
  const [d, setD] = useState<AIDraft>(() => aiDraft(latest));
  const w = useWrite();
  const dirty = JSON.stringify(d) !== JSON.stringify(aiDraft(latest));
  const set = (p: Partial<AIDraft>) => {
    w.reset();
    setD({ ...d, ...p });
  };
  const save = async () => {
    const b = buildAI(latest, d);
    if (!b.ok) return w.reject(t(b.error));
    const r = await w.run(saveSettings(b.settings));
    if (r.kind === "ok") setD(clearKey(d));
  };
  const keySet = latest.ai.key_set;
  return (
    <SetCard title={t("ai.title")} icon="eye" help={t("ai.help")} id="ai">
      <div className="form-grid">
        <div className="field span-2">
          <Check checked={d.enabled} onChange={(v) => set({ enabled: v })}>
            {t("ai.enable")}
          </Check>
        </div>
        <Field label={t("ai.key")} help={keySet ? t("ai.keyKeep") : t("ai.keyHelp")}>
          {(p) => (
            <div className="secret-row">
              <input
                {...p}
                className="input"
                type="password"
                dir="ltr"
                autoComplete="new-password"
                spellCheck={false}
                placeholder={keySet ? "••••••••" : ""}
                value={d.key}
                onChange={(e) => set({ key: e.target.value })}
              />
              {keySet && (
                <span className="badge" data-tone="ok">
                  {t("ai.keySet")}
                </span>
              )}
            </div>
          )}
        </Field>
        <Field label={t("ai.modelLabel")} help={t("ai.modelHelp")} def={AI_DEFAULT_MODEL}>
          {(p) => <input {...p} className="input" dir="ltr" spellCheck={false} value={d.model} onChange={(e) => set({ model: e.target.value })} />}
        </Field>
        <Field label={t("ai.paths")} help={t("ai.pathsHelp")} className="span-2">
          {(p) => <textarea {...p} className="input" dir="ltr" rows={3} spellCheck={false} value={d.privatePaths} onChange={(e) => set({ privatePaths: e.target.value })} />}
        </Field>
      </div>
      <div className="notice" data-tone="warn">
        <p>
          <b>{t("ai.sentTitle")}</b>
        </p>
        <ul className="sent-list">
          {SENT.map((k) => (
            <li key={k}>{t(k)}</li>
          ))}
        </ul>
      </div>
      <SaveBar w={w} dirty={dirty} onSave={() => void save()} />
    </SetCard>
  );
}
