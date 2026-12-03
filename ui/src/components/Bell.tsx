import { useEffect, useRef, useState, type FocusEvent } from "react";
import { FindingBadge } from "./Parts";
import { Icon } from "./Icon";
import { Link } from "../lib/router";
import { dataOf } from "../lib/feed";
import { useFindings, useLive } from "../lib/hooks";
import { groupLink } from "../lib/nav";
import { pct, relative } from "../lib/format";
import { Ltr } from "./Ltr";
import { t } from "../i18n";

export function Bell() {
  const live = useLive();
  const findings = useFindings();
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const liveData = dataOf(live);
  const findingData = dataOf(findings);
  const incident = liveData?.open_incident;
  const list = findingData ?? [];
  const stale = live.status === "error" || findings.status === "error";
  const unknown = liveData === undefined && findingData === undefined;
  const count = list.length + (incident ? 1 : 0);

  useEffect(() => {
    if (!open) return;
    pop.current?.focus();
    const onDown = (e: MouseEvent) => {
      if (wrap.current && !wrap.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        btn.current?.focus();
      }
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const onBlur = (e: FocusEvent<HTMLDivElement>) => {
    if (open && !wrap.current?.contains(e.relatedTarget as Node | null)) setOpen(false);
  };

  const label = unknown ? t("bell.unknownLabel") : t(stale ? "bell.stale" : "bell.label", { n: count });

  return (
    <div className="bell-wrap" ref={wrap} onBlur={onBlur}>
      <button ref={btn} type="button" className="icon-btn bell-btn edge-light" aria-label={label} aria-expanded={open} aria-haspopup="dialog" onClick={() => setOpen((v) => !v)}>
        <Icon name="events" size={18} />
        {(unknown || count > 0) && <span className={`bell-count num ${stale ? "is-stale" : ""}`}>{unknown ? "?" : count > 99 ? "99+" : count}</span>}
      </button>
      {open && (
        <div className="bell-pop" ref={pop} tabIndex={-1} role="dialog" aria-label={t("bell.region")}>
          <div className="bell-title">{t("bell.title")}</div>
          {stale && (
            <div className="stale" role="status">
              <i className="dot bad" />
              {unknown ? t("bell.staleUnknown") : t("bell.staleKnown")}
            </div>
          )}
          {unknown ? null : count === 0 ? (
            <div className="state">
              <strong>{t("bell.nothing")}</strong>
              <span>{t("bell.nothingHint")}</span>
            </div>
          ) : (
            <div className="list">
              {incident && (
                <Link to={`/cpu?incident=${incident.id}`} className="row row-incident is-open" onClick={() => setOpen(false)}>
                  <div className="row-main">
                    <span className="row-title">{t("bell.incident", { id: incident.id })}</span>
                    <span className="row-meta num">{t("bell.incidentMeta", { peak: pct(incident.peak_cpu_pct), t: relative(incident.started_at) })}</span>
                  </div>
                  <div className="row-end"><span className="badge" data-tone="open">{t("bell.open")}</span></div>
                </Link>
              )}
              {list.slice(0, 8).map((f) => (
                <Link key={f.id} to={groupLink(f.group_key)} className="row row-incident" onClick={() => setOpen(false)}>
                  <div className="row-main">
                    <span className="row-title" title={f.group_key}><Ltr>{f.group_key}</Ltr></span>
                    <span className="row-meta" dir="auto">{f.rule} · {f.evidence}</span>
                  </div>
                  <div className="row-end"><FindingBadge f={f} /></div>
                </Link>
              ))}
              {list.length > 8 && <p className="card-sub">{t("bell.more", { n: list.length - 8 })}</p>}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
