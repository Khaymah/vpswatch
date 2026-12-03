import { useState } from "react";
import { WriteNotice } from "./WriteNotice";
import { testChannel } from "../../lib/write";
import { deliveryHint } from "../../lib/delivery";
import { useWrite } from "../../lib/useWrite";
import { t } from "../../i18n";

export function TestChannel({ id, disabled }: { id: string; disabled?: boolean }) {
  const w = useWrite();
  const [res, setRes] = useState<{ ok: boolean; error?: string } | null>(null);
  const click = async () => {
    setRes(null);
    const r = await w.run(testChannel(id));
    if (r.kind === "ok") setRes(r.data);
  };
  return (
    <>
      <button type="button" className="btn btn-ghost edge-light btn-sm" disabled={disabled || w.busy} onClick={() => void click()}>
        {w.busy ? t("channel.testing") : t("channel.test")}
      </button>
      <span aria-live="polite">
        {res?.ok && <output className="save-ok">{t("channel.testOk")}</output>}
        {res && !res.ok && (
          <span className="field-error">
            {t("channel.testFail")} {t(deliveryHint(res.error))}
          </span>
        )}
      </span>
      <WriteNotice fail={w.fail} />
    </>
  );
}
