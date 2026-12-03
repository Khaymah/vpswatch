import { useEffect, useState } from "react";
import { Async } from "../components/Async";
import { Card } from "../components/Card";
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
      {label ?? (ok ? "pass" : "fail")}
    </span>
  );
}

function PressureNow({ live }: { live: Live }) {
  const p = live.host.pressure;
  const rows = [
    { label: "CPU", v: p.cpu.some_avg10_pct, color: "var(--cat-cpu)" },
    { label: "Mem", v: p.memory.some_avg10_pct, color: "var(--cat-mem)" },
    { label: "I/O", v: p.io.some_avg10_pct, color: "var(--cat-iowait)" },
  ];
  return (
    <div>
      {rows.map((r) => (
        <div className="meter" key={r.label}>
          <span>{r.label}</span>
          <Track value={r.v} color={r.color} label={`${r.label} pressure ${pct(r.v)}`} />
          <output className="num">{pct(r.v)}</output>
        </div>
      ))}
      <p className="card-sub" style={{ marginTop: 10 }}>PSI some avg10: share of the last 10 seconds tasks were stalled.</p>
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
                <span className="row-meta num">{u.n_restarts} restarts</span>
              </div>
            </div>
          ))}
        </div>
      ) : incomplete ? (
        <div className="state is-error" role="status">
          <strong>Unknown, inventory incomplete</strong>
          <span>The unit scan did not finish, so failed units cannot be ruled out.</span>
        </div>
      ) : (
        <div className="state">
          <strong>No failed units</strong>
          <span>{(inv.units ?? []).length} systemd units checked.</span>
        </div>
      )}
      {incomplete && <p className="card-sub">Inventory warnings: {errors.join("; ")}</p>}
    </>
  );
}

