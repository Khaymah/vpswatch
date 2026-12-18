import { afterEach, describe, expect, it } from "vitest";
import { setLang, t } from "../i18n";
import { accessCard, backupMissing, backupStale, backupsCard, certsCard, exposureCard, exposureSplit, firstToOpen, hygieneCard, siteView, sitesCard, updatesCard } from "./posture";
import type { Posture, SiteCheck } from "./types";

afterEach(() => setLang("en"));

const NOW = "2026-12-03T10:00:00Z";
const ZERO = "0001-01-01T00:00:00Z";

const site = (over: Partial<SiteCheck> = {}): SiteCheck => ({ domain: "shop.example.com", url: "https://shop.example.com/", at: NOW, ok: true, status: 200, millis: 120, failing_for: 0, since: ZERO, ...over });

const posture = (over: Partial<Posture> = {}): Posture => ({
  at: NOW,
  sites_at: NOW,
  sites_on: true,
  sites: [site()],
  exposed: [],
  firewall: { known: true, active: true, name: "ufw" },
  ssh: { config_known: true, password_login: false, root_login: "prohibit-password", log_known: true, failed_24h: 0, top_sources: [], new_logins: [], accepted_24h: 1, accepted_password_24h: 0 },
  updates: { known: true, pending: 0, security: 0, reboot_required: false, kernel_newer: false, os: "Ubuntu 22.04", eol: "2032-04-01T00:00:00Z", eol_known: true },
  backups: { dirs: ["/www/backup"], files: 3, targets: [{ kind: "site", name: "shop.example.com", last_at: new Date().toISOString(), last_bytes: 100, prev_bytes: 100, count: 3 }], tools: [] },
  hygiene: [],
  cert_renewal_found: true,
  ...over,
});

describe("siteView", () => {
  it("turns each error code into a state and a sentence", () => {
    expect(siteView(site())).toMatchObject({ ok: true, key: "sec.site.ok" });
    for (const code of ["dns", "not_public", "timeout", "refused", "tls", "connect"]) {
      const v = siteView(site({ ok: false, error: code, status: 0 }));
      expect(v.ok).toBe(false);
      expect(v.key).toBe(`sec.site.err.${code}`);
    }
    const five = siteView(site({ ok: false, error: "http_5xx", status: 502 }));
    expect(five.key).toBe("sec.site.err.http_5xx");
    expect(five.params).toEqual({ status: 502 });
    expect(t(five.key, five.params)).toContain("502");
  });
  it("falls back to a generic sentence for an unknown code", () => {
    expect(siteView(site({ ok: false, error: "weird" })).key).toBe("sec.site.err.other");
    expect(siteView(site({ ok: false })).key).toBe("sec.site.err.other");
  });
  it("has the sentence in both languages", () => {
    const v = siteView(site({ ok: false, error: "dns" }));
    setLang("ar");
    expect(t(v.key)).toContain("DNS");
  });
});

describe("posture card states", () => {
  it("is pending before the first check and unknown when sites are off", () => {
    expect(sitesCard(posture({ sites_at: ZERO }))).toBe("pending");
    expect(sitesCard(posture({ sites_on: false }))).toBe("unknown");
    expect(certsCard(posture({ sites_at: ZERO }))).toBe("pending");
    expect(exposureCard(posture({ at: ZERO }))).toBe("pending");
    expect(backupsCard(posture({ at: ZERO }))).toBe("pending");
  });
  it("needs attention when a site fails and is fine otherwise", () => {
    expect(sitesCard(posture())).toBe("ok");
    expect(sitesCard(posture({ sites: [site(), site({ domain: "b.example.com", ok: false, error: "timeout" })] }))).toBe("attention");
    expect(sitesCard(posture({ sites: [] }))).toBe("unknown");
  });
  it("flags certificates that expire within 14 days or have a problem", () => {
    const tls = (days: number, problem?: string) => site({ tls: { not_after: "2027-01-01T00:00:00Z", days_left: days, problem } });
    expect(certsCard(posture({ sites: [tls(60)] }))).toBe("ok");
    expect(certsCard(posture({ sites: [tls(14)] }))).toBe("attention");
    expect(certsCard(posture({ sites: [tls(60, "untrusted")] }))).toBe("attention");
    expect(certsCard(posture({ sites: [site()] }))).toBe("unknown");
  });
  it("separates expected ports from risky ones", () => {
    const list = [
      { port: 443, address: "0.0.0.0", name: "HTTPS", kind: "web" },
      { port: 3306, address: "0.0.0.0", name: "MySQL", kind: "database" },
      { port: 1234, address: "0.0.0.0", name: "x", kind: "" },
    ];
    const split = exposureSplit(list);
    expect(split.expected.map((e) => e.port)).toEqual([443]);
    expect(split.risky.map((e) => e.port)).toEqual([3306]);
    expect(split.other.map((e) => e.port)).toEqual([1234]);
    expect(exposureCard(posture({ exposed: list }))).toBe("attention");
    expect(exposureCard(posture({ exposed: [list[0]!] }))).toBe("ok");
  });
  it("reads login, update, backup and hygiene state", () => {
    expect(accessCard(posture())).toBe("ok");
    expect(accessCard(posture({ ssh: { ...posture().ssh, password_login: true } }))).toBe("attention");
    expect(accessCard(posture({ ssh: { ...posture().ssh, config_known: false, log_known: false } }))).toBe("unknown");
    expect(updatesCard(posture())).toBe("ok");
    expect(updatesCard(posture({ updates: { ...posture().updates, security: 3 } }))).toBe("attention");
    expect(updatesCard(posture({ updates: { ...posture().updates, known: false, eol_known: false } }))).toBe("unknown");
    expect(hygieneCard(posture({ hygiene: [{ kind: "env_world_readable", path: "/www/wwwroot/a/.env" }] }))).toBe("attention");
    expect(hygieneCard(posture())).toBe("ok");
  });
  it("treats a missing or week-old backup as a problem", () => {
    const target = (over: object) => ({ kind: "site", name: "a", last_at: NOW, last_bytes: 1, prev_bytes: 1, count: 1, ...over });
    const now = new Date(NOW).getTime();
    expect(backupMissing(target({ count: 0, last_at: ZERO }))).toBe(true);
    expect(backupStale(target({ last_at: "2026-11-20T00:00:00Z" }), now)).toBe(true);
    expect(backupStale(target({}), now)).toBe(false);
    const p = posture({ backups: { dirs: [], files: 0, tools: [], targets: [target({ count: 0, last_at: ZERO })] } });
    expect(backupsCard(p, now)).toBe("attention");
    expect(backupsCard(posture({ backups: { dirs: [], files: 0, tools: [], targets: [] } }))).toBe("unknown");
  });
});

describe("firstToOpen", () => {
  it("opens the first check that needs attention, else the first one", () => {
    expect(firstToOpen([["a", "ok"], ["b", "unknown"], ["c", "attention"], ["d", "attention"]])).toBe("c");
    expect(firstToOpen([["a", "pending"], ["b", "ok"]])).toBe("a");
    expect(firstToOpen([])).toBe("");
  });
});
