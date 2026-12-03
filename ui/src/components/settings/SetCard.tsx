import type { ReactNode } from "react";
import { Card } from "../Card";
import type { IconName } from "../Icon";

export function SetCard({ title, icon, help, id, children }: { title: string; icon: IconName; help: string; id?: string; children: ReactNode }) {
  return (
    <Card title={title} icon={icon} className="set-card" id={id}>
      <p className="set-help">{help}</p>
      {children}
    </Card>
  );
}
