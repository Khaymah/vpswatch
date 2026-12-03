import { SetCard } from "./SetCard";
import { WriteNotice } from "./WriteNotice";
import { Ltr } from "../Ltr";
import { dateTime, isZeroTime } from "../../lib/format";
import { unignoreInsight } from "../../lib/write";
import { useWrite } from "../../lib/useWrite";
import { t } from "../../i18n";
import type { IgnoredInsight, SettingsView } from "../../lib/types";

export function activeIgnores(list: IgnoredInsight[] | null | undefined, now = Date.now()): IgnoredInsight[] {
  return (list ?? []).filter((i) => isZeroTime(i.until) || new Date(i.until).getTime() > now);
}

export function IgnoredSection({ view }: { view: SettingsView }) {
  const list = activeIgnores(view.settings.insights.ignored);
  const w = useWrite();
  return (
    <SetCard title={t("settings.ignored")} icon="eye" help={t("settings.ignoredHelp")}>
      {list.length === 0 ? (
        <div className="state">
          <strong>{t("settings.ignoredEmpty")}</strong>
          <span>{t("settings.ignoredEmptyHint")}</span>
        </div>
      ) : (
        <ul className="ignored-list">
          {list.map((i) => (
            <li key={i.id}>
              <span className="ignored-main">
                <Ltr className="mono">{i.id}</Ltr>
                <span className="row-meta">{isZeroTime(i.until) ? t("ignore.untilRemoved") : t("ignore.until", { date: dateTime(i.until) })}</span>
                {i.note && <span className="row-meta" dir="auto">{t("ignore.noteLabel")}: {i.note}</span>}
              </span>
              <button type="button" className="btn btn-ghost edge-light btn-sm" disabled={w.busy} onClick={() => void w.run(unignoreInsight(i.id))}>
                {t("ignore.remove")}
              </button>
            </li>
          ))}
        </ul>
      )}
      <WriteNotice fail={w.fail} />
    </SetCard>
  );
}
