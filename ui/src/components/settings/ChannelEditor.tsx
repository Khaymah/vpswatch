import { useState } from "react";
import { Check, Field } from "./Field";
import { WriteNotice } from "./WriteNotice";
import { hasErrors, upsertChannel, validateChannel, type ChannelForm } from "../../lib/settings";
import { saveSettings } from "../../lib/write";
import { useWrite } from "../../lib/useWrite";
import { t, type Key } from "../../i18n";
import type { SettingsView } from "../../lib/types";

const SEVERITIES = ["info", "warning", "critical"] as const;

export function kindName(k: string): string {
  const key = `kind.insight.${k}` as Key;
  const label = t(key);
  return label === key ? k : label;
}

interface Props {
  view: SettingsView;
  initial: ChannelForm;
  onClose: () => void;
  onSaved?: (id: string) => void;
}

export function ChannelEditor({ view, initial, onClose, onSaved }: Props) {
  const [f, setF] = useState<ChannelForm>(initial);
  const [tried, setTried] = useState(false);
  const [more, setMore] = useState(false);
  const w = useWrite();
  const taken = (view.settings.alerts.channels ?? []).map((c) => c.id);
  const errors = tried ? validateChannel(f, taken) : {};
  const err = (k: keyof typeof errors) => (errors[k] ? t(errors[k] as Key) : null);
  const optionError = Boolean(errors.id || errors.name || errors.quiet);
  const set = (p: Partial<ChannelForm>) => {
    w.reset();
    setF((cur) => ({ ...cur, ...p }));
  };
  const kinds = [...new Set([...(view.insight_kinds ?? []), ...f.kinds])];
  const isTg = f.type === "telegram";
  const typeName = t(`channel.type.${f.type}` as Key);

  const save = async () => {
    setTried(true);
    if (hasErrors(validateChannel(f, taken))) return;
    const r = await w.run(saveSettings(upsertChannel(view.settings, f), view.revision));
    if (r.kind === "ok") {
      onSaved?.(f.id);
      onClose();
    }
  };

  return (
    <form
      className="stack-v"
      noValidate
      aria-label={t(f.isNew ? "channel.addTitle" : "channel.editTitle", { type: typeName })}
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      <h3 className="set-sub">{t(f.isNew ? "channel.addTitle" : "channel.editTitle", { type: typeName })}</h3>
      <div className="form-grid">
        <Field
          className="span-2"
          label={t(isTg ? "channel.secretTelegram" : "channel.secretUrl")}
          help={f.secret_set ? t("channel.secretKeep") : t(isTg ? "channel.secretTelegramHelp" : `channel.secretUrlHelp.${f.type}` as Key)}
          error={err("secret")}
        >
          {(p) => (
            <input
              {...p}
              className="input"
              type="password"
              dir="ltr"
              autoComplete="off"
              spellCheck={false}
              placeholder={f.secret_set ? "••••••••" : ""}
              value={f.secret}
              onChange={(e) => set({ secret: e.target.value })}
            />
          )}
        </Field>
        {isTg && (
          <Field className="span-2" label={t("channel.chatId")} help={t("channel.chatIdHelp")} error={err("chat_id")}>
            {(p) => <input {...p} className="input" dir="ltr" inputMode="text" spellCheck={false} placeholder="-1001234567890" value={f.chat_id} onChange={(e) => set({ chat_id: e.target.value })} />}
          </Field>
        )}
      </div>
      <Check checked={f.enabled} onChange={(v) => set({ enabled: v })}>
        {t("channel.enabled")}
      </Check>
      <details className="tech-details" open={more || optionError} onToggle={(e) => setMore(e.currentTarget.open)}>
        <summary>{t("channel.more")}</summary>
        <div className="stack-v">
          <div className="form-grid">
            <Field label={t("channel.name")} help={t("channel.nameHelp")} error={err("name")}>
              {(p) => <input {...p} className="input" maxLength={64} value={f.name} onChange={(e) => set({ name: e.target.value })} />}
            </Field>
            <Field label={t("channel.id")} help={t(f.isNew ? "channel.idHelp" : "channel.idFixed")} error={err("id")}>
              {(p) => <input {...p} className="input" dir="ltr" maxLength={32} spellCheck={false} disabled={!f.isNew} value={f.id} onChange={(e) => set({ id: e.target.value.trim() })} />}
            </Field>
            <Field label={t("channel.minSeverity")} help={t("channel.minSeverityHelp")}>
              {(p) => (
                <select {...p} className="input" value={f.min_severity} onChange={(e) => set({ min_severity: e.target.value as ChannelForm["min_severity"] })}>
                  <option value="">{t("channel.sameAsGlobal")}</option>
                  {SEVERITIES.map((s) => (
                    <option key={s} value={s}>
                      {t(`sev.${s}` as Key)}
                    </option>
                  ))}
                </select>
              )}
            </Field>
            <Field label={t("channel.language")} help={t("channel.languageHelp")}>
              {(p) => (
                <select {...p} className="input" value={f.language} onChange={(e) => set({ language: e.target.value as ChannelForm["language"] })}>
                  <option value="">{t("channel.sameAsGlobal")}</option>
                  <option value="ar">{t("settings.ar")}</option>
                  <option value="en">{t("settings.en")}</option>
                </select>
              )}
            </Field>
            <Field label={t("channel.quietFrom")} help={t("channel.quietHelp")} error={err("quiet")}>
              {(p) => <input {...p} className="input" type="time" dir="ltr" value={f.quiet_from} onChange={(e) => set({ quiet_from: e.target.value })} />}
            </Field>
            <Field label={t("channel.quietTo")}>
              {(p) => <input {...p} className="input" type="time" dir="ltr" value={f.quiet_to} onChange={(e) => set({ quiet_to: e.target.value })} />}
            </Field>
          </div>
          <fieldset>
            <legend className="field-label">{t("channel.kinds")}</legend>
            <p className="field-help">{t("channel.kindsHelp")}</p>
            <div className="checks">
              {kinds.map((k) => (
                <Check key={k} checked={f.kinds.includes(k)} onChange={(on) => set({ kinds: on ? [...f.kinds, k] : f.kinds.filter((x) => x !== k) })}>
                  {kindName(k)}
                </Check>
              ))}
            </div>
          </fieldset>
        </div>
      </details>
      <div className="btn-row">
        <button type="submit" className="btn btn-primary" disabled={w.busy}>
          {w.busy ? t("common.saving") : t("common.save")}
        </button>
        <button type="button" className="btn btn-ghost edge-light" onClick={onClose}>
          {t("common.cancel")}
        </button>
      </div>
      <WriteNotice fail={w.fail} />
    </form>
  );
}

