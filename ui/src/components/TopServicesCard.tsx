import { useState } from "react";
import { Card } from "./Card";
import { KindTag, Track } from "./Parts";
import { Link } from "../lib/router";
import { bytes, pct } from "../lib/format";
import type { Live } from "../lib/types";

type By = "cpu" | "mem";

export function TopServicesCard({ live }: { live: Live }) {
  const [by, setBy] = useState<By>("cpu");
  const groups = [...(live.groups ?? [])].sort((a, b) => (by === "cpu" ? b.cpu_pct - a.cpu_pct : b.mem.anon_bytes - a.mem.anon_bytes)).slice(0, 5);
  const max = Math.max(1e-9, ...groups.map((g) => (by === "cpu" ? g.cpu_pct : g.mem.anon_bytes)));
  return (
    <Card title="Top services" icon="services" linkTo="/services" linkLabel="All services">
      <div className="seg" role="group" aria-label="Rank services by" style={{ alignSelf: "flex-start" }}>
        <button type="button" className="seg-btn" aria-pressed={by === "cpu"} onClick={() => setBy("cpu")}>CPU</button>
        <button type="button" className="seg-btn" aria-pressed={by === "mem"} onClick={() => setBy("mem")}>Memory</button>
      </div>
      {groups.length === 0 ? (
        <div className="state">
          <strong>No services detected</strong>
          <span>The agent has not grouped any processes yet.</span>
        </div>
      ) : (
        <div className="table-wrap">
          <table className="table" style={{ minWidth: 520 }}>
            <thead>
              <tr>
                <th>Service</th>
                <th>Type</th>
                <th className="r">CPU</th>
                <th className="r">Anon memory</th>
                <th>Relative</th>
              </tr>
            </thead>
            <tbody>
              {groups.map((g) => (
                <tr key={g.key}>
                  <td className="cell-key" title={g.key}>
                    <Link to={`/services?key=${encodeURIComponent(g.key)}`} className="inline-link">{g.key}</Link>
                  </td>
                  <td><KindTag kind={g.kind} /></td>
                  <td className="r num">{pct(g.cpu_pct)}</td>
                  <td className="r num">{bytes(g.mem.anon_bytes)}</td>
                  <td style={{ minWidth: 90 }}>
                    <Track value={((by === "cpu" ? g.cpu_pct : g.mem.anon_bytes) / max) * 100} color={by === "cpu" ? "var(--cat-cpu)" : "var(--cat-mem)"} label={`${g.key} ${by === "cpu" ? pct(g.cpu_pct) : bytes(g.mem.anon_bytes)}`} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}
