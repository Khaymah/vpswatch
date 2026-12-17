import type { ReactNode } from "react";
import { Icon, type IconName } from "./Icon";
import { Link } from "../lib/router";

interface CardProps {
  title: string;
  icon?: IconName;
  linkTo?: string;
  linkLabel?: string;
  sub?: string;
  children: ReactNode;
  className?: string;
  id?: string;
  accent?: Accent;
  panel?: boolean;
  actions?: ReactNode;
}

type Accent = "blue" | "violet" | "amber" | "coral" | "green";

export function Card({ title, icon, linkTo, linkLabel, sub, children, className, id, accent, panel, actions }: CardProps) {
  return (
    <section id={id} className={`surface-card card ${panel ? "is-panel" : ""} ${className ?? ""}`} data-tint={accent}>
      <header className="card-head">
        {icon && (
          <span className="icon-well">
            <Icon name={icon} size={15} />
          </span>
        )}
        <h2>{title}</h2>
        <span className="spacer" />
        {sub && <span className="card-sub">{sub}</span>}
        {actions}
        {linkTo && (
          <Link to={linkTo} className="card-link">
            {linkLabel ?? ""}
            <Icon name="chevron" size={12} />
          </Link>
        )}
      </header>
      {panel ? <div className="card-body">{children}</div> : children}
    </section>
  );
}

export function Panel(props: Omit<CardProps, "panel">) {
  return <Card {...props} panel />;
}

interface KpiProps {
  title: string;
  icon: IconName;
  accent: Accent;
  children: ReactNode;
}

export function Kpi({ title, icon, accent, children }: KpiProps) {
  return (
    <section className="surface-card card kpi" data-accent={accent}>
      <div className="kpi-title">
        <Icon name={icon} size={22} />
        <h2>{title}</h2>
      </div>
      {children}
    </section>
  );
}
