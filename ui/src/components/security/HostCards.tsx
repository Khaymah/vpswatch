import { Ltr } from "../Ltr";
import { Fact } from "../Section";
import { PostureCard } from "./PostureCard";
import { accessCard, exposureCard, exposureSplit, updatesCard } from "../../lib/posture";
import { count, dateOnly, isZeroTime } from "../../lib/format";
import { t, type Key } from "../../i18n";
import type { ExposedPort, Posture } from "../../lib/types";

function kindName(k: string): string {
  const key = `sec.kind.${k}` as Key;
  const label = t(key);
  return label === key ? k : label;
}

function PortGroup({ title, list }: { title: string; list: ExposedPort[] }) {
  if (list.length === 0) return null;
  return (
    <div className="sec-group">
      <h3 className="section-title">{title}</h3>
      <ul className="sec-list">
        {list.map((e) => (
          <li key={`${e.address}:${e.port}`}>
            <span>
              <Ltr className="num">{e.port}</Ltr> · <Ltr>{e.name}</Ltr> · {kindName(e.kind)}
            </span>
            <Ltr className="mono row-meta">{e.address}</Ltr>
          </li>
        ))}
      </ul>
    </div>
  );
}

function firewallText(p: Posture): string {
  if (!p.firewall.known) return t("sec.fw.unknown");
  return p.firewall.active ? t("sec.fw.active", { name: p.firewall.name ?? "" }) : t("sec.fw.none");
}

export function ExposedCard({ p }: { p: Posture }) {
  const state = exposureCard(p);
  const split = exposureSplit(p.exposed ?? []);
  const sentence = (p.exposed ?? []).length === 0 ? t("sec.exp.none") : split.risky.length > 0 ? t("sec.exp.bad") : t("sec.exp.ok");
  return (
    <PostureCard id="sec-exposed" title={t("sec.q.exposed")} state={state} sentence={sentence}>
      <PortGroup title={t("sec.exp.risky")} list={split.risky} />
      <PortGroup title={t("sec.exp.expected")} list={split.expected} />
      <PortGroup title={t("sec.exp.other")} list={split.other} />
      <dl className="facts">
        <Fact label={t("sec.fw.label")}>{firewallText(p)}</Fact>
      </dl>
    </PostureCard>
  );
}

function rootText(mode: string): string {
  const key = `sec.acc.root.${mode}` as Key;
  const label = t(key);
  return label === key ? t("sec.acc.root.other") : label;
}

export function AccessCard({ p }: { p: Posture }) {
  const s = p.ssh;
  const sources = s.top_sources ?? [];
  const fresh = s.new_logins ?? [];
  const sentence = !s.config_known && !s.log_known ? t("sec.acc.unknown") : s.config_known && s.root_login === "yes" ? t("sec.acc.root") : s.config_known && s.password_login ? t("sec.acc.pw") : fresh.length > 0 ? t("sec.acc.newLogins") : t("sec.acc.ok");
  return (
    <PostureCard id="sec-access" title={t("sec.q.access")} state={accessCard(p)} sentence={sentence}>
      <dl className="facts">
        {s.config_known && <Fact label={t("sec.acc.password")}>{t(s.password_login ? "sec.acc.on" : "sec.acc.off")}</Fact>}
        {s.config_known && <Fact label={t("sec.acc.rootLabel")}>{rootText(s.root_login)}</Fact>}
        <Fact label={t("sec.acc.failed")}>{s.log_known ? <span className="num">{count(s.failed_24h)}</span> : t("sec.acc.logUnknown")}</Fact>
        {s.log_known && <Fact label={t("sec.acc.accepted")}><span className="num">{count(s.accepted_24h)}</span></Fact>}
        {s.log_known && (
          <Fact label={t("sec.acc.sources")}>
            {sources.length === 0 ? t("sec.acc.none") : sources.map((x) => (
              <span key={x.address} className="block">
                <Ltr className="mono">{x.address}</Ltr> · {t("sec.acc.times", { n: count(x.count) })}
              </span>
            ))}
          </Fact>
        )}
        {s.log_known && (
          <Fact label={t("sec.acc.newLabel")}>
            {fresh.length === 0 ? t("sec.acc.none") : fresh.map((x) => (
              <span key={x.address} className="block">
                <Ltr className="mono">{x.address}</Ltr> · {t("sec.acc.times", { n: count(x.count) })}
              </span>
            ))}
          </Fact>
        )}
      </dl>
    </PostureCard>
  );
}

export function UpdatesCard({ p }: { p: Posture }) {
  const u = p.updates;
  const nothingKnown = !u.known && !u.eol_known && !u.reboot_required && !u.kernel_newer;
  const sentence = nothingKnown ? t("sec.upd.unknown") : u.known && u.security > 0 ? t("sec.upd.sec", { n: u.security }) : u.reboot_required || u.kernel_newer ? t("sec.upd.reboot") : u.eol_known && new Date(u.eol).getTime() - Date.now() < 90 * 86400000 ? t("sec.upd.eol") : u.known ? t("sec.upd.ok") : t("sec.upd.unknown");
  const eolPast = u.eol_known && new Date(u.eol).getTime() <= Date.now();
  return (
    <PostureCard id="sec-updates" title={t("sec.q.updates")} state={updatesCard(p)} sentence={sentence}>
      <dl className="facts">
        {u.known && <Fact label={t("sec.upd.pending")}><span className="num">{count(u.pending)}</span></Fact>}
        {u.known && <Fact label={t("sec.upd.security")}><span className="num">{count(u.security)}</span></Fact>}
        <Fact label={t("sec.upd.rebootLabel")}>{t(u.reboot_required ? "sec.upd.yes" : "sec.upd.no")}</Fact>
        {u.kernel_newer && <Fact label={t("sec.upd.kernel")}>{t("sec.upd.yes")}</Fact>}
        {u.os && <Fact label={t("sec.upd.os")}><Ltr>{u.os}</Ltr></Fact>}
        {u.eol_known && !isZeroTime(u.eol) && (
          <Fact label={t("sec.upd.eolLabel")}>
            {dateOnly(u.eol)}
            {eolPast ? ` · ${t("sec.upd.eolPast")}` : ""}
          </Fact>
        )}
      </dl>
    </PostureCard>
  );
}
