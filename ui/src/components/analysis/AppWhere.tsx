import { Async } from "../Async";
import { Section } from "../Section";
import { Heatmap } from "./Heatmap";
import { AppTimeline, DiskBlock, LogErrors, MemoryBlock, PHPSlow } from "./Blocks";
import { Processes } from "./Processes";
import { Traffic } from "./Traffic";
import { useAnalysis } from "../../lib/hooks";
import { t, tx } from "../../i18n";
import type { AppAnalysis } from "../../lib/types";

function Body({ a }: { a: AppAnalysis }) {
  return (
    <>
      <h3 className="section-title">{t("an.procs")}</h3>
      <Processes procs={a.processes ?? []} />
      <h3 className="section-title">{t("an.logs")}</h3>
      <LogErrors groups={a.log_errors ?? []} hours={a.error_hours ?? []} />
      {a.php_slow && a.php_slow.count_24h > 0 && (
        <>
          <h3 className="section-title">{t("an.phpSlowTitle")}</h3>
          <PHPSlow slow={a.php_slow} />
        </>
      )}
      <h3 className="section-title">{t("an.memory")}</h3>
      <MemoryBlock m={a.memory} />
      <h3 className="section-title">{t("an.disk")}</h3>
      <DiskBlock d={a.disk} />
      <h3 className="section-title">{t("an.pattern")}</h3>
      <p className="plain-sentence">{tx(a.pattern_text)}</p>
      <Heatmap a={a} />
      <h3 className="section-title">{t("an.traffic")}</h3>
      <Traffic traffic={a.traffic ?? []} bursts={a.error_bursts ?? []} />
      <h3 className="section-title">{t("an.timeline")}</h3>
      <AppTimeline events={a.timeline ?? []} />
    </>
  );
}

export function AppWhere({ appId, id }: { appId: string; id: string }) {
  const state = useAnalysis(appId);
  return (
    <Section id={id} title={t("app.where")}>
      <Async state={state} skeletonHeight={280} errorTitle={(m) => (m === "Not found" ? t("an.empty") : null)}>
        {(a) => <Body a={a} />}
      </Async>
    </Section>
  );
}
