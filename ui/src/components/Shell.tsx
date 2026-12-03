import { useEffect, useState, type ReactNode } from "react";
import { Header } from "./Header";
import { Palette } from "./Palette";
import { Icon } from "./Icon";
import { Link, useNav } from "../lib/router";
import { NAV, normalize } from "../lib/nav";

export function Shell({ children }: { children: ReactNode }) {
  const { loc } = useNav();
  const path = normalize(loc.path);
  const [open, setOpen] = useState(false);
  const [palette, setPalette] = useState(false);
  const active = NAV.find((n) => n.to === path);

  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPalette((v) => !v);
      }
    };
    window.addEventListener("keydown", on);
    return () => window.removeEventListener("keydown", on);
  }, []);

  useEffect(() => {
    setOpen(false);
    document.title = `${active?.label ?? "Not found"} · vpswatch`;
  }, [path, active]);

  return (
    <div className={`app ${open ? "nav-open" : ""}`}>
      <aside className="sidebar" id="sidebar" aria-label="Primary">
        <div className="sidebar-inner">
        <div className="brand">
          <span className="brand-mark">
            <Icon name="eye" size={18} />
          </span>
          <span>vpswatch</span>
        </div>
        <nav className="nav">
          {NAV.map((n) =>
            n.soon ? (
              <span key={n.to} className="nav-item is-disabled" aria-disabled="true" title={`${n.label} is coming soon`}>
                <Icon name={n.icon} />
                <span className="label">{n.label}</span>
                <span className="nav-tag">soon</span>
              </span>
            ) : (
              <Link key={n.to} to={n.to} className="nav-item" aria-current={n.to === path ? "page" : undefined} title={n.label}>
                <Icon name={n.icon} />
                <span className="label">{n.label}</span>
              </Link>
            ),
          )}
        </nav>
        <div className="nav-bottom">
          <div className="sidebar-foot">Report only. vpswatch never changes this host.</div>
        </div>
        </div>
      </aside>
      <div className="scrim" onClick={() => setOpen(false)} />
      <div className="main">
        <Header title={active?.label ?? "Not found"} open={open} onMenu={() => setOpen((v) => !v)} onSearch={() => setPalette(true)} />
        {palette && <Palette onClose={() => setPalette(false)} />}
        <main className="content">{children}</main>
      </div>
    </div>
  );
}
