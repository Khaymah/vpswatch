import { Icon } from "../Icon";
import { Ltr } from "../Ltr";
import { ActionRun } from "./ActionRun";
import { VERB_KEY, commandLine, findAction, parseActionProposal } from "../../lib/actions";
import { dataOf } from "../../lib/feed";
import { useActions } from "../../lib/hooks";
import { t } from "../../i18n";

export function ActionProposal({ json, live }: { json: string; live?: boolean }) {
  const view = dataOf(useActions());
  const id = parseActionProposal(json);
  if (!id) return live ? null : <p className="chat-note">{t("actions.badProposal")}</p>;
  const item = findAction(view, id);
  return (
    <div className="watch-card action-card edge-light">
      <span className="watch-card-label">
        <Icon name="alert" size={14} />
        {t("actions.proposal")}
      </span>
      {item ? (
        <>
          <p>
            {t(VERB_KEY[item.verb])}
            {item.target && (
              <>
                {" "}
                <Ltr className="mono">{item.target}</Ltr>
              </>
            )}
          </p>
          <p className="action-cmd">
            <Ltr className="mono">{commandLine(item.steps)}</Ltr>
          </p>
          {!live && view && <ActionRun item={item} view={view} source="chat" />}
        </>
      ) : (
        <p className="muted">{view ? t("actions.notListed") : t("state.loading")}</p>
      )}
    </div>
  );
}
