import { t } from "../../i18n";
import type { WriteState } from "../../lib/useWrite";
import { WriteNotice } from "./WriteNotice";

export function SaveBar({ w, dirty, onSave, label }: { w: WriteState; dirty: boolean; onSave: () => void; label?: string }) {
  return (
    <>
      <div className="save-bar">
        <button type="button" className="btn btn-primary" disabled={w.busy || !dirty} onClick={onSave}>
          {w.busy ? t("common.saving") : (label ?? t("common.save"))}
        </button>
        {w.done && !dirty && (
          <output className="save-ok" aria-live="polite">
            {t("common.saved")}
          </output>
        )}
      </div>
      <WriteNotice fail={w.fail} />
    </>
  );
}
