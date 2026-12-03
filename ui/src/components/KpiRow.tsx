import { Kpi } from "./Card";
import { Spark } from "./Spark";
import { change, diskPct, fullestDisk, memUsedPct, netTotal, pointActive, pointMemPct, pointNet, xy, xyDefined, type Change } from "../lib/metrics";
import { activePct, busyPct, bytes, pct, rate } from "../lib/format";
import { useHostSeries } from "../lib/ranges";
import type { Live } from "../lib/types";

function Tri({ dir }: { dir: "up" | "down" }) {
  return (
    <svg width="10" height="8" viewBox="0 0 10 8" aria-hidden="true">
      <path d={dir === "up" ? "M5 0l5 8H0z" : "M5 8L0 0h10z"} fill="currentColor" />
    </svg>
  );
}

function Delta({ c }: { c: Change | null }) {
  if (!c) return <span className="delta">Collecting history</span>;
  return (
    <span className="delta">
      {c.dir !== "flat" && <Tri dir={c.dir} />}
      <span className="num">{c.text}</span>
      <span className="card-sub">vs {c.ago}</span>
    </span>
  );
}

export function KpiRow({ live }: { live: Live }) {
  const series = useHostSeries("1h");
  const points = series.status === "ok" ? (series.data.points ?? []) : series.status === "error" ? (series.data?.points ?? []) : [];
  const h = live.host;

  const cpu = activePct(h.cpu);
  const cpuSeries = xy(points, pointActive);
  const mem = memUsedPct(h);
  const memSeries = xy(points, (p) => pointMemPct(p, h.mem.total_bytes));
  const disk = fullestDisk(h);
  const diskVal = disk ? diskPct(disk) : null;
  const diskSeries = xyDefined(points, (p) => p.disk_used_pct);
  const net = netTotal(h);
  const hasNet = h.net != null;
  const netSeries = hasNet ? xyDefined(points, (p) => (p.net_rx_bytes_per_sec === undefined && p.net_tx_bytes_per_sec === undefined ? undefined : pointNet(p))) : [];

  return (
    <div className="grid grid-kpi">
      <Kpi title="CPU" icon="cpu" accent="blue">
        <div className="kpi-value num">{pct(cpu)}</div>
        <div className="kpi-sub"><Delta c={change(cpuSeries, cpu, "pct")} /></div>
        <Spark data={cpuSeries} color="var(--accent-blue)" label="CPU active" />
        <div className="kpi-split num">
          <span>Busy <b>{pct(busyPct(h.cpu))}</b></span>
          <span>I/O wait <b>{pct(h.cpu.iowait_pct)}</b></span>
          <span>Steal <b>{pct(h.cpu.steal_pct)}</b></span>
        </div>
      </Kpi>
      <Kpi title="Memory" icon="memory" accent="violet">
        <div className="kpi-value num">{pct(mem)}</div>
        <div className="kpi-sub"><Delta c={change(memSeries, mem, "pct")} /></div>
        <Spark data={memSeries} color="var(--accent-violet-soft)" label="Memory used" />
        <div className="kpi-split num">
          <span>Used <b>{bytes(h.mem.total_bytes - h.mem.available_bytes)}</b></span>
          <span>Total <b>{bytes(h.mem.total_bytes)}</b></span>
        </div>
      </Kpi>
      <Kpi title="Disk" icon="disk" accent="amber">
        <div className="kpi-value num">{diskVal === null ? "n/a" : pct(diskVal)}</div>
        <div className="kpi-sub">{diskVal === null ? <span className="delta">No disk data yet</span> : <Delta c={change(diskSeries, diskVal, "pct")} />}</div>
        <Spark data={diskSeries} color="var(--accent-amber)" label="Fullest disk used" />
        <div className="kpi-split num">
          {disk ? (
            <>
              <span>Fullest <b className="mono">{disk.mount}</b></span>
              <span>{bytes(disk.used_bytes)} of {bytes(disk.used_bytes + disk.avail_bytes)}</span>
            </>
          ) : (
            <span>Reported once the agent collects mounts</span>
          )}
        </div>
      </Kpi>
      <Kpi title="Network" icon="network" accent="green">
        <div className="kpi-value num">{hasNet ? rate(net) : "n/a"}</div>
        <div className="kpi-sub">{hasNet ? <Delta c={change(netSeries, net, "rate")} /> : <span className="delta">No network data yet</span>}</div>
        <Spark data={netSeries} color="var(--accent-green)" label="Network throughput" />
        <div className="kpi-split num">
          {hasNet ? (
            <>
              <span>Rx <b>{rate(h.net?.rx_bytes_per_sec ?? 0)}</b></span>
              <span>Tx <b>{rate(h.net?.tx_bytes_per_sec ?? 0)}</b></span>
            </>
          ) : (
            <span>Host-wide, all interfaces except loopback</span>
          )}
        </div>
      </Kpi>
    </div>
  );
}
