import { useState, type CSSProperties } from "react";
import { Async } from "../components/Async";
import { Card, Kpi } from "../components/Card";
import { CpuHistoryCard } from "../components/CpuHistoryCard";
import { KindTag, Skeleton, Track } from "../components/Parts";
import { EventsTimeline } from "../components/EventsTimeline";
import { InsightCard } from "../components/InsightCard";
import { Onboarding } from "../components/Onboarding";
import { Spark } from "../components/Spark";
import { Link } from "../lib/router";
import { dataOf } from "../lib/feed";
import { useLive, useOverview } from "../lib/hooks";
import { attentionInsights, cleanupInsights, infoInsights } from "../lib/insights";
import { activePct, busyPct, bytes, futureSpan, isZeroTime, num, pct, rate } from "../lib/format";
import { diskPct, fullestDisk, pointActive, pointMemPct, xy, xyDefined } from "../lib/metrics";
import { useHostSeries } from "../lib/ranges";
import { t, tx } from "../i18n";
import { appLink, groupLink } from "../lib/nav";
import { Ltr } from "../components/Ltr";
import type { Group, Insight, Live, Overview } from "../lib/types";

const ATTENTION_FIRST = 3;
const PCT: [number, number] = [0, 100];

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
  const [all, setAll] = useState(false);
  const shown = all ? list : list.slice(0, ATTENTION_FIRST);
  return (
    <section className="home-section" aria-labelledby="attention-h">
      <div className="section-head">
        <h2 id="attention-h">{t("home.attention")}</h2>
        {list.length > ATTENTION_FIRST && (
          <button type="button" className="card-link link-plain" aria-expanded={all} aria-controls="attention-list" onClick={() => setAll((v) => !v)}>
            {all ? t("home.attentionLess") : t("home.attentionMore", { n: list.length })}
          </button>
        )}
      </div>
      {list.length === 0 ? (
        <div className="state ok-state">
          <strong>{t("home.attentionEmpty")}</strong>
          <span>{t("home.attentionEmptyHint")}</span>
        </div>
      ) : (
        <div className="stack-v" id="attention-list">
          {shown.map((i) => (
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
    <Card title={t("home.cleanup")} icon="files" accent="violet">
      {list.length === 0 && cleanup.count === 0 ? (
        <div className="state">
          <strong>{t("home.cleanupEmpty")}</strong>
        </div>
      ) : (
        <div className="scroll-box" style={{ "--box": "300px" } as CSSProperties}>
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
    </Card>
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

function Capacity({ o, live }: { o: Overview; live: Live | undefined }) {
  const c = o.capacity;
  const hasDisk = c.mount !== "";
  const net = live?.host.net;
  let forecast = t("home.diskNoForecast");
  if (c.has_forecast) forecast = c.growth_pct_per_day <= 0 || c.days_until_full <= 0 ? t("home.diskStable") : t("home.diskFull", { span: futureSpan(c.days_until_full * 86400) });
  return (
    <Card title={t("home.capacity")} icon="disk" accent="amber">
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
      {net && (
        <div className="cap-row">
          <p className="plain-sentence">
            {t("signal.network")}: {t("home.netSentence", { rx: rate(net.rx_bytes_per_sec), tx: rate(net.tx_bytes_per_sec) })}
          </p>
        </div>
      )}
    </Card>
  );
}

function Kpis({ live }: { live: Live }) {
  const series = useHostSeries("1h");
  const points = dataOf(series)?.points ?? [];
  const h = live.host;
  const total = h.mem.total_bytes;
  const disk = fullestDisk(h);
  return (
    <div className="grid grid-kpi">
      <Kpi title={t("home.kpiCpu")} icon="cpu" accent="blue">
        <div className="kpi-value num">{pct(activePct(h.cpu))}</div>
        <div className="kpi-foot">{t("home.cpuSub", { busy: pct(busyPct(h.cpu)), io: pct(h.cpu.iowait_pct), steal: pct(h.cpu.steal_pct) })}</div>
        <Spark data={xy(points, pointActive)} color="var(--accent-blue)" label={t("home.kpiCpu")} domain={PCT} />
      </Kpi>
      <Kpi title={t("home.kpiMem")} icon="memory" accent="green">
        <div className="kpi-value num">
          {bytes(total - h.mem.available_bytes)}
          <small>{t("home.of", { total: bytes(total) })}</small>
        </div>
        <div className="kpi-foot">{t("home.memSub", { size: bytes(h.mem.available_bytes) })}</div>
        <Spark data={xy(points, (p) => pointMemPct(p, total))} color="var(--accent-success)" label={t("home.kpiMem")} domain={PCT} />
      </Kpi>
      <Kpi title={t("home.kpiDisk")} icon="disk" accent="violet">
        {disk ? (
          <>
            <div className="kpi-value num">
              {pct(diskPct(disk))}
              <small>{t("home.of", { total: bytes(disk.total_bytes) })}</small>
            </div>
            <div className="kpi-foot">
              <Ltr>{t("home.diskSub", { mount: disk.mount })}</Ltr>
            </div>
          </>
        ) : (
          <div className="kpi-value num">{t("home.noDisk")}</div>
        )}
        <Spark data={xyDefined(points, (p) => p.disk_used_pct)} color="var(--accent-violet-soft)" label={t("home.kpiDisk")} domain={PCT} />
      </Kpi>
      <Kpi title={t("home.kpiLoad")} icon="load" accent="amber">
        <div className="kpi-value num">
          {num(h.load.load1)}
          <small>{t("home.cores", { n: h.cpu_count })}</small>
        </div>
        <div className="kpi-foot">{t("home.loadSub", { cpu: pct(h.pressure.cpu.some_avg10_pct), io: pct(h.pressure.io.some_avg10_pct) })}</div>
        <Spark data={xy(points, (p) => p.load1)} color="var(--accent-amber)" label={t("home.kpiLoad")} />
      </Kpi>
    </div>
  );
}

const TOP_COLORS = ["var(--accent-violet)", "var(--accent-blue-strong)", "var(--accent-success)", "var(--accent-coral)", "var(--accent-amber)"];

function TopMemory({ groups }: { groups: Group[] }) {
  const top = [...groups].sort((a, b) => b.mem.anon_bytes - a.mem.anon_bytes).slice(0, 5);
  const max = Math.max(1, top[0]?.mem.anon_bytes ?? 1);
  return (
    <Card title={t("home.topMem")} icon="memory" accent="green" linkTo="/memory" linkLabel={t("home.topMemAll")}>
      {top.length === 0 ? (
        <div className="state">
          <strong>{t("home.topMemEmpty")}</strong>
        </div>
      ) : (
        <ol className="top-mem">
          {top.map((g, i) => (
            <li key={g.key}>
              <span className="top-rank num">{i + 1}</span>
              <Link to={groupLink(g.key)} className="top-name">
                <Ltr>{g.key}</Ltr>
              </Link>
              <KindTag kind={g.kind} />
              <span className="top-val num">{bytes(g.mem.anon_bytes)}</span>
              <span className="top-bar">
                <Track value={(g.mem.anon_bytes / max) * 100} color={TOP_COLORS[i] ?? "var(--accent-blue)"} />
              </span>
            </li>
          ))}
        </ol>
      )}
      <p className="card-sub">{t("home.topMemNote")}</p>
    </Card>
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
  const l = dataOf(live);
  const insights = o?.insights ?? [];
  return (
    <div className="home">
      <Onboarding />
      <Async state={overview} isEmpty={(x) => isZeroTime(x.at)} emptyTitle={t("home.noOverview")} emptyHint={t("home.noOverviewHint")} skeletonHeight={90}>
        {(x) => <StatusCard o={x} />}
      </Async>
      <Async state={live} isEmpty={(x) => isZeroTime(x.at)} emptyTitle={t("state.waitingSample")} emptyHint={t("state.waitingSampleHint")} skeletonHeight={150}>
        {(x) => <Kpis live={x} />}
      </Async>
      <div className="grid grid-2-1">
        <CpuHistoryCard link />
        {l && !isZeroTime(l.at) ? <TopMemory groups={l.groups ?? []} /> : <Skeleton height={300} />}
      </div>
      {o && !isZeroTime(o.at) && <Attention list={attentionInsights(insights)} />}
      <div className="grid grid-3">
        {o && !isZeroTime(o.at) && <Cleanup o={o} />}
        {o && !isZeroTime(o.at) && <Capacity o={o} live={l} />}
        <Card title={t("home.recent")} icon="events" accent="coral" linkTo="/events" linkLabel={t("home.recentAll")}>
          <div className="scroll-box" style={{ "--box": "300px" } as CSSProperties}>
            <EventsTimeline exclude={["agent_started"]} />
          </div>
        </Card>
      </div>
      <Fyi all={infoInsights(insights)} />
    </div>
  );
}
