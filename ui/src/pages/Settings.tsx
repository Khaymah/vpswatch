import type { ReactNode } from "react";
import { Async } from "../components/Async";
import { CopyLine } from "../components/CopyLine";
import { AISection } from "../components/settings/AISection";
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
import { UpdatesSection } from "../components/settings/UpdatesSection";
import { useConfig, useSettingsView } from "../lib/hooks";
import { t } from "../i18n";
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

function Editable({ view }: { view: SettingsView }) {
  const off = !view.writable;
  return (
    <div className="settings-page">
      <p className="page-intro">{t("settings.intro")}</p>
      <Notices view={view} />
      <LanguageSection view={view} readOnly={off} />
      <Locked off={off}>
        <NotificationsSection view={view} />
        <ChannelsSection view={view} />
        <AISection view={view} />
        <ProblemsSection view={view} />
        <FilesSection view={view} />
        <ChecksSection view={view} />
        <IgnoredSection view={view} />
        <ProjectsSection view={view} />
        <UpdatesSection view={view} />
      </Locked>
      <LockedSection view={view} />
      <BackupSection view={view} readOnly={off} />
      <Details />
    </div>
  );
}

function Details() {
  const config = useConfig();
  return (
    <details className="plain-card surface-card">
      <summary>{t("settings.allValues")}</summary>
      <p className="row-meta">{t("settings.allValuesHelp")}</p>
      <Async state={config} emptyTitle={t("settings.empty")} skeletonHeight={200}>
        {(c) => <ConfigDetails c={c} />}
      </Async>
    </details>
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

