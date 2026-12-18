import { t, tx } from "../i18n";
import { Ltr } from "../components/Ltr";
import { Async } from "../components/Async";
import { Panel } from "../components/Card";
import { CompactList } from "../components/CompactList";
import { CpuHistoryCard } from "../components/CpuHistoryCard";
import { IncidentCause } from "../components/IncidentCause";
import { CauseBadge, KindTag, StackBar, Track } from "../components/Parts";
import { useMemo, useState } from "react";
import { useNav, useSearchParam } from "../lib/router";
import { useSheets } from "../lib/sheets";
import type { Group } from "../lib/compact";
import { useConfig, useIncident, useIncidents, useLive, useServiceKeys } from "../lib/hooks";
import { dataOf } from "../lib/feed";
import { bytes, cmdline, dateTime, incidentDuration, isOpen, pct, relative } from "../lib/format";
import type { Cause, Incident, Live } from "../lib/types";

const CAUSE_COLOR: Record<Cause, string> = {
  cpu: "var(--cat-cpu)",
  iowait: "var(--cat-iowait)",
  steal: "var(--cat-steal)",
  unknown: "var(--text-tertiary)",
};

type View = "grouped" | "ordered" | "live";
const VIEWS: View[] = ["grouped", "ordered", "live"];

function groupOf(i: Incident): string {
  return i.culprits?.[0]?.group_key ?? `cause:${i.cause}`;
}

function CulpritName({ i }: { i: Incident }) {
  const top = i.culprits?.[0];
  return top ? <Ltr>{top.group_key}</Ltr> : <>{t("cpu.noCulprit")}</>;
}

function IncidentList({ list, view, selected }: { list: Incident[]; view: "grouped" | "ordered"; selected: Incident | null }) {
  const { navigate } = useNav();
  const pick = (g: Group<Incident>) => navigate(`/cpu?incident=${g.items[0]!.id}`, { replace: true, keepScroll: true });
  const row = (g: Group<Incident>) => {
    const last = g.items[0]!;
    const peak = Math.max(...g.items.map((i) => i.peak_cpu_pct));
    return {
      title: <CulpritName i={last} />,
      tag: (
        <>
          {isOpen(last) && <span className="badge" data-tone="open">{t("tech.open")}</span>} {view === "grouped" ? t("cpu.lastAt", { t: relative(last.started_at) }) : `${dateTime(last.started_at)} · ${incidentDuration(last)}`}
        </>
      ),
      value: pct(peak),
    };
  };
  const selectedKey = selected ? (view === "grouped" ? groupOf(selected) : String(selected.id)) : null;
  return (
    <CompactList
      items={list}
      keyOf={(i) => String(i.id)}
      groupBy={view === "grouped" ? groupOf : undefined}
      row={row}
      label={t("cpu.incidents")}
      empty={t("cpu.noIncidents")}
      onOpen={pick}
      selected={selectedKey}
    />
  );
}

function Occurrences({ group, selected }: { group: Incident[]; selected: number }) {
  const { navigate } = useNav();
  if (group.length < 2) return null;
  return (
    <div className="occurrences" role="group" aria-label={t("cpu.occurrences", { n: group.length })}>
      <span className="ver-side">{t("cpu.occurrences", { n: group.length })}</span>
      {group.slice(0, 24).map((i) => (
        <button key={i.id} type="button" className="chip num" aria-pressed={i.id === selected} title={`#${i.id} · ${pct(i.peak_cpu_pct)}`} onClick={() => navigate(`/cpu?incident=${i.id}`, { replace: true, keepScroll: true })}>
          {dateTime(i.started_at)}
        </button>
      ))}
    </div>
  );
}

function PeakBreakdown({ incident }: { incident: Incident }) {
  const c = incident.at_peak;
  const user = c.user_pct;
  const system = c.system_pct;
  const other = c.nice_pct + c.irq_pct + c.softirq_pct;
  const segments = [
    { label: t("cpu.user"), value: user, color: "var(--accent-blue)" },
    { label: t("cpu.system"), value: system, color: "var(--accent-blue-soft)" },
    { label: t("cpu.other"), value: other, color: "var(--accent-blue-strong)" },
    { label: t("cpu.iowait"), value: c.iowait_pct, color: "var(--cat-iowait)" },
    { label: t("cpu.steal"), value: c.steal_pct, color: "var(--cat-steal)" },
  ];
  return (
    <>
      <StackBar segments={segments} total={100} />
      <div className="legend num">
        {segments.map((s) => (
          <span key={s.label} style={{ color: s.color }}>
            <i />
            <em style={{ color: "var(--text-secondary)", fontStyle: "normal" }}>
              {s.label} {pct(s.value)}
            </em>
          </span>
        ))}
        <span style={{ color: "var(--color-track)" }}>
          <i />
          <em style={{ color: "var(--text-secondary)", fontStyle: "normal" }}>
            {t("cpu.idle")} {pct(c.idle_pct)}
          </em>
        </span>
      </div>
    </>
  );
}

