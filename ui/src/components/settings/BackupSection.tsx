import { useRef, useState } from "react";
import { SetCard } from "./SetCard";
import { WriteNotice } from "./WriteNotice";
import { exportText, parseImport, type ImportKey } from "../../lib/settings";
import { resetSettings, saveSettings } from "../../lib/write";
import { useWrite } from "../../lib/useWrite";
import { t, type Key } from "../../i18n";
import type { SettingsData, SettingsView } from "../../lib/types";

const FILE = "vpswatch-settings.json";

function download(text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "application/json" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = FILE;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

interface Plan {
  settings: SettingsData;
  changed: ImportKey[];
  revision: string;
}

export function BackupSection({ view, readOnly, onReplaced }: { view: SettingsView; readOnly: boolean; onReplaced: () => void }) {
  const pick = useRef<HTMLInputElement>(null);
  const [confirm, setConfirm] = useState(false);
  const [plan, setPlan] = useState<Plan | null>(null);
  const [same, setSame] = useState(false);
  const w = useWrite();
  const onFile = async (file: File | undefined) => {
    if (!file) return;
    w.reset();
    setSame(false);
    setPlan(null);
    if (file.size > 60 * 1024) return w.reject(t("backup.tooBig"));
    const r = parseImport(await file.text(), view.settings);
    if (!r.ok) return w.reject(t(r.reason === "json" ? "backup.badJson" : "backup.badShape"));
    if (r.changed.length === 0) return setSame(true);
    setPlan({ settings: r.settings, changed: r.changed, revision: view.revision });
  };
  const apply = async () => {
    if (!plan) return;
    const r = await w.run(saveSettings(plan.settings, plan.revision));
    setPlan(null);
    if (r.kind === "ok") onReplaced();
  };
  const reset = async () => {
    setConfirm(false);
    const r = await w.run(resetSettings());
    if (r.kind === "ok") onReplaced();
  };
  return (
    <SetCard title={t("settings.backup")} icon="files" help={t("settings.backupHelp")}>
      <div className="btn-row">
        <button type="button" className="btn btn-ghost edge-light" onClick={() => download(exportText(view.settings))}>
          {t("backup.export")}
        </button>
        <button type="button" className="btn btn-ghost edge-light" disabled={readOnly || w.busy} onClick={() => pick.current?.click()}>
          {t("backup.import")}
        </button>
        <input
          ref={pick}
          type="file"
          accept="application/json,.json"
          hidden
          aria-label={t("backup.import")}
          onChange={(e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            void onFile(f);
          }}
        />
        {!confirm && (
          <button type="button" className="btn btn-danger edge-light" disabled={readOnly || w.busy} onClick={() => setConfirm(true)}>
            {t("backup.reset")}
          </button>
        )}
      </div>
      {plan && (
        <div className="notice" data-tone="warn" role="alertdialog" aria-label={t("backup.importTitle")}>
          <p>
            <b>{t("backup.importTitle")}</b>
          </p>
          <p>{t("backup.importBody")}</p>
          <ul className="sent-list">
            {plan.changed.map((k) => (
              <li key={k}>{t(`backup.part.${k}` as Key)}</li>
            ))}
          </ul>
          <p>{t("backup.importKeeps")}</p>
          <div className="btn-row">
            <button type="button" className="btn btn-primary" disabled={w.busy} onClick={() => void apply()}>
              {t("backup.importYes")}
            </button>
            <button type="button" className="btn btn-ghost edge-light" onClick={() => setPlan(null)}>
              {t("common.cancel")}
            </button>
          </div>
        </div>
      )}
      {confirm && (
        <div className="notice" data-tone="warn" role="alertdialog" aria-label={t("backup.resetTitle")}>
          <p>
            <b>{t("backup.resetTitle")}</b>
          </p>
          <p>{t("backup.resetBody")}</p>
          <div className="btn-row">
            <button type="button" className="btn btn-danger edge-light" onClick={() => void reset()}>
              {t("backup.resetYes")}
            </button>
            <button type="button" className="btn btn-ghost edge-light" onClick={() => setConfirm(false)}>
              {t("common.cancel")}
            </button>
          </div>
        </div>
      )}
      <span aria-live="polite">
        {same && <output className="row-meta">{t("backup.same")}</output>}
        {w.done && !w.busy && <output className="save-ok">{t("backup.done")}</output>}
      </span>
      <WriteNotice fail={w.fail} />
    </SetCard>
  );
}
