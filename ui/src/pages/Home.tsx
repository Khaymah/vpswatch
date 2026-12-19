import { useState } from "react";
import { Async } from "../components/Async";
import { Kpi, Panel } from "../components/Card";
import { CompactList } from "../components/CompactList";
import { CpuHistoryCard } from "../components/CpuHistoryCard";
import { KindTag, Skeleton } from "../components/Parts";
import { EventsTimeline } from "../components/EventsTimeline";
import { Onboarding } from "../components/Onboarding";
import { Spark } from "../components/Spark";
import { useSheets } from "../lib/sheets";
import { dataOf } from "../lib/feed";
import { useLive, useOverview, useServiceKeys } from "../lib/hooks";
import { attentionInsights, cleanupInsights, infoInsights } from "../lib/insights";
import { activePct, busyPct, bytes, futureSpan, isZeroTime, num, pct, relative } from "../lib/format";
import { diskPct, fullestDisk, pointActive, pointMemPct, xy, xyDefined } from "../lib/metrics";
import { useHostSeries } from "../lib/ranges";
import { t, tx } from "../i18n";
import { Ltr } from "../components/Ltr";
import type { Group, Insight, Live, Overview } from "../lib/types";

const PCT: [number, number] = [0, 100];

function StatusLine({ o }: { o: Overview }) {
  const c = o.app_counts;
  const counts = (["running", "stopped", "broken", "unused"] as const).filter((k) => c[k] > 0).map((k) => t(`home.count.${k}`, { n: c[k] }));
  return (
    <section className="status-line" data-level={o.level} aria-labelledby="status-h">
      <h2 id="status-h" className="sr-only">{t("home.statusLabel")}</h2>
      <i className="dot" aria-hidden="true" />
      <p className="status-sentence">{tx(o.summary)}</p>
      {counts.length > 0 && <p className="status-counts">{counts.join(" · ")}</p>}
    </section>
  );
}

type InsightTab = "attention" | "cleanup" | "fyi";
const INSIGHT_TABS: InsightTab[] = ["attention", "cleanup", "fyi"];

function savesOf(i: Insight): string {
  const parts = [(i.saves_ram_bytes ?? 0) > 0 ? t("home.cleanupRam", { ram: bytes(i.saves_ram_bytes ?? 0) }) : "", (i.saves_disk_bytes ?? 0) > 0 ? t("home.cleanupDisk", { disk: bytes(i.saves_disk_bytes ?? 0) }) : ""];
  return parts.filter(Boolean).join(" · ");
}

function InsightsPanel({ o }: { o: Overview }) {
  const [tab, setTab] = useState<InsightTab>("attention");
  const sheets = useSheets();
  const all = o.insights ?? [];
  const info = infoInsights(all);
  const lists: Record<InsightTab, Insight[]> = {
    attention: attentionInsights(all),
    cleanup: cleanupInsights(info),
    fyi: info.filter((i) => (i.saves_ram_bytes ?? 0) === 0 && (i.saves_disk_bytes ?? 0) === 0),
  };
  const list = lists[tab];
  const sub = tab === "cleanup" && (o.cleanup.ram_bytes > 0 || o.cleanup.disk_bytes > 0) ? t("home.cleanupSummary", { ram: bytes(o.cleanup.ram_bytes), disk: bytes(o.cleanup.disk_bytes) }) : undefined;
  return (
    <Panel
      title={t("home.attention")}
      icon="alert"
      sub={sub}
      actions={
        <div className="seg" role="group" aria-label={t("home.insightsView")}>
          {INSIGHT_TABS.map((k) => (
            <button key={k} type="button" className="seg-btn" aria-pressed={k === tab} onClick={() => setTab(k)}>
              {t(`home.tab.${k}`)} <span className="num">{lists[k].length}</span>
            </button>
          ))}
        </div>
      }
    >
      <CompactList
        key={tab}
        items={list}
        keyOf={(i) => i.id}
        row={(g) => {
          const i = g.items[0]!;
          return { title: <span dir="auto">{tx(i.title)}</span>, tag: tab === "attention" ? t(`insight.severity.${i.severity}`) : undefined, value: savesOf(i) || (isZeroTime(i.since) ? "" : relative(i.since)) };
        }}
        label={t(`home.tab.${tab}`)}
        empty={tab === "attention" ? t(o.warming ? "home.attentionWarming" : "home.attentionEmpty") : tab === "cleanup" ? t("home.cleanupEmpty") : t("home.fyiEmpty")}
        onOpen={(g) => sheets.open("insight", g.items[0]!.id)}
      />
    </Panel>
  );
}

type TopTab = "mem" | "cpu" | "events";
const TOP_TABS: TopTab[] = ["mem", "cpu", "events"];

