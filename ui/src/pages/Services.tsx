import { useMemo, useState } from "react";
import { Async } from "../components/Async";
import { Card } from "../components/Card";
import { KindTag, UsageBadge, VerdictBadge, VERDICT_RANK } from "../components/Parts";
import { ServiceDrawer } from "../components/ServiceDrawer";
import { useNav, useSearchParam } from "../lib/router";
import { useServices, useStatus } from "../lib/hooks";
import { bytes, pct } from "../lib/format";
import type { ServiceReport, Usage, Verdict } from "../lib/types";

const USAGES: Usage[] = ["active", "idle", "orphan", "dead"];
const VERDICTS: Verdict[] = ["ok", "wasteful", "leaking", "starved", "unstable"];

function Chips<T extends string>({ label, options, value, onChange }: { label: string; options: T[]; value: T | null; onChange: (v: T | null) => void }) {
  return (
    <div className="chips" role="group" aria-label={label}>
      <span className="chips-label">{label}</span>
      {options.map((o) => (
        <button key={o} type="button" className="chip" aria-pressed={o === value} onClick={() => onChange(o === value ? null : o)}>
          {o}
        </button>
      ))}
    </div>
  );
}

function ServiceTable({ rows, selected, onSelect }: { rows: ServiceReport[]; selected: string | null; onSelect: (k: string) => void }) {
  return (
    <div className="table-wrap">
      <table className="table" style={{ minWidth: 1080 }}>
        <thead>
          <tr>
            <th>Service</th>
            <th>Usage</th>
            <th>Verdict</th>
            <th className="r">CPU now</th>
            <th className="r">Avg</th>
            <th className="r">p95</th>
            <th className="r">Anon</th>
            <th>Ports</th>
            <th>Vhosts</th>
            <th className="r">Restarts</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((s) => (
            <tr key={s.group_key} className={`is-clickable ${s.group_key === selected ? "is-selected" : ""}`} onClick={() => onSelect(s.group_key)}>
              <td>
                <button type="button" className="link-btn" title={s.group_key} onClick={(e) => { e.stopPropagation(); onSelect(s.group_key); }}>
                  {s.group_key}
                </button>
                <span className="cell-sub">
                  <KindTag kind={s.kind} />
                  {!s.running && <span className="stopped">not running</span>}
                </span>
              </td>
              <td>
                <UsageBadge usage={s.usage} />
                <span className="cell-sub" title={s.usage_reason} style={{ maxWidth: 220, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{s.usage_reason}</span>
              </td>
              <td><VerdictBadge verdict={s.verdict} /></td>
              <td className="r num">{pct(s.cpu_pct)}</td>
              <td className="r num">{pct(s.avg_cpu_pct)}</td>
              <td className="r num">{pct(s.p95_cpu_pct)}</td>
              <td className="r num">{bytes(s.mem.anon_bytes)}</td>
              <td className="num">{s.ports && s.ports.length > 0 ? s.ports.slice(0, 3).join(", ") + (s.ports.length > 3 ? ` +${s.ports.length - 3}` : "") : "–"}</td>
              <td title={s.vhosts?.join(", ")} style={{ maxWidth: 180, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{s.vhosts && s.vhosts.length > 0 ? s.vhosts.join(", ") : "–"}</td>
              <td className="r num">{s.n_restarts}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function Services() {
  const services = useServices();
  const status = useStatus();
  const { navigate } = useNav();
  const key = useSearchParam("key");
  const [query, setQuery] = useState("");
  const [usage, setUsage] = useState<Usage | null>(null);
  const [verdict, setVerdict] = useState<Verdict | null>(null);

  const all = services.status === "ok" ? services.data : services.status === "error" ? (services.data ?? []) : [];
  const hasStore = status.status === "ok" ? status.data.has_store : null;

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase();
    return all
      .filter((s) => (usage ? s.usage === usage : true))
      .filter((s) => (verdict ? s.verdict === verdict : true))
      .filter((s) => (q ? `${s.group_key} ${s.kind} ${s.vhosts?.join(" ") ?? ""} ${s.usage_reason}`.toLowerCase().includes(q) : true))
      .sort((a, b) => VERDICT_RANK[a.verdict] - VERDICT_RANK[b.verdict] || b.cpu_pct - a.cpu_pct);
  }, [all, query, usage, verdict]);

  const selected = key ? all.find((s) => s.group_key === key) : undefined;
  const select = (k: string) => navigate(`/services?key=${encodeURIComponent(k)}`, { replace: true });
  const close = () => navigate("/services", { replace: true });

  return (
    <>
      {hasStore === false && (
        <div className="state is-error" role="status">
          <strong>History is off</strong>
          <span>The agent runs without a store, so averages, p95, findings and charts are not recorded. Enable the store in the agent config to turn them on.</span>
        </div>
      )}
      <div className="page-head">
        <p>Every service the agent knows about, running or not, with a verdict on whether it is used. Reports refresh every few minutes.</p>
      </div>
      <div className="toolbar">
        <input className="search" type="search" placeholder="Search service, type or vhost" aria-label="Search services" value={query} onChange={(e) => setQuery(e.target.value)} />
        <Chips label="Usage" options={USAGES} value={usage} onChange={setUsage} />
        <Chips label="Verdict" options={VERDICTS} value={verdict} onChange={setVerdict} />
      </div>
      <Card title="Services" icon="services" sub={all.length > 0 ? `${rows.length} of ${all.length}` : undefined}>
        <Async state={services} isEmpty={(l) => l.length === 0} emptyTitle="No services reported yet" emptyHint={hasStore === false ? "History is off, so service reports are not built." : "The first report arrives about 30 seconds after the agent starts."} skeletonHeight={320}>
          {() =>
            rows.length === 0 ? (
              <div className="state">
                <strong>No service matches</strong>
                <span>Clear the search or filters to see all services.</span>
              </div>
            ) : (
              <ServiceTable rows={rows} selected={selected?.group_key ?? null} onSelect={select} />
            )
          }
        </Async>
      </Card>
      {selected && <ServiceDrawer key={selected.group_key} svc={selected} hasStore={hasStore} onClose={close} />}
    </>
  );
}
