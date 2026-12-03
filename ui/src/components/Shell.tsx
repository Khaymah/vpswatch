import { useEffect, useState, type ReactNode } from "react";
import { Header } from "./Header";
import { Icon } from "./Icon";
import { Palette } from "./Palette";
import { Link, useNav } from "../lib/router";
import { NAV, NAV_MAIN, NAV_TECH, isTech, normalize } from "../lib/nav";
import { t } from "../i18n";

export function Shell({ children }: { children: ReactNode }) {
  const { loc } = useNav();
  const path = normalize(loc.path);
  const [open, setOpen] = useState(false);
  const [palette, setPalette] = useState(false);
  const [techOpen, setTechOpen] = useState(isTech(path));
  const active = NAV.find((n) => n.to === path);
  const title = active ? t(active.label) : t("nav.notFound");
  const current = path === "/app" ? "/apps" : path;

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
    <div className={`app ${open ? "nav-open" : ""}`}>
      <aside className="sidebar" id="sidebar" aria-label={t("nav.primary")}>
        <div className="sidebar-inner">
          <div className="brand">
            <span className="brand-mark">
              <Icon name="eye" size={18} />
            </span>
            <span>vpswatch</span>
          </div>
          <nav className="nav">
            {NAV_MAIN.map((n) => (
              <Link key={n.to} to={n.to} className="nav-item" aria-current={n.to === current ? "page" : undefined} title={t(n.label)}>
                <Icon name={n.icon} />
                <span className="label">{t(n.label)}</span>
              </Link>
            ))}
            <button type="button" className="nav-item nav-toggle" aria-expanded={techOpen} aria-controls="nav-tech" onClick={() => setTechOpen((v) => !v)}>
              <Icon name="cpu" />
              <span className="label">{t("nav.tech")}</span>
              <span className={`nav-chev ${techOpen ? "is-open" : ""}`}>
                <Icon name="chevron" size={14} />
              </span>
            </button>
            {techOpen && (
              <div id="nav-tech" className="nav-sub">
                {NAV_TECH.map((n) => (
                  <Link key={n.to} to={n.to} className="nav-item nav-item-sub" aria-current={n.to === current ? "page" : undefined} title={t(n.label)}>
                    <Icon name={n.icon} size={16} />
                    <span className="label">{t(n.label)}</span>
                  </Link>
                ))}
              </div>
            )}
          </nav>
          <div className="nav-bottom">
            <div className="sidebar-foot">{t("nav.readOnly")}</div>
          </div>
        </div>
      </aside>
      <div className="scrim" onClick={() => setOpen(false)} />
      <div className="main">
        <Header title={title} open={open} onMenu={() => setOpen((v) => !v)} onSearch={() => setPalette(true)} />
        {palette && <Palette onClose={() => setPalette(false)} />}
        <main className="content">{children}</main>
      </div>
    </div>
  );
}
