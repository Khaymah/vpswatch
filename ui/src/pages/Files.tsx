import { Async } from "../components/Async";
import { Card } from "../components/Card";
import { Link } from "../lib/router";
import { useFileAudit } from "../lib/hooks";
import { bytes, durNs, isZeroTime, relative, signedBytes } from "../lib/format";
import type { FileAudit, PathUsage, Waste } from "../lib/types";

const KIND_LABEL: Record<string, string> = {
  unrotated_log: "Unrotated logs",
  backup: "Backups",
  node_modules: "node_modules",
  deleted_open: "Deleted but open",
  duplicate: "Duplicates",
};

function Owner({ g }: { g?: string }) {
  if (!g) return <span className="muted">–</span>;
  return (
    <Link to={`/services?key=${encodeURIComponent(g)}`} className="inline-link" title={g}>
      {g}
    </Link>
  );
}

function Summary({ audit }: { audit: FileAudit }) {
  const waste = audit.waste ?? [];
  const kinds = new Map<string, { bytes: number; n: number }>();
  for (const w of waste) {
    const k = kinds.get(w.kind) ?? { bytes: 0, n: 0 };
    kinds.set(w.kind, { bytes: k.bytes + w.bytes, n: k.n + 1 });
  }
  return (
    <div className="kinds-grid">
      <div className="stat">
        <span>Reclaimable</span>
        <b className="num">{bytes(audit.reclaimable_bytes)}</b>
        <small>audited {relative(audit.at)} in {durNs(audit.duration_ns)}</small>
      </div>
      {[...kinds.entries()]
        .sort((a, b) => b[1].bytes - a[1].bytes)
        .map(([k, v]) => (
          <div className="stat" key={k}>
            <span>{KIND_LABEL[k] ?? k}</span>
            <b className="num">{bytes(v.bytes)}</b>
            <small>{v.n} item{v.n === 1 ? "" : "s"}</small>
          </div>
        ))}
    </div>
  );
}

function WasteTable({ waste }: { waste: Waste[] }) {
  if (waste.length === 0) {
    return (
      <div className="state">
        <strong>No waste found</strong>
        <span>No unrotated logs, old backups, node_modules, deleted-but-open files or duplicates were detected.</span>
      </div>
    );
  }
  const rows = [...waste].sort((a, b) => b.bytes - a.bytes);
  return (
    <div className="table-wrap">
      <table className="table" style={{ minWidth: 760 }}>
        <thead>
          <tr>
            <th>Kind</th>
            <th>Path</th>
            <th>Service</th>
            <th className="r">Size</th>
            <th>Detail</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((w, i) => (
            <tr key={`${w.kind}:${w.path}:${i}`}>
              <td><span className="badge" data-tone="idle">{KIND_LABEL[w.kind] ?? w.kind}</span></td>
              <td className="wrap-cell mono">{w.path}</td>
              <td><Owner g={w.group_key} /></td>
              <td className="r num">{bytes(w.bytes)}</td>
              <td className="wrap-cell">{w.detail}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Access({ p }: { p: PathUsage }) {
  if (p.atime_mode === "noatime") return <span className="muted" title="Mounted noatime, access time is not recorded">unreliable</span>;
  if (isZeroTime(p.last_access_at)) return <span className="muted">–</span>;
  const t = relative(p.last_access_at as string);
  if (p.atime_mode === "relatime") return <span title="relatime: accurate to about one day">≈ {t}</span>;
  return <>{t}</>;
}

function PathsTable({ paths }: { paths: PathUsage[] }) {
  if (paths.length === 0) {
    return (
      <div className="state">
        <strong>No paths audited</strong>
        <span>The audit found no service-owned paths to measure.</span>
      </div>
    );
  }
  const rows = [...paths].sort((a, b) => b.bytes - a.bytes);
  return (
    <div className="table-wrap">
      <table className="table" style={{ minWidth: 900 }}>
        <thead>
          <tr>
            <th>Path</th>
            <th>Service</th>
            <th className="r">Size</th>
            <th className="r">Files</th>
            <th className="r">Growth 7d</th>
            <th>Modified</th>
            <th>Accessed</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((p) => (
            <tr key={p.path}>
              <td className="wrap-cell mono">
                {p.path}
                {p.truncated && <span className="badge" data-tone="warn" style={{ marginInlineStart: 8 }} title="The scan hit the entry limit, so size and file count are lower bounds">truncated</span>}
                <span className="cell-sub">{p.source}</span>
              </td>
              <td><Owner g={p.group_key} /></td>
              <td className="r num">{bytes(p.bytes)}{p.truncated ? "+" : ""}</td>
              <td className="r num">{p.files.toLocaleString()}{p.truncated ? "+" : ""}</td>
              <td className="r num">{p.has_growth ? signedBytes(p.growth_bytes_7d) : "—"}</td>
              <td className="num">{isZeroTime(p.newest_mod_at) ? "–" : relative(p.newest_mod_at as string)}</td>
              <td className="num"><Access p={p} /></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Body({ audit }: { audit: FileAudit }) {
  const paths = audit.paths ?? [];
  const noatime = paths.some((p) => p.atime_mode === "noatime");
  const relatime = paths.some((p) => p.atime_mode === "relatime");
  return (
    <>
      <Summary audit={audit} />
      {(audit.errors ?? []).length > 0 && <p className="note"><b>Audit warnings:</b> {audit.errors?.join("; ")}</p>}
      <Card title="Waste" icon="alert" sub="sorted by size">
        <WasteTable waste={audit.waste ?? []} />
      </Card>
      <Card title="Paths by size" icon="files" sub={`${paths.length} paths`}>
        {(noatime || relatime) && (
          <p className="note">
            <b>Access time:</b> {noatime ? "paths on noatime mounts show no access time because it is not recorded. " : ""}
            {relatime ? "relatime paths (marked ≈) are accurate to about one day." : ""}
          </p>
        )}
        <PathsTable paths={paths} />
      </Card>
    </>
  );
}

export function Files() {
  const audit = useFileAudit();
  return (
    <Async state={audit} isEmpty={(a) => isZeroTime(a.at)} emptyTitle="No audit yet" emptyHint="First audit runs about 2 minutes after the agent starts, then every 6h." skeletonHeight={300}>
      {(a) => <Body audit={a} />}
    </Async>
  );
}
