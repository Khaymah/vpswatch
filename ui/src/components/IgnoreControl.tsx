import { useId, useState } from "react";
import { WriteNotice } from "./settings/WriteNotice";
import { dataOf } from "../lib/feed";
import { useSettingsView } from "../lib/hooks";
import { ignoreInsight } from "../lib/write";
import { useWrite } from "../lib/useWrite";
import { t } from "../i18n";

const CHOICES: { days: number; label: "ignore.days7" | "ignore.days30" | "ignore.forever" }[] = [
  { days: 7, label: "ignore.days7" },
  { days: 30, label: "ignore.days30" },
  { days: 0, label: "ignore.forever" },
];

export function IgnoreControl({ insightId }: { insightId: string }) {
  const view = dataOf(useSettingsView());
  const [open, setOpen] = useState(false);
  const [days, setDays] = useState(7);
  const [note, setNote] = useState("");
  const w = useWrite();
  const name = useId();
  const noteId = useId();
  if (!view?.writable) return null;
  if (!open) {
    return (
      <button type="button" className="btn btn-ghost edge-light btn-sm" aria-expanded={false} onClick={() => setOpen(true)}>
        {t("ignore.button")}
      </button>
    );
  }
  const submit = async () => {
    const r = await w.run(ignoreInsight(insightId, days, note.trim()));
    if (r.kind === "ok") setOpen(false);
  };
  return (
    <form
      className="ignore-box"
      aria-label={t("ignore.title")}
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <fieldset>
        <legend className="field-label">{t("ignore.title")}</legend>
        <p className="field-help">{t("ignore.help")}</p>
        {CHOICES.map((c) => (
          <label key={c.days} className="check">
            <input type="radio" name={name} checked={days === c.days} onChange={() => setDays(c.days)} />
            <span>{t(c.label)}</span>
          </label>
        ))}
      </fieldset>
      <div className="field">
        <label className="field-label" htmlFor={noteId}>
          {t("ignore.note")}
        </label>
        <input id={noteId} className="input" maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} />
      </div>
      <div className="btn-row">
        <button type="submit" className="btn btn-primary btn-sm" disabled={w.busy}>
          {w.busy ? t("common.saving") : t("ignore.confirm")}
        </button>
        <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={() => setOpen(false)}>
          {t("common.cancel")}
        </button>
      </div>
      <WriteNotice fail={w.fail} />
    </form>
  );
}
