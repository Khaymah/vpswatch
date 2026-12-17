import { useEffect, useState, type ReactNode } from "react";
import { Header } from "./Header";
import { Icon } from "./Icon";
import { Palette } from "./Palette";
import { SheetStack } from "./SheetStack";
import { OverflowTip } from "./OverflowTip";
import { DragScroll } from "./DragScroll";
import { Link, useNav } from "../lib/router";
import { NAV, NAV_MAIN, NAV_TECH, isTech, normalize } from "../lib/nav";
import { getLang, setLang, t, useLang } from "../i18n";
import { dataOf } from "../lib/feed";
import { useIncidents, useLive, useOverview, useStatus } from "../lib/hooks";
import { attentionInsights } from "../lib/insights";
import { bytes, clock, dateOnly, isOpen, pct } from "../lib/format";

const DAY_MS = 86_400_000;

function useBadges(): Record<string, number> {
  const overview = useOverview();
  const incidents = useIncidents();
  const attention = attentionInsights(dataOf(overview)?.insights ?? []).length;
  const since = Date.now() - DAY_MS;
  const recent = (dataOf(incidents) ?? []).filter((i) => new Date(i.started_at).getTime() >= since).length;
  return { "/": attention, "/cpu": recent };
}

function NavBadge({ n }: { n: number | undefined }) {
  if (!n) return null;
  return <em className="nav-count num">{n}</em>;
}

function Clock() {
  const [now, setNow] = useState(() => new Date().toISOString());
  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date().toISOString()), 1000);
    return () => window.clearInterval(id);
  }, []);
  return (
    <time className="side-clock num" dateTime={now}>
      {dateOnly(now)} {clock(now)}
    </time>
  );
}

function LangButton() {
  const lang = useLang();
  return (
    <button type="button" className="nav-item side-lang" aria-label={t("header.langLabel")} data-tip={t("header.langLabel")} onClick={() => setLang(getLang() === "ar" ? "en" : "ar")}>
      <span className="side-lang-mark" aria-hidden="true">{lang === "ar" ? "EN" : "ع"}</span>
      <span className="label" lang={lang === "ar" ? "en" : "ar"}>{t("header.lang")}</span>
    </button>
  );
}

function Footer() {
  const live = useLive();
  const status = useStatus();
  const l = dataOf(live);
  const s = dataOf(status);
  const recording = l?.open_incident != null && isOpen(l.open_incident);
  const mac = typeof navigator !== "undefined" && /mac/i.test(navigator.platform);
  return (
    <footer className="foot">
      <span className="foot-state" data-tone={recording ? "bad" : "ok"}>
        <i className="dot" />
        {recording ? t("shell.recording") : t("shell.ready")}
      </span>
      {s && <span className="num">{t("shell.agent", { rss: bytes(s.rss_bytes), cpu: pct(s.cpu_pct) })}</span>}
      {l && <span className="num">{t("shell.procs", { n: l.proc_count })}</span>}
      <span className="foot-keys">
        <span>
          <kbd dir="ltr">{mac ? "⌘K" : "Ctrl K"}</kbd>
          {t("shell.keySearch")}
        </span>
        <span>
          <kbd dir="ltr">Esc</kbd>
          {t("shell.keyClose")}
        </span>
      </span>
    </footer>
  );
}

const COLLAPSE_KEY = "vpswatch.nav.collapsed";

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSE_KEY) === "1";
  } catch {
    return false;
  }
}

function writeCollapsed(v: boolean) {
  try {
    localStorage.setItem(COLLAPSE_KEY, v ? "1" : "0");
  } catch {
    return;
  }
}

export function Shell({ children }: { children: ReactNode }) {
  const { loc } = useNav();
  const path = normalize(loc.path);
  const [open, setOpen] = useState(false);
  const [palette, setPalette] = useState(false);
  const [techOpen, setTechOpen] = useState(isTech(path));
  const [collapsed, setCollapsed] = useState(readCollapsed);
  const toggleCollapsed = () =>
    setCollapsed((c) => {
      writeCollapsed(!c);
      return !c;
    });
  const active = NAV.find((n) => n.to === path);
  const title = active ? t(active.label) : t("nav.notFound");
  const current = path === "/app" ? "/apps" : path;
  const badges = useBadges();

  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.code === "KeyK") {
        e.preventDefault();
        setPalette((v) => !v);
      }
    };
    window.addEventListener("keydown", on);
    return () => window.removeEventListener("keydown", on);
  }, []);

  useEffect(() => {
    setOpen(false);
    if (isTech(path)) setTechOpen(true);
    document.title = `${title} · vpswatch`;
  }, [path, title]);

  return (
    <div className={`app ${open ? "nav-open" : ""} ${collapsed ? "nav-collapsed" : ""}`}>
      <aside className="sidebar" id="sidebar" aria-label={t("nav.primary")}>
        <div className="sidebar-inner">
          <div className="brand">
            <span className="brand-mark">
              <Icon name="eye" size={18} />
            </span>
            <span>vpswatch</span>
            <button type="button" className="nav-collapse" aria-expanded={!collapsed} aria-controls="sidebar" aria-label={t(collapsed ? "nav.expand" : "nav.collapse")} data-tip={t(collapsed ? "nav.expand" : "nav.collapse")} onClick={toggleCollapsed}>
              <Icon name="sidebar" size={16} />
            </button>
          </div>
          <nav className="nav">
            {NAV_MAIN.map((n) => (
              <Link key={n.to} to={n.to} className="nav-item" aria-current={n.to === current ? "page" : undefined} data-tip={t(n.label)}>
                <Icon name={n.icon} />
                <span className="label">{t(n.label)}</span>
                <NavBadge n={badges[n.to]} />
              </Link>
            ))}
            <button type="button" className="nav-item nav-toggle" aria-expanded={techOpen} aria-controls="nav-tech" data-tip={t("nav.tech")} onClick={() => setTechOpen((v) => !v)}>
              <Icon name="cpu" />
              <span className="label">{t("nav.tech")}</span>
              <span className={`nav-chev ${techOpen ? "is-open" : ""}`}>
                <Icon name="chevron" size={14} />
              </span>
            </button>
            {techOpen && (
              <div id="nav-tech" className="nav-sub">
                {NAV_TECH.map((n) => (
                  <Link key={n.to} to={n.to} className="nav-item nav-item-sub" aria-current={n.to === current ? "page" : undefined} data-tip={t(n.label)}>
                    <Icon name={n.icon} size={16} />
                    <span className="label">{t(n.label)}</span>
                    <NavBadge n={badges[n.to]} />
                  </Link>
                ))}
              </div>
            )}
          </nav>
          <div className="nav-bottom">
            <LangButton />
            <Clock />
            <div className="sidebar-foot">{t("nav.readOnly")}</div>
          </div>
        </div>
      </aside>
      <div className="scrim" onClick={() => setOpen(false)} />
      <div className="main">
        <Header title={title} open={open} onMenu={() => setOpen((v) => !v)} onSearch={() => setPalette(true)} />
        {palette && <Palette onClose={() => setPalette(false)} />}
        <main className="content">{children}</main>
        <Footer />
      </div>
      <SheetStack />
      <OverflowTip />
      <DragScroll />
    </div>
  );
}
