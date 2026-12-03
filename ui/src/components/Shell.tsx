import { useEffect, useState, type ReactNode } from "react";
import { Icon } from "./Icon";
import { Link, useNav } from "../lib/router";
import { FEEDS, useFeed } from "../lib/feed";
import { NAV, normalize } from "../lib/nav";
import { isZeroTime, relative } from "../lib/format";
import type { Live } from "../lib/types";

function LivePill() {
  const live = useFeed<Live>(FEEDS.live.url, FEEDS.live.everyMs);
  const [, tick] = useState(0);
  useEffect(() => {
    const id = window.setInterval(() => tick((n) => n + 1), 1000);
    return () => window.clearInterval(id);
  }, []);
  let tone: "ok" | "bad" | "idle" = "idle";
  let text = "Connecting";
  if (live.status === "ok") {
    tone = "ok";
    text = isZeroTime(live.data.at) ? "Waiting for first sample" : `Updated ${relative(live.data.at)}`;
  } else if (live.status === "error") {
    tone = "bad";
    text = live.message;
  }
  return (
    <div className="live-pill edge-light" role="status">
      <i className={`dot ${tone}`} />
      <span className="live-text">{text}</span>
    </div>
  );
}

export function Shell({ children }: { children: ReactNode }) {
  const { loc } = useNav();
  const path = normalize(loc.path);
  const [open, setOpen] = useState(false);
  const active = NAV.find((n) => n.to === path);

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
        <header className="topbar">
          <button type="button" className="menu-btn" aria-label="Open navigation" aria-expanded={open} aria-controls="sidebar" onClick={() => setOpen((v) => !v)}>
            <Icon name="menu" />
          </button>
          <h1>{active?.label ?? "Not found"}</h1>
          <span className="topbar-spacer" />
          <LivePill />
        </header>
        <main className="content">{children}</main>
      </div>
    </div>
  );
}
