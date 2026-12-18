import { useState } from "react";
import { Check } from "./Field";
import { SaveBar } from "./SaveBar";
import { SetCard } from "./SetCard";
import { WriteNotice } from "./WriteNotice";
import { CHAT_SCOPES, DEFAULT_SCOPES, RISKY_SCOPES, deleteChats, type ChatScope } from "../../lib/chat";
import { dataOf } from "../../lib/feed";
import { useChats } from "../../lib/hooks";
import { saveSettings } from "../../lib/write";
import { useDraft } from "../../lib/useDraft";
import { useWrite } from "../../lib/useWrite";
import { t, type Key } from "../../i18n";
import type { SettingsView } from "../../lib/types";

export function ChatSection({ view }: { view: SettingsView }) {
  const latest = view.settings;
  const [scopes, setScopes, dirty] = useDraft<string[]>(latest.ai.chat_scopes ?? DEFAULT_SCOPES);
  const w = useWrite();
  const del = useWrite();
  const [confirm, setConfirm] = useState(false);
  const [deleted, setDeleted] = useState<number | null>(null);
  const count = (dataOf(useChats(true)) ?? []).length;
  const toggle = (s: ChatScope, on: boolean) => {
    w.reset();
    setScopes((cur) => CHAT_SCOPES.filter((x) => (x === s ? on : cur.includes(x))));
  };
  const save = () => void w.run(saveSettings({ ...latest, ai: { ...latest.ai, chat_scopes: scopes } }, view.revision));
  const removeAll = async () => {
    const r = await del.run(deleteChats("all"));
    if (r.kind === "ok") {
      setDeleted(r.data.deleted);
      setConfirm(false);
    }
  };
  const row = (s: ChatScope) => (
    <li key={s}>
      <Check checked={scopes.includes(s)} onChange={(v) => toggle(s, v)}>
        {t(`chat.scope.${s}` as Key)}
      </Check>
    </li>
  );
  return (
    <SetCard title={t("chat.title")} icon="chat" help={t("chat.settingsHelp")} id="chat">
      <fieldset className="chat-scopes">
        <legend>{t("chat.scopes")}</legend>
        <ul>{CHAT_SCOPES.filter((s) => !RISKY_SCOPES.includes(s)).map(row)}</ul>
        <p className="field-help">{t("chat.risky")}</p>
        <ul>{RISKY_SCOPES.map(row)}</ul>
      </fieldset>
      <SaveBar w={w} dirty={dirty} onSave={save} />
      <p className="field-help">{t("chat.kept")}</p>
      <div className="btn-row">
        {!confirm && (
          <button type="button" className="btn btn-danger edge-light btn-sm" disabled={count === 0} onClick={() => setConfirm(true)}>
            {t("chat.deleteAll")} ({count})
          </button>
        )}
        {deleted !== null && !confirm && <output className="save-ok">{t("chat.deletedN", { n: deleted })}</output>}
      </div>
      {confirm && (
        <div className="notice" data-tone="warn" role="alertdialog" aria-label={t("chat.deleteAll")}>
          <p>{t("chat.deleteAllBody")}</p>
          <div className="btn-row">
            <button type="button" className="btn btn-danger edge-light btn-sm" disabled={del.busy} onClick={() => void removeAll()}>
              {t("chat.deleteAllYes")}
            </button>
            <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={() => setConfirm(false)}>
              {t("common.cancel")}
            </button>
          </div>
        </div>
      )}
      <WriteNotice fail={del.fail} />
    </SetCard>
  );
}
