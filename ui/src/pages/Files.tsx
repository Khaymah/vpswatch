import { Async } from "../components/Async";
import { Ltr } from "../components/Ltr";
import { Link } from "../lib/router";
import { useFileAudit } from "../lib/hooks";
import { groupLink } from "../lib/nav";
import { bytes, count, durNs, isZeroTime, relative, signedBytes } from "../lib/format";
import { Databases } from "../components/Databases";
import { wasteLabel } from "../lib/waste";
import { t, useLang } from "../i18n";
import type { FileAudit, PathUsage, Waste } from "../lib/types";

const BIGGEST = 10;

function Owner({ g }: { g?: string }) {
  if (!g) return <span className="muted">–</span>;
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
    <ul className="waste-list">
      {rows.map((w, i) => (
        <li key={`${w.kind}:${w.path}:${i}`} className="waste-item">
          <div className="waste-main">
            <span className="badge" data-tone="idle">{wasteLabel(w.kind)}</span>
            <Ltr className="mono waste-path">{w.path}</Ltr>
          </div>
          {lang === "en" && <p className="row-meta" dir="auto">{w.detail}</p>}
          <div className="waste-foot">
            <span className="num waste-size">{bytes(w.bytes)}</span>
            {w.group_key && <Owner g={w.group_key} />}
          </div>
        </li>
      ))}
    </ul>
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

function Body({ audit }: { audit: FileAudit }) {
  const paths = audit.paths ?? [];
  return (
    <div className="home">
      <section className="status-card surface-card" data-level={audit.reclaimable_bytes > 0 ? "warning" : "normal"}>
        <p className="status-sentence">{t("files.reclaimable", { size: bytes(audit.reclaimable_bytes) })}</p>
        <p className="status-counts">{t("files.audited", { t: relative(audit.at), d: durNs(audit.duration_ns) })}</p>
      </section>
      {(audit.errors ?? []).length > 0 && (
        <p className="note">
          <b>{t("files.warnings")}</b> {audit.errors?.join("; ")}
        </p>
      )}
      <section className="home-section">
        <h2>{t("files.waste")}</h2>
        <WasteList waste={audit.waste ?? []} />
      </section>
      <section className="home-section">
        <h2>{t("files.biggest")}</h2>
        <div className="plain-card surface-card">
          <Biggest paths={paths} />
        </div>
      </section>
      <Databases databases={audit.databases ?? []} slow={audit.slow_queries} pgSlow={audit.pg_slow_queries} />
      <details className="tech-details app-tech surface-card">
        <summary>{t("files.details")}</summary>
        <AllPaths paths={paths} />
      </details>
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

