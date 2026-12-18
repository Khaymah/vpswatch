import { t, type Key } from "../i18n";
import { Async } from "../components/Async";
import { Panel } from "../components/Card";
import { EventTable } from "../components/EventTable";
import { Ltr } from "../components/Ltr";
import { Schedules } from "../components/Schedules";
import { Slow } from "../components/Databases";
import { AccessCard } from "../components/security/HostCards";
import { Link, useNav, useSearchParam } from "../lib/router";
import { appLink, groupLink } from "../lib/nav";
import { useApps, useEvents, useFileAudit, useInventory, usePosture, useServiceKeys } from "../lib/hooks";
import { count, isZeroTime, relative } from "../lib/format";
import type { App, Inventory, VpsEvent } from "../lib/types";

const TABS = ["ops", "run", "cron", "web", "security", "ssh", "crash"] as const;
type LogsTab = (typeof TABS)[number];
const TAB_TITLE: Record<LogsTab, Key> = { ops: "logs.ops", run: "logs.run", cron: "logs.cron", web: "logs.web", security: "logs.security", ssh: "logs.ssh", crash: "logs.crash" };
const TAB_SUB: Record<LogsTab, Key> = { ops: "logs.opsSub", run: "logs.runSub", cron: "logs.cronSub", web: "logs.webSub", security: "logs.securitySub", ssh: "logs.sshSub", crash: "logs.crashSub" };
const TAB_ICON = { ops: "settings", run: "services", cron: "clock", web: "network", security: "eye", ssh: "eye", crash: "alert" } as const;

const OPS_KINDS = new Set(["settings_changed", "agent_started", "agent_updated", "app_deployed"]);
const RUN_KINDS = new Set(["unit_failed", "app_restarted"]);
const SECURITY_KINDS = new Set(["file_changed", "packages_changed"]);

function EventsOf({ events, kinds, empty }: { events: VpsEvent[]; kinds: Set<string>; empty: Key }) {
  const rows = events.filter((e) => kinds.has(e.kind)).sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime());
  if (rows.length === 0) {
    return (
      <div className="state">
        <strong>{t(empty)}</strong>
      </div>
    );
  }
  return <EventTable rows={rows} />;
}

function UnitName({ name }: { name: string }) {
  const known = useServiceKeys();
  if (!known.has(name)) return <Ltr className="mono">{name}</Ltr>;
  return (
    <Link to={groupLink(name)} className="inline-link">
      <Ltr className="mono">{name}</Ltr>
    </Link>
  );
}

