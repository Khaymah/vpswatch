import { serverError } from "../../lib/serverError";
import { REAUTH_COMMAND, type WriteFailure } from "../../lib/write";
import { getLang, isolateLatin, t, type Key } from "../../i18n";
import { CopyLine } from "../CopyLine";

const PLAIN: Partial<Record<WriteFailure["kind"], Key>> = {
  limited: "write.limited",
  conflict: "write.conflict",
  unsure: "write.unsure",
  down: "write.down",
};

export function WriteNotice({ fail }: { fail: WriteFailure | null }) {
  if (!fail || fail.kind === "expired") return null;
  if (fail.kind === "reauth") {
    return (
      <div className="notice" data-tone="warn" role="alert">
        <p>
          <b>{t("write.reauthTitle")}</b>
        </p>
        <p>{t("write.reauthBody")}</p>
        <ol className="sent-list">
          <li>
            {t("write.reauthStep1")}
            <CopyLine text={REAUTH_COMMAND} />
          </li>
          <li>{t("write.reauthStep2")}</li>
          <li>{t("write.reauthStep3")}</li>
        </ol>
      </div>
    );
  }
  if (fail.kind === "invalid") {
    const known = serverError(fail.message);
    if (known) {
      return (
        <div className="notice" data-tone="bad" role="alert">
          <p>
            <b>{t("write.invalid")}</b>
          </p>
          <p>{t(known.key, known.params)}</p>
        </div>
      );
    }
    const detail = fail.message && getLang() === "ar" ? isolateLatin(fail.message) : fail.message;
    return (
      <div className="notice" data-tone="bad" role="alert">
        <p>
          <b>{t("write.invalid")}</b>
        </p>
        {detail && <p dir="auto">{detail}</p>}
      </div>
    );
  }
  return (
    <div className="notice" data-tone={fail.kind === "down" ? "bad" : "warn"} role="alert">
      <p>{t(PLAIN[fail.kind] ?? "write.down")}</p>
    </div>
  );
}
