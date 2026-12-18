import { WriteNotice } from "../settings/WriteNotice";
import { Icon } from "../Icon";
import { useSaveWatch } from "./WatchForm";
import { describeWatch, parseProposal } from "../../lib/watch";
import { t } from "../../i18n";

export function WatchProposal({ json, appName, live }: { json: string; appName: (id: string) => string | null; live?: boolean }) {
  const { w, save, ready } = useSaveWatch();
  const d = parseProposal(json);
  if (!d) return live ? null : <p className="chat-note">{t("watch.badProposal")}</p>;
  return (
    <div className="watch-card edge-light">
      <span className="watch-card-label">
        <Icon name="events" size={14} />
        {t("watch.proposal")}
      </span>
      <p>{describeWatch(d, appName)}</p>
      {w.done ? (
        <p className="watch-card-done" role="status">
          <Icon name="check" size={14} />
          {t("watch.saved")}
        </p>
      ) : (
        !live && (
          <button type="button" className="btn btn-aurora btn-sm" disabled={!ready || w.busy} aria-busy={w.busy} onClick={() => void save(d)}>
            {t("watch.save")}
          </button>
        )
      )}
      <WriteNotice fail={w.fail} />
    </div>
  );
}
