import { useRef, useState, type ReactNode } from "react";
import { Async } from "../components/Async";
import { Panel } from "../components/Card";
import { CopyLine } from "../components/CopyLine";
import { AISection } from "../components/settings/AISection";
import { ChatSection } from "../components/settings/ChatSection";
import { BackupSection } from "../components/settings/BackupSection";
import { ChannelsSection } from "../components/settings/ChannelsSection";
import { ChecksSection } from "../components/settings/ChecksSection";
import { ConfigDetails } from "../components/settings/ConfigDetails";
import { FilesSection } from "../components/settings/FilesSection";
import { IgnoredSection } from "../components/settings/IgnoredSection";
import { LanguageSection } from "../components/settings/LanguageSection";
import { LockedSection } from "../components/settings/LockedSection";
import { NotificationsSection } from "../components/settings/NotificationsSection";
import { ProblemsSection } from "../components/settings/ProblemsSection";
import { ProjectsSection } from "../components/settings/ProjectsSection";
import { WatchesSection } from "../components/settings/WatchesSection";
import { UpdatesSection } from "../components/settings/UpdatesSection";
import { useConfig, useSettingsView } from "../lib/hooks";
import { t, type Key } from "../i18n";
import type { SettingsView } from "../lib/types";

function Locked({ off, children }: { off: boolean; children: ReactNode }) {
  return <fieldset disabled={off}>{children}</fieldset>;
}

function Notices({ view }: { view: SettingsView }) {
  return (
    <>
      {!view.writable && (
        <div className="notice" data-tone="warn" role="status">
          <p>
            <b>{t("settings.readOnlyTitle")}</b>
          </p>
          <p>{t("settings.readOnlyBody", { dir: view.locked.state_dir || "agent.state_dir" })}</p>
        </div>
      )}
      {view.needs_restart && (
        <div className="notice" data-tone="warn" role="status">
          <p>
            <b>{t("settings.restartTitle")}</b>
          </p>
          <p>{t("settings.restartBody")}</p>
          {view.restart_command && <CopyLine text={view.restart_command} />}
        </div>
      )}
    </>
  );
}

type Item = { key: string; label: Key; advanced?: boolean; body: ReactNode };

function Editable({ view }: { view: SettingsView }) {
  const off = !view.writable;
  const [epoch, setEpoch] = useState(0);
  const [current, setCurrent] = useState("channels");
  const detail = useRef<HTMLDivElement>(null);
  const select = (key: string) => {
    setCurrent(key);
    if (window.matchMedia("(max-width: 1023px)").matches) detail.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  };
  const items: Item[] = [
    { key: "channels", label: "settings.channels", body: <Locked off={off}><ChannelsSection view={view} /></Locked> },
    { key: "notify", label: "settings.notify", body: <Locked off={off}><NotificationsSection view={view} /></Locked> },
    { key: "language", label: "settings.language", body: <LanguageSection view={view} readOnly={off} /> },
    { key: "projects", label: "settings.projects", advanced: true, body: <Locked off={off}><ProjectsSection view={view} /></Locked> },
    { key: "watches", label: "watch.title", advanced: true, body: <Locked off={off}><WatchesSection view={view} /></Locked> },
    { key: "ignored", label: "settings.ignored", advanced: true, body: <Locked off={off}><IgnoredSection view={view} /></Locked> },
    { key: "ai", label: "ai.title", advanced: true, body: <Locked off={off}><AISection view={view} /></Locked> },
    { key: "chat", label: "chat.title", advanced: true, body: <Locked off={off}><ChatSection view={view} /></Locked> },
    { key: "problems", label: "settings.problems", advanced: true, body: <Locked off={off}><ProblemsSection view={view} /></Locked> },
    { key: "checks", label: "settings.checksTitle", advanced: true, body: <Locked off={off}><ChecksSection view={view} /></Locked> },
    { key: "files", label: "settings.filesTitle", advanced: true, body: <Locked off={off}><FilesSection view={view} /></Locked> },
    { key: "updates", label: "settings.updates", advanced: true, body: <Locked off={off}><UpdatesSection view={view} /></Locked> },
    { key: "locked", label: "settings.locked", advanced: true, body: <LockedSection view={view} /> },
    { key: "backup", label: "settings.backup", advanced: true, body: <BackupSection view={view} readOnly={off} onReplaced={() => setEpoch((n) => n + 1)} /> },
    { key: "all", label: "settings.allValues", advanced: true, body: <Details /> },
  ];
  const navItem = (it: Item) => (
    <li key={it.key}>
      <button type="button" className="set-nav-btn" aria-current={it.key === current ? "true" : undefined} aria-controls={`set-${it.key}`} onClick={() => select(it.key)}>
        {t(it.label)}
      </button>
    </li>
  );
  return (
    <div className="page-fit settings-split">
      <Panel title={t("nav.settings")} icon="settings" sub={t("settings.intro")}>
        <ul className="set-nav">{items.filter((it) => !it.advanced).map(navItem)}</ul>
        <p className="set-nav-group">{t("settings.advanced")}</p>
        <ul className="set-nav">{items.filter((it) => it.advanced).map(navItem)}</ul>
      </Panel>
      <div ref={detail} className="settings-detail">
        <Notices view={view} />
        {items.map((it) => (
          <div key={`${it.key}-${epoch}`} id={`set-${it.key}`} className="set-pane" hidden={it.key !== current}>
            {it.body}
          </div>
        ))}
      </div>
    </div>
  );
}

function Details() {
  const config = useConfig();
  return (
    <section className="plain-card surface-card">
      <h2 className="set-pane-title">{t("settings.allValues")}</h2>
      <p className="row-meta">{t("settings.allValuesHelp")}</p>
      <Async state={config} emptyTitle={t("settings.empty")} skeletonHeight={200}>
        {(c) => <ConfigDetails c={c} />}
      </Async>
    </section>
  );
}

export function Settings() {
  const view = useSettingsView();
  return (
    <Async state={view} emptyTitle={t("settings.empty")} skeletonHeight={300}>
      {(v) => <Editable view={v} />}
    </Async>
  );
}
