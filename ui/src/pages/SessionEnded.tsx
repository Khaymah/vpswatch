import { Ltr } from "../components/Ltr";
import { t } from "../i18n";

export function SessionEnded() {
  return (
    <div className="fullscreen">
      <div className="surface-card panel" role="alert">
        <h1>{t("session.title")}</h1>
        <p>
          {t("session.hint", { cmd: "vpswatch open <host>" })}
          <br />
          <Ltr><code>vpswatch open &lt;host&gt;</code></Ltr>
        </p>
      </div>
    </div>
  );
}
