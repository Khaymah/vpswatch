import { t, tx, type Key } from "../i18n";
import { Ltr } from "../components/Ltr";
import { useMemo, useState } from "react";
import { Async } from "../components/Async";
import { Panel } from "../components/Card";
import { FilterSeg } from "../components/FilterSeg";
import { KindTag, UsageBadge, VerdictBadge, VERDICT_RANK } from "../components/Parts";
import { useSheets } from "../lib/sheets";
import { useServices, useStatus } from "../lib/hooks";
import { bytes, pct } from "../lib/format";
import type { ServiceReport, Usage, Verdict } from "../lib/types";

const USAGES: Usage[] = ["active", "idle", "orphan", "dead"];
const VERDICTS: Verdict[] = ["ok", "wasteful", "leaking", "starved", "unstable"];

function ServiceTable({ rows, selected, onSelect }: { rows: ServiceReport[]; selected: string | null; onSelect: (k: string) => void }) {
  return (
    <div className="table-wrap">
      <table className="table svc-table">
        <thead>
          <tr>
            <th>{t("tech.service")}</th>
            <th>{t("tech.type")}</th>
            <th>{t("svc.usage")}</th>
            <th>{t("svc.verdict")}</th>
            <th className="r">{t("tech.cpuNow")}</th>
            <th className="r">{t("tech.avg")}</th>
            <th className="r">{t("tech.p95")}</th>
            <th className="r">{t("tech.anon")}</th>
            <th>{t("tech.ports")}</th>
            <th>{t("tech.vhosts")}</th>
            <th className="r">{t("tech.restarts")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((s) => (
            <tr key={s.group_key} className={`is-clickable ${s.group_key === selected ? "is-selected" : ""}`} onClick={() => onSelect(s.group_key)}>
              <td>
                <span className="svc-cell">
                  <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); onSelect(s.group_key); }}>
                    <Ltr>{s.group_key}</Ltr>
                  </button>
                  {!s.running && <span className="stopped">{t("svc.notRunning")}</span>}
                </span>
              </td>
              <td><KindTag kind={s.kind} /></td>
              <td><UsageBadge usage={s.usage} /></td>
              <td><VerdictBadge verdict={s.verdict} /></td>
              <td className="r num">{pct(s.cpu_pct)}</td>
              <td className="r num">{pct(s.avg_cpu_pct)}</td>
              <td className="r num">{pct(s.p95_cpu_pct)}</td>
              <td className="r num">{bytes(s.mem.anon_bytes)}</td>
              <td className="num">{s.ports && s.ports.length > 0 ? s.ports.slice(0, 3).join(", ") + (s.ports.length > 3 ? ` +${s.ports.length - 3}` : "") : "–"}</td>
              <td><span className="cell-clip">{s.vhosts && s.vhosts.length > 0 ? <Ltr>{s.vhosts.join(", ")}</Ltr> : "–"}</span></td>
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
  const { stack, open } = useSheets();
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
      .filter((s) => (q ? `${s.group_key} ${s.kind} ${s.vhosts?.join(" ") ?? ""} ${tx(s.usage_reason)}`.toLowerCase().includes(q) : true))
      .sort((a, b) => VERDICT_RANK[a.verdict] - VERDICT_RANK[b.verdict] || b.cpu_pct - a.cpu_pct);
  }, [all, query, usage, verdict]);

  const selected = [...stack].reverse().find((s) => s.kind === "service")?.id ?? null;
  const select = (k: string) => open("service", k);
  const allLabel = t("apps.f.all");

  return (
    <div className="page-fit services">
      {hasStore === false && (
        <div className="state is-error" role="status">
          <strong>{t("svc.historyOff")}</strong>
          <span>{t("svc.historyOffHint")}</span>
        </div>
      )}
      <div className="filter-bar">
        <input className="search" type="search" placeholder={t("svc.search")} aria-label={t("svc.searchLabel")} value={query} onChange={(e) => setQuery(e.target.value)} />
        <FilterSeg
          label={t("svc.usage")}
          options={[{ key: "", label: allLabel, n: all.length }, ...USAGES.map((u) => ({ key: u, label: t(`usage.${u}` as Key), n: all.filter((s) => s.usage === u).length }))]}
          value={usage ?? ""}
          onChange={(k) => setUsage(k === "" ? null : (k as Usage))}
        />
        <FilterSeg
          label={t("svc.verdict")}
          options={[{ key: "", label: allLabel }, ...VERDICTS.map((v) => ({ key: v, label: t(`verdict.${v}` as Key), n: all.filter((s) => s.verdict === v).length }))]}
          value={verdict ?? ""}
          onChange={(k) => setVerdict(k === "" ? null : (k as Verdict))}
        />
      </div>
      <Panel title={t("svc.title")} icon="services" sub={all.length > 0 ? `${t("tech.ofN", { a: rows.length, b: all.length })} · ${t("svc.intro")}` : t("svc.intro")}>
        <Async state={services} isEmpty={(l) => l.length === 0} emptyTitle={t("svc.empty")} emptyHint={hasStore === false ? t("svc.emptyOff") : t("svc.emptyHint")} skeletonHeight={320}>
          {() =>
            rows.length === 0 ? (
              <div className="state">
                <strong>{t("svc.noMatch")}</strong>
                <span>{t("svc.noMatchHint")}</span>
              </div>
            ) : (
              <ServiceTable rows={rows} selected={selected} onSelect={select} />
            )
          }
        </Async>
      </Panel>
    </div>
  );
}
