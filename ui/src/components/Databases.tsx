import { Ltr } from "./Ltr";
import { bytes } from "../lib/format";
import { largestShare } from "../lib/heatmap";
import { t, type Key } from "../i18n";
import type { Database } from "../lib/types";

function engineName(e: string): string {
  const key = `db.engine.${e}` as Key;
  const label = t(key);
  return label === key ? e : label;
}

const PG_OID = /^oid (\d+)$/;

function dbName(d: Database): string {
  const m = d.engine === "postgres" ? PG_OID.exec(d.name) : null;
  return m ? t("db.unnamed", { n: m[1] ?? "" }) : d.name;
}

function Item({ d }: { d: Database }) {
  const tables = [...(d.tables ?? [])].sort((a, b) => b.bytes - a.bytes).slice(0, 5);
  return (
    <li className="db-item">
      <div className="db-head">
        <span className="db-title">
          {PG_OID.test(d.name) && d.engine === "postgres" ? <span>{dbName(d)}</span> : <Ltr className="mono">{d.name}</Ltr>}
          <span className="badge" data-tone="plain">{engineName(d.engine)}</span>
        </span>
        <span className="num">{bytes(d.bytes)}</span>
      </div>
      <p className="row-meta">
        {d.has_growth ? (d.growth_bytes_7d < 0 ? t("db.shrank", { size: bytes(-d.growth_bytes_7d) }) : t("db.growth", { size: bytes(d.growth_bytes_7d) })) : t("db.growthNone")}
      </p>
      {tables.length > 0 && (
        <>
          <p className="row-meta">{t("db.tables")}</p>
          <ul className="db-tables">
            {tables.map((x) => (
              <li key={x.name}>
                <Ltr className="mono">{x.name}</Ltr>
                <span className="num">{bytes(x.bytes)}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </li>
  );
}

export function Databases({ databases }: { databases: Database[] }) {
  const user = databases.filter((d) => !d.system).sort((a, b) => b.bytes - a.bytes);
  const system = databases.filter((d) => d.system).sort((a, b) => b.bytes - a.bytes);
  const top = largestShare(user, (d) => d.bytes);
  const hasPg = databases.some((d) => d.engine === "postgres");
  return (
    <section className="home-section" aria-labelledby="f-db">
      <h2 id="f-db">{t("db.title")}</h2>
      {databases.length === 0 ? (
        <div className="state">
          <strong>{t("db.none")}</strong>
        </div>
      ) : (
        <>
          <p className="row-meta">{t("db.note")}</p>
          {hasPg && <p className="row-meta">{t("db.pgName")}</p>}
          {top && <p className="plain-sentence">{t("db.biggest", { name: dbName(top), engine: engineName(top.engine), size: bytes(top.bytes) })}</p>}
          {user.length > 0 && (
            <ul className="db-list">
              {user.map((d) => (
                <Item key={`${d.engine}:${d.path}`} d={d} />
              ))}
            </ul>
          )}
          {system.length > 0 && (
            <details className="tech-details plain-card surface-card">
              <summary>{t("db.system", { n: system.length })}</summary>
              <ul className="db-list">
                {system.map((d) => (
                  <Item key={`${d.engine}:${d.path}`} d={d} />
                ))}
              </ul>
            </details>
          )}
        </>
      )}
    </section>
  );
}
