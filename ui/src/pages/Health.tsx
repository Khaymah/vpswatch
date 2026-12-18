import { t, type Key } from "../i18n";
import { Ltr } from "../components/Ltr";
import { useState } from "react";
import { Async } from "../components/Async";
import { Card, Panel } from "../components/Card";
import { RangeSelect } from "../components/RangeSelect";
import { SeriesChart } from "../components/SeriesChart";
import { Track } from "../components/Parts";
import { useSearchParam } from "../lib/router";
import { useInventory, useLive, useStatus } from "../lib/hooks";
import { RANGE_MS, resolutionNote, useHostSeries, type Range } from "../lib/ranges";
import { bytes, pct, rate, relative, until, uptime, isZeroTime } from "../lib/format";
import { diskPct, inodePct } from "../lib/metrics";
import type { AgentStatus, DiskUsage, HostSeries, Inventory, Live } from "../lib/types";

const STEAL_FLAG_PCT = 5;
const RSS_BUDGET_BYTES = 30 * 1024 * 1024;
const CPU_BUDGET_PCT = 1;

function Pass({ ok, label }: { ok: boolean; label?: string }) {
  return (
    <span className="badge" data-tone={ok ? "ok" : "bad"}>
      {label ?? (ok ? t("health.pass") : t("health.fail"))}
    </span>
  );
}

function PressureNow({ live }: { live: Live }) {
  const p = live.host.pressure;
  const rows = [
    { label: t("signal.cpu"), v: p.cpu.some_avg10_pct, color: "var(--cat-cpu)" },
    { label: t("signal.memory"), v: p.memory.some_avg10_pct, color: "var(--cat-mem)" },
    { label: t("signal.disk"), v: p.io.some_avg10_pct, color: "var(--cat-iowait)" },
  ];
  return (
    <div>
      {rows.map((r) => (
        <div className="meter" key={r.label}>
          <span>{r.label}</span>
          <Track value={r.v} color={r.color} label={`${r.label} ${pct(r.v)}`} />
          <output className="num">{pct(r.v)}</output>
        </div>
      ))}
      <p className="card-sub" style={{ marginTop: 10 }}>{t("health.psiNote")}</p>
    </div>
  );
}

function FailedUnits({ inv }: { inv: Inventory }) {
  const failed = (inv.units ?? []).filter((u) => u.active_state === "failed");
  const errors = inv.errors ?? [];
  const incomplete = errors.length > 0;
  return (
    <>
      {failed.length > 0 ? (
        <div className="list">
          {failed.map((u) => (
            <div className="row row-incident is-open" key={u.name}>
              <div className="row-main">
                <span className="row-title" title={u.name}>{u.name}</span>
                <span className="row-meta">{u.description || u.sub_state}</span>
              </div>
              <div className="row-end">
                <span className="badge" data-tone="bad">{u.sub_state || "failed"}</span>
                <span className="row-meta num">{t("health.restarts", { n: u.n_restarts })}</span>
              </div>
            </div>
          ))}
        </div>
      ) : incomplete ? (
        <div className="state is-error" role="status">
          <strong>{t("health.unknown")}</strong>
          <span>{t("health.unknownUnits")}</span>
        </div>
      ) : (
        <div className="state">
          <strong>{t("health.noFailed")}</strong>
          <span>{t("health.checked", { n: (inv.units ?? []).length })}</span>
        </div>
      )}
      {incomplete && <p className="card-sub" dir="auto">{t("health.warnings", { list: errors.join("; ") })}</p>}
    </>
  );
}

