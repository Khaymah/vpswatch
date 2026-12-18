import { useEffect, useMemo, useRef, useState } from "react";
import { Async } from "../components/Async";
import { Panel } from "../components/Card";
import { BackupsCard, HygieneCard } from "../components/security/DataCards";
import { AccessCard, ExposedCard, UpdatesCard } from "../components/security/HostCards";
import { PostureView } from "../components/security/PostureCard";
import { CertsCard, SitesCard } from "../components/security/SitesCards";
import { usePosture } from "../lib/hooks";
import { isZeroTime, relative } from "../lib/format";
import { accessCard, backupsCard, certsCard, exposureCard, firstToOpen, hygieneCard, sitesCard, updatesCard } from "../lib/posture";
import { t } from "../i18n";
import type { Posture } from "../lib/types";

function Cards({ p }: { p: Posture }) {
  return (
    <>
      <SitesCard p={p} />
      <CertsCard p={p} />
      <ExposedCard p={p} />
      <AccessCard p={p} />
      <UpdatesCard p={p} />
      <BackupsCard p={p} />
      <HygieneCard p={p} />
    </>
  );
}

function Body({ p }: { p: Posture }) {
  const first = useMemo(
    () =>
      firstToOpen([
        ["sec-sites", sitesCard(p)],
        ["sec-certs", certsCard(p)],
        ["sec-exposed", exposureCard(p)],
        ["sec-access", accessCard(p)],
        ["sec-updates", updatesCard(p)],
        ["sec-backups", backupsCard(p)],
        ["sec-hygiene", hygieneCard(p)],
      ]),
    [p],
  );
  const [chosen, setChosen] = useState<string | null>(null);
  const selected = chosen ?? first;
  const detail = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (chosen && window.matchMedia("(max-width: 1023px)").matches) detail.current?.scrollIntoView({ block: "start", behavior: "smooth" });
  }, [chosen]);
  const sub = isZeroTime(p.at) ? t("sec.intro") : `${t("sec.checkedAt", { t: relative(p.at) })} · ${t("sec.intro")}`;
  return (
    <div className="page-fit sec-split">
      <Panel title={t("nav.security")} icon="eye" sub={sub}>
        <ul className="sec-checks">
          <PostureView.Provider value={{ mode: "row", selected, select: setChosen }}>
            <Cards p={p} />
          </PostureView.Provider>
        </ul>
      </Panel>
      <div className="sec-detail" ref={detail}>
        <PostureView.Provider value={{ mode: "full", selected, select: setChosen }}>
          <Cards p={p} />
        </PostureView.Provider>
      </div>
    </div>
  );
}

export function Security() {
  const posture = usePosture();
  return (
    <Async state={posture} skeletonHeight={360}>
      {(p) => <Body p={p} />}
    </Async>
  );
}
