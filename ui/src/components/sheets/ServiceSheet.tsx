import { useId } from "react";
import { GroupHistory } from "../GroupHistory";
import { Ltr } from "../Ltr";
import { KindTag, UsageBadge, VerdictBadge } from "../Parts";
import { Fact, Section } from "../Section";
import { useServiceErrors, useServices, useStatus } from "../../lib/hooks";
import { Async } from "../Async";
import { LogErrors } from "../analysis/Blocks";
import { dataOf } from "../../lib/feed";
import { bytes, pct, relative } from "../../lib/format";
import { t, tx, type Key } from "../../i18n";

function ruleName(rule: string): string {
  const key = `rule.${rule}` as Key;
  return t(key) === key ? rule : t(key);
}

function Tags({ items, className }: { items: string[]; className?: string }) {
  if (items.length === 0) return <>{t("app.none")}</>;
  return (
    <span className="domain-tags">
      {items.map((v) => (
        <Ltr key={v} className={className ? `kind ${className}` : "kind"}>{v}</Ltr>
      ))}
    </span>
  );
}

function UnitErrors({ unit }: { unit: string }) {
  const errors = useServiceErrors(unit);
  return (
    <Async state={errors} skeletonHeight={80}>
      {(e) => (e.known ? <LogErrors groups={e.groups} hours={[]} none={t("svc.errorsNone")} /> : <p className="row-meta">{t("svc.errorsUnknown")}</p>)}
    </Async>
  );
}

export function ServiceSheet({ id }: { id: string }) {
  const services = useServices();
  const hasStore = dataOf(useStatus())?.has_store ?? null;
  const svc = (dataOf(services) ?? []).find((s) => s.group_key === id);
  const uid = useId();

  if (!svc) {
    return (
      <div className="state" role="status">
        <strong>{services.status === "loading" ? t("sheet.loading") : t("sheet.svcMissing")}</strong>
        {services.status !== "loading" && <span>{t("sheet.svcMissingHint")}</span>}
      </div>
    );
  }

  const findings = svc.findings ?? [];

  return (
    <div className="app-detail">
      <div className="badges">
        <VerdictBadge verdict={svc.verdict} />
        <UsageBadge usage={svc.usage} />
        <KindTag kind={svc.kind} />
        {!svc.running && <span className="badge" data-tone="dead">{t("svc.notRunning")}</span>}
      </div>
      <p className="sheet-lead">{tx(svc.usage_reason) || t("svc.noReason")}</p>

      {findings.length > 0 && (
        <Section id={`${uid}-findings`} title={t("svc.findings")}>
          {findings.map((f) => (
            <div className="finding" key={f.id}>
              <div className="finding-head">
                <VerdictBadge verdict={f.verdict} />
                <strong>{ruleName(f.rule)}</strong>
                <span className="row-meta">{t("svc.firstSeen", { t: relative(f.first_seen) })} · {t("svc.lastSeen", { t: relative(f.last_seen) })}</span>
              </div>
              <p>{tx(f.evidence)}</p>
              <p className="advice">{tx(f.advice)}</p>
            </div>
          ))}
        </Section>
      )}

      <Section id={`${uid}-cost`} title={t("app.cost")}>
        <div className="detail-grid">
          <div className="stat"><span>{t("tech.cpuNow")}</span><b className="num">{pct(svc.cpu_pct)}</b></div>
          <div className="stat"><span>{t("svc.cpuAvg")}</span><b className="num">{pct(svc.avg_cpu_pct)}</b></div>
          <div className="stat"><span>{t("svc.cpuP95")}</span><b className="num">{pct(svc.p95_cpu_pct)}</b></div>
          <div className="stat"><span>{t("tech.anon")}</span><b className="num">{bytes(svc.mem.anon_bytes)}</b></div>
          <div className="stat"><span>{t("svc.procs")}</span><b className="num">{svc.proc_count}</b></div>
          <div className="stat"><span>{t("tech.restarts")}</span><b className="num">{svc.n_restarts}</b></div>
        </div>
      </Section>

      <Section id={`${uid}-what`} title={t("app.what")}>
        <dl className="facts">
          {svc.unit && <Fact label={t("svc.unit")}><Ltr className="mono">{svc.unit}</Ltr></Fact>}
          {svc.state && <Fact label={t("tech.state")}><Ltr className="mono">{svc.state}</Ltr></Fact>}
          <Fact label={t("svc.ports")}><Tags items={(svc.ports ?? []).map(String)} className="num" /></Fact>
          <Fact label={t("svc.vhostsTitle")}><Tags items={svc.vhosts ?? []} /></Fact>
          {(svc.timers?.length ?? 0) > 0 && <Fact label={t("svc.timers")}><Tags items={svc.timers ?? []} /></Fact>}
        </dl>
      </Section>

      {svc.unit?.endsWith(".service") && (
        <Section id={`${uid}-errors`} title={t("svc.errors")}>
          <UnitErrors unit={svc.unit} />
        </Section>
      )}

      <Section id={`${uid}-history`} title={t("app.history")}>
        <GroupHistory groupKey={svc.group_key} historyOff={hasStore === false} />
      </Section>
    </div>
  );
}
