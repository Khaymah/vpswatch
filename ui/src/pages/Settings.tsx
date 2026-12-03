import type { ReactNode } from "react";
import { Async } from "../components/Async";
import { Card } from "../components/Card";
import { useConfig } from "../lib/hooks";
import { durNs, pct } from "../lib/format";
import type { AppConfig } from "../lib/types";
import type { IconName } from "../components/Icon";

type Row = [string, ReactNode];

function Section({ title, icon, rows }: { title: string; icon: IconName; rows: Row[] }) {
  return (
    <Card title={title} icon={icon}>
      <div>
        {rows.map(([k, v]) => (
          <div className="kv" key={k}>
            <span>{k}</span>
            <span className="wrap">{v}</span>
          </div>
        ))}
      </div>
    </Card>
  );
}

const s = (v: unknown): string => (v === null || v === undefined || v === "" ? "–" : String(v));
const n = (v: unknown): number => (typeof v === "number" ? v : 0);

const EMPTY_TG = { enabled: false, credential_file: "", chat_id: "", api_url: "" };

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
      <div className="note">
        <b>Read-only.</b> Edit <code>/etc/vpswatch/config.yaml</code> on the server and restart <code>vpswatch-agent</code>.
      </div>
      <div className="settings-grid">
        <Section
          title="Agent"
          icon="eye"
          rows={[
            ["Fast interval", durNs(n(c.agent.fast_interval_ns))],
            ["Slow interval", durNs(n(c.agent.slow_interval_ns))],
            ["History points", s(c.agent.history_points)],
            ["Max incidents kept", s(c.agent.max_incidents)],
            ["Proc root", s(c.agent.proc_root)],
            ["Signatures file", s(c.agent.signatures_path)],
            ["Socket", s(c.agent.socket_path)],
            ["Socket group", s(c.agent.socket_group)],
          ]}
        />
        <Section
          title="Incident detection"
          icon="incident"
          rows={[
            ["Threshold", pct(n(c.spike.threshold_pct))],
            ["Minimum", pct(n(c.spike.min_pct))],
            ["Delta over baseline", pct(n(c.spike.delta_pct))],
            ["Hysteresis", pct(n(c.spike.hysteresis_pct))],
            ["Sustain", durNs(n(c.spike.sustain_ns))],
            ["Recover", durNs(n(c.spike.recover_ns))],
          ]}
        />
        <Section
          title="Web"
          icon="dashboard"
          rows={[
            ["Session idle timeout", durNs(n(c.web.session_idle_ns))],
            ["Launch token lifetime", durNs(n(c.web.token_ttl_ns))],
            ["Web socket", s(c.web.socket_path)],
            ["Launch socket", s(c.web.launch_socket_path)],
            ["Socket group", s(c.web.socket_group)],
          ]}
        />
        <Section
          title="History store"
          icon="services"
          rows={[
            ["Database", s(c.store.path)],
            ["Raw (1s) retention", durNs(n(c.store.raw_retention_ns))],
            ["Per-minute retention", durNs(n(c.store.minute_retention_ns))],
            ["Per-hour retention", durNs(n(c.store.hour_retention_ns))],
          ]}
        />
        <Section
          title="File audit and watch"
          icon="files"
          rows={[
            ["Audit every", durNs(n(c.files.audit_every_ns))],
            ["Max entries per scan", n(c.files.max_entries).toLocaleString()],
            ["Watch debounce", durNs(n(c.files.watch_debounce_ns))],
            ["Max watches", n(c.files.max_watches).toLocaleString()],
            ["Watched paths", watch.length === 0 ? "none" : watch.join(", ")],
          ]}
        />
        <Section
          title="Alerts"
          icon="events"
          rows={[
            ["Minimum severity", s(c.alerts.min_severity)],
            ["Cooldown", durNs(n(c.alerts.cooldown_ns))],
            ["Max per hour", s(c.alerts.max_per_hour)],
            [
              "Telegram",
              <span key="tg" className="badge" data-tone={tg.enabled ? "ok" : "dead"}>
                {tg.enabled ? "enabled" : "disabled"}
              </span>,
            ],
            ["Chat ID", s(tg.chat_id)],
            ["Credential file", s(tg.credential_file)],
            ["API URL", s(tg.api_url)],
          ]}
        />
      </div>
    </>
  );
}

export function Settings() {
  const config = useConfig();
  return (
    <Async state={config} emptyTitle="No configuration" skeletonHeight={300}>
      {(c) => <View c={c} />}
    </Async>
  );
}
