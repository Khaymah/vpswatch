import { useState } from "react";
import { Async } from "../components/Async";
import { Icon } from "../components/Icon";
import { Section } from "../components/Section";
import { ShareTable } from "../components/report/ShareTable";
import { useReport } from "../lib/hooks";
import { dateOnly } from "../lib/format";
import { DEFAULT_PERIOD, PERIODS, isUnassigned, showProjects, type Period } from "../lib/report";
import { t, tx, type Key } from "../i18n";
import type { LText, Report as ReportData } from "../lib/types";

function Lines({ id, title, lines }: { id: string; title: string; lines: LText[] | null }) {
  if (!lines || lines.length === 0) return null;
  return (
    <Section id={id} title={title}>
      <ul className="report-lines">
        {lines.map((l, i) => (
          <li key={i}>{tx(l)}</li>
        ))}
      </ul>
    </Section>
  );
}

function Body({ report, days }: { report: ReportData; days: Period }) {
  const apps = report.apps ?? [];
  const projects = report.projects ?? [];
  const hasLines = [report.happened, report.fixed, report.next].some((l) => (l?.length ?? 0) > 0);
  return (
    <div className="report">
      <header className="report-print-title">
        <h1>{t("report.printTitle", { host: report.host })}</h1>
        <p>
          {t("report.dates", { from: dateOnly(report.from), to: dateOnly(report.to) })} · {t(`report.period.${days}` as Key)}
        </p>
      </header>
      <section className="status-card surface-card" data-level="normal">
        <p className="status-sentence">{tx(report.summary)}</p>
        <p className="status-counts">{t("report.dates", { from: dateOnly(report.from), to: dateOnly(report.to) })}</p>
      </section>
      {!report.has_history && (
        <p className="note" role="status">
          {t("report.noHistory")}
        </p>
      )}
      <div className="report-grid">
        <div className="report-main">
          {showProjects(projects) && (
            <Section id="report-projects" title={t("report.projects")}>
              <ShareTable rows={projects} byProject />
              {projects.some((p) => isUnassigned(p.name)) && <p className="row-meta screen-only">{t("report.noProjectHelp")}</p>}
            </Section>
          )}
          <Section id="report-apps" title={t("report.apps")}>
            {apps.length === 0 ? (
              <div className="state">
                <strong>{t("report.empty")}</strong>
                <span>{t("report.emptyHint")}</span>
              </div>
            ) : (
              <ShareTable rows={apps} byProject={false} />
            )}
            <p className="note">{t("report.how")}</p>
          </Section>
        </div>
        {hasLines && (
          <div className="report-side">
            <Lines id="report-happened" title={t("report.happened")} lines={report.happened} />
            <Lines id="report-fixed" title={t("report.fixed")} lines={report.fixed} />
            <Lines id="report-next" title={t("report.next")} lines={report.next} />
          </div>
        )}
      </div>
    </div>
  );
}

export function Report() {
  const [days, setDays] = useState<Period>(DEFAULT_PERIOD);
  const report = useReport(days);
  return (
    <div className="report-page">
      <div className="report-actions">
        <div className="seg" role="group" aria-label={t("report.period")}>
          {PERIODS.map((p) => (
            <button key={p} type="button" className="seg-btn" aria-pressed={p === days} onClick={() => setDays(p)}>
              {t(`report.period.${p}` as Key)}
            </button>
          ))}
        </div>
        <span className="spacer" />
        <a className="btn btn-ghost edge-light btn-sm" href={`/api/report.csv?days=${days}`} download>
          <Icon name="files" size={15} />
          &nbsp;{t("report.download")}
        </a>
        <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={() => window.print()}>
          {t("report.print")}
        </button>
      </div>
      <Async state={report} skeletonHeight={320}>
        {(r) => <Body report={r} days={days} />}
      </Async>
    </div>
  );
}
