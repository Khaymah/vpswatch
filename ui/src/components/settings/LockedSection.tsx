import { SetCard } from "./SetCard";
import { Ltr } from "../Ltr";
import { t } from "../../i18n";
import type { SettingsView } from "../../lib/types";

const show = (v: string) => (v === "" ? "–" : <Ltr>{v}</Ltr>);

export function LockedSection({ view }: { view: SettingsView }) {
  const l = view.locked;
  const rows: [string, string][] = [
    [t("locked.mode"), l.mode],
    [t("locked.listen"), l.listen],
    [t("locked.publicUrl"), l.public_url],
    [t("locked.stateDir"), l.state_dir],
    [t("locked.storePath"), l.store_path],
    [t("locked.configPath"), l.config_path],
  ];
  return (
    <SetCard title={t("settings.locked")} icon="services" help={t("settings.lockedHelp", { file: l.config_path || "config.yaml" })}>
      <div>
        {rows.map(([k, v]) => (
          <div className="kv" key={k}>
            <span>{k}</span>
            <span className="wrap">{show(v)}</span>
          </div>
        ))}
      </div>
    </SetCard>
  );
}
