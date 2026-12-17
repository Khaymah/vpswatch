import { useMemo, useRef, useState, type KeyboardEvent } from "react";
import { Icon, type IconName } from "./Icon";
import { Ltr } from "./Ltr";
import { useDialog } from "../lib/dialog";
import { useNav } from "../lib/router";
import { useApps } from "../lib/hooks";
import { NAV_MAIN, NAV_TECH, appLink } from "../lib/nav";
import { dataOf } from "../lib/feed";
import { t } from "../i18n";

type Group = "palette.pages" | "palette.apps" | "palette.domains";

interface Item {
  id: string;
  group: Group;
  label: string;
  ltr: boolean;
  sub?: string;
  to: string;
  icon: IconName;
}

const LIMIT_PER_GROUP = 8;

export function Palette({ onClose }: { onClose: () => void }) {
  const { navigate } = useNav();
  const apps = useApps();
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const dialogRef = useRef<HTMLDivElement>(null);
  useDialog(dialogRef, onClose, inputRef);

  const items = useMemo(() => {
    const q = query.trim().toLowerCase();
    const match = (s: string) => q === "" || s.toLowerCase().includes(q);
    const pages: Item[] = [...NAV_MAIN, ...NAV_TECH].filter((n) => match(t(n.label))).map((n) => ({ id: `p:${n.to}`, group: "palette.pages", label: t(n.label), ltr: false, to: n.to, icon: n.icon }));
    const list = dataOf(apps) ?? [];
    const appItems: Item[] = list
      .filter((a) => match(`${a.name} ${a.kind}`))
      .slice(0, LIMIT_PER_GROUP)
      .map((a) => ({ id: `a:${a.id}`, group: "palette.apps", label: a.name, ltr: true, sub: a.kind, to: appLink(a.id), icon: "services" }));
    const domainItems: Item[] = [];
    if (q !== "") {
      for (const a of list) {
        for (const d of a.domains ?? []) {
          if (domainItems.length < LIMIT_PER_GROUP && match(d.name)) domainItems.push({ id: `d:${a.id}:${d.name}:${d.file}`, group: "palette.domains", label: d.name, ltr: true, sub: a.name, to: appLink(a.id), icon: "network" });
        }
      }
    }
    return [...pages, ...appItems, ...domainItems];
  }, [query, apps]);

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

  const safeActive = Math.min(active, Math.max(0, items.length - 1));

  let lastGroup = "";
  return (
    <>
      <div className="palette-scrim" onClick={onClose} />
      <div className="palette" ref={dialogRef} role="dialog" aria-modal="true" aria-label={t("header.search")} onKeyDown={onKey}>
        <div className="palette-input">
          <Icon name="search" size={18} />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setActive(0);
            }}
            placeholder={t("header.searchHint")}
            role="combobox"
            aria-expanded="true"
            aria-controls="palette-list"
            aria-activedescendant={items[safeActive] ? `pal-${safeActive}` : undefined}
            aria-label={t("header.searchHint")}
            autoComplete="off"
            spellCheck={false}
          />
          <kbd dir="ltr">Esc</kbd>
        </div>
        <ul className="palette-list" id="palette-list" role="listbox" ref={listRef}>
          {items.length === 0 && <li className="palette-empty">{t("palette.empty", { q: query })}</li>}
          {items.map((it, i) => {
            const header = it.group !== lastGroup;
            lastGroup = it.group;
            return (
              <li key={it.id} role="presentation">
                {header && <div className="palette-group">{t(it.group)}</div>}
                <div
                  id={`pal-${i}`}
                  data-idx={i}
                  role="option"
                  aria-selected={i === safeActive}
                  className="palette-item"
                  onMouseMove={() => setActive(i)}
                  onClick={() => go(it)}
                  ref={i === safeActive ? (el) => el?.scrollIntoView({ block: "nearest" }) : undefined}
                >
                  <Icon name={it.icon} size={16} />
                  <span className="palette-label">{it.ltr ? <Ltr>{it.label}</Ltr> : it.label}</span>
                  {it.sub && <span className="row-meta"><Ltr>{it.sub}</Ltr></span>}
                </div>
              </li>
            );
          })}
        </ul>
        <div className="palette-foot">
          <span><kbd>↑</kbd> <kbd>↓</kbd> {t("palette.move")}</span>
          <span><kbd>Enter</kbd> {t("palette.open")}</span>
        </div>
      </div>
    </>
  );
}
