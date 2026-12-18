import { t, type Key } from "../i18n";
import { useMemo, useState } from "react";
import { Async } from "../components/Async";
import { Panel } from "../components/Card";
import { FilterSeg } from "../components/FilterSeg";
import { EVENT_KIND_IDS, SEVERITIES, kindLabel } from "../components/EventParts";
import { EventTable } from "../components/EventTable";
import { RangeSelect } from "../components/RangeSelect";
import { useEvents } from "../lib/hooks";
import type { Range } from "../lib/ranges";
import type { Severity } from "../lib/types";

export function Events() {
  const [range, setRange] = useState<Range>("24h");
  const [kind, setKind] = useState<string>("");
  const [severity, setSeverity] = useState<Severity | null>(null);
  const [query, setQuery] = useState("");
  const events = useEvents(range, 500);

  const all = events.status === "loading" ? [] : (events.status === "ok" ? events.data : (events.data ?? []));
  const rows = useMemo(() => {
    const q = query.trim().toLowerCase();
    return all
      .filter((e) => (kind ? e.kind === kind : true))
      .filter((e) => (severity ? e.severity === severity : true))
      .filter((e) => (q ? `${e.kind} ${e.group_key ?? ""} ${e.path ?? ""} ${e.detail}`.toLowerCase().includes(q) : true))
      .sort((a, b) => new Date(b.at).getTime() - new Date(a.at).getTime());
  }, [all, kind, severity, query]);

  const allLabel = t("apps.f.all");

  return (
    <div className="page-fit events">
      <div className="filter-bar">
        <input className="search" type="search" placeholder={t("ev.search")} aria-label={t("ev.searchLabel")} value={query} onChange={(e) => setQuery(e.target.value)} />
        <RangeSelect value={range} onChange={setRange} label={t("ev.rangeLabel")} />
        <FilterSeg
          label={t("ev.severity")}
          options={[{ key: "", label: allLabel, n: all.length }, ...SEVERITIES.map((s) => ({ key: s, label: t(`sev.${s}` as Key), n: all.filter((e) => e.severity === s).length }))]}
          value={severity ?? ""}
          onChange={(k) => setSeverity(k === "" ? null : (k as Severity))}
        />
        <select className="search ev-kind" value={kind} onChange={(e) => setKind(e.target.value)} aria-label={t("ev.kindLabel")}>
          <option value="">{t("ev.allKinds")}</option>
          {EVENT_KIND_IDS.map((k) => (
            <option key={k} value={k}>{kindLabel(k)}</option>
          ))}
        </select>
      </div>
      <Panel title={t("ev.title")} icon="events" sub={[all.length > 0 ? t("tech.ofN", { a: rows.length, b: all.length }) : "", all.length >= 500 ? t("ev.limit") : t("ev.intro")].filter(Boolean).join(" · ")}>
        <Async state={events} isEmpty={(l) => l.length === 0} emptyTitle={t("ev.empty")} emptyHint={t("ev.emptyHint")} skeletonHeight={300}>
          {() =>
            rows.length === 0 ? (
              <div className="state">
                <strong>{t("ev.noMatch")}</strong>
                <span>{t("ev.noMatchHint")}</span>
              </div>
            ) : (
              <EventTable rows={rows} />
            )
          }
        </Async>
      </Panel>
    </div>
  );
}
