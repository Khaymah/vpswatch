import { t } from "../i18n";
import { Ltr } from "../components/Ltr";
import { Async } from "../components/Async";
import { Card, Panel } from "../components/Card";
import { KindTag, StackBar, Track } from "../components/Parts";
import { useMemory, useServiceKeys } from "../lib/hooks";
import { useSheets } from "../lib/sheets";
import { bytes, pct } from "../lib/format";
import type { GroupMem, MemReport } from "../lib/types";

const empty = (m: MemReport) => m.total_bytes === 0;

function HostBreakdown({ m }: { m: MemReport }) {
  const parts = [
    { label: t("mem.apps"), value: m.apps_bytes, color: "var(--cat-mem)", hint: t("mem.appsHint") },
    { label: t("mem.cache"), value: m.page_cache_bytes, color: "var(--cat-cpu)", hint: t("mem.cacheHint") },
    { label: t("mem.shared"), value: m.shmem_bytes, color: "var(--cat-iowait)", hint: t("mem.sharedHint") },
    { label: t("mem.slab"), value: m.slab_bytes, color: "var(--cat-steal)", hint: t("mem.slabHint") },
    { label: t("mem.free"), value: m.free_bytes, color: "var(--text-muted)", hint: t("mem.freeHint") },
  ];
  const swap = m.swap_total_bytes > 0 ? `${bytes(m.swap_used_bytes)} ${t("mem.swapOf", { size: bytes(m.swap_total_bytes) })}` : t("mem.noSwap");
  return (
    <>
      <StackBar segments={parts} total={m.total_bytes} />
      <ul className="mem-legend">
        {parts.map((p) => (
          <li key={p.label} title={p.hint}>
            <i className="dot" style={{ color: p.color }} aria-hidden="true" />
            {p.label} <b className="num">{bytes(p.value)}</b> <span className="num">{pct((p.value / m.total_bytes) * 100)}</span>
          </li>
        ))}
        <li>
          {t("mem.total")} <b className="num">{bytes(m.total_bytes)}</b> <span className="num">{t("mem.available", { size: bytes(m.available_bytes) })}</span>
        </li>
        <li>
          {t("mem.swapUsed")} <b className="num">{swap}</b>
        </li>
        <li title={t("mem.unattrHint")}>
          {t("mem.unattr")} <b className="num">{bytes(m.unattributed_bytes)}</b>
        </li>
      </ul>
    </>
  );
}

function ServiceTable({ groups, selected, onOpen }: { groups: GroupMem[]; selected: string | null; onOpen: (key: string) => void }) {
  const known = useServiceKeys();
  const rows = [...groups].sort((a, b) => b.mem.anon_bytes - a.mem.anon_bytes);
  const max = Math.max(1e-9, ...rows.map((g) => g.share_pct));
  return (
    <div className="table-wrap">
      <table className="table mem-table">
        <thead>
          <tr>
            <th>{t("tech.service")}</th>
            <th>{t("tech.type")}</th>
            <th className="r">{t("tech.anon")}</th>
            <th className="r">{t("tech.file")}</th>
            <th className="r">{t("tech.shmem")}</th>
            <th className="r">{t("tech.kernel")}</th>
            <th className="r">{t("tech.swap")}</th>
            <th className="r">PSS</th>
            <th>{t("tech.share")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((g) => (
            <tr key={g.group_key} className={!known.has(g.group_key) ? undefined : `is-clickable ${g.group_key === selected ? "is-selected" : ""}`} onClick={!known.has(g.group_key) ? undefined : () => onOpen(g.group_key)}>
              <td className="cell-key">
                {!known.has(g.group_key) ? (
                  <Ltr>{g.group_key}</Ltr>
                ) : (
                  <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); onOpen(g.group_key); }}>
                    <Ltr>{g.group_key}</Ltr>
                  </button>
                )}
              </td>
              <td><KindTag kind={g.kind} /></td>
              <td className="r num">{bytes(g.mem.anon_bytes)}</td>
              <td className="r num">{bytes(g.mem.file_bytes)}</td>
              <td className="r num">{bytes(g.mem.shmem_bytes)}</td>
              <td className="r num">{bytes(g.mem.kernel_bytes)}</td>
              <td className="r num">{bytes(g.mem.swap_bytes)}</td>
              <td className="r num">{g.mem.pss_bytes > 0 ? bytes(g.mem.pss_bytes) : "–"}</td>
              <td>
                <div className="share">
                  <Track value={(g.share_pct / max) * 100} color="var(--cat-mem)" label={`${g.group_key} ${pct(g.share_pct)}`} />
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
  const { stack, open } = useSheets();
  const selected = [...stack].reverse().find((s) => s.kind === "service")?.id ?? null;
  return (
    <div className="page-fit memory">
      <Card title={t("mem.hostTitle")} icon="memory" sub={t("mem.hostSub")} className="mem-host">
        <Async state={mem} isEmpty={empty} emptyTitle={t("mem.noData")} emptyHint={t("mem.noDataHint")} skeletonHeight={80}>
          {(m) => <HostBreakdown m={m} />}
        </Async>
      </Card>
      <Panel title={t("mem.svcTitle")} icon="services" sub={`${t("mem.svcSub")} · ${t("mem.note")}`}>
        <Async state={mem} isEmpty={(m) => empty(m) || !m.groups || m.groups.length === 0} emptyTitle={t("mem.noSvc")} emptyHint={t("mem.noSvcHint")} skeletonHeight={300}>
          {(m) => <ServiceTable groups={m.groups ?? []} selected={selected} onOpen={(k) => open("service", k)} />}
        </Async>
      </Panel>
    </div>
  );
}
