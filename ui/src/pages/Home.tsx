import { Async } from "../components/Async";
import { EventsTimeline } from "../components/EventsTimeline";
import { InsightCard } from "../components/InsightCard";
import { Onboarding } from "../components/Onboarding";
import { Spark } from "../components/Spark";
import { Link } from "../lib/router";
import { dataOf } from "../lib/feed";
import { useLive, useOverview } from "../lib/hooks";
import { attentionInsights, cleanupInsights, infoInsights } from "../lib/insights";
import { activePct, bytes, futureSpan, isZeroTime, pct, rate } from "../lib/format";
import { netTotal, pointActive, pointNet, xy, xyDefined } from "../lib/metrics";
import { useHostSeries } from "../lib/ranges";
import { t, tx } from "../i18n";
import { appLink } from "../lib/nav";
import { Ltr } from "../components/Ltr";
import type { Insight, Live, Overview } from "../lib/types";

function StatusCard({ o }: { o: Overview }) {
  const c = o.app_counts;
  const counts = (["running", "stopped", "broken", "unused"] as const).filter((k) => c[k] > 0).map((k) => t(`home.count.${k}`, { n: c[k] }));
  return (
    <section className="status-card surface-card" data-level={o.level} aria-labelledby="status-h">
      <h2 id="status-h" className="sr-only">{t("home.statusLabel")}</h2>
      <p className="status-sentence">{tx(o.summary)}</p>
      {counts.length > 0 && <p className="status-counts">{counts.join(" · ")}</p>}
    </section>
  );
}

function Attention({ list }: { list: Insight[] }) {
  return (
    <section className="home-section" aria-labelledby="attention-h">
      <h2 id="attention-h">{t("home.attention")}</h2>
      {list.length === 0 ? (
        <div className="state ok-state">
          <strong>{t("home.attentionEmpty")}</strong>
          <span>{t("home.attentionEmptyHint")}</span>
        </div>
      ) : (
        <div className="stack-v">
          {list.map((i) => (
            <InsightCard key={i.id} insight={i} />
          ))}
        </div>
      )}
    </section>
  );
}

