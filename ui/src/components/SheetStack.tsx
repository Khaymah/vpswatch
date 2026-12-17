import { useEffect, useRef } from "react";
import { Icon } from "./Icon";
import { Ltr } from "./Ltr";
import { SHEETS } from "./sheets/registry";
import { useDialog } from "../lib/dialog";
import { Link, useNav } from "../lib/router";
import { sheetHref, useSheets, type SheetRef } from "../lib/sheets";
import { t } from "../i18n";

function SheetName({ sheet }: { sheet: SheetRef }) {
  const Title = SHEETS[sheet.kind]?.Title;
  return Title ? <span dir="auto"><Title id={sheet.id} /></span> : <Ltr>{sheet.id}</Ltr>;
}

interface LayerProps {
  sheet: SheetRef;
  index: number;
  behind: number;
  stack: SheetRef[];
  path: string;
  onBack: () => void;
  onJump: (n: number) => void;
}

function Layer({ sheet, index, behind, stack, path, onBack, onJump }: LayerProps) {
  const ref = useRef<HTMLElement>(null);
  const first = useRef<HTMLButtonElement>(null);
  useDialog(ref, onBack, first);
  const kind = SHEETS[sheet.kind]!;
  const top = behind === 0;
  useEffect(() => {
    if (top && !ref.current?.contains(document.activeElement)) first.current?.focus();
  }, [top]);

  return (
    <aside ref={ref} className="sheet" data-behind={behind} inert={!top} role="dialog" aria-modal={top} aria-label={`${t(kind.label)} ${sheet.id}`}>
      <header className="sheet-head">
        {index > 0 ? (
          <button ref={first} type="button" className="icon-btn sheet-back" aria-label={t("sheet.back")} title={t("sheet.back")} onClick={onBack}>
            <Icon name="chevron" size={16} />
          </button>
        ) : null}
        <div className="sheet-title">
          {index > 0 && (
            <nav className="sheet-crumbs" aria-label={t("sheet.trail")}>
              {stack.slice(0, index).map((s, i) => (
                <button key={`${i}:${s.kind}:${s.id}`} type="button" className="sheet-crumb" onClick={() => onJump(i + 1)}>
                  <SheetName sheet={s} />
                </button>
              ))}
            </nav>
          )}
          <h2>
            <span className="sheet-kind">{t(kind.label)}</span>
            <SheetName sheet={sheet} />
          </h2>
        </div>
        {kind.page && kind.page !== path && (
          <Link to={sheetHref(kind.page, sheet)} className="btn btn-ghost btn-sm">
            {t("sheet.openPage")}
          </Link>
        )}
        <button ref={index > 0 ? undefined : first} type="button" className="icon-btn" aria-label={t("sheet.closeAll")} title={t("sheet.closeAll")} onClick={() => onJump(0)}>
          <Icon name="close" size={16} />
        </button>
      </header>
      <div className="sheet-body">
        <kind.Body id={sheet.id} />
      </div>
    </aside>
  );
}

export function SheetStack() {
  const { loc } = useNav();
  const { stack, close, truncate, replace } = useSheets();
  const known = stack.filter((s) => s.kind in SHEETS);
  const stale = known.length !== stack.length;
  useEffect(() => {
    if (stale) replace(known);
  }, [stale, known, replace]);
  if (stale || known.length === 0) return null;
  return (
    <div className="sheets">
      <div className="sheet-scrim" onClick={close} />
      {known.map((s, i) => (
        <Layer key={`${i}:${s.kind}:${s.id}`} sheet={s} index={i} behind={known.length - 1 - i} stack={known} path={loc.path} onBack={close} onJump={truncate} />
      ))}
    </div>
  );
}
