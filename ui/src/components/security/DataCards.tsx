import { Ltr } from "../Ltr";
import { Fact } from "../Section";
import { PostureCard } from "./PostureCard";
import { backupMissing, backupStale, backupsCard, hygieneCard } from "../../lib/posture";
import { bytes, relative } from "../../lib/format";
import { t, type Key } from "../../i18n";
import type { BackupTarget, Posture } from "../../lib/types";

function TargetRow({ b }: { b: BackupTarget }) {
  const missing = backupMissing(b);
  const stale = backupStale(b);
  return (
    <tr>
      <td data-label={t("sec.bak.col.item")}>
        <span className="cell-stack">
          <Ltr className="mono">{b.name}</Ltr>
          <span className="row-meta">{t(b.kind === "database" ? "sec.bak.database" : "sec.bak.site")}</span>
        </span>
      </td>
      <td data-label={t("sec.bak.col.last")}>
        {missing ? <span className="badge" data-tone="bad">{t("sec.bak.missing")}</span> : (
          <span className="cell-stack">
            <span>{relative(b.last_at)}</span>
            {stale && <span className="badge" data-tone="warn">{t("sec.bak.stale")}</span>}
          </span>
        )}
      </td>
      <td className="num" data-label={t("sec.bak.col.size")}>{missing ? "–" : bytes(b.last_bytes)}</td>
    </tr>
  );
}

export function BackupsCard({ p }: { p: Posture }) {
  const b = p.backups;
  const targets = [...(b.targets ?? [])].sort((a, c) => Number(backupMissing(c)) - Number(backupMissing(a)) || a.name.localeCompare(c.name));
  const dirs = b.dirs ?? [];
  const tools = b.tools ?? [];
  const state = backupsCard(p);
  const sentence = state === "unknown" ? t("sec.bak.unknown") : state === "attention" ? t("sec.bak.bad") : t("sec.bak.ok");
  return (
    <PostureCard id="sec-backups" title={t("sec.q.backups")} state={state} sentence={sentence}>
      {targets.length > 0 && (
        <table className="stack-table">
          <thead>
            <tr>
              <th>{t("sec.bak.col.item")}</th>
              <th>{t("sec.bak.col.last")}</th>
              <th>{t("sec.bak.col.size")}</th>
            </tr>
          </thead>
          <tbody>
            {targets.map((x) => (
              <TargetRow key={`${x.kind}:${x.name}`} b={x} />
            ))}
          </tbody>
        </table>
      )}
      <dl className="facts">
        <Fact label={t("sec.bak.dirs")}>
          {dirs.length === 0 ? t("sec.bak.dirsNone") : dirs.map((d) => <Ltr key={d} className="mono block">{d}</Ltr>)}
        </Fact>
        <Fact label={t("sec.bak.tools")}>
          {tools.length === 0 ? t("sec.bak.toolsNone") : tools.map((x) => <Ltr key={x} className="mono block">{x.trim()}</Ltr>)}
        </Fact>
      </dl>
    </PostureCard>
  );
}

export function HygieneCard({ p }: { p: Posture }) {
  const list = p.hygiene ?? [];
  const reason = (kind: string): string => {
    const key = `sec.hyg.${kind}` as Key;
    const label = t(key);
    return label === key ? t("sec.hyg.other") : label;
  };
  return (
    <PostureCard id="sec-hygiene" title={t("sec.q.hygiene")} state={hygieneCard(p)} sentence={list.length > 0 ? t("sec.hyg.bad") : t("sec.hyg.ok")}>
      {list.length > 0 && (
        <ul className="sec-list">
          {list.map((h, i) => (
            <li key={`${h.path}:${i}`}>
              <span className="cell-stack">
                <span>{reason(h.kind)}</span>
                <Ltr className="mono">{h.path}</Ltr>
                {h.site && <Ltr className="row-meta">{h.site}</Ltr>}
              </span>
            </li>
          ))}
        </ul>
      )}
      <p className="note">{t("sec.hyg.note")}</p>
    </PostureCard>
  );
}
