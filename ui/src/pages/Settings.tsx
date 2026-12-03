import type { ReactNode } from "react";
import { Async } from "../components/Async";
import { Card } from "../components/Card";
import { Ltr } from "../components/Ltr";
import type { IconName } from "../components/Icon";
import { useConfig } from "../lib/hooks";
import { durNs, pct } from "../lib/format";
import { setLang, t, useLang, type Key, type Lang } from "../i18n";
import type { AppConfig } from "../lib/types";

type Row = [Key, ReactNode];

function Section({ title, icon, rows }: { title: string; icon: IconName; rows: Row[] }) {
  return (
    <Card title={title} icon={icon}>
      <div>
        {rows.map(([k, v]) => (
          <div className="kv" key={k}>
            <span>{t(k)}</span>
            <span className="wrap">{v}</span>
          </div>
        ))}
      </div>
    </Card>
  );
}

const s = (v: unknown): ReactNode => (v === null || v === undefined || v === "" ? "–" : <Ltr>{String(v)}</Ltr>);
const n = (v: unknown): number => (typeof v === "number" ? v : 0);

const EMPTY_TG = { enabled: false, credential_file: "", chat_id: "", api_url: "" };

function LanguageCard() {
  const lang = useLang();
  const options: Lang[] = ["ar", "en"];
  return (
    <Card title={t("settings.language")} icon="eye">
      <div className="seg" role="group" aria-label={t("settings.language")} style={{ alignSelf: "flex-start" }}>
        {options.map((o) => (
          <button key={o} type="button" className="seg-btn lang-opt" lang={o} aria-pressed={o === lang} onClick={() => setLang(o)}>
            {t(`settings.${o}`)}
          </button>
        ))}
      </div>
      <p className="row-meta">{t("settings.languageHint")}</p>
    </Card>
  );
}

function View({ c: raw }: { c: AppConfig }) {
  const c = {
    agent: raw.agent ?? {},
    spike: raw.spike ?? {},
    web: raw.web ?? {},
    store: raw.store ?? {},
    files: raw.files ?? {},
    alerts: raw.alerts ?? {},
  };
  const tg = { ...EMPTY_TG, ...raw.alerts?.telegram };
  const watch = c.files.watch_paths ?? [];
  return (
    <>
      <div className="settings-grid">
        <LanguageCard />
        <Section
          title={t("settings.agent")}
          icon="eye"
          rows={[
            ["settings.fastInterval", s(durNs(n(c.agent.fast_interval_ns)))],
            ["settings.slowInterval", s(durNs(n(c.agent.slow_interval_ns)))],
            ["settings.historyPoints", s(c.agent.history_points)],
            ["settings.maxIncidents", s(c.agent.max_incidents)],
            ["settings.procRoot", s(c.agent.proc_root)],
            ["settings.signatures", s(c.agent.signatures_path)],
            ["settings.socket", s(c.agent.socket_path)],
            ["settings.socketGroup", s(c.agent.socket_group)],
          ]}
        />
        <Section
          title={t("settings.spike")}
          icon="incident"
          rows={[
            ["settings.threshold", s(pct(n(c.spike.threshold_pct)))],
            ["settings.minPct", s(pct(n(c.spike.min_pct)))],
            ["settings.delta", s(pct(n(c.spike.delta_pct)))],
            ["settings.hysteresis", s(pct(n(c.spike.hysteresis_pct)))],
            ["settings.sustain", s(durNs(n(c.spike.sustain_ns)))],
            ["settings.recover", s(durNs(n(c.spike.recover_ns)))],
          ]}
        />
        <Section
          title={t("settings.web")}
          icon="dashboard"
          rows={[
            ["settings.sessionIdle", s(durNs(n(c.web.session_idle_ns)))],
            ["settings.tokenTtl", s(durNs(n(c.web.token_ttl_ns)))],
            ["settings.webSocket", s(c.web.socket_path)],
            ["settings.launchSocket", s(c.web.launch_socket_path)],
            ["settings.socketGroup", s(c.web.socket_group)],
          ]}
        />
        <Section
          title={t("settings.store")}
          icon="services"
          rows={[
            ["settings.database", s(c.store.path)],
            ["settings.rawRetention", s(durNs(n(c.store.raw_retention_ns)))],
            ["settings.minuteRetention", s(durNs(n(c.store.minute_retention_ns)))],
            ["settings.hourRetention", s(durNs(n(c.store.hour_retention_ns)))],
          ]}
        />
        <Section
          title={t("settings.files")}
          icon="files"
          rows={[
            ["settings.auditEvery", s(durNs(n(c.files.audit_every_ns)))],
            ["settings.maxEntries", s(n(c.files.max_entries).toLocaleString())],
            ["settings.debounce", s(durNs(n(c.files.watch_debounce_ns)))],
            ["settings.maxWatches", s(n(c.files.max_watches).toLocaleString())],
            ["settings.watchPaths", watch.length === 0 ? t("settings.none") : watch.map((w) => <Ltr key={w} className="block">{w}</Ltr>)],
          ]}
        />
        <Section
          title={t("settings.alerts")}
          icon="events"
          rows={[
            ["settings.minSeverity", c.alerts.min_severity ? t(`sev.${c.alerts.min_severity}` as Key) : "–"],
            ["settings.cooldown", s(durNs(n(c.alerts.cooldown_ns)))],
            ["settings.maxPerHour", s(c.alerts.max_per_hour)],
            [
              "settings.telegram",
              <span key="tg" className="badge" data-tone={tg.enabled ? "ok" : "dead"}>
                {tg.enabled ? t("settings.enabled") : t("settings.disabled")}
              </span>,
            ],
            ["settings.chatId", s(tg.chat_id)],
            ["settings.credFile", s(tg.credential_file)],
            ["settings.apiUrl", s(tg.api_url)],
          ]}
        />
      </div>
    </>
  );
}

export function Settings() {
  const config = useConfig();
  return (
    <>
      <div className="note">
        <b>{t("settings.readonly")}</b> {t("settings.intro")}
        <br />
        {t("settings.edit", { file: "/etc/vpswatch/config.yaml", svc: "vpswatch-agent" })}
      </div>
      <Async state={config} emptyTitle={t("settings.empty")} skeletonHeight={300}>
        {(c) => <View c={c} />}
      </Async>
    </>
  );
}
