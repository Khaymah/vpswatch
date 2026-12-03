import { Icon } from "../Icon";
import { Ltr } from "../Ltr";
import { PostureCard } from "./PostureCard";
import { certNeedsAttention, certProblem, certsCard, siteView, sitesCard } from "../../lib/posture";
import { count, futureSpan, isZeroTime, relative } from "../../lib/format";
import { iso, t, type Key } from "../../i18n";
import type { Posture, SiteCheck } from "../../lib/types";

function sitesSentence(p: Posture): string {
  const sites = p.sites ?? [];
  if (!p.sites_on) return t("sec.sites.off");
  if (isZeroTime(p.sites_at)) return t("sec.sites.pending");
  if (sites.length === 0) return t("sec.sites.none");
  const bad = sites.filter((s) => !s.ok).length;
  return bad === 0 ? t("sec.sites.ok", { n: sites.length }) : t("sec.sites.bad", { bad, n: sites.length });
}

function SiteRow({ s }: { s: SiteCheck }) {
  const v = siteView(s);
  return (
    <tr>
      <td data-label={t("sec.col.site")}>
        <Ltr className="mono">{s.domain}</Ltr>
      </td>
      <td data-label={t("sec.col.state")}>
        <span className="cell-stack">
          <span className="badge" data-tone={v.ok ? "ok" : "bad"}>{t(v.ok ? "sec.site.up" : "sec.site.down")}</span>
          <span>{t(v.key, v.params)}</span>
        </span>
      </td>
      <td className="num" data-label={t("sec.col.time")}>{s.millis > 0 ? iso(`${count(s.millis)} ms`) : "–"}</td>
      <td data-label={t("sec.col.since")}>{!s.ok && !isZeroTime(s.since) ? relative(s.since) : "–"}</td>
    </tr>
  );
}

export function SitesCard({ p }: { p: Posture }) {
  const sites = [...(p.sites ?? [])].sort((a, b) => Number(a.ok) - Number(b.ok) || a.domain.localeCompare(b.domain));
  return (
    <PostureCard id="sec-sites" title={t("sec.q.sites")} state={sitesCard(p)} sentence={sitesSentence(p)}>
      {!p.sites_on && <span className="badge" data-tone="idle">{t("sec.sites.offBadge")}</span>}
      {p.sites_on && <p className="row-meta">{t("sec.sites.note")}</p>}
      {sites.length > 0 && (
        <table className="stack-table">
          <thead>
            <tr>
              <th>{t("sec.col.site")}</th>
              <th>{t("sec.col.state")}</th>
              <th>{t("sec.col.time")}</th>
              <th>{t("sec.col.since")}</th>
            </tr>
          </thead>
          <tbody>
            {sites.map((s) => (
              <SiteRow key={s.domain} s={s} />
            ))}
          </tbody>
        </table>
      )}
    </PostureCard>
  );
}

function certNote(s: SiteCheck): { key: Key; tone: "ok" | "warn" | "bad" } {
  const problem = certProblem(s);
  if (problem === "expired") return { key: "sec.cert.expired", tone: "bad" };
  if (problem === "name_mismatch") return { key: "sec.cert.name_mismatch", tone: "bad" };
  if (problem) return { key: "sec.cert.untrusted", tone: "bad" };
  return certNeedsAttention(s) ? { key: "sec.cert.soon", tone: "warn" } : { key: "sec.cert.fine", tone: "ok" };
}

function certsSentence(p: Posture, withTls: SiteCheck[]): string {
  if (!p.sites_on) return t("sec.sites.off");
  if (isZeroTime(p.sites_at)) return t("sec.sites.pending");
  if (withTls.length === 0) return t("sec.certs.none");
  const bad = withTls.filter(certNeedsAttention).length;
  if (bad > 0) return t("sec.certs.bad", { n: bad });
  const nearest = Math.min(...withTls.map((s) => s.tls?.days_left ?? Infinity));
  return t("sec.certs.ok", { span: futureSpan(nearest * 86400) });
}

export function CertsCard({ p }: { p: Posture }) {
  const withTls = (p.sites ?? []).filter((s) => s.tls).sort((a, b) => (a.tls?.days_left ?? 0) - (b.tls?.days_left ?? 0));
  return (
    <PostureCard id="sec-certs" title={t("sec.q.certs")} state={certsCard(p)} sentence={certsSentence(p, withTls)}>
      {withTls.length > 0 && (
        <>
          <table className="stack-table">
            <thead>
              <tr>
                <th>{t("sec.col.site")}</th>
                <th>{t("sec.certs.col.left")}</th>
                <th>{t("sec.certs.col.note")}</th>
              </tr>
            </thead>
            <tbody>
              {withTls.map((s) => {
                const n = certNote(s);
                const days = s.tls?.days_left ?? 0;
                return (
                  <tr key={s.domain}>
                    <td data-label={t("sec.col.site")}>
                      <Ltr className="mono">{s.domain}</Ltr>
                    </td>
                    <td data-label={t("sec.certs.col.left")}>{days > 0 ? futureSpan(days * 86400) : t("sec.cert.expired")}</td>
                    <td data-label={t("sec.certs.col.note")}>
                      <span className="badge flag" data-tone={n.tone}>
                        {n.tone === "bad" && <Icon name="alert" size={12} />}
                        {t(n.key)}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          <p className="note">{t(p.cert_renewal_found ? "sec.certs.renewYes" : "sec.certs.renewNo")}</p>
        </>
      )}
    </PostureCard>
  );
}
