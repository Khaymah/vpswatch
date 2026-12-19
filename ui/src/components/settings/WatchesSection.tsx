import { useState } from "react";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { WatchForm } from "../watch/WatchForm";
import { dataOf } from "../../lib/feed";
import { useApps } from "../../lib/hooks";
import { useDraft } from "../../lib/useDraft";
import { useWrite } from "../../lib/useWrite";
import { buildWatches, describeWatch } from "../../lib/watch";
import { saveSettings } from "../../lib/write";
import { t } from "../../i18n";
import type { SettingsView, Watch } from "../../lib/types";

export function WatchesSection({ view }: { view: SettingsView }) {
  const apps = dataOf(useApps()) ?? [];
  const name = (id: string) => apps.find((a) => a.id === id)?.name ?? null;
  const [list, setList, dirty] = useDraft<Watch[]>(view.settings.watches ?? []);
  const [adding, setAdding] = useState(false);
  const w = useWrite();
  const save = async () => {
    const b = buildWatches(view.settings, list);
    if (!b.ok) return w.reject(t(b.error));
    await w.run(saveSettings(b.settings, view.revision));
  };
  return (
    <SetCard title={t("watch.title")} icon="events" help={t("watch.help")}>
      {list.length === 0 ? (
        <p className="chat-note">{t("watch.none")}</p>
      ) : (
        <ul className="watch-list">
          {list.map((x) => {
            const text = describeWatch(x, name);
            return (
              <li key={x.id}>
                <span className="watch-sev" data-sev={x.severity}>
                  {t(`sev.${x.severity}`)}
                </span>
                <span className="watch-text">{text}</span>
                <button
                  type="button"
                  className="btn btn-ghost edge-light btn-sm"
                  aria-label={t("watch.delete", { name: text })}
                  onClick={() => {
                    w.reset();
                    setList(list.filter((y) => y.id !== x.id));
                  }}
                >
                  ✕
                </button>
              </li>
            );
          })}
        </ul>
      )}
      <SaveBar w={w} dirty={dirty} onSave={() => void save()} />
      {adding ? (
        <WatchForm onDone={() => setAdding(false)} />
      ) : (
        <button type="button" className="btn btn-ghost edge-light btn-sm" disabled={dirty} onClick={() => setAdding(true)}>
          {t("watch.add")}
        </button>
      )}
    </SetCard>
  );
}
