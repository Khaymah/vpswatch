import { useState } from "react";
import { Async } from "../components/Async";
import { Panel } from "../components/Card";
import { Ltr } from "../components/Ltr";
import { Link } from "../lib/router";
import { useFileAudit, useServiceKeys } from "../lib/hooks";
import { groupLink } from "../lib/nav";
import { bytes, count, durNs, isZeroTime, relative, signedBytes } from "../lib/format";
import { Databases } from "../components/Databases";
import { wasteLabel } from "../lib/waste";
import { t, useLang, type Key } from "../i18n";
import type { FileAudit, PathUsage, Waste } from "../lib/types";

const BIGGEST = 10;

function Owner({ g }: { g?: string }) {
  const known = useServiceKeys();
  if (!g) return <span className="muted">–</span>;
  if (!g.startsWith("host:") && !known.has(g)) return <Ltr className="muted">{g}</Ltr>;
  return (
    <Link to={groupLink(g)} className="inline-link" title={g}>
      <Ltr>{g}</Ltr>
    </Link>
  );
}

function WasteList({ waste }: { waste: Waste[] }) {
  const lang = useLang();
  if (waste.length === 0) {
    return (
      <div className="state ok-state">
        <strong>{t("files.wasteEmpty")}</strong>
        <span>{t("files.wasteEmptyHint")}</span>
      </div>
    );
  }
  const rows = [...waste].sort((a, b) => b.bytes - a.bytes);
  return (
    <div className="table-wrap">
      <table className="table waste-table">
        <thead>
          <tr>
            <th className="waste-kind">{t("files.colKind")}</th>
            <th>{t("files.colPath")}</th>
            <th className="waste-owner">{t("files.colOwner")}</th>
            <th className="r waste-size">{t("files.colSize")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((w, i) => (
            <tr key={`${w.kind}:${w.path}:${i}`}>
              <td><span className="badge" data-tone="idle">{wasteLabel(w.kind)}</span></td>
              <td className="wrap-cell">
                <Ltr className="mono">{w.path}</Ltr>
                {lang === "en" && w.detail && <span className="cell-sub">{w.detail}</span>}
              </td>
              <td><span className="ev-clip"><Owner g={w.group_key} /></span></td>
              <td className="r num">{bytes(w.bytes)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Access({ p }: { p: PathUsage }) {
  if (p.atime_mode === "noatime") return <span className="muted" title={t("files.accessNoatimeTip")}>{t("files.accessNoatime")}</span>;
  if (isZeroTime(p.last_access_at)) return <span className="muted">–</span>;
  const rel = relative(p.last_access_at as string);
  if (p.atime_mode === "relatime") return <span title={t("files.accessRelatime")}>≈ {rel}</span>;
  return <>{rel}</>;
}

function Biggest({ paths }: { paths: PathUsage[] }) {
  if (paths.length === 0) {
    return (
      <div className="state">
        <strong>{t("files.noPaths")}</strong>
        <span>{t("files.noPathsHint")}</span>
      </div>
    );
  }
  const rows = [...paths].sort((a, b) => b.bytes - a.bytes).slice(0, BIGGEST);
  const max = rows[0]?.bytes || 1;
  return (
    <ul className="path-list">
      {rows.map((p) => (
        <li key={p.path}>
          <div className="path-main">
            <Ltr className="mono">{p.path}</Ltr>
            <span className="num">{bytes(p.bytes)}{p.truncated ? "+" : ""}</span>
          </div>
          <div className="track" role="img" aria-label={`${p.path} ${bytes(p.bytes)}`} style={{ color: "var(--accent-amber)" }}>
            <i style={{ width: `${Math.max(2, (p.bytes / max) * 100)}%` }} />
          </div>
          <div className="row-meta">
            {p.group_key ? <Owner g={p.group_key} /> : <span>{p.source}</span>}
          </div>
        </li>
      ))}
    </ul>
  );
}

function AllPaths({ paths }: { paths: PathUsage[] }) {
  const rows = [...paths].sort((a, b) => b.bytes - a.bytes);
  const noatime = rows.some((p) => p.atime_mode === "noatime");
  const relatime = rows.some((p) => p.atime_mode === "relatime");
  return (
    <>
      {(noatime || relatime) && <p className="note">{t("files.noteAccess")}</p>}
      <div className="table-wrap">
        <table className="table" style={{ minWidth: 900 }}>
          <thead>
            <tr>
              <th>{t("files.colPath")}</th>
              <th>{t("files.colOwner")}</th>
              <th className="r">{t("files.colSize")}</th>
              <th className="r">{t("files.colFiles")}</th>
              <th className="r">{t("files.colGrowth")}</th>
              <th>{t("files.colMod")}</th>
              <th>{t("files.colAccess")}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((p) => (
              <tr key={p.path}>
                <td className="wrap-cell">
                  <Ltr className="mono">{p.path}</Ltr>
                  {p.truncated && <span className="badge" data-tone="warn" style={{ marginInlineStart: 8 }} title={t("files.truncatedTip")}>{t("files.truncated")}</span>}
                  <span className="cell-sub"><Ltr>{p.source}</Ltr></span>
                </td>
                <td><Owner g={p.group_key} /></td>
                <td className="r num">{bytes(p.bytes)}{p.truncated ? "+" : ""}</td>
                <td className="r num">{count(p.files)}{p.truncated ? "+" : ""}</td>
                <td className="r num">{p.has_growth ? signedBytes(p.growth_bytes_7d) : "—"}</td>
                <td className="num">{isZeroTime(p.newest_mod_at) ? "–" : relative(p.newest_mod_at as string)}</td>
                <td className="num"><Access p={p} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}

const TABS = ["waste", "biggest", "databases", "all"] as const;
type FilesTab = (typeof TABS)[number];
const TAB_TITLE: Record<FilesTab, Key> = { waste: "files.waste", biggest: "files.biggest", databases: "db.title", all: "files.allPaths" };
const TAB_ICON = { waste: "alert", biggest: "disk", databases: "services", all: "files" } as const;

function Body({ audit }: { audit: FileAudit }) {
  const paths = audit.paths ?? [];
  const waste = audit.waste ?? [];
  const [tab, setTab] = useState<FilesTab>(waste.length > 0 ? "waste" : "biggest");
  return (
    <div className="page-fit files">
      <section className="status-card surface-card files-status" data-level={audit.reclaimable_bytes > 0 ? "warning" : "normal"}>
        <p className="status-sentence">{t("files.reclaimable", { size: bytes(audit.reclaimable_bytes) })}</p>
        <p className="status-counts">{t("files.audited", { t: relative(audit.at), d: durNs(audit.duration_ns) })}</p>
      </section>
      {(audit.errors ?? []).length > 0 && (
        <p className="note files-status">
          <b>{t("files.warnings")}</b> {audit.errors?.join("; ")}
        </p>
      )}
      <Panel
        title={t(TAB_TITLE[tab])}
        icon={TAB_ICON[tab]}
        sub={tab === "waste" && waste.length > 0 ? t("files.wasteSub", { n: waste.length }) : undefined}
        actions={
          <div className="seg" role="group" aria-label={t("files.view")}>
            {TABS.map((k) => (
              <button key={k} type="button" className="seg-btn" aria-pressed={k === tab} onClick={() => setTab(k)}>
                {t(TAB_TITLE[k])}
              </button>
            ))}
          </div>
        }
      >
        {tab === "waste" && <WasteList waste={waste} />}
        {tab === "biggest" && <Biggest paths={paths} />}
        {tab === "databases" && <Databases databases={audit.databases ?? []} slow={audit.slow_queries} pgSlow={audit.pg_slow_queries} />}
        {tab === "all" && <AllPaths paths={paths} />}
      </Panel>
    </div>
  );
}

export function Files() {
  const audit = useFileAudit();
  return (
    <Async state={audit} isEmpty={(a) => isZeroTime(a.at)} emptyTitle={t("files.noAudit")} emptyHint={t("files.noAuditHint")} skeletonHeight={300}>
      {(a) => <Body audit={a} />}
    </Async>
  );
}
