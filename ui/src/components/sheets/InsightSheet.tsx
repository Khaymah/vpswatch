import { InsightCard } from "../InsightCard";
import { useOverview } from "../../lib/hooks";
import { dataOf } from "../../lib/feed";
import { t, tx } from "../../i18n";

function useInsight(id: string) {
  const overview = useOverview();
  return { state: overview.status, insight: (dataOf(overview)?.insights ?? []).find((i) => i.id === id) };
}

export function InsightTitle({ id }: { id: string }) {
  const { insight } = useInsight(id);
  return <>{insight ? tx(insight.title) : id}</>;
}

export function InsightSheet({ id }: { id: string }) {
  const { state, insight } = useInsight(id);
  if (!insight) {
    return (
      <div className="state" role="status">
        <strong>{state === "loading" ? t("sheet.loading") : state === "error" ? t("sheet.loadFailed") : t("sheet.insightGone")}</strong>
        {state === "ok" && <span>{t("sheet.insightGoneHint")}</span>}
      </div>
    );
  }
  return <InsightCard insight={insight} />;
}
