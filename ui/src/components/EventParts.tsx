import { Link } from "../lib/router";
import { groupLink } from "../lib/nav";
import { clock, dateTime, relative } from "../lib/format";
import type { Severity, VpsEvent } from "../lib/types";

export const EVENT_KINDS: Record<string, string> = {
  file_changed: "File changed",
  incident_opened: "Incident opened",
  incident_closed: "Incident closed",
  finding_opened: "Finding opened",
  finding_resolved: "Finding resolved",
  unit_failed: "Unit failed",
  agent_started: "Agent started",
};

export const SEVERITIES: Severity[] = ["info", "warning", "critical"];
export const SEVERITY_RANK: Record<Severity, number> = { critical: 2, warning: 1, info: 0 };

const TONE: Record<Severity, string> = { info: "plain", warning: "idle", critical: "bad" };

export function SeverityBadge({ severity }: { severity: Severity }) {
  return (
    <span className="badge" data-tone={TONE[severity] ?? "plain"}>
      {severity}
    </span>
  );
}

export function EventDetail({ e }: { e: VpsEvent }) {
  const m = /^incident (\d+)/.exec(e.detail);
  return (
    <>
      {m ? (
        <Link to={`/cpu?incident=${m[1]}`} className="inline-link">
          {e.detail}
        </Link>
      ) : (
        e.detail
      )}
    </>
  );
}

export function EventTarget({ e }: { e: VpsEvent }) {
  return (
    <>
      {e.group_key && (
        <Link to={groupLink(e.group_key)} className="inline-link" title={e.group_key}>
          {e.group_key}
        </Link>
      )}
      {e.group_key && e.path ? " · " : ""}
      {e.path && <span className="mono" title={e.path}>{e.path}</span>}
    </>
  );
}

export function eventTime(iso: string, long: boolean): string {
  return long ? dateTime(iso) : `${clock(iso).slice(0, 5)} · ${relative(iso)}`;
}
