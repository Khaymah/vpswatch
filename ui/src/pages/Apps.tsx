import { useMemo, useState } from "react";
import { Async } from "../components/Async";
import { Ltr } from "../components/Ltr";
import { Track } from "../components/Parts";
import { Link } from "../lib/router";
import { useApps, useSettingsView } from "../lib/hooks";
import { projectsByApp } from "../lib/settings";
import { appLink } from "../lib/nav";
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

function Row({ app, projects }: { app: App; projects: string[] }) {
  const used = isZeroTime(app.last_used_at) ? t("apps.never") : relative(app.last_used_at);
  return (
    <li>
      <Link to={appLink(app.id)} className="app-row" aria-label={t("apps.open", { name: app.name })}>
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
      </Link>
    </li>
  );
}

function List({ apps, byApp }: { apps: App[]; byApp: Map<string, string[]> }) {
  return (
    <ul className="app-list">
      <li className="app-head" aria-hidden="true">
        <span>{t("apps.colName")}</span>
        <span>{t("apps.colState")}</span>
        <span>{t("apps.colLast")}</span>
        <span>{t("apps.colMem")}</span>
      </li>
      {apps.map((a) => (
        <Row key={a.id} app={a} projects={byApp.get(a.id) ?? []} />
      ))}
    </ul>
  );
}

export function Apps() {
  const state = useApps();
  const [filter, setFilter] = useState<Filter>("all");
  const [query, setQuery] = useState("");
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

  return (
    <div className="apps-page">
      <p className="page-intro">{t("apps.intro")}</p>
      <div className="toolbar">
        <input className="search" type="search" placeholder={t("apps.search")} aria-label={t("apps.search")} value={query} onChange={(e) => setQuery(e.target.value)} />
        <div className="chips" role="group" aria-label={t("apps.filter")}>
          {FILTERS.map((f) => {
            const n = all.filter((a) => matchesFilter(a, f)).length;
            return (
              <button key={f} type="button" className="chip" data-empty={n === 0} aria-pressed={f === filter} onClick={() => setFilter(f)}>
                {t(`apps.f.${f}` as Key)} <span className="num">({count(n)})</span>
              </button>
            );
          })}
        </div>
      </div>
      {projectList.length > 0 && (
        <div className="project-filter" role="group" aria-label={t("apps.projectFilter")}>
          <span className="chips-label">{t("apps.project")}</span>
          <button type="button" className="chip" aria-pressed={activeProject === null} onClick={() => setProject(null)}>
            {t("apps.allProjects")}
          </button>
          {projectList.map((p) => (
            <button key={p.name} type="button" className="chip" aria-pressed={activeProject === p.name} onClick={() => setProject(p.name)}>
              <span dir="auto">{p.name}</span> <span className="num">({count((p.apps ?? []).length)})</span>
            </button>
          ))}
        </div>
      )}
      <Async state={state} isEmpty={(l) => l.length === 0} emptyTitle={t("apps.empty")} emptyHint={t("apps.emptyHint")} skeletonHeight={320}>
        {() =>
          shown.length === 0 ? (
            <div className="state">
              <strong>{t("apps.noMatch")}</strong>
              <span>{t("apps.noMatchHint")}</span>
            </div>
          ) : (
            <>
              {mine.length > 0 && (
                <div className="plain-card surface-card">
                  <List apps={mine} byApp={byApp} />
                </div>
              )}
              {system.length > 0 && (
                <details className="sys-group plain-card surface-card" open={mine.length === 0 || query.trim() !== ""}>
                  <summary>
                    {t("apps.system")} <span className="row-meta num">({system.length})</span>
                  </summary>
                  <p className="row-meta">{t("apps.systemHint")}</p>
                  <List apps={system} byApp={byApp} />
                </details>
              )}
            </>
          )
        }
      </Async>
    </div>
  );
}
