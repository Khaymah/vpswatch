import { heatmapRange, heatmapRows, LEVELS } from "../../lib/heatmap";
import { hourLabel, pct, weekdayName } from "../../lib/format";
import { t, tx, useLang } from "../../i18n";
import type { AppAnalysis } from "../../lib/types";

const TICKS = [0, 6, 12, 18, 23];

export function Heatmap({ a }: { a: AppAnalysis }) {
  const lang = useLang();
  const range = heatmapRange(a.heatmap, a.heatmap_samples);
  const sentence = tx(a.pattern_text);
  if (!range.any) return <p className="row-meta">{t("an.heat.none")}</p>;
  const rows = heatmapRows(a.heatmap, a.heatmap_samples, lang);
  const label = (day: number, hour: number, v: number, n: number) =>
    n > 0 ? t("an.heat.cell", { day: weekdayName(day), hour: hourLabel(hour), v: pct(v) }) : t("an.heat.cellNone", { day: weekdayName(day), hour: hourLabel(hour) });
  return (
    <div className="heat">
      <div className="heat-grid" dir="ltr" aria-hidden="true">
        <div className="heat-row">
          <span />
          {Array.from({ length: 24 }, (_, h) => (
            <span key={h} className="heat-tick num">{TICKS.includes(h) ? h : ""}</span>
          ))}
        </div>
        {rows.map((r) => (
          <div key={r.day} className="heat-row">
            <span className="heat-day">{weekdayName(r.day)}</span>
            {r.cells.map((c) => (
              <i key={c.hour} className="heat-cell" data-level={c.level ?? "none"} title={label(c.day, c.hour, c.value, c.samples)} />
            ))}
          </div>
        ))}
      </div>
      <div className="heat-legend" aria-hidden="true">
        <span className="num">{t("an.heat.min", { v: pct(range.min) })}</span>
        <span className="heat-ramp" dir="ltr">
          {Array.from({ length: LEVELS }, (_, l) => (
            <i key={l} className="heat-cell" data-level={l} />
          ))}
        </span>
        <span className="num">{t("an.heat.max", { v: pct(range.max) })}</span>
        <span className="heat-nodata">
          <i className="heat-cell" data-level="none" />
          {t("an.heat.noData")}
        </span>
      </div>
      <p className="row-meta">{t("an.heat.note")}</p>
      <div className="sr-only">
        <table>
          <caption>{sentence}</caption>
          <thead>
            <tr>
              <th scope="col">{t("an.heat.day")}</th>
              {Array.from({ length: 24 }, (_, h) => (
                <th key={h} scope="col">{hourLabel(h)}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.day}>
                <th scope="row">{weekdayName(r.day)}</th>
                {r.cells.map((c) => (
                  <td key={c.hour}>{c.samples > 0 ? pct(c.value) : t("an.heat.noData")}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