function AgentCard({ st }: { st: AgentStatus }) {
  const rssOk = st.rss_bytes < RSS_BUDGET_BYTES;
  const cpuOk = st.cpu_pct < CPU_BUDGET_PCT;
  return (
    <div>
      <div className="kv"><span>RSS (budget under 30 MiB)</span><span className="num">{bytes(st.rss_bytes)} <Pass ok={rssOk} /></span></div>
      <div className="kv"><span>CPU (budget under 1%)</span><span className="num">{pct(st.cpu_pct)} <Pass ok={cpuOk} /></span></div>
      <div className="kv"><span>Cgroup v2</span><span><Pass ok={st.has_cgroup_v2} label={st.has_cgroup_v2 ? "available" : "missing"} /></span></div>
      <div className="kv"><span>History store</span><span><Pass ok={st.has_store} label={st.has_store ? "on" : "off"} /></span></div>
      <div className="kv"><span>Version</span><span className="mono">{st.version}</span></div>
      <div className="kv"><span>Uptime</span><span className="num">{uptime(st.started_at)}</span></div>
      <div className="kv"><span>Tracking</span><span className="num">{st.proc_count} processes, {st.group_count} services</span></div>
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
            <th>Mount</th>
            <th>Device</th>
            <th>Filesystem</th>
            <th className="r">Used / total</th>
            <th>Used</th>
            <th className="r">Inodes used</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((d) => {
            const p = diskPct(d);
            const ip = inodePct(d);
            const hot = p >= 90;
            return (
              <tr key={`${d.mount}:${d.device}`} className={d.mount === mount ? "is-selected" : ""} aria-current={d.mount === mount ? "true" : undefined}>
                <td className="cell-key mono" title={d.mount}>{d.mount}</td>
                <td className="cell-cmd">{d.device}</td>
                <td>{d.fs_type}</td>
                <td className="r num">{bytes(d.used_bytes)} / {bytes(d.used_bytes + d.avail_bytes)}</td>
                <td style={{ minWidth: 150 }}>
                  <div className="share">
                    <Track value={p} color={hot ? "var(--accent-coral)" : "var(--accent-amber)"} label={`${d.mount} used ${pct(p)}`} />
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
  const t = (p: { at: string }) => new Date(p.at).getTime();
  const w = RANGE_MS[range];
  const avgSteal = pts.length > 0 ? pts.reduce((s, p) => s + p.cpu.steal_pct, 0) / pts.length : 0;
  const stealHigh = avgSteal > STEAL_FLAG_PCT;
  return (
    <div className="grid grid-2">
      <Card title="Pressure (PSI some avg10)" icon="pressure">
        <SeriesChart
          lines={[
            { key: "cpu", label: "CPU", color: "var(--cat-cpu)", data: pts.map((p) => ({ t: t(p), v: p.cpu_pressure_pct ?? 0 })) },
            { key: "mem", label: "Memory", color: "var(--cat-mem)", data: pts.map((p) => ({ t: t(p), v: p.memory_pressure_pct ?? 0 })) },
            { key: "io", label: "I/O", color: "var(--cat-iowait)", data: pts.map((p) => ({ t: t(p), v: p.io_pressure_pct ?? 0 })) },
          ]}
          windowMs={w}
          to={to}
          format={(v) => pct(v)}
          minMax={10}
          label="Pressure history"
        />
      </Card>
      <Card title="CPU steal" icon="cpu">
        <div className="badges">
          <span className="num card-sub">Average {pct(avgSteal)}</span>
          {stealHigh ? <span className="badge" data-tone="warn">High steal, the hypervisor is taking CPU</span> : <span className="badge" data-tone="ok">Within normal range</span>}
        </div>
        <SeriesChart
          lines={[{ key: "steal", label: "Steal", color: "var(--cat-steal)", data: pts.map((p) => ({ t: t(p), v: p.cpu.steal_pct })), area: true }]}
          windowMs={w}
          to={to}
          format={(v) => pct(v)}
          guide={{ value: STEAL_FLAG_PCT, label: `${STEAL_FLAG_PCT}% flag` }}
          label="CPU steal history"
        />
      </Card>
      <Card title="I/O wait" icon="load">
        <SeriesChart
          lines={[{ key: "iowait", label: "I/O wait", color: "var(--cat-iowait)", data: pts.map((p) => ({ t: t(p), v: p.cpu.iowait_pct })), area: true }]}
          windowMs={w}
          to={to}
          format={(v) => pct(v)}
          minMax={1}
          label="I/O wait history"
        />
      </Card>
      <Card title="Disk I/O" icon="disk">
        <SeriesChart
          lines={[
            { key: "read", label: "Read", color: "var(--accent-amber)", data: pts.map((p) => ({ t: t(p), v: p.disk_read_bytes_per_sec ?? 0 })) },
            { key: "write", label: "Write", color: "var(--accent-coral)", data: pts.map((p) => ({ t: t(p), v: p.disk_write_bytes_per_sec ?? 0 })) },
          ]}
          windowMs={w}
          to={to}
          format={rate}
          minMax={1024}
          label="Disk I/O history in bytes per second"
        />
      </Card>
      <Card title="Network" icon="network">
        <SeriesChart
          lines={[
            { key: "rx", label: "Rx", color: "var(--accent-green)", data: pts.map((p) => ({ t: t(p), v: p.net_rx_bytes_per_sec ?? 0 })) },
            { key: "tx", label: "Tx", color: "var(--accent-blue)", data: pts.map((p) => ({ t: t(p), v: p.net_tx_bytes_per_sec ?? 0 })) },
          ]}
          windowMs={w}
          to={to}
          format={rate}
          minMax={1024}
          label="Network history in bytes per second"
        />
      </Card>
      <Card title="Swap used" icon="memory">
        <SeriesChart
          lines={[{ key: "swap", label: "Swap", color: "var(--accent-amber-soft)", data: pts.map((p) => ({ t: t(p), v: p.swap_used_bytes ?? 0 })), area: true }]}
          windowMs={w}
          to={to}
          format={bytes}
          minMax={1048576}
          label="Swap used history"
        />
      </Card>
    </div>
  );
}

function Schedules({ inv }: { inv: Inventory }) {
  const timers = inv.timers ?? [];
  const incomplete = (inv.errors ?? []).length > 0;
  const show = (n: number) => (incomplete && n === 0 ? "?" : String(n));
  const counts = [
    { label: "Timers", v: show(timers.length) },
    { label: "Cron entries", v: show((inv.cron ?? []).length) },
    { label: "PM2 apps", v: show((inv.pm2 ?? []).length) },
    { label: "Nginx vhosts", v: show((inv.vhosts ?? []).length) },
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
      {incomplete && <p className="note"><b>Inventory incomplete.</b> A "?" means the scan failed, so the real count is unknown.</p>}
      {timers.length === 0 ? (
        <div className="state">
          <strong>{incomplete ? "Timers unknown" : "No systemd timers"}</strong>
          <span>{incomplete ? "The timer scan did not finish." : "Nothing is scheduled through systemd on this host."}</span>
        </div>
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Timer</th>
                <th>Runs</th>
                <th>State</th>
                <th>Next run</th>
                <th>Last run</th>
              </tr>
            </thead>
            <tbody>
              {timers.map((t) => (
                <tr key={t.name}>
                  <td className="cell-key" title={t.name}>{t.name}</td>
                  <td className="cell-cmd">{t.activates}</td>
                  <td>{t.active_state}</td>
                  <td className="num">{until(t.next_run_at)}</td>
                  <td className="num">{isZeroTime(t.last_run_at) ? "never" : relative(t.last_run_at as string)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

export function Health() {
  const live = useLive();
  const inv = useInventory();
  const status = useStatus();
  const [range, setRange] = useState<Range>("1h");
  const series = useHostSeries(range);
  const mount = useSearchParam("mount");
  const disksReady = live.status === "ok";
  useEffect(() => {
    if (disksReady && window.location.hash === "#disks") document.getElementById("disks")?.scrollIntoView({ block: "start" });
  }, [disksReady]);
  const note = series.status === "ok" ? resolutionNote(series.data.resolution_s) : null;
  const failedCount = inv.status === "ok" ? (inv.data.units ?? []).filter((u) => u.active_state === "failed").length : 0;

  return (
    <>
      <div className="grid grid-3">
        <Card title="Pressure now" icon="pressure">
          <Async state={live} isEmpty={(l) => isZeroTime(l.at)} emptyTitle="Waiting for the first sample" skeletonHeight={120}>
            {(l) => <PressureNow live={l} />}
          </Async>
        </Card>
        <Card title="Failed units" icon="alert" sub={failedCount > 0 ? `${failedCount} failed` : undefined}>
          <Async state={inv} isEmpty={(i) => isZeroTime(i.at)} emptyTitle="No inventory yet" emptyHint="The first inventory scan runs shortly after the agent starts." skeletonHeight={120}>
            {(i) => <FailedUnits inv={i} />}
          </Async>
        </Card>
        <Card title="Agent self-usage" icon="eye" sub="budget check">
          <Async state={status} skeletonHeight={180}>
            {(s) => <AgentCard st={s} />}
          </Async>
        </Card>
      </div>
      <Card title="Disks" icon="disk" sub="per mount" id="disks">
        <Async state={live} isEmpty={(l) => isZeroTime(l.at) || (l.host.disks ?? []).length === 0} emptyTitle="No disk data yet" emptyHint="Mounts are reported once the agent has run its slow collection tick." skeletonHeight={140}>
          {(l) => <DisksTable disks={l.host.disks ?? []} mount={mount} />}
        </Async>
      </Card>
      <div className="toolbar">
        <h2 className="section-title" style={{ margin: 0 }}>History</h2>
        <RangeSelect value={range} onChange={setRange} label="Health history range" />
        {note && <span className="res-note">{note}</span>}
      </div>
      <Async state={series} isEmpty={(s) => !s.points || s.points.length === 0} emptyTitle="Collecting samples" emptyHint="Charts fill in as the agent records history." skeletonHeight={300}>
        {(s) => <Charts series={s} range={range} />}
      </Async>
      <Card title="Cron and timers" icon="events">
        <Async state={inv} isEmpty={(i) => isZeroTime(i.at)} emptyTitle="No inventory yet" skeletonHeight={160}>
          {(i) => <Schedules inv={i} />}
        </Async>
      </Card>
    </>
  );
}

