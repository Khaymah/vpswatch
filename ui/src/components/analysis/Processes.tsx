import { useState } from "react";
import { Ltr } from "../Ltr";
import { bytes, count, pct } from "../../lib/format";
import { CpuPct } from "../CpuPct";
import { largestShare } from "../../lib/heatmap";
import { t } from "../../i18n";
import type { AppProc } from "../../lib/types";

const COLLAPSED = 8;
const MAX_INDENT = 6;

export function Processes({ procs }: { procs: AppProc[] }) {
  const [all, setAll] = useState(false);
  if (procs.length === 0) return <p className="row-meta">{t("an.procNone")}</p>;
  const heaviest = largestShare(procs, (p) => p.rss_bytes);
  const busiest = largestShare(procs, (p) => p.cpu_pct);
  const shown = all ? procs : procs.slice(0, COLLAPSED);
  return (
    <>
      {heaviest && heaviest.rss_bytes > 0 && (
        <p className="plain-sentence lead">{t("an.heaviestMem", { name: heaviest.name, size: bytes(heaviest.rss_bytes) })}</p>
      )}
      {busiest && busiest.cpu_pct >= 1 && <p className="plain-sentence lead">{t("an.heaviestCpu", { name: busiest.name, v: pct(busiest.cpu_pct) })}</p>}
      <ul className="proc-tree">
        {shown.map((p) => (
          <li key={p.pid} className="proc" data-child={p.depth > 0 ? "1" : undefined} style={{ marginInlineStart: `${Math.min(p.depth, MAX_INDENT) * 18}px` }}>
            <span className="proc-name">
              <Ltr className="mono">{p.name}</Ltr> <Ltr className="row-meta">#{p.pid}</Ltr>
            </span>
            <span className="proc-stats">
              <span>{t("an.col.cpu")} <b><CpuPct value={p.cpu_pct} /></b></span>
              <span>{t("an.col.mem")} <b className="num">{bytes(p.rss_bytes)}</b></span>
              <span>{t("an.col.threads")} <b className="num">{count(p.threads)}</b></span>
              <span>{t("an.col.files")} <b className="num">{count(p.fds)}</b></span>
              {p.fd_kinds && <span>{t("an.fdKinds", { sockets: count(p.sockets ?? 0), files: count(p.files ?? 0), pipes: count(p.pipes ?? 0) })}</span>}
            </span>
          </li>
        ))}
      </ul>
      {procs.length > COLLAPSED && (
        <button type="button" className="chip" aria-expanded={all} onClick={() => setAll(!all)}>
          {all ? t("an.showLess") : t("an.showAll", { n: procs.length })}
        </button>
      )}
    </>
  );
}
