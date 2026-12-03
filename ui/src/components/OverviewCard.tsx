import { Card } from "./Card";
import { Icon, type IconName } from "./Icon";
import { LevelBadge } from "./Parts";
import { signalValue } from "../lib/metrics";
import type { Live, SignalName } from "../lib/types";

const META: Record<SignalName, { label: string; icon: IconName }> = {
  cpu: { label: "CPU", icon: "cpu" },
  memory: { label: "Memory", icon: "memory" },
  disk: { label: "Disk", icon: "disk" },
  network: { label: "Network", icon: "network" },
  load: { label: "Load average", icon: "load" },
  steal: { label: "CPU steal", icon: "pressure" },
};

export function OverviewCard({ live }: { live: Live }) {
  const status = live.status ?? [];
  return (
    <Card title="Overview" icon="health" linkTo="/health" linkLabel="System Health">
      {status.length === 0 ? (
        <div className="state">
          <strong>No status yet</strong>
          <span>The agent has not reported signal levels. They appear after the first collection.</span>
        </div>
      ) : (
        <div className="list">
          {status.map((s) => {
            const m = META[s.signal] ?? { label: s.signal, icon: "health" as IconName };
            return (
              <div className="row row-signal" key={s.signal} title={s.detail}>
                <span className="icon-well"><Icon name={m.icon} size={15} /></span>
                <div className="row-main">
                  <span className="row-title">{m.label}</span>
                  <span className="row-meta">{s.detail || "No detail"}</span>
                </div>
                <div className="row-end">
                  <span className="row-val num">{s.level === "unknown" && s.signal !== "network" ? "–" : signalValue(s.unit, s.value)}</span>
                  {s.signal === "network" && s.level === "unknown" ? <span className="badge" data-tone="plain">info</span> : <LevelBadge level={s.level} />}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </Card>
  );
}
