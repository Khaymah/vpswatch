import type { ReactNode } from "react";
import { Card } from "../Card";
import type { IconName } from "../Icon";

export function SetCard({ title, icon, help, id, note, children }: { title: string; icon: IconName; help: string; id?: string; note?: string; children: ReactNode }) {
  return (
    <Card title={title} icon={icon} className="set-card" id={id}>
      <p className="set-help">{help}</p>
      {note && (
        <p>
          <span className="badge" data-tone="idle">
            {note}
          </span>
        </p>
      )}
      {children}
    </Card>
  );
}
