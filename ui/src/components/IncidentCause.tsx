import { TimelineList } from "./EventsTimeline";
import { useSheets } from "../lib/sheets";
import { t, tx, type Key } from "../i18n";
import type { Incident } from "../lib/types";

const TONE: Record<string, string> = { traffic: "cpu", cron: "iowait", change: "idle", unknown: "dead" };

export function IncidentCause({ incident }: { incident: Incident }) {
  const trigger = incident.trigger;
  const before = [...(incident.before ?? [])].sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime());
  const evidence = trigger?.evidence ?? [];
  const during = [...(incident.during ?? [])].sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime());
  const sites = incident.sites ?? [];
  const sheets = useSheets();
  return (
    <>
      {trigger && (
        <section className="cause surface-card" aria-labelledby="inc-cause">
          <div className="cause-head">
            <h3 id="inc-cause">{t("inc.cause")}</h3>
            <span className="badge" data-tone={TONE[trigger.kind] ?? "dead"}>{t(`inc.kind.${trigger.kind in TONE ? trigger.kind : "unknown"}` as Key)}</span>
          </div>
          <p className="plain-sentence">{tx(trigger.text)}</p>
          {incident.app_id && (
            <p>
              <button type="button" className="link-btn inline" onClick={() => sheets.open("app", incident.app_id!)}>
                {t("inc.openApp")}
              </button>
            </p>
          )}
          {evidence.length > 0 && (
            <details className="tech-details">
              <summary>{t("common.details")}</summary>
              <p className="row-meta">{t("inc.evidence")}</p>
              <ul className="tech-list evidence" dir="ltr">
                {evidence.map((line, i) => (
                  <li key={i}>{line}</li>
                ))}
              </ul>
            </details>
          )}
        </section>
      )}
      {(trigger || incident.before) && (
        <>
          <h3 className="section-title">{t("inc.before")}</h3>
          {before.length === 0 ? <p className="row-meta">{t("inc.beforeNone")}</p> : <TimelineList events={before} />}
        </>
      )}
      {(incident.during || incident.sites) && (
        <>
          <h3 className="section-title">{t("inc.during")}</h3>
          {during.length === 0 && sites.length === 0 && <p className="row-meta">{t("inc.duringNone")}</p>}
          {sites.map((s) => (
            <p key={s.app_id} className="plain-sentence">
              <button type="button" className="link-btn inline" onClick={() => sheets.open("app", s.app_id)}>
                <bdi>{s.app}</bdi>
              </button>
              {": "}
              {t("inc.siteErrors", { n: s.errors_5xx, usual: s.usual_errors_5xx })}
            </p>
          ))}
          {during.length > 0 && <TimelineList events={during} />}
        </>
      )}
    </>
  );
}
