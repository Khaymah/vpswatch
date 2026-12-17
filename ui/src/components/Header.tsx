import { useEffect, useState } from "react";
import { Bell } from "./Bell";
import { Icon } from "./Icon";
import { Ltr } from "./Ltr";
import { Versions } from "./Versions";
import { useLive, useStatus } from "../lib/hooks";
import { fetchServers, switchServer, type OpenerServers } from "../lib/opener";
import { dataOf } from "../lib/feed";
import { bytes, clock, dateOnly, isZeroTime, relative, uptime } from "../lib/format";
import { getLang, setLang, t, useLang } from "../i18n";

function LivePill() {
  const live = useLive();
  const [, tick] = useState(0);
  useEffect(() => {
    const id = window.setInterval(() => tick((n) => n + 1), 1000);
    return () => window.clearInterval(id);
  }, []);
  let tone: "ok" | "bad" | "idle" = "idle";
  let label = t("header.connecting");
  let text = "";
  if (live.status === "ok") {
    tone = "ok";
    label = t("header.live");
    text = isZeroTime(live.data.at) ? t("header.waiting") : t("header.updated", { t: relative(live.data.at) });
  } else if (live.status === "error") {
    tone = "bad";
    label = t("header.offline");
    text = live.message;
  }
  return (
    <div className="live-pill edge-light" role="status">
      <i className={`dot ${tone}`} />
      <b>{label}</b>
      {text && <span className="live-text">{text}</span>}
    </div>
  );
}

function Identity() {
  const status = useStatus();
  if (status.status !== "ok" || !status.data.hostname) return null;
  const s = status.data;
  const up = s.boot_time && !isZeroTime(s.boot_time) ? uptime(s.boot_time) : null;
  return (
    <div className="identity" aria-label={t("header.server")}>
      <Ltr className="identity-host">{s.hostname}</Ltr>
      <span className="identity-meta">
        {[s.os_name, up ? t("header.up", { t: up }) : null].filter(Boolean).join(" · ")}
      </span>
    </div>
  );
}

function ServerSwitch() {
  const [list, setList] = useState<OpenerServers | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    let live = true;
    void fetchServers().then((v) => {
      if (live) setList(v);
    });
    return () => {
      live = false;
    };
  }, []);
  if (!list || list.servers.length < 2) return null;
  const pick = async (name: string) => {
    if (name === list.current) return;
    setBusy(name);
    setError("");
    const r = await switchServer(name);
    if (r.kind === "ok") {
      window.location.assign(r.url);
      return;
    }
    setBusy("");
    setError(t(r.kind === "busy" ? "header.switchBusy" : "header.switchFailed", { name }));
  };
  return (
    <span className="server-switch">
      <select className="input" aria-label={t("header.switchServer")} value={busy || list.current} disabled={busy !== ""} onChange={(e) => void pick(e.target.value)}>
        {list.servers.map((s) => (
          <option key={s.name} value={s.name}>
            {s.name === list.current ? t("header.currentServer", { name: s.name }) : s.name}
          </option>
        ))}
      </select>
      {busy && <span className="server-switch-note" role="status">{t("header.switching", { name: busy })}</span>}
      {error && <span className="server-switch-note bad" role="alert">{error}</span>}
    </span>
  );
}

function Specs() {
  const live = dataOf(useLive());
  if (!live || live.host.cpu_count === 0) return null;
  return <span className="chip-static num" dir="ltr">{t("header.specs", { n: live.host.cpu_count, mem: bytes(live.host.mem.total_bytes) })}</span>;
}

function Clock() {
  const [now, setNow] = useState(() => new Date().toISOString());
  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date().toISOString()), 1000);
    return () => window.clearInterval(id);
  }, []);
  return (
    <time className="chip-static num clock" dateTime={now}>
      {dateOnly(now)} {clock(now)}
    </time>
  );
}

export function Header({ title, open, onMenu, onSearch }: { title: string; open: boolean; onMenu: () => void; onSearch: () => void }) {
  const lang = useLang();
  const mac = typeof navigator !== "undefined" && /mac/i.test(navigator.platform);
  return (
    <header className="topbar">
      <button type="button" className="menu-btn" aria-label={t("nav.open")} aria-expanded={open} aria-controls="sidebar" onClick={onMenu}>
        <Icon name="menu" />
      </button>
      <h1>{title}</h1>
      <Identity />
      <ServerSwitch />
      <span className="topbar-spacer" />
      <Specs />
      <Versions />
      <Clock />
      <button type="button" className="search-btn edge-light" aria-label={t("header.search")} aria-keyshortcuts="Control+K Meta+K" onClick={onSearch}>
        <Icon name="search" size={16} />
        <span className="search-text">{t("header.search")}</span>
        <kbd dir="ltr">{mac ? "⌘K" : "Ctrl K"}</kbd>
      </button>
      <button type="button" className="lang-btn edge-light" lang={lang === "ar" ? "en" : "ar"} aria-label={t("header.langLabel")} onClick={() => setLang(getLang() === "ar" ? "en" : "ar")}>
        {t("header.lang")}
      </button>
      <Bell />
      <LivePill />
    </header>
  );
}
