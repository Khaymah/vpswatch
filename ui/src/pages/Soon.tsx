import { Link } from "../lib/router";
import { t } from "../i18n";

export function Soon({ label }: { label: string | null }) {
  return (
    <div className="soon-page">
      <div className="state">
        <strong>{label ? t("soon.title", { label }) : t("nav.notFound")}</strong>
        <span>{label ? t("soon.hint") : t("soon.notFound")}</span>
        <Link to="/" className="btn btn-ghost edge-light">
          {t("common.backHome")}
        </Link>
      </div>
    </div>
  );
}