function TopPanel({ groups }: { groups: Group[] }) {
  const [tab, setTab] = useState<TopTab>("mem");
  const sheets = useSheets();
  const known = useServiceKeys();
  const sorted = tab === "cpu" ? [...groups].sort((a, b) => b.cpu_pct - a.cpu_pct) : [...groups].sort((a, b) => b.mem.anon_bytes - a.mem.anon_bytes);
  return (
    <Panel
      title={tab === "events" ? t("nav.events") : t("home.top")}
      icon={tab === "events" ? "events" : "memory"}
      sub={tab === "mem" ? t("home.topMemNote") : undefined}
      actions={
        <div className="seg" role="group" aria-label={t("home.topView")}>
          {TOP_TABS.map((k) => (
            <button key={k} type="button" className="seg-btn" aria-pressed={k === tab} onClick={() => setTab(k)}>
              {t(`home.topTab.${k}`)}
            </button>
          ))}
        </div>
      }
    >
      {tab === "events" ? (
        <EventsTimeline exclude={["agent_started"]} />
      ) : (
        <CompactList
          key={tab}
          items={sorted.slice(0, 50)}
          keyOf={(g) => g.key}
          row={(x) => {
            const g = x.items[0]!;
            return { title: <Ltr>{g.key}</Ltr>, tag: <KindTag kind={g.kind} />, value: tab === "cpu" ? pct(g.cpu_pct) : bytes(g.mem.anon_bytes) };
          }}
          label={t(`home.topTab.${tab}`)}
          empty={t("home.topMemEmpty")}
          canOpen={(x) => known.has(x.items[0]!.key)}
          onOpen={(x) => sheets.open("service", x.items[0]!.key)}
        />
      )}
    </Panel>
  );
}

function diskForecast(o: Overview | undefined): string {
  const c = o?.capacity;
  if (!c || c.mount === "" || !c.has_forecast) return "";
  return c.growth_pct_per_day <= 0 || c.days_until_full <= 0 ? t("home.diskStable") : t("home.diskFull", { span: futureSpan(c.days_until_full * 86400) });
}

function Kpis({ live, o }: { live: Live; o: Overview | undefined }) {
  const series = useHostSeries("1h");
  const points = dataOf(series)?.points ?? [];
  const h = live.host;
  const total = h.mem.total_bytes;
  const disk = fullestDisk(h);
  return (
    <div className="grid grid-kpi is-compact">
      <Kpi title={t("home.kpiCpu")} icon="cpu" accent="blue">
        <div className="kpi-value num">
          {pct(activePct(h.cpu))}
          {h.cpu_count > 1 && <small>{t("home.cpuOfCores")}</small>}
        </div>
        <div className="kpi-foot">{t("home.cpuSub", { busy: pct(busyPct(h.cpu)), io: pct(h.cpu.iowait_pct), steal: pct(h.cpu.steal_pct) })}</div>
        <Spark data={xy(points, pointActive)} color="var(--accent-blue)" label={t("home.kpiCpu")} domain={PCT} />
      </Kpi>
      <Kpi title={t("home.kpiMem")} icon="memory" accent="green">
        <div className="kpi-value num">
          {bytes(total - h.mem.available_bytes)}
          <small>{t("home.of", { total: bytes(total) })}</small>
        </div>
        <div className="kpi-foot">
          {[t("home.memSub", { size: bytes(h.mem.available_bytes) }), o && o.capacity.mem_peak_pct > 0 ? t("home.memPeak", { pct: pct(o.capacity.mem_peak_pct) }) : ""].filter(Boolean).join(" · ")}
        </div>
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
              {diskForecast(o) && <span>{diskForecast(o)}</span>}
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

export function Home() {
  const overview = useOverview();
  const live = useLive();
  const o = dataOf(overview);
  const l = dataOf(live);
  const ready = o !== undefined && !isZeroTime(o.at);
  return (
    <div className="page-fit home">
      <Onboarding />
      <Async state={overview} isEmpty={(x) => isZeroTime(x.at)} emptyTitle={t("home.noOverview")} emptyHint={t("home.noOverviewHint")} skeletonHeight={44}>
        {(x) => <StatusLine o={x} />}
      </Async>
      <Async state={live} isEmpty={(x) => isZeroTime(x.at)} emptyTitle={t("state.waitingSample")} emptyHint={t("state.waitingSampleHint")} skeletonHeight={96}>
        {(x) => <Kpis live={x} o={o} />}
      </Async>
      <div className="grid grid-3 fill-row">
        {ready ? <InsightsPanel o={o} /> : <Skeleton height={300} />}
        <CpuHistoryCard link compact />
        {l && !isZeroTime(l.at) ? <TopPanel groups={l.groups ?? []} /> : <Skeleton height={300} />}
      </div>
    </div>
  );
}
