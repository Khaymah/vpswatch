import { Async } from "../components/Async";
import { Card } from "../components/Card";
import { KindTag, StackBar, Track } from "../components/Parts";
import { useMemory } from "../lib/hooks";
import { bytes, pct } from "../lib/format";
import type { GroupMem, MemReport } from "../lib/types";

const empty = (m: MemReport) => m.total_bytes === 0;

function HostBreakdown({ m }: { m: MemReport }) {
  const parts = [
    { label: "Apps", value: m.apps_bytes, color: "var(--cat-mem)", hint: "Anonymous memory held by services" },
    { label: "Page cache", value: m.page_cache_bytes, color: "var(--cat-cpu)", hint: "Reclaimable file cache" },
    { label: "Shared (shmem)", value: m.shmem_bytes, color: "var(--cat-iowait)", hint: "tmpfs and shared memory" },
    { label: "Slab", value: m.slab_bytes, color: "var(--cat-steal)", hint: "Kernel allocations" },
    { label: "Free", value: m.free_bytes, color: "var(--text-muted)", hint: "Untouched memory" },
  ];
  const swapPct = m.swap_total_bytes > 0 ? (m.swap_used_bytes / m.swap_total_bytes) * 100 : 0;
  return (
    <>
      <StackBar segments={parts} total={m.total_bytes} />
      <div className="mem-parts num">
        {parts.map((p) => (
          <div className="mem-part" key={p.label} style={{ color: p.color }} title={p.hint}>
            <span>{p.label}</span>
            <b>{bytes(p.value)}</b>
            <span>{pct((p.value / m.total_bytes) * 100)}</span>
          </div>
        ))}
        <div className="mem-part" style={{ color: "var(--text-tertiary)" }}>
          <span>Total</span>
          <b>{bytes(m.total_bytes)}</b>
          <span>{bytes(m.available_bytes)} available</span>
        </div>
      </div>
      <div className="grid grid-2">
        <div className="stat">
          <span>Swap used</span>
          <b className="num">
            {bytes(m.swap_used_bytes)} <small>of {bytes(m.swap_total_bytes)}</small>
          </b>
          {m.swap_total_bytes > 0 ? <Track value={swapPct} color="var(--cat-iowait)" label={`Swap used ${pct(swapPct)}`} /> : <small>No swap configured</small>}
        </div>
        <div className="stat">
          <span>Unattributed</span>
          <b className="num">{bytes(m.unattributed_bytes)}</b>
          <small>Memory in use that no service accounts for</small>
        </div>
      </div>
    </>
  );
}

function ServiceTable({ groups }: { groups: GroupMem[] }) {
  const rows = [...groups].sort((a, b) => b.mem.anon_bytes - a.mem.anon_bytes);
  const max = Math.max(1e-9, ...rows.map((g) => g.share_pct));
  return (
    <div className="table-wrap">
      <table className="table" style={{ minWidth: 820 }}>
        <thead>
          <tr>
            <th>Service</th>
            <th>Type</th>
            <th className="r">Anon</th>
            <th className="r">File</th>
            <th className="r">Shmem</th>
            <th className="r">Kernel</th>
            <th className="r">Swap</th>
            <th className="r">PSS</th>
            <th>Share</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((g) => (
            <tr key={g.group_key}>
              <td className="cell-key" title={g.group_key}>{g.group_key}</td>
              <td><KindTag kind={g.kind} /></td>
              <td className="r num">{bytes(g.mem.anon_bytes)}</td>
              <td className="r num">{bytes(g.mem.file_bytes)}</td>
              <td className="r num">{bytes(g.mem.shmem_bytes)}</td>
              <td className="r num">{bytes(g.mem.kernel_bytes)}</td>
              <td className="r num">{bytes(g.mem.swap_bytes)}</td>
              <td className="r num">{g.mem.pss_bytes > 0 ? bytes(g.mem.pss_bytes) : "–"}</td>
              <td>
                <div className="share">
                  <Track value={(g.share_pct / max) * 100} color="var(--cat-mem)" label={`${g.group_key} share ${pct(g.share_pct)}`} />
                  <output className="num">{pct(g.share_pct)}</output>
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function Memory() {
  const mem = useMemory();
  return (
    <>
      <Card title="Host memory" icon="memory" sub="where the RAM goes">
        <Async state={mem} isEmpty={empty} emptyTitle="No memory data yet" emptyHint="Waiting for the first memory report from the agent." skeletonHeight={260}>
          {(m) => <HostBreakdown m={m} />}
        </Async>
      </Card>
      <Card title="Memory by service" icon="services" sub="sorted by anon">
        <p className="note">
          <b>Anon</b> is what a service really holds and cannot give back without swapping. <b>File</b> is page cache the kernel can reclaim, so a large file number is not a problem.
        </p>
        <Async state={mem} isEmpty={(m) => empty(m) || !m.groups || m.groups.length === 0} emptyTitle="No services reported" emptyHint="Per-service memory appears once the agent has grouped processes." skeletonHeight={300}>
          {(m) => <ServiceTable groups={m.groups ?? []} />}
        </Async>
      </Card>
    </>
  );
}
