import { useMemo, useState } from "react";
import { Async } from "../components/Async";
import { Ltr } from "../components/Ltr";
import { Track } from "../components/Parts";
import { Panel } from "../components/Card";
import { Icon } from "../components/Icon";
import { useSheets } from "../lib/sheets";
import { useApps, useSettingsView } from "../lib/hooks";
import { projectsByApp } from "../lib/settings";
import { count, isZeroTime, pct, relative } from "../lib/format";
import { dataOf } from "../lib/feed";
import { locale, t, type Key } from "../i18n";
import { FILTERS, RANK, matchesFilter, matchesQuery, type Filter } from "../lib/apps";
import type { App, AppState } from "../lib/types";

const TONE: Record<AppState, string> = { running: "ok", stopped: "idle", failed: "bad", broken: "bad", unknown: "plain" };

export function StateBadge({ app }: { app: App }) {
  return (
    <span className="badge" data-tone={TONE[app.state]}>
      {t(`state.app.${app.state}` as Key)}
    </span>
  );
}

function Row({ app, projects, selected, onOpen }: { app: App; projects: string[]; selected: boolean; onOpen: (id: string) => void }) {
  const used = isZeroTime(app.last_used_at) ? t("apps.never") : relative(app.last_used_at);
  return (
    <li>
      <button type="button" className="app-row" aria-current={selected || undefined} aria-label={t("apps.open", { name: app.name })} onClick={() => onOpen(app.id)}>
        <span className="app-name">
          <Ltr className="app-name-text">{app.name}</Ltr>
          {!(app.kind === "site" && app.state === "broken") && <span className="kind">{t(`kind.${app.kind}` as Key)}{app.runtime ? ` · ${app.runtime}` : ""}</span>}
          {projects.length > 0 && (
            <span className="proj-chips" aria-label={t("apps.project")}>
              {projects.map((p) => (
                <span key={p} className="proj-chip" dir="auto">
                  {p}
                </span>
              ))}
            </span>
          )}
        </span>
        <span className="app-state">
          <StateBadge app={app} />
          {app.unused && app.state === "running" && <span className="kind">{t("apps.unusedTag")}</span>}
        </span>
        <span className="app-last">{used}</span>
        <span className="app-share">
          <Track value={app.mem_share_pct} color="var(--cat-mem)" label={`${app.name} ${pct(app.mem_share_pct)}`} />
          <output className="num">{pct(app.mem_share_pct)}</output>
        </span>
      </button>
    </li>
  );
}

function Rows({ apps, byApp, selected, onOpen }: { apps: App[]; byApp: Map<string, string[]>; selected: string | null; onOpen: (id: string) => void }) {
  return (
    <>
      {apps.map((a) => (
        <Row key={a.id} app={a} projects={byApp.get(a.id) ?? []} selected={a.id === selected} onOpen={onOpen} />
      ))}
    </>
  );
}

export function Apps() {
  const state = useApps();
  const sheets = useSheets();
  const [filter, setFilter] = useState<Filter>("all");
  const [query, setQuery] = useState("");
  const [sysChoice, setSysChoice] = useState<boolean | null>(null);
  const all = dataOf(state) ?? [];
  const settings = dataOf(useSettingsView());
  const projectList = settings?.settings.projects ?? [];
  const byApp = useMemo(() => projectsByApp(projectList), [projectList]);
  const [project, setProject] = useState<string | null>(null);
  const activeProject = project !== null && projectList.some((p) => p.name === project) ? project : null;

  const shown = useMemo(
    () =>
      all
        .filter((a) => matchesFilter(a, filter) && matchesQuery(a, query) && (activeProject === null || (byApp.get(a.id) ?? []).includes(activeProject)))
        .sort((a, b) => RANK[a.state] - RANK[b.state] || a.name.localeCompare(b.name, locale())),
    [all, filter, query, activeProject, byApp],
  );
  const mine = shown.filter((a) => !a.system);
  const system = shown.filter((a) => a.system);
  const sysOpen = sysChoice ?? (mine.length === 0 || query.trim() !== "");
  const top = sheets.stack[sheets.stack.length - 1];
  const selected = top?.kind === "app" ? top.id : null;
  const open = (id: string) => (selected === id ? undefined : sheets.open("app", id));

  return (
    <div className="page-fit apps">
      <div className="apps-bar">
        <input className="search" type="search" placeholder={t("apps.search")} aria-label={t("apps.search")} value={query} onChange={(e) => setQuery(e.target.value)} />
        <div className="seg" role="group" aria-label={t("apps.filter")}>
          {FILTERS.map((f) => {
            const n = all.filter((a) => matchesFilter(a, f)).length;
            return (
              <button key={f} type="button" className="seg-btn" data-empty={n === 0} aria-pressed={f === filter} onClick={() => setFilter(f)}>
                {t(`apps.f.${f}` as Key)} <span className="num">{count(n)}</span>
              </button>
            );
          })}
        </div>
        {projectList.length > 0 && (
          <div className="seg" role="group" aria-label={t("apps.projectFilter")}>
            <button type="button" className="seg-btn" aria-pressed={activeProject === null} onClick={() => setProject(null)}>
              {t("apps.allProjects")}
            </button>
            {projectList.map((p) => (
              <button key={p.name} type="button" className="seg-btn" aria-pressed={activeProject === p.name} onClick={() => setProject(p.name)}>
                <span dir="auto">{p.name}</span> <span className="num">{count((p.apps ?? []).length)}</span>
              </button>
            ))}
          </div>
        )}
      </div>
      <Panel title={t("nav.apps")} icon="services" sub={t("apps.intro")}>
        <Async state={state} isEmpty={(l) => l.length === 0} emptyTitle={t("apps.empty")} emptyHint={t("apps.emptyHint")} skeletonHeight={320}>
          {() =>
            shown.length === 0 ? (
              <div className="state">
                <strong>{t("apps.noMatch")}</strong>
                <span>{t("apps.noMatchHint")}</span>
              </div>
            ) : (
              <ul className="app-list">
                <li className="app-head" aria-hidden="true">
                  <span>{t("apps.colName")}</span>
                  <span>{t("apps.colState")}</span>
                  <span>{t("apps.colLast")}</span>
                  <span>{t("apps.colMem")}</span>
                </li>
                <Rows apps={mine} byApp={byApp} selected={selected} onOpen={open} />
                {system.length > 0 && (
                  <li className="app-group">
                    <button type="button" className="app-group-btn" aria-expanded={sysOpen} onClick={() => setSysChoice(!sysOpen)}>
                      <Icon name="chevron" size={12} />
                      {t("apps.system")} <span className="num">{count(system.length)}</span>
                      <span className="row-meta">{t("apps.systemHint")}</span>
                    </button>
                  </li>
                )}
                {sysOpen && <Rows apps={system} byApp={byApp} selected={selected} onOpen={open} />}
              </ul>
            )
          }
        </Async>
      </Panel>
    </div>
  );
}
