import { useId, useState } from "react";
import { WatchForm } from "../watch/WatchForm";
import { Async } from "../Async";
import { GroupHistory } from "../GroupHistory";
import { InsightCard } from "../InsightCard";
import { AppWhere } from "../analysis/AppWhere";
import { Ltr } from "../Ltr";
import { Track } from "../Parts";
import { Fact, Section } from "../Section";
import { StateBadge } from "../../pages/Apps";
import { dataOf } from "../../lib/feed";
import { CpuPct } from "../CpuPct";
import { useApp, useApps, useOverview, useSettingsView, useStatus } from "../../lib/hooks";
import { insightsForApp } from "../../lib/insights";
import { describeCron } from "../../lib/cron";
import { bytes, count, dateTime, isZeroTime, pct, relative, since } from "../../lib/format";
import { iso, t, tx, type Key } from "../../i18n";
import type { App, AppDomain } from "../../lib/types";

const SLOW_MS = 500;
const seconds = (ms: number): string => iso(ms < 1000 ? `${Math.round(ms)}ms` : `${(ms / 1000).toFixed(ms < 10_000 ? 1 : 0)}s`);

function Domain({ d }: { d: AppDomain }) {
  const human = Math.max(0, d.requests_24h - d.bot_requests_24h);
  const paths = d.top_paths ?? [];
  const slow = (d.slow_paths ?? []).filter((p) => (p.avg_millis ?? 0) >= SLOW_MS);
  return (
    <div className="domain">
      <div className="domain-head">
        <Ltr className="domain-name">{d.name}</Ltr>
        <span className="row-meta">{isZeroTime(d.last_request_at) ? t("app.noTraffic") : `${t("app.lastRequest")}: ${relative(d.last_request_at)}`}</span>
      </div>
      {(d.upstream_missing ?? []).length > 0 && <p className="domain-warn">{t("app.upstreamMissing", { ports: (d.upstream_missing ?? []).join(", ") })}</p>}
      {d.has_traffic && (
        <ul className="plain-list">
          <li>
            <span>{t("app.requests")}</span>
            <span className="num">
              {t("app.reqHuman", { n: count(human) })}
              {d.bot_requests_24h > 0 ? ` · ${t("app.reqBots", { n: count(d.bot_requests_24h) })}` : ""}
            </span>
          </li>
          <li>
            <span>{t("app.errors")}</span>
            <span className="num">{count(d.errors_5xx_24h)}</span>
          </li>
        </ul>
      )}
      {(d.timed_requests ?? 0) > 0 && <p className="row-meta">{t("app.speed", { p50: seconds(d.p50_millis ?? 0), p95: seconds(d.p95_millis ?? 0) })}</p>}
      {paths.length > 0 && (
        <>
          <h4 className="section-title">{t("app.topPaths")}</h4>
          <ul className="plain-list">
            {paths.slice(0, 5).map((p) => (
              <li key={p.path}>
                <Ltr className="mono">{p.path}</Ltr>
                <span className="num">{t("app.reqCount", { n: count(p.requests) })}{p.errors_5xx > 0 ? ` · ${t("app.errCount", { n: count(p.errors_5xx) })}` : ""}</span>
              </li>
            ))}
          </ul>
        </>
      )}
      {slow.length > 0 && (
        <>
          <h4 className="section-title">{t("app.slowPaths")}</h4>
          <ul className="plain-list">
            {slow.map((p) => (
              <li key={p.path}>
                <Ltr className="mono">{p.path}</Ltr>
                <span className="num">{t("app.slowTime", { avg: seconds(p.avg_millis ?? 0), p95: seconds(p.p95_millis ?? 0), max: seconds(p.max_millis ?? 0), n: count(p.timed ?? 0) })}</span>
              </li>
            ))}
          </ul>
          <p className="row-meta">{t("app.slowNote")}</p>
        </>
      )}
    </div>
  );
}

