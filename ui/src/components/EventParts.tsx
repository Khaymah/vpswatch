import { Link } from "../lib/router";
import { groupLink } from "../lib/nav";
import { t, tx, type Key } from "../i18n";
import { Ltr } from "./Ltr";
import { clock, dateTime, relative } from "../lib/format";
import type { Severity, VpsEvent } from "../lib/types";

export const EVENT_KIND_IDS = ["file_changed", "incident_opened", "incident_closed", "finding_opened", "finding_resolved", "unit_failed", "agent_started"];

export function kindLabel(kind: string): string {
  const key = `event.${kind}` as Key;
  const label = t(key);
  return label === key ? kind : label;
}

export const SEVERITIES: Severity[] = ["info", "warning", "critical"];
export const SEVERITY_RANK: Record<Severity, number> = { critical: 2, warning: 1, info: 0 };

const TONE: Record<Severity, string> = { info: "plain", warning: "idle", critical: "bad" };

export function SeverityBadge({ severity }: { severity: Severity }) {
  return (
    <span className="badge" data-tone={TONE[severity] ?? "plain"}>
      {t(`sev.${severity}` as Key)}
    </span>
  );
}

export function EventDetail({ e }: { e: VpsEvent }) {
  const m = /^incident (\d+)/.exec(e.detail);
  const text = tx(e.text) || e.detail;
  return (
    <>
      {m ? (
        <Link to={`/cpu?incident=${m[1]}`} className="inline-link" dir="auto">
          {text}
        </Link>
      ) : (
        <span dir="auto">{text}</span>
      )}
    </>
  );
}

export function EventTarget({ e }: { e: VpsEvent }) {
  return (
    <>
      {e.group_key && (
        <Link to={groupLink(e.group_key)} className="inline-link" title={e.group_key}>
          <Ltr>{e.group_key}</Ltr>
        </Link>
      )}
      {e.group_key && e.path ? " · " : ""}
      {e.path && <Ltr className="mono" title={e.path}>{e.path}</Ltr>}
    </>
  );
}

export function eventTime(iso: string, long: boolean): string {
  return long ? dateTime(iso) : `${clock(iso).slice(0, 5)} · ${relative(iso)}`;
}
