import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { Icon, type IconName } from "./Icon";
import { useDialog } from "../lib/dialog";
import { useNav } from "../lib/router";
import { useFileAudit, useServices } from "../lib/hooks";
import { NAV } from "../lib/nav";

interface Item {
  id: string;
  group: "Pages" | "Services" | "Paths";
  label: string;
  sub?: string;
  to: string;
  icon: IconName;
}

const LIMIT_PER_GROUP = 8;

export function Palette({ onClose }: { onClose: () => void }) {
  const { navigate } = useNav();
  const services = useServices();
  const files = useFileAudit();
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const dialogRef = useRef<HTMLDivElement>(null);
  useDialog(dialogRef, onClose, inputRef);

  const items = useMemo(() => {
    const q = query.trim().toLowerCase();
    const match = (s: string) => q === "" || s.toLowerCase().includes(q);
    const pages: Item[] = NAV.filter((n) => match(n.label)).map((n) => ({ id: `p:${n.to}`, group: "Pages", label: n.label, to: n.to, icon: n.icon }));
    const svc: Item[] = (services.status === "loading" ? [] : (services.status === "ok" ? services.data : (services.data ?? [])))
      .filter((s) => match(`${s.group_key} ${s.kind}`))
      .slice(0, LIMIT_PER_GROUP)
      .map((s) => ({ id: `s:${s.group_key}`, group: "Services", label: s.group_key, sub: `${s.kind} · ${s.usage}`, to: `/services?key=${encodeURIComponent(s.group_key)}`, icon: "services" }));
    const paths: Item[] = (files.status === "ok" ? (files.data.paths ?? []) : [])
      .filter((p) => q !== "" && match(p.path))
      .slice(0, LIMIT_PER_GROUP)
      .map((p) => ({ id: `f:${p.path}`, group: "Paths", label: p.path, sub: p.group_key ?? p.source, to: "/files", icon: "files" }));
    return [...pages, ...svc, ...paths];
  }, [query, services, files]);

  useEffect(() => {
    setActive(0);
  }, [query]);

  useEffect(() => {
    listRef.current?.querySelector(`[data-idx="${active}"]`)?.scrollIntoView({ block: "nearest" });
  }, [active]);

  const go = (it: Item | undefined) => {
    if (!it) return;
    onClose();
    navigate(it.to);
  };

  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setActive((i) => Math.max(0, Math.min(items.length - 1, i + 1)));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((i) => Math.max(0, i - 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      go(items[active]);
    }
  };

  let lastGroup = "";
  return (
    <>
      <div className="drawer-scrim" onClick={onClose} />
      <div className="palette" ref={dialogRef} role="dialog" aria-modal="true" aria-label="Search" onKeyDown={onKey}>
        <div className="palette-input">
          <Icon name="search" size={18} />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search pages, services and paths"
            role="combobox"
            aria-expanded="true"
            aria-controls="palette-list"
            aria-activedescendant={items[active] ? `pal-${active}` : undefined}
            aria-label="Search pages, services and paths"
            autoComplete="off"
            spellCheck={false}
          />
          <kbd>Esc</kbd>
        </div>
        <ul className="palette-list" id="palette-list" role="listbox" ref={listRef}>
          {items.length === 0 && <li className="palette-empty">No match for "{query}"</li>}
          {items.map((it, i) => {
            const header = it.group !== lastGroup;
            lastGroup = it.group;
            return (
              <li key={it.id} role="presentation">
                {header && <div className="palette-group">{it.group}</div>}
                <div id={`pal-${i}`} data-idx={i} role="option" aria-selected={i === active} className="palette-item" onMouseMove={() => setActive(i)} onClick={() => go(it)}>
                  <Icon name={it.icon} size={16} />
                  <span className="palette-label">{it.label}</span>
                  {it.sub && <span className="row-meta">{it.sub}</span>}
                </div>
              </li>
            );
          })}
        </ul>
        <div className="palette-foot">
          <span><kbd>↑</kbd> <kbd>↓</kbd> to move</span>
          <span><kbd>Enter</kbd> to open</span>
        </div>
      </div>
    </>
  );
}