function Follow({ id }: { id: string }) {
  const writable = Boolean(dataOf(useSettingsView())?.writable);
  const [open, setOpen] = useState(false);
  if (!writable) return null;
  return open ? (
    <div className="watch-inline">
      <WatchForm target={`app:${id}`} onDone={() => setOpen(false)} />
    </div>
  ) : (
    <button type="button" className="btn btn-ghost edge-light btn-sm watch-follow" onClick={() => setOpen(true)}>
      {t("watch.follow")}
    </button>
  );
}

function Detail({ app }: { app: App }) {
  const overview = useOverview();
  const status = useStatus();
  const problems = insightsForApp(dataOf(overview)?.insights ?? [], app.id);
  const domains = app.domains ?? [];
  const ports = app.ports ?? [];
  const cron = app.cron ?? [];
  const groups = app.group_keys ?? [];
  const historyOff = status.status === "ok" && !status.data.has_store;
  const reasonKey = `reason.${app.state_reason}` as Key;
  const reason = t(reasonKey) === reasonKey ? t("reason.unknown") : t(reasonKey);
  const uid = useId();

  return (
    <div className="app-detail">
      <div className="badges">
        <StateBadge app={app} />
        <span className="kind">{t(`kind.${app.kind}` as Key)}{app.runtime ? ` · ${app.runtime}` : ""}</span>
        {app.system && <span className="kind">{t("kind.system")}</span>}
      </div>
      <Follow id={app.id} />

      {problems.length > 0 && (
        <Section id={`${uid}-problem`} title={t("app.problem")}>
          <div className="stack-v">
            {problems.map((i) => (
              <InsightCard key={i.id} insight={i} compact />
            ))}
          </div>
        </Section>
      )}

      <Section id={`${uid}-what`} title={t("app.what")}>
        <dl className="facts">
          {app.runtime && <Fact label={t("app.runtime")}><Ltr>{app.runtime}</Ltr></Fact>}
          {app.owner && <Fact label={t("app.owner")}><Ltr>{app.owner}</Ltr></Fact>}
          <Fact label={t("app.folder")}>{app.dir ? <Ltr className="mono">{app.dir}</Ltr> : t("app.none")}</Fact>
          <Fact label={t("app.ports")}>{ports.length > 0 ? <Ltr className="num">{ports.join(", ")}</Ltr> : t("app.none")}</Fact>
          <Fact label={t("app.domains")}>
            {domains.length > 0 ? (
              <span className="domain-tags">
                {domains.map((d, i) => (
                  <Ltr key={`${i}:${d.name}`} className="kind">{d.name}</Ltr>
                ))}
              </span>
            ) : (
              t("app.none")
            )}
          </Fact>
        </dl>
      </Section>

      <Section id={`${uid}-running`} title={t("app.running")}>
        <p className="plain-sentence">
          <StateBadge app={app} /> {reason}
          {tx(app.state_detail) && <span className="row-meta"> · {tx(app.state_detail)}</span>}
        </p>
        {!isZeroTime(app.state_since) && (
          <p className="plain-sentence">
            {t("app.stateSince")}: {since(app.state_since, app.since_exact)}
            <span className="row-meta"> ({dateTime(app.state_since)})</span>
          </p>
        )}
      </Section>

      <Section id={`${uid}-used`} title={t("app.used")}>
        <p className="plain-sentence">
          {t("app.lastUsed")}: {isZeroTime(app.last_used_at) ? t("app.noUse") : relative(app.last_used_at)}
        </p>
        {app.unused && <p className="note">{t("app.unusedNote")}</p>}
        {domains.length > 0 ? domains.map((d, i) => <Domain key={`${i}:${d.name}`} d={d} />) : <p className="row-meta">{t("app.noTraffic")}</p>}
        <h4 className="section-title">{t("app.cron")}</h4>
        {cron.length === 0 ? (
          <p className="row-meta">{t("app.cronNone")}</p>
        ) : (
          <ul className="plain-list">
            {cron.map((c, i) => {
              const sentence = describeCron(c.schedule);
              return (
                <li key={i}>
                  <span className="cron-when">
                    {sentence ? (
                      <>
                        <span>{sentence}</span>
                        <Ltr className="mono cron-raw">{c.schedule}</Ltr>
                      </>
                    ) : (
                      <Ltr className="mono">{c.schedule}</Ltr>
                    )}
                  </span>
                  <Ltr className="mono wrap-text">{c.command}</Ltr>
                </li>
              );
            })}
          </ul>
        )}
      </Section>

      <Section id={`${uid}-cost`} title={t("app.cost")}>
        <dl className="facts">
          <Fact label={t("app.cpuNow")}><CpuPct value={app.cpu_pct} core /></Fact>
          <Fact label={t("app.cpuAvg")}><CpuPct value={app.avg_cpu_pct} core /></Fact>
          <Fact label={t("app.memHeld")}><span className="num">{bytes(app.mem.anon_bytes)}</span></Fact>
          <Fact label={t("app.memShare")}>
            <span className="share">
              <Track value={app.mem_share_pct} color="var(--cat-mem)" label={`${t("app.memShare")} ${pct(app.mem_share_pct)}`} />
              <output className="num">{pct(app.mem_share_pct)}</output>
            </span>
          </Fact>
          <Fact label={t("app.procs")}><span className="num">{app.proc_count}</span></Fact>
        </dl>
      </Section>

      <Section id={`${uid}-history`} title={t("app.history")}>
        {groups[0] ? <GroupHistory key={groups[0]} groupKey={groups[0]} historyOff={historyOff} /> : <p className="row-meta">{t("app.noHistory")}</p>}
      </Section>

      <AppWhere appId={app.id} id={`${uid}-where`} />

      <details className="tech-details app-tech surface-card">
        <summary>{t("common.details")}</summary>
        <dl className="facts">
          <Fact label={t("app.tech.ids")}><Ltr className="mono">{app.id}</Ltr></Fact>
          <Fact label={t("app.tech.groups")}>{groups.length > 0 ? groups.map((g) => <Ltr key={g} className="mono block">{g}</Ltr>) : t("app.none")}</Fact>
          <Fact label={t("app.tech.restarts")}><span className="num">{app.restarts}</span></Fact>
          <Fact label={t("app.tech.reason")}><Ltr className="mono">{app.state_reason}</Ltr></Fact>
          <Fact label={t("app.firstSeen")}>{isZeroTime(app.first_seen) ? t("app.none") : dateTime(app.first_seen)}</Fact>
          <Fact label={t("app.tech.cpuWindow")}>{isZeroTime(app.last_active_at) ? t("app.none") : relative(app.last_active_at)}</Fact>
          <Fact label={t("app.tech.output")}>{isZeroTime(app.last_output_at) ? t("app.none") : relative(app.last_output_at)}</Fact>
          {domains.map((d, i) => (
            <Fact key={`${i}:${d.name}`} label={`${t("app.tech.linked")}`}>
              <Ltr className="mono block">{d.name}: {d.linked_by}</Ltr>
              <Ltr className="mono block">{d.file}</Ltr>
              {(d.upstream_ports ?? []).length > 0 && <Ltr className="mono block">{t("app.tech.upstream")}: {(d.upstream_ports ?? []).join(", ")}</Ltr>}
            </Fact>
          ))}
        </dl>
      </details>
    </div>
  );
}

export function AppTitle({ id }: { id: string }) {
  const app = (dataOf(useApps()) ?? []).find((a) => a.id === id);
  return <>{app ? app.name : id}</>;
}

export function AppSheet({ id }: { id: string }) {
  const state = useApp(id);
  return (
    <Async state={state} skeletonHeight={400} errorTitle={(m) => (m === "Not found" ? `${t("app.notFound")}. ${t("app.notFoundHint")}` : null)}>
      {(a) => <Detail app={a} />}
    </Async>
  );
}