function Detail({ incident }: { incident: Incident }) {
  const sheets = useSheets();
  const known = useServiceKeys();
  const open = isOpen(incident);
  const culprits = incident.culprits ?? [];
  const procs = incident.new_procs ?? [];
  const color = CAUSE_COLOR[incident.cause];
  const compare = [
    { label: t("cpu.baseline"), value: incident.base_cpu_pct, color: "var(--text-tertiary)" },
    { label: t("cpu.average"), value: incident.avg_cpu_pct, color: "var(--accent-blue)" },
    { label: t("cpu.peakLabel"), value: incident.peak_cpu_pct, color },
  ];
  return (
    <>
      <div className="page-head">
        <div className="row-main">
          <span className="row-val">{t("cpu.incident", { id: incident.id })}</span>
          <span className="row-meta num">
            {dateTime(incident.started_at)} → {open ? t("cpu.now") : dateTime(incident.ended_at)} · {incidentDuration(incident)}
          </span>
        </div>
        <span style={{ flex: 1 }} />
        {open && <span className="badge" data-tone="open">{t("cpu.openBadge")}</span>}
        <CauseBadge cause={incident.cause} />
      </div>
      <IncidentCause incident={incident} />
      <div className="detail-grid">
        {compare.map((c) => (
          <div className="stat" key={c.label}>
            <span>{c.label}</span>
            <b className="num">{pct(c.value)}</b>
            <Track value={c.value} color={c.color} label={`${c.label} ${pct(c.value)}`} />
          </div>
        ))}
      </div>
      <h3 className="section-title">{t("cpu.breakdown")}</h3>
      <PeakBreakdown incident={incident} />
      <h3 className="section-title">{t("cpu.culprits")}</h3>
      {culprits.length === 0 ? (
        <div className="state">
          <strong>{t("cpu.noCulprit")}</strong>
          <span>{incident.cause === "iowait" || incident.cause === "steal" ? t("cpu.noCulpritHost") : t("cpu.noCulpritNone")}</span>
        </div>
      ) : (
        <div className="culprit-list">
          {culprits.map((c) => (
            <div className="culprit" key={c.group_key}>
              <span className="name">
                {!known.has(c.group_key) ? (
                  <Ltr>{c.group_key}</Ltr>
                ) : (
                  <button type="button" className="link-btn inline" onClick={() => sheets.open("service", c.group_key)}>
                    <Ltr>{c.group_key}</Ltr>
                  </button>
                )}
              </span>
              <KindTag kind={c.kind} />
              <output className="num">{pct(c.cpu_pct)}</output>
              <output className="num">{pct(c.share_pct)}</output>
              <Track value={c.share_pct} color={color} label={`${c.group_key} ${pct(c.share_pct)}`} />
            </div>
          ))}
        </div>
      )}
      <h3 className="section-title">{t("cpu.newProcs")}</h3>
      {procs.length === 0 ? (
        <div className="state">
          <strong>{t("cpu.noNew")}</strong>
          <span>{t("cpu.noNewHint")}</span>
        </div>
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>{t("tech.pid")}</th>
                <th>{t("tech.command")}</th>
                <th>{t("tech.started")}</th>
                <th className="r">{t("tech.cpu")}</th>
                <th className="r">{t("tech.rss")}</th>
              </tr>
            </thead>
            <tbody>
              {procs.map((p) => (
                <tr key={`${p.key.pid}@${p.key.start_time}`}>
                  <td className="num">{p.key.pid}</td>
                  <td>
                    <span className="cell-key"><Ltr>{p.comm}</Ltr></span>
                    <span className="cell-cmd" style={{ display: "block" }} title={cmdline(p)}>{cmdline(p)}</span>
                  </td>
                  <td className="num">{dateTime(p.started_at)}</td>
                  <td className="r num">{pct(p.cpu_pct)}</td>
                  <td className="r num">{bytes(p.rss_bytes)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

function DetailPanel({ id, group }: { id: number | null; group: Incident[] }) {
  const state = useIncident(id);
  if (id === null) {
    return (
      <div className="state">
        <strong>{t("cpu.select")}</strong>
        <span>{t("cpu.selectHint")}</span>
      </div>
    );
  }
  return (
    <Async state={state} skeletonHeight={320}>
      {(i) => (
        <>
          {i.recurrence && (
            <p className="plain-sentence">
              <b>{t("cpu.recurrence")}</b> {tx(i.recurrence.text)}
            </p>
          )}
          <Occurrences group={group} selected={i.id} />
          <Detail incident={i} />
        </>
      )}
    </Async>
  );
}

function LiveProcs({ live }: { live: Live }) {
  const procs = [...(live.procs ?? [])].sort((a, b) => b.cpu_pct - a.cpu_pct).slice(0, 15);
  if (procs.length === 0) {
    return (
      <div className="state">
        <strong>{t("cpu.noProcs")}</strong>
        <span>{t("cpu.noProcsHint")}</span>
      </div>
    );
  }
  return (
    <div className="table-wrap">
      <table className="table">
        <thead>
          <tr>
            <th>{t("tech.pid")}</th>
            <th>{t("tech.command")}</th>
            <th>{t("tech.started")}</th>
            <th className="r">{t("tech.cpu")}</th>
            <th className="r">{t("tech.rss")}</th>
          </tr>
        </thead>
        <tbody>
          {procs.map((p) => (
            <tr key={`${p.key.pid}@${p.key.start_time}`}>
              <td className="num">{p.key.pid}</td>
              <td>
                <span className="cell-key"><Ltr>{p.comm}</Ltr></span>
                <span className="cell-cmd" style={{ display: "block" }} title={cmdline(p)}>{cmdline(p)}</span>
              </td>
              <td className="num">{relative(p.started_at)}</td>
              <td className="r num">{pct(p.cpu_pct)}</td>
              <td className="r num">{bytes(p.rss_bytes)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function CpuForensics() {
  const incidents = useIncidents();
  const live = useLive();
  const param = useSearchParam("incident");
  const [view, setView] = useState<View>("grouped");
  const parsed = param && /^\d+$/.test(param) ? Number.parseInt(param, 10) : NaN;
  const list = incidents.status === "ok" ? incidents.data : incidents.status === "error" ? (incidents.data ?? []) : [];
  const selectedId = Number.isFinite(parsed) && parsed > 0 ? parsed : (list[0]?.id ?? null);
  const selected = list.find((i) => i.id === selectedId) ?? null;
  const group = selected ? list.filter((i) => groupOf(i) === groupOf(selected)) : [];
  const groups = useMemo(() => new Set(list.map(groupOf)).size, [list]);
  const since = list.length > 0 ? list[list.length - 1]!.started_at : null;
  const kept = Number(dataOf(useConfig())?.agent?.max_incidents ?? 0);
  const countKey = kept > 0 && list.length >= kept ? "cpu.countCapped" : "cpu.countSince";

  return (
    <div className="page-fit">
      <CpuHistoryCard compact />
      <div className="grid grid-1-2 fill-row">
        <Panel
          title={t("cpu.incidents")}
          icon="incident"
          sub={view !== "live" && list.length > 0 && since ? t(countKey, { n: list.length, g: groups, t: relative(since) }) : view === "live" ? t("cpu.topSub") : undefined}
          actions={
            <div className="seg" role="group" aria-label={t("cpu.viewLabel")}>
              {VIEWS.map((v) => (
                <button key={v} type="button" className="seg-btn" aria-pressed={v === view} onClick={() => setView(v)}>
                  {t(`cpu.view.${v}`)}
                </button>
              ))}
            </div>
          }
        >
          {view === "live" ? (
            <Async state={live} isEmpty={(l) => l.procs === null || l.procs.length === 0} emptyTitle={t("cpu.noProcs")} skeletonHeight={240}>
              {(l) => <LiveProcs live={l} />}
            </Async>
          ) : (
            <Async state={incidents} isEmpty={(l) => l.length === 0} emptyTitle={t("cpu.noIncidents")} emptyHint={t("cpu.noIncidentsHint")} skeletonHeight={240}>
              {(l) => <IncidentList list={l} view={view} selected={selected} />}
            </Async>
          )}
        </Panel>
        <Panel title={t("cpu.detail")} icon="cpu">
          <DetailPanel id={selectedId} group={group} />
        </Panel>
      </div>
    </div>
  );
}