function Troubled({ inv }: { inv: Inventory }) {
  const units = (inv.units ?? []).filter((u) => u.active_state === "failed" || u.n_restarts > 0).sort((a, b) => Number(b.active_state === "failed") - Number(a.active_state === "failed") || b.n_restarts - a.n_restarts);
  if (units.length === 0) return <p className="plain-sentence">{t("logs.runNone")}</p>;
  return (
    <div className="table-wrap">
      <table className="table logs-units">
        <thead>
          <tr>
            <th>{t("logs.unit")}</th>
            <th className="logs-state">{t("tech.state")}</th>
            <th className="r logs-num">{t("logs.restarts")}</th>
          </tr>
        </thead>
        <tbody>
          {units.map((u) => (
            <tr key={u.name}>
              <td><span className="ev-clip"><UnitName name={u.name} /></span></td>
              <td><span className="badge" data-tone={u.active_state === "failed" ? "bad" : "idle"}>{u.active_state === "failed" ? t("logs.failed") : t("logs.restarting")}</span></td>
              <td className="r num">{count(u.n_restarts)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Sites({ apps }: { apps: App[] }) {
  const rows = apps.flatMap((a) => (a.domains ?? []).map((d) => ({ app: a, d }))).sort((x, y) => y.d.requests_24h - x.d.requests_24h);
  if (rows.length === 0) {
    return (
      <div className="state">
        <strong>{t("logs.webNone")}</strong>
      </div>
    );
  }
  return (
    <div className="table-wrap">
      <table className="table logs-sites">
        <thead>
          <tr>
            <th>{t("logs.site")}</th>
            <th>{t("logs.app")}</th>
            <th className="r logs-num">{t("logs.requests")}</th>
            <th className="r logs-num">{t("logs.bots")}</th>
            <th className="r logs-num">{t("logs.errors5xx")}</th>
            <th className="r logs-num">p95</th>
            <th className="logs-when">{t("logs.lastRequest")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(({ app, d }) => (
            <tr key={`${app.id}:${d.name}`}>
              <td><span className="ev-clip"><Ltr className="mono">{d.name}</Ltr></span></td>
              <td><span className="ev-clip"><Link to={appLink(app.id)} className="inline-link">{app.name}</Link></span></td>
              <td className="r num">{d.has_traffic ? count(d.requests_24h) : "–"}</td>
              <td className="r num">{d.has_traffic ? count(d.bot_requests_24h) : "–"}</td>
              <td className="r num" data-bad={d.errors_5xx_24h > 0 || undefined}>{d.has_traffic ? count(d.errors_5xx_24h) : "–"}</td>
              <td className="r num">{d.p95_millis ? t("logs.ms", { n: count(d.p95_millis) }) : "–"}</td>
              <td className="num">{isZeroTime(d.last_request_at) ? t("rel.never") : relative(d.last_request_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Crashes() {
  const audit = useFileAudit();
  return (
    <Async state={audit} isEmpty={(a) => isZeroTime(a.at)} emptyTitle={t("files.noAudit")} emptyHint={t("files.noAuditHint")} skeletonHeight={160}>
      {(a) => {
        const dbs = a.databases ?? [];
        const my = dbs.some((d) => d.engine === "mysql") || a.slow_queries?.known;
        const pg = dbs.some((d) => d.engine === "postgres") || a.pg_slow_queries?.known;
        return (
          <div className="logs-stack">
            {!my && !pg && <p className="plain-sentence">{t("logs.noDb")}</p>}
            {my && (
              <>
                <h3 className="section-title">{t("db.slowTitle")}</h3>
                <Slow slow={a.slow_queries} engine="mysql" />
              </>
            )}
            {pg && (
              <>
                <h3 className="section-title">{t("db.slowTitlePg")}</h3>
                <Slow slow={a.pg_slow_queries} engine="postgres" />
              </>
            )}
            <p className="row-meta">{t("logs.phpSlow")}</p>
          </div>
        );
      }}
    </Async>
  );
}

export function Logs() {
  const { navigate } = useNav();
  const asked = useSearchParam("tab");
  const tab: LogsTab = (TABS as readonly string[]).includes(asked ?? "") ? (asked as LogsTab) : "ops";
  const setTab = (k: LogsTab) => navigate(`/logs?tab=${k}`, { replace: true, keepScroll: true });
  const events = useEvents("7d", 500);
  const inv = useInventory();
  const apps = useApps();
  const posture = usePosture();

  return (
    <div className="page-fit logs">
      <Panel
        title={t(TAB_TITLE[tab])}
        icon={TAB_ICON[tab]}
        sub={t(TAB_SUB[tab])}
        actions={
          <div className="seg" role="group" aria-label={t("logs.view")}>
            {TABS.map((k) => (
              <button key={k} type="button" className="seg-btn" aria-pressed={k === tab} onClick={() => setTab(k)}>
                {t(TAB_TITLE[k])}
              </button>
            ))}
          </div>
        }
      >
        {(tab === "ops" || tab === "security") && (
          <Async state={events} skeletonHeight={240}>
            {(all) => <EventsOf events={all} kinds={tab === "ops" ? OPS_KINDS : SECURITY_KINDS} empty={tab === "ops" ? "logs.opsEmpty" : "logs.securityEmpty"} />}
          </Async>
        )}
        {tab === "run" && (
          <div className="logs-stack">
            <h3 className="section-title">{t("logs.runNow")}</h3>
            <Async state={inv} isEmpty={(i) => isZeroTime(i.at)} emptyTitle={t("health.noInventory")} skeletonHeight={120}>
              {(i) => <Troubled inv={i} />}
            </Async>
            <h3 className="section-title">{t("logs.runEvents")}</h3>
            <Async state={events} skeletonHeight={160}>
              {(all) => <EventsOf events={all} kinds={RUN_KINDS} empty="logs.runEmpty" />}
            </Async>
          </div>
        )}
        {tab === "cron" && (
          <Async state={inv} isEmpty={(i) => isZeroTime(i.at)} emptyTitle={t("health.noInventory")} emptyHint={t("health.noInventoryHint")} skeletonHeight={200}>
            {(i) => <Schedules inv={i} withCron />}
          </Async>
        )}
        {tab === "web" && (
          <Async state={apps} skeletonHeight={200}>
            {(list) => <Sites apps={list} />}
          </Async>
        )}
        {tab === "ssh" && (
          <Async state={posture} isEmpty={(p) => isZeroTime(p.at)} emptyTitle={t("logs.sshPending")} skeletonHeight={200}>
            {(p) => <AccessCard p={p} />}
          </Async>
        )}
        {tab === "crash" && <Crashes />}
      </Panel>
    </div>
  );
}