function Cleanup({ o }: { o: Overview }) {
  const list = cleanupInsights(infoInsights(o.insights ?? []));
  const { cleanup } = o;
  return (
    <section className="home-section" aria-labelledby="cleanup-h">
      <h2 id="cleanup-h">{t("home.cleanup")}</h2>
      {list.length === 0 && cleanup.count === 0 ? (
        <div className="state">
          <strong>{t("home.cleanupEmpty")}</strong>
        </div>
      ) : (
        <div className="plain-card surface-card">
          {(cleanup.ram_bytes > 0 || cleanup.disk_bytes > 0) && <p className="plain-sentence">{t("home.cleanupSummary", { ram: bytes(cleanup.ram_bytes), disk: bytes(cleanup.disk_bytes) })}</p>}
          <ul className="plain-list">
            {list.map((i) => (
              <li key={i.id} className="cleanup-row">
                <div className="cleanup-head">
                  <span>{tx(i.title)}</span>
                  <span className="plain-save">
                    {(i.saves_ram_bytes ?? 0) > 0 && <span>{t("home.cleanupRam", { ram: bytes(i.saves_ram_bytes ?? 0) })}</span>}
                    {(i.saves_disk_bytes ?? 0) > 0 && <span>{t("home.cleanupDisk", { disk: bytes(i.saves_disk_bytes ?? 0) })}</span>}
                  </span>
                </div>
                <ul className="cleanup-items">
                  {(i.items ?? []).slice(0, 5).map((it, n) => (
                    <li key={`${n}:${it.subject}`}>
                      {it.app_id ? (
                        <Link to={appLink(it.app_id)} className="inline-link">
                          <Ltr>{it.subject}</Ltr>
                        </Link>
                      ) : (
                        <Ltr className="mono">{it.subject}</Ltr>
                      )}
                      <span className="row-meta">{tx(it.detail)}</span>
                    </li>
                  ))}
                </ul>
                {tx(i.action) && <p className="row-meta">{tx(i.action)}</p>}
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

function Bar({ value, label, level }: { value: number; label: string; level: "ok" | "warn" | "bad" }) {
  const w = Math.max(0, Math.min(100, Number.isFinite(value) ? value : 0));
  return (
    <div className="cap-bar" role="img" aria-label={`${label}: ${pct(value)}`} data-level={level}>
      <i style={{ width: `${w}%` }} />
    </div>
  );
}

const levelOf = (v: number): "ok" | "warn" | "bad" => (v >= 90 ? "bad" : v >= 75 ? "warn" : "ok");

function Capacity({ o }: { o: Overview }) {
  const c = o.capacity;
  const hasDisk = c.mount !== "";
  let forecast = t("home.diskNoForecast");
  if (c.has_forecast) forecast = c.growth_pct_per_day <= 0 || c.days_until_full <= 0 ? t("home.diskStable") : t("home.diskFull", { span: futureSpan(c.days_until_full * 86400) });
  return (
    <section className="home-section" aria-labelledby="capacity-h">
      <h2 id="capacity-h">{t("home.capacity")}</h2>
      <div className="plain-card surface-card">
        <div className="cap-row">
          {hasDisk ? (
            <>
              <p className="plain-sentence">
                {t("home.diskNow", { mount: c.mount, pct: pct(c.used_pct) })} {forecast}
              </p>
              <Bar value={c.used_pct} label={t("home.diskBar")} level={levelOf(c.used_pct)} />
            </>
          ) : (
            <p className="plain-sentence">{t("home.diskNone")}</p>
          )}
        </div>
        <div className="cap-row">
          <p className="plain-sentence">{c.mem_peak_pct > 0 ? t("home.memNow", { pct: pct(c.mem_used_pct), peak: pct(c.mem_peak_pct) }) : t("home.memNowOnly", { pct: pct(c.mem_used_pct) })}</p>
          <Bar value={c.mem_used_pct} label={t("home.memBar")} level={levelOf(c.mem_used_pct)} />
        </div>
      </div>
    </section>
  );
}

function Mini({ title, value, sentence, data, color }: { title: string; value: string; sentence: string; data: ReturnType<typeof xy>; color: string }) {
  return (
    <div className="mini surface-card">
      <span className="mini-title">{title}</span>
      <span className="mini-value num">{value}</span>
      <Spark data={data} color={color} label={title} />
      <span className="mini-sentence">{sentence}</span>
    </div>
  );
}

function Numbers({ live }: { live: Live }) {
  const series = useHostSeries("1h");
  const points = dataOf(series)?.points ?? [];
  const h = live.host;
  const hasNet = h.net != null;
  return (
    <section className="home-section" aria-labelledby="numbers-h">
      <h2 id="numbers-h">{t("home.live")}</h2>
      <div className="mini-grid">
        <Mini title={t("signal.cpu")} value={pct(activePct(h.cpu))} sentence={t("home.lastHour")} data={xy(points, pointActive)} color="var(--accent-blue)" />
        <Mini
          title={t("signal.network")}
          value={hasNet ? rate(netTotal(h)) : t("home.noDisk")}
          sentence={hasNet ? t("home.netSentence", { rx: rate(h.net?.rx_bytes_per_sec ?? 0), tx: rate(h.net?.tx_bytes_per_sec ?? 0) }) : ""}
          data={hasNet ? xyDefined(points, (p) => (p.net_rx_bytes_per_sec === undefined && p.net_tx_bytes_per_sec === undefined ? undefined : pointNet(p))) : []}
          color="var(--accent-green)"
        />
      </div>
    </section>
  );
}

function Fyi({ all }: { all: Insight[] }) {
  const list = all.filter((i) => (i.saves_ram_bytes ?? 0) === 0 && (i.saves_disk_bytes ?? 0) === 0);
  if (list.length === 0) return null;
  return (
    <section className="home-section quiet" aria-labelledby="fyi-h">
      <h2 id="fyi-h">{t("home.fyi")}</h2>
      <ul className="plain-list quiet-list">
        {list.map((i) => (
          <li key={i.id}>
            <b>{tx(i.title)}</b>
            <span>{tx(i.why)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

export function Home() {
  const overview = useOverview();
  const live = useLive();
  const o = dataOf(overview);
  const insights = o?.insights ?? [];
  return (
    <div className="home">
      <Onboarding />
      <Async state={overview} isEmpty={(x) => isZeroTime(x.at)} emptyTitle={t("home.noOverview")} emptyHint={t("home.noOverviewHint")} skeletonHeight={260}>
        {(x) => (
          <>
            <StatusCard o={x} />
            <Attention list={attentionInsights(insights)} />
            <Cleanup o={x} />
            <Capacity o={x} />
          </>
        )}
      </Async>
      <Async state={live} isEmpty={(l) => isZeroTime(l.at)} emptyTitle={t("state.waitingSample")} emptyHint={t("state.waitingSampleHint")} skeletonHeight={180}>
        {(l) => <Numbers live={l} />}
      </Async>
      <section className="home-section" aria-labelledby="recent-h">
        <div className="section-head">
          <h2 id="recent-h">{t("home.recent")}</h2>
          <Link to="/events" className="card-link">
            {t("home.recentAll")}
          </Link>
        </div>
        <div className="plain-card surface-card">
          <EventsTimeline exclude={["agent_started"]} />
        </div>
      </section>
      <Fyi all={infoInsights(insights)} />
    </div>
  );
}
