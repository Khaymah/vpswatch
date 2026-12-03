import { useEffect, useState } from "react";
import { Bell } from "./Bell";
import { Icon } from "./Icon";
import { useLive, useStatus } from "../lib/hooks";
import { isZeroTime, relative, uptime } from "../lib/format";

function LivePill() {
  const live = useLive();
  const [, tick] = useState(0);
  useEffect(() => {
    const id = window.setInterval(() => tick((n) => n + 1), 1000);
    return () => window.clearInterval(id);
  }, []);
  let tone: "ok" | "bad" | "idle" = "idle";
  let label = "Connecting";
  let text = "";
  if (live.status === "ok") {
    tone = "ok";
    label = "Live";
    text = isZeroTime(live.data.at) ? "waiting for first sample" : `updated ${relative(live.data.at)}`;
  } else if (live.status === "error") {
    tone = "bad";
    label = "Offline";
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
    <div className="identity" aria-label="Server">
      <b className="identity-host">{s.hostname}</b>
      <span className="identity-meta">
        {[s.os_name, s.kernel, up ? `up ${up}` : null].filter(Boolean).join(" · ")}
      </span>
    </div>
  );
}

export function Header({ title, open, onMenu, onSearch }: { title: string; open: boolean; onMenu: () => void; onSearch: () => void }) {
  const mac = typeof navigator !== "undefined" && /mac/i.test(navigator.platform);

  return (
    <header className="topbar">
      <button type="button" className="menu-btn" aria-label="Open navigation" aria-expanded={open} aria-controls="sidebar" onClick={onMenu}>
        <Icon name="menu" />
      </button>
      <h1>{title}</h1>
      <Identity />
      <span className="topbar-spacer" />
      <button type="button" className="search-btn edge-light" aria-label="Search" aria-keyshortcuts="Control+K Meta+K" onClick={onSearch}>
        <Icon name="search" size={16} />
        <span className="search-text">Search</span>
        <kbd>{mac ? "⌘K" : "Ctrl K"}</kbd>
      </button>
      <Bell />
      <LivePill />
    </header>
  );
}
