import { useState } from "react";
import { ChannelEditor } from "./ChannelEditor";
import { SetCard } from "./SetCard";
import { TestChannel } from "./TestChannel";
import { WriteNotice } from "./WriteNotice";
import { Ltr } from "../Ltr";
import { deliveryHint } from "../../lib/delivery";
import { relative, isZeroTime } from "../../lib/format";
import { CHANNEL_TYPES, emptyChannel, formFromChannel, removeChannel, type ChannelForm } from "../../lib/settings";
import { saveSettings } from "../../lib/write";
import { useWrite } from "../../lib/useWrite";
import { t, type Key } from "../../i18n";
import type { ChannelSettings, ChannelStatus, SettingsView } from "../../lib/types";

export function Delivery({ status }: { status: ChannelStatus | undefined }) {
  const ok = status && !isZeroTime(status.last_ok_at) ? status.last_ok_at : undefined;
  const bad = status && !isZeroTime(status.last_error_at) ? status.last_error_at : undefined;
  const failedLast = bad !== undefined && (ok === undefined || new Date(bad).getTime() > new Date(ok).getTime());
  if (!ok && !bad) return <div className="channel-state">{t("channel.neverSent")}</div>;
  return (
    <div className="channel-state">
      {ok && <span>{t("channel.lastOk", { when: relative(ok) })}</span>}
      {failedLast && (
        <span className="bad">
          <b>{t("channel.lastFail")}</b> {t(deliveryHint(status?.last_error))}
        </span>
      )}
    </div>
  );
}

function Row({ c, view, onEdit }: { c: ChannelSettings; view: SettingsView; onEdit: () => void }) {
  const [confirm, setConfirm] = useState(false);
  const w = useWrite();
  const status = (view.channels ?? []).find((s) => s.id === c.id);
  return (
    <li className="channel-item">
      <div className="channel-top">
        <span className="channel-name" dir="auto">
          {c.name || c.id}
        </span>
        <span className="badge" data-tone="plain">
          {t(`channel.type.${c.type}` as Key)}
        </span>
        <span className="badge" data-tone={c.enabled ? "ok" : "dead"}>
          {c.enabled ? t("common.on") : t("common.off")}
        </span>
        {!c.secret_set && (
          <span className="badge" data-tone="idle">
            {t("channel.noSecret")}
          </span>
        )}
        <Ltr className="row-meta mono">{c.id}</Ltr>
      </div>
      <Delivery status={status} />
      <div className="btn-row">
        <TestChannel id={c.id} disabled={!c.secret_set} />
        <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={onEdit}>
          {t("common.edit")}
        </button>
        {!confirm && (
          <button type="button" className="btn btn-danger edge-light btn-sm" onClick={() => setConfirm(true)}>
            {t("common.delete")}
          </button>
        )}
      </div>
      {confirm && (
        <div className="notice" data-tone="warn" role="alertdialog" aria-label={t("channel.deleteTitle")}>
          <p>{t("channel.deleteBody")}</p>
          <div className="btn-row">
            <button type="button" className="btn btn-danger edge-light btn-sm" disabled={w.busy} onClick={() => void w.run(saveSettings(removeChannel(view.settings, c.id), view.revision))}>
              {t("channel.deleteYes")}
            </button>
            <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={() => setConfirm(false)}>
              {t("common.cancel")}
            </button>
          </div>
        </div>
      )}
      <WriteNotice fail={w.fail} />
    </li>
  );
}

export function ChannelsSection({ view }: { view: SettingsView }) {
  const channels = view.settings.alerts.channels ?? [];
  const [editing, setEditing] = useState<ChannelForm | null>(null);
  return (
    <SetCard title={t("settings.channels")} icon="events" help={t("settings.channelsHelp")} id="channels">
      {channels.length === 0 && !editing && (
        <div className="state">
          <strong>{t("channel.empty")}</strong>
          <span>{t("channel.emptyHint")}</span>
        </div>
      )}
      <ul className="channel-list">
        {channels.map((c) =>
          editing && !editing.isNew && editing.id === c.id ? (
            <li key={c.id} className="channel-item">
              <ChannelEditor view={view} initial={editing} onClose={() => setEditing(null)} />
            </li>
          ) : (
            <Row key={c.id} c={c} view={view} onEdit={() => setEditing(formFromChannel(c))} />
          ),
        )}
      </ul>
      {editing?.isNew ? (
        <div className="channel-item">
          <ChannelEditor key={editing.type} view={view} initial={editing} onClose={() => setEditing(null)} />
        </div>
      ) : (
        <div className="stack-v">
          <span className="field-label">{t("channel.add")}</span>
          <div className="type-pick">
            {CHANNEL_TYPES.map((ty) => (
              <button
                key={ty}
                type="button"
                className="btn btn-ghost edge-light btn-sm"
                onClick={() =>
                  setEditing(
                    emptyChannel(
                      ty,
                      channels.map((c) => c.id),
                    ),
                  )
                }
              >
                {t(`channel.type.${ty}` as Key)}
              </button>
            ))}
          </div>
        </div>
      )}
    </SetCard>
  );
}
