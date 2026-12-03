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
}

export function Card({ title, icon, linkTo, linkLabel, sub, children, className, id }: CardProps) {
  return (
    <section id={id} className={`surface-card card ${className ?? ""}`}>
      <header className="card-head">
        {icon && (
          <span className="icon-well">
            <Icon name={icon} size={15} />
          </span>
        )}
        <h2>{title}</h2>
        <span className="spacer" />
        {sub && <span className="card-sub">{sub}</span>}
        {linkTo && (
          <Link to={linkTo} className="card-link">
            {linkLabel ?? "View all"}
            <Icon name="chevron" size={12} />
          </Link>
        )}
      </header>
      {children}
    </section>
  );
}

interface KpiProps {
  title: string;
  icon: IconName;
  accent: "blue" | "violet" | "amber" | "coral" | "green";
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