function AgentCard({ st }: { st: AgentStatus }) {
  const rssOk = st.rss_bytes < RSS_BUDGET_BYTES;
  const cpuOk = st.cpu_pct < CPU_BUDGET_PCT;
  return (
    <div>
      <div className="kv"><span>{t("health.rssBudget", { limit: bytes(RSS_BUDGET_BYTES) })}</span><span className="num">{bytes(st.rss_bytes)} <Pass ok={rssOk} /></span></div>
      <div className="kv"><span>{t("health.cpuBudget", { limit: pct(CPU_BUDGET_PCT) })}</span><span className="num">{pct(st.cpu_pct)} <Pass ok={cpuOk} /></span></div>
      <div className="kv"><span>{t("health.cgroup")}</span><span><Pass ok={st.has_cgroup_v2} label={st.has_cgroup_v2 ? t("health.available") : t("health.missing")} /></span></div>
      <div className="kv"><span>{t("health.store")}</span><span><Pass ok={st.has_store} label={st.has_store ? t("common.on") : t("common.off")} /></span></div>
      <div className="kv"><span>{t("health.version")}</span><span className="mono">{st.version}</span></div>
      <div className="kv"><span>{t("health.uptime")}</span><span className="num">{uptime(st.started_at)}</span></div>
      <div className="kv"><span>{t("health.tracking")}</span><span className="num">{t("health.trackingValue", { p: st.proc_count, g: st.group_count })}</span></div>
    </div>
  );
}

