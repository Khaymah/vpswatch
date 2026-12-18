import { useEffect, useState } from "react";
import { Bell } from "./Bell";
import { Icon } from "./Icon";
import { Ltr } from "./Ltr";
import { VersionRows, useVersions } from "./Versions";
import { useLive, useStatus } from "../lib/hooks";
import { useSheets } from "../lib/sheets";
import { Link, useNav } from "../lib/router";
import { useChatAvailable } from "../lib/chat";
import { fetchServers, switchServer, type OpenerServers } from "../lib/opener";
import { dataOf } from "../lib/feed";
import { bytes, isZeroTime, relative, uptime } from "../lib/format";
import { usePopover } from "../lib/usePopover";
import { t } from "../i18n";

function StatusDot() {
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
    <span className="live-dot" role="status" aria-label={label} title={text ? `${label} · ${text}` : label}>
      <i className={`dot ${tone}`} />
    </span>
  );
}

function useServers() {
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
  const pick = async (name: string) => {
    if (!list || name === list.current || busy) return;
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
  return { list: list && list.servers.length > 1 ? list : null, busy, error, pick };
}

function ServerMenu() {
  const status = dataOf(useStatus());
  const live = dataOf(useLive());
  const v = useVersions();
  const servers = useServers();
  const { open, setOpen, wrap, btn, pop, onBlur } = usePopover();

  const host = status?.hostname || t("header.server");
  const specs = live && live.host.cpu_count > 0 ? t("header.specs", { n: live.host.cpu_count, mem: bytes(live.host.mem.total_bytes) }) : "";
  const up = status?.boot_time && !isZeroTime(status.boot_time) ? t("header.up", { t: uptime(status.boot_time) }) : "";
  const sub = [v.version, specs].filter(Boolean).join(" · ");
  const facts = [status?.os_name, up].filter(Boolean).join(" · ");

  return (
    <div className="bell-wrap server-menu" ref={wrap} onBlur={onBlur}>
      <button ref={btn} type="button" className="server-btn" aria-label={t("header.serverMenu", { name: host })} aria-expanded={open} aria-haspopup="dialog" onClick={() => setOpen((o) => !o)}>
        <span className="server-btn-text">
          <Ltr className="server-btn-host">{host}</Ltr>
          {sub && <span className="server-btn-sub num" dir="ltr">{sub}</span>}
        </span>
        {v.attention && <i className="dot warn" title={t("header.updateReady")} />}
        <span className="server-btn-chev">
          <Icon name="chevron" size={14} />
        </span>
      </button>
      {open && (
        <div className="bell-pop server-pop" ref={pop} tabIndex={-1} role="dialog" aria-label={t("header.server")}>
          <div className="server-pop-head">
            <Ltr className="bell-title">{host}</Ltr>
            {facts && <span className="ver-note">{facts}</span>}
            {specs && <span className="ver-note num" dir="ltr">{specs}</span>}
          </div>
          {servers.list && (
            <div className="server-list" role="group" aria-label={t("header.switchServer")}>
              <span className="ver-side">{t("header.switchServer")}</span>
              {servers.list.servers.map((s) => {
                const current = s.name === servers.list?.current;
                return (
                  <button key={s.name} type="button" className="server-item" aria-current={current || undefined} disabled={servers.busy !== ""} onClick={() => void servers.pick(s.name)}>
                    <i className={`dot ${current ? "ok" : "idle"}`} />
                    <Ltr>{s.name}</Ltr>
                    <span className="server-item-note">{current ? t("header.current") : servers.busy === s.name ? t("header.switching", { name: s.name }) : ""}</span>
                  </button>
                );
              })}
              {servers.error && <span className="ver-note bad" role="alert">{servers.error}</span>}
            </div>
          )}
          <VersionRows v={v} />
        </div>
      )}
    </div>
  );
}

function ChatButton() {
  const available = useChatAvailable();
  const { stack } = useSheets();
  const { loc } = useNav();
  if (!available || loc.path === "/chat") return null;
  const from = [loc.path, ...stack.map((s) => `${s.kind}:${s.id}`)].join(" ");
  return (
    <Link to={`/chat?from=${encodeURIComponent(from)}`} className="icon-btn chat-btn edge-light" aria-label={t("chat.open")} title={t("chat.open")}>
      <Icon name="chat" size={18} />
    </Link>
  );
}

export function Header({ title, open, onMenu, onSearch }: { title: string; open: boolean; onMenu: () => void; onSearch: () => void }) {
  const mac = typeof navigator !== "undefined" && /mac/i.test(navigator.platform);
  return (
    <header className="topbar">
      <button type="button" className="menu-btn" aria-label={t("nav.open")} aria-expanded={open} aria-controls="sidebar" onClick={onMenu}>
        <Icon name="menu" />
      </button>
      <h1 className="topbar-title">{title}</h1>
      <ServerMenu />
      <span className="topbar-spacer" />
      <button type="button" className="search-btn edge-light" aria-label={t("header.search")} aria-keyshortcuts="Control+K Meta+K" onClick={onSearch}>
        <Icon name="search" size={16} />
        <span className="search-text">{t("header.search")}</span>
        <kbd dir="ltr">{mac ? "⌘K" : "Ctrl K"}</kbd>
      </button>
      <ChatButton />
      <Bell />
      <StatusDot />
    </header>
  );
}
