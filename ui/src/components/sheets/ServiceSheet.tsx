import { GroupHistory } from "../GroupHistory";
import { Ltr } from "../Ltr";
import { KindTag, UsageBadge, VerdictBadge } from "../Parts";
import { useServices, useStatus } from "../../lib/hooks";
import { dataOf } from "../../lib/feed";
import { bytes, pct, relative } from "../../lib/format";
import { t } from "../../i18n";

export function ServiceSheet({ id }: { id: string }) {
  const services = useServices();
  const hasStore = dataOf(useStatus())?.has_store ?? null;
  const svc = (dataOf(services) ?? []).find((s) => s.group_key === id);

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
    <>
      <div className="badges">
        <KindTag kind={svc.kind} />
        <UsageBadge usage={svc.usage} />
        <VerdictBadge verdict={svc.verdict} />
        {!svc.running && <span className="badge" data-tone="dead">{t("svc.notRunning")}</span>}
      </div>
      <div className="note" dir="auto">
        <b>{t("svc.usageReason")}</b> {svc.usage_reason || t("svc.noReason")}
      </div>
      <div className="detail-grid">
        <div className="stat"><span>{t("tech.cpuNow")}</span><b className="num">{pct(svc.cpu_pct)}</b></div>
        <div className="stat"><span>{t("svc.cpuAvg")}</span><b className="num">{pct(svc.avg_cpu_pct)}</b></div>
        <div className="stat"><span>{t("svc.cpuP95")}</span><b className="num">{pct(svc.p95_cpu_pct)}</b></div>
        <div className="stat"><span>{t("tech.anon")}</span><b className="num">{bytes(svc.mem.anon_bytes)}</b></div>
        <div className="stat"><span>{t("svc.procs")}</span><b className="num">{svc.proc_count}</b></div>
        <div className="stat"><span>{t("tech.restarts")}</span><b className="num">{svc.n_restarts}</b><small>{svc.state ?? ""}</small></div>
      </div>

      <h3 className="section-title">{t("svc.findings")}</h3>
      {findings.length === 0 ? (
        <div className="state">
          <strong>{t("svc.noFindings")}</strong>
          <span>{t("svc.noFindingsHint")}</span>
        </div>
      ) : (
        findings.map((f) => (
          <div className="finding" key={f.id}>
            <div className="finding-head">
              <VerdictBadge verdict={f.verdict} />
              <strong>{f.rule}</strong>
              <span className="row-meta">{t("svc.firstSeen", { t: relative(f.first_seen) })} · {t("svc.lastSeen", { t: relative(f.last_seen) })}</span>
            </div>
            <p dir="auto">{f.evidence}</p>
            <p className="advice" dir="auto">{f.advice}</p>
          </div>
        ))
      )}

      {(svc.timers?.length ?? 0) > 0 && (
        <>
          <h3 className="section-title">{t("svc.timers")}</h3>
          <div className="pill-list">{svc.timers?.map((tm) => <Ltr key={tm}>{tm}</Ltr>)}</div>
        </>
      )}
      {(svc.vhosts?.length ?? 0) > 0 && (
        <>
          <h3 className="section-title">{t("svc.vhostsTitle")}</h3>
          <div className="pill-list">{svc.vhosts?.map((v) => <Ltr key={v}>{v}</Ltr>)}</div>
        </>
      )}
      {(svc.ports?.length ?? 0) > 0 && (
        <>
          <h3 className="section-title">{t("svc.ports")}</h3>
          <div className="pill-list">{svc.ports?.map((p) => <Ltr key={p} className="num">{p}</Ltr>)}</div>
        </>
      )}

      <h3 className="section-title">{t("svc.history")}</h3>
      <GroupHistory groupKey={svc.group_key} historyOff={hasStore === false} />
    </>
  );
}