function DisksTable({ disks, mount }: { disks: DiskUsage[]; mount: string | null }) {
  const rows = [...disks].sort((a, b) => diskPct(b) - diskPct(a));
  return (
    <div className="table-wrap">
      <table className="table" style={{ minWidth: 720 }}>
        <thead>
          <tr>
            <th>{t("tech.mount")}</th>
            <th>{t("tech.device")}</th>
            <th>{t("tech.fs")}</th>
            <th className="r">{t("tech.usedTotal")}</th>
            <th>{t("tech.used")}</th>
            <th className="r">{t("tech.inodes")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((d) => {
            const p = diskPct(d);
            const ip = inodePct(d);
            const hot = p >= 90;
            return (
              <tr key={`${d.mount}:${d.device}`} className={d.mount === mount ? "is-selected" : ""} aria-current={d.mount === mount ? "true" : undefined}>
                <td className="cell-key mono" title={d.mount}><Ltr>{d.mount}</Ltr></td>
                <td className="cell-cmd"><Ltr>{d.device}</Ltr></td>
                <td>{d.fs_type}</td>
                <td className="r num">{t("common.of", { a: bytes(d.used_bytes), b: bytes(d.used_bytes + d.avail_bytes) })}</td>
                <td style={{ minWidth: 150 }}>
                  <div className="share">
                    <Track value={p} color={hot ? "var(--accent-coral)" : "var(--accent-amber)"} label={`${d.mount} ${pct(p)}`} />
                    <output className="num">{pct(p)}</output>
                  </div>
                </td>
                <td className="r num">{d.inodes_total > 0 ? pct(ip) : "–"}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function Charts({ series, range }: { series: HostSeries; range: Range }) {
  const pts = series.points ?? [];
  const to = pts.length > 0 ? new Date(pts[pts.length - 1]!.at).getTime() : Date.now();
  const ts = (p: { at: string }) => new Date(p.at).getTime();
  const w = RANGE_MS[range];
  const avgSteal = pts.length > 0 ? pts.reduce((s, p) => s + p.cpu.steal_pct, 0) / pts.length : 0;
  const stealHigh = avgSteal > STEAL_FLAG_PCT;
  return (
    <div className="chart-tiles">
      <div className="chart-tile">
        <h3 className="section-title">{t("health.psiTitle")}</h3>
        <SeriesChart
          lines={[
            { key: "cpu", label: t("signal.cpu"), color: "var(--cat-cpu)", data: pts.map((p) => ({ t: ts(p), v: p.cpu_pressure_pct ?? 0 })) },
            { key: "mem", label: t("signal.memory"), color: "var(--cat-mem)", data: pts.map((p) => ({ t: ts(p), v: p.memory_pressure_pct ?? 0 })) },
            { key: "io", label: t("signal.disk"), color: "var(--cat-iowait)", data: pts.map((p) => ({ t: ts(p), v: p.io_pressure_pct ?? 0 })) },
          ]}
          windowMs={w}
          to={to}
          format={(v) => pct(v)}
          minMax={10}
          height={130}
          label={t("health.ariaPsi")}
        />
      </div>
      <div className="chart-tile">
        <h3 className="section-title">{t("health.stealTitle")}</h3>
        <div className="badges">
          <span className="num card-sub">{t("health.stealAvg", { pct: pct(avgSteal) })}</span>
          {stealHigh ? <span className="badge" data-tone="warn">{t("health.stealHigh")}</span> : <span className="badge" data-tone="ok">{t("health.stealOk")}</span>}
        </div>
        <SeriesChart
          lines={[{ key: "steal", label: t("chart.steal"), color: "var(--cat-steal)", data: pts.map((p) => ({ t: ts(p), v: p.cpu.steal_pct })), area: true }]}
          windowMs={w}
          to={to}
          format={(v) => pct(v)}
          guide={{ value: STEAL_FLAG_PCT, label: t("health.flag", { pct: STEAL_FLAG_PCT }) }}
          height={130}
          label={t("health.ariaSteal")}
        />
      </div>
      <div className="chart-tile">
        <h3 className="section-title">{t("health.iowait")}</h3>
        <SeriesChart
          lines={[{ key: "iowait", label: t("chart.iowait"), color: "var(--cat-iowait)", data: pts.map((p) => ({ t: ts(p), v: p.cpu.iowait_pct })), area: true }]}
          windowMs={w}
          to={to}
          format={(v) => pct(v)}
          minMax={1}
          height={130}
          label={t("health.ariaIowait")}
        />
      </div>
      <div className="chart-tile">
        <h3 className="section-title">{t("health.diskIo")}</h3>
        <SeriesChart
          lines={[
            { key: "read", label: t("health.read"), color: "var(--accent-amber)", data: pts.map((p) => ({ t: ts(p), v: p.disk_read_bytes_per_sec ?? 0 })) },
            { key: "write", label: t("health.write"), color: "var(--accent-coral)", data: pts.map((p) => ({ t: ts(p), v: p.disk_write_bytes_per_sec ?? 0 })) },
          ]}
          windowMs={w}
          to={to}
          format={rate}
          minMax={1024}
          height={130}
          label={t("health.ariaDisk")}
        />
      </div>
      <div className="chart-tile">
        <h3 className="section-title">{t("health.network")}</h3>
        <SeriesChart
          lines={[
            { key: "rx", label: t("health.rx"), color: "var(--accent-green)", data: pts.map((p) => ({ t: ts(p), v: p.net_rx_bytes_per_sec ?? 0 })) },
            { key: "tx", label: t("health.tx"), color: "var(--accent-blue)", data: pts.map((p) => ({ t: ts(p), v: p.net_tx_bytes_per_sec ?? 0 })) },
          ]}
          windowMs={w}
          to={to}
          format={rate}
          minMax={1024}
          height={130}
          label={t("health.ariaNet")}
        />
      </div>
      <div className="chart-tile">
        <h3 className="section-title">{t("health.swap")}</h3>
        <SeriesChart
          lines={[{ key: "swap", label: t("tech.swap"), color: "var(--accent-amber-soft)", data: pts.map((p) => ({ t: ts(p), v: p.swap_used_bytes ?? 0 })), area: true }]}
          windowMs={w}
          to={to}
          format={bytes}
          minMax={1048576}
          height={130}
          label={t("health.ariaSwap")}
        />
      </div>
    </div>
  );
}

function Schedules({ inv }: { inv: Inventory }) {
  const timers = inv.timers ?? [];
  const incomplete = (inv.errors ?? []).length > 0;
  const show = (n: number) => (incomplete && n === 0 ? "?" : String(n));
  const counts = [
    { label: t("health.timers"), v: show(timers.length) },
    { label: t("health.cronEntries"), v: show((inv.cron ?? []).length) },
    { label: t("health.pm2"), v: show((inv.pm2 ?? []).length) },
    { label: t("health.vhosts"), v: show((inv.vhosts ?? []).length) },
  ];
  return (
    <>
      <div className="detail-grid" style={{ gridTemplateColumns: "repeat(auto-fit, minmax(120px, 1fr))" }}>
        {counts.map((c) => (
          <div className="stat" key={c.label}>
            <span>{c.label}</span>
            <b className="num">{c.v}</b>
          </div>
        ))}
      </div>
      {incomplete && <p className="note"><b>{t("health.incomplete")}</b> {t("health.incompleteHint")}</p>}
      {timers.length === 0 ? (
        <div className="state">
          <strong>{incomplete ? t("health.timersUnknown") : t("health.timersNone")}</strong>
          <span>{incomplete ? t("health.timersFail") : t("health.timersNoneHint")}</span>
        </div>
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>{t("tech.timer")}</th>
                <th>{t("tech.runs")}</th>
                <th>{t("tech.state")}</th>
                <th>{t("tech.next")}</th>
                <th>{t("tech.last")}</th>
              </tr>
            </thead>
            <tbody>
              {timers.map((tm) => (
                <tr key={tm.name}>
                  <td className="cell-key" title={tm.name}>{tm.name}</td>
                  <td className="cell-cmd">{tm.activates}</td>
                  <td>{tm.active_state}</td>
                  <td className="num">{until(tm.next_run_at)}</td>
                  <td className="num">{isZeroTime(tm.last_run_at) ? t("rel.never") : relative(tm.last_run_at as string)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

const TABS = ["disks", "history", "cron", "agent"] as const;
type HealthTab = (typeof TABS)[number];
const TAB_TITLE: Record<HealthTab, Key> = { disks: "health.disks", history: "health.history", cron: "health.cron", agent: "health.agent" };
const TAB_ICON = { disks: "disk", history: "load", cron: "events", agent: "eye" } as const;

export function Health() {
  const live = useLive();
  const inv = useInventory();
  const status = useStatus();
  const [range, setRange] = useState<Range>("1h");
  const series = useHostSeries(range);
  const mount = useSearchParam("mount");
  const [tab, setTab] = useState<HealthTab>("disks");
  const note = series.status === "ok" ? resolutionNote(series.data.resolution_s) : null;
  const failedCount = inv.status === "ok" ? (inv.data.units ?? []).filter((u) => u.active_state === "failed").length : 0;

  return (
    <div className="page-fit health">
      <div className="grid grid-2 health-now">
        <Card title={t("health.pressureNow")} icon="pressure">
          <Async state={live} isEmpty={(l) => isZeroTime(l.at)} emptyTitle={t("state.waitingSample")} skeletonHeight={120}>
            {(l) => <PressureNow live={l} />}
          </Async>
        </Card>
        <Card title={t("health.failedUnits")} icon="alert" sub={failedCount > 0 ? t("health.failedSub", { n: failedCount }) : undefined}>
          <Async state={inv} isEmpty={(i) => isZeroTime(i.at)} emptyTitle={t("health.noInventory")} emptyHint={t("health.noInventoryHint")} skeletonHeight={120}>
            {(i) => <FailedUnits inv={i} />}
          </Async>
        </Card>
      </div>
      <Panel
        id="disks"
        title={t(TAB_TITLE[tab])}
        icon={TAB_ICON[tab]}
        sub={tab === "disks" ? t("health.disksSub") : tab === "agent" ? t("health.agentSub") : undefined}
        actions={
          <div className="seg" role="group" aria-label={t("health.view")}>
            {TABS.map((k) => (
              <button key={k} type="button" className="seg-btn" aria-pressed={k === tab} onClick={() => setTab(k)}>
                {t(TAB_TITLE[k])}
              </button>
            ))}
          </div>
        }
      >
        {tab === "disks" && (
          <Async state={live} isEmpty={(l) => isZeroTime(l.at) || (l.host.disks ?? []).length === 0} emptyTitle={t("health.noDisk")} emptyHint={t("health.noDiskHint")} skeletonHeight={140}>
            {(l) => <DisksTable disks={l.host.disks ?? []} mount={mount} />}
          </Async>
        )}
        {tab === "history" && (
          <>
            <div className="toolbar history-bar">
              <RangeSelect value={range} onChange={setRange} label={t("health.rangeLabel")} />
              {note && <span className="res-note">{note}</span>}
            </div>
            <Async state={series} isEmpty={(s) => !s.points || s.points.length === 0} emptyTitle={t("cpu.collecting")} emptyHint={t("cpu.collectingHint")} skeletonHeight={300}>
              {(s) => <Charts series={s} range={range} />}
            </Async>
          </>
        )}
        {tab === "cron" && (
          <Async state={inv} isEmpty={(i) => isZeroTime(i.at)} emptyTitle={t("health.noInventory")} skeletonHeight={160}>
            {(i) => <Schedules inv={i} />}
          </Async>
        )}
        {tab === "agent" && (
          <Async state={status} skeletonHeight={180}>
            {(st) => <AgentCard st={st} />}
          </Async>
        )}
      </Panel>
    </div>
  );
}
