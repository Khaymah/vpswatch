import { useState } from "react";
import { Field } from "../settings/Field";
import { WriteNotice } from "../settings/WriteNotice";
import { dataOf } from "../../lib/feed";
import { useApps, useSettingsView } from "../../lib/hooks";
import { useWrite } from "../../lib/useWrite";
import { saveSettings } from "../../lib/write";
import { WATCH_METRICS, buildWatches, fromUnit, minutesToNs, newWatchId, watchError, type WatchDraft } from "../../lib/watch";
import type { Severity, WatchMetric } from "../../lib/types";
import { t, type Key } from "../../i18n";

const SEVERITIES: Severity[] = ["info", "warning", "critical"];

export function useSaveWatch() {
  const view = dataOf(useSettingsView());
  const w = useWrite();
  const save = async (d: WatchDraft) => {
    if (!view) return;
    const list = view.settings.watches ?? [];
    const b = buildWatches(view.settings, [...list, { ...d, id: newWatchId(list) }]);
    if (!b.ok) return w.reject(t(b.error));
    await w.run(saveSettings(b.settings, view.revision));
  };
  return { w, save, ready: Boolean(view?.writable) };
}

export function useWatchTargets(): { value: string; label: string }[] {
  const apps = dataOf(useApps()) ?? [];
  const projects = dataOf(useSettingsView())?.settings.projects ?? [];
  return [
    ...projects.map((p) => ({ value: `project:${p.name}`, label: t("watch.targetProject", { name: p.name }) })),
    ...apps.filter((a) => !a.system).map((a) => ({ value: `app:${a.id}`, label: t("watch.targetApp", { name: a.name }) })),
  ];
}

export function WatchForm({ target: fixed, onDone }: { target?: string; onDone?: () => void }) {
  const targets = useWatchTargets();
  const { w, save, ready } = useSaveWatch();
  const [target, setTarget] = useState(fixed ?? "");
  const [metric, setMetric] = useState<WatchMetric>("ram_bytes");
  const [op, setOp] = useState<"above" | "below">("above");
  const [value, setValue] = useState("1024");
  const [minutes, setMinutes] = useState("5");
  const [severity, setSeverity] = useState<Severity>("warning");
  const [err, setErr] = useState<Key | null>(null);
  const draft = (): WatchDraft => ({
    target,
    metric,
    op: metric === "down" ? "" : op,
    value: metric === "down" ? 0 : fromUnit(metric, Number(value)),
    for_ns: minutesToNs(Number(minutes)),
    severity,
  });
  const submit = async () => {
    const d = draft();
    const blank = minutes.trim() === "" || (metric !== "down" && value.trim() === "");
    const e = blank ? (minutes.trim() === "" ? "watch.err.for" : "watch.err.value") : watchError(d);
    setErr(e);
    if (e) return;
    await save(d);
  };
  if (w.done) {
    return (
      <div className="notice" data-tone="good" role="status">
        <p>{t("watch.saved")}</p>
        {onDone && (
          <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={onDone}>
            {t("common.close")}
          </button>
        )}
      </div>
    );
  }
  return (
    <form
      className="watch-form"
      noValidate
      aria-label={t("watch.add")}
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <div className="form-grid">
        {!fixed && (
          <Field className="span-2" label={t("watch.target")}>
            {(p) => (
              <select {...p} className="input" value={target} onChange={(e) => setTarget(e.target.value)}>
                <option value="">—</option>
                {targets.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            )}
          </Field>
        )}
        <Field label={t("watch.metric")}>
          {(p) => (
            <select {...p} className="input" value={metric} onChange={(e) => setMetric(e.target.value as WatchMetric)}>
              {WATCH_METRICS.map((m) => (
                <option key={m} value={m}>
                  {t(`watch.metric.${m}` as Key)}
                </option>
              ))}
            </select>
          )}
        </Field>
        {metric !== "down" && (
          <Field label={t("watch.op")}>
            {(p) => (
              <select {...p} className="input" value={op} onChange={(e) => setOp(e.target.value as "above" | "below")}>
                <option value="above">{t("watch.above")}</option>
                <option value="below">{t("watch.below")}</option>
              </select>
            )}
          </Field>
        )}
        {metric !== "down" && (
          <Field label={`${t("watch.value")} (${t(`watch.unit.${metric}` as Key)})`}>
            {(p) => <input {...p} className="input num" type="number" min={0} inputMode="decimal" value={value} onChange={(e) => setValue(e.target.value)} />}
          </Field>
        )}
        <Field label={t("watch.forLabel")}>
          {(p) => <input {...p} className="input num" type="number" min={0} max={1440} inputMode="numeric" value={minutes} onChange={(e) => setMinutes(e.target.value)} />}
        </Field>
        <Field label={t("watch.severity")}>
          {(p) => (
            <select {...p} className="input" value={severity} onChange={(e) => setSeverity(e.target.value as Severity)}>
              {SEVERITIES.map((s) => (
                <option key={s} value={s}>
                  {t(`sev.${s}` as Key)}
                </option>
              ))}
            </select>
          )}
        </Field>
      </div>
      {err && (
        <p className="notice" data-tone="bad" role="alert">
          {t(err)}
        </p>
      )}
      <WriteNotice fail={w.fail} />
      <div className="btn-row">
        <button type="submit" className="btn btn-aurora btn-sm" disabled={!ready || w.busy} aria-busy={w.busy}>
          {t("watch.save")}
        </button>
        {onDone && (
          <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={onDone}>
            {t("common.cancel")}
          </button>
        )}
      </div>
    </form>
  );
}
