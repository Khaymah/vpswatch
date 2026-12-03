import { REAUTH_COMMAND, type WriteFailure } from "../../lib/write";
import { t } from "../../i18n";
import { CopyLine } from "../CopyLine";

export function WriteNotice({ fail }: { fail: WriteFailure | null }) {
  if (!fail) return null;
  if (fail.kind === "reauth") {
    return (
      <div className="notice" data-tone="warn" role="alert">
        <p>
          <b>{t("write.reauthTitle")}</b>
        </p>
        <p>{t("write.reauthBody")}</p>
        <CopyLine text={REAUTH_COMMAND} />
        <p>{t("write.reauthAfter")}</p>
      </div>
    );
  }
  const text = fail.kind === "invalid" ? fail.message || t("write.invalid") : fail.kind === "limited" ? t("write.limited") : t("write.down");
  return (
    <div className="notice" data-tone="bad" role="alert">
      <p dir="auto">{text}</p>
    </div>
  );
}
