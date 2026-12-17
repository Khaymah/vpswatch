import { useMemo, useState, type ReactNode } from "react";
import { VIRTUAL_FROM, ROW_PX, groupRepeats, windowRange, type Group } from "../lib/compact";
import { useBox } from "../lib/useWidth";

export interface CompactRow {
  title: ReactNode;
  tag?: ReactNode;
  value?: ReactNode;
}

interface Props<T> {
  items: T[];
  keyOf: (item: T) => string;
  groupBy?: (item: T) => string;
  row: (group: Group<T>) => CompactRow;
  label: string;
  empty: string;
  onOpen?: (group: Group<T>) => void;
  canOpen?: (group: Group<T>) => boolean;
  selected?: string | null;
}

function Row<T>({ group, row, onOpen, selected, pos, size }: { group: Group<T>; row: (g: Group<T>) => CompactRow; onOpen?: (g: Group<T>) => void; selected: boolean; pos?: number; size?: number }) {
  const r = row(group);
  const n = group.items.length;
  const body = (
    <>
      <span className="clist-title">{r.title}</span>
      {n > 1 && <span className="clist-count num">×{n}</span>}
      {r.tag && <span className="clist-tag">{r.tag}</span>}
      <span className="clist-value num">{r.value}</span>
    </>
  );
  return (
    <li className="clist-row" data-selected={selected || undefined} aria-posinset={pos} aria-setsize={size}>
      {onOpen ? (
        <button type="button" className="clist-hit" aria-current={selected || undefined} onClick={() => onOpen(group)}>
          {body}
        </button>
      ) : (
        <div className="clist-hit">{body}</div>
      )}
    </li>
  );
}

export function CompactList<T>({ items, keyOf, groupBy, row, label, empty, onOpen, canOpen, selected }: Props<T>) {
  const groups = useMemo(() => (groupBy ? groupRepeats(items, groupBy) : items.map((i) => ({ key: keyOf(i), items: [i] }))), [items, keyOf, groupBy]);
  const [ref, box] = useBox<HTMLDivElement>();
  const [top, setTop] = useState(0);
  const virtual = groups.length > VIRTUAL_FROM;

  const { start, end } = virtual ? windowRange(groups.length, top, box.height) : { start: 0, end: groups.length };
  return (
    <div ref={ref} className="clist" onScroll={virtual ? (e) => setTop(e.currentTarget.scrollTop) : undefined}>
      {groups.length === 0 && <p className="clist-empty">{empty}</p>}
      <ul aria-label={label} hidden={groups.length === 0} style={virtual ? { paddingTop: start * ROW_PX, paddingBottom: (groups.length - end) * ROW_PX } : undefined}>
        {groups.slice(start, end).map((g, i) => (
          <Row key={g.key} group={g} row={row} onOpen={canOpen && !canOpen(g) ? undefined : onOpen} selected={g.key === selected} pos={virtual ? start + i + 1 : undefined} size={virtual ? groups.length : undefined} />
        ))}
      </ul>
    </div>
  );
}
