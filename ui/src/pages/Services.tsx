import { t, type Key } from "../i18n";
import { Ltr } from "../components/Ltr";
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

function Chips<T extends string>({ label, options, value, onChange, labelOf }: { label: string; options: T[]; value: T | null; onChange: (v: T | null) => void; labelOf: (o: T) => string }) {
  return (
    <div className="chips" role="group" aria-label={label}>
      <span className="chips-label">{label}</span>
      {options.map((o) => (
        <button key={o} type="button" className="chip" aria-pressed={o === value} onClick={() => onChange(o === value ? null : o)}>
          {labelOf(o)}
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
            <th>{t("tech.service")}</th>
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
                <button type="button" className="link-btn" title={s.group_key} onClick={(e) => { e.stopPropagation(); onSelect(s.group_key); }}>
                  <Ltr>{s.group_key}</Ltr>
                </button>
                <span className="cell-sub">
                  <KindTag kind={s.kind} />
                  {!s.running && <span className="stopped">{t("svc.notRunning")}</span>}
                </span>
              </td>
              <td>
                <UsageBadge usage={s.usage} />
                <span className="cell-sub" dir="auto" title={s.usage_reason} style={{ maxWidth: 220, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{s.usage_reason}</span>
              </td>
              <td><VerdictBadge verdict={s.verdict} /></td>
              <td className="r num">{pct(s.cpu_pct)}</td>
              <td className="r num">{pct(s.avg_cpu_pct)}</td>
              <td className="r num">{pct(s.p95_cpu_pct)}</td>
              <td className="r num">{bytes(s.mem.anon_bytes)}</td>
              <td className="num">{s.ports && s.ports.length > 0 ? s.ports.slice(0, 3).join(", ") + (s.ports.length > 3 ? ` +${s.ports.length - 3}` : "") : "–"}</td>
              <td title={s.vhosts?.join(", ")} style={{ maxWidth: 180, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{s.vhosts && s.vhosts.length > 0 ? <Ltr>{s.vhosts.join(", ")}</Ltr> : "–"}</td>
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
          <strong>{t("svc.historyOff")}</strong>
          <span>{t("svc.historyOffHint")}</span>
        </div>
      )}
      <div className="page-head">
        <p>{t("svc.intro")}</p>
      </div>
      <div className="toolbar">
        <input className="search" type="search" placeholder={t("svc.search")} aria-label={t("svc.searchLabel")} value={query} onChange={(e) => setQuery(e.target.value)} />
        <Chips label={t("svc.usage")} options={USAGES} value={usage} onChange={setUsage} labelOf={(o) => t(`usage.${o}` as Key)} />
        <Chips label={t("svc.verdict")} options={VERDICTS} value={verdict} onChange={setVerdict} labelOf={(o) => t(`verdict.${o}` as Key)} />
      </div>
      <Card title={t("svc.title")} icon="services" sub={all.length > 0 ? t("tech.ofN", { a: rows.length, b: all.length }) : undefined}>
        <Async state={services} isEmpty={(l) => l.length === 0} emptyTitle={t("svc.empty")} emptyHint={hasStore === false ? t("svc.emptyOff") : t("svc.emptyHint")} skeletonHeight={320}>
          {() =>
            rows.length === 0 ? (
              <div className="state">
                <strong>{t("svc.noMatch")}</strong>
                <span>{t("svc.noMatchHint")}</span>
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
