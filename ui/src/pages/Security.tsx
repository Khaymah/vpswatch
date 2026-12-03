import { Async } from "../components/Async";
import { BackupsCard, HygieneCard } from "../components/security/DataCards";
import { AccessCard, ExposedCard, UpdatesCard } from "../components/security/HostCards";
import { CertsCard, SitesCard } from "../components/security/SitesCards";
import { usePosture } from "../lib/hooks";
import { isZeroTime, relative } from "../lib/format";
import { t } from "../i18n";
import type { Posture } from "../lib/types";

function Body({ p }: { p: Posture }) {
  return (
    <div className="sec-page">
      <p className="page-intro">{t("sec.intro")}</p>
      {!isZeroTime(p.at) && <p className="row-meta">{t("sec.checkedAt", { t: relative(p.at) })}</p>}
      <SitesCard p={p} />
      <CertsCard p={p} />
      <ExposedCard p={p} />
      <AccessCard p={p} />
      <UpdatesCard p={p} />
      <BackupsCard p={p} />
      <HygieneCard p={p} />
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
