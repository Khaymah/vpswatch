import type { IconName } from "../components/Icon";

export interface NavItem {
  to: string;
  label: string;
  icon: IconName;
  soon?: boolean;
}

export const NAV: NavItem[] = [
  { to: "/", label: "Dashboard", icon: "dashboard" },
  { to: "/cpu", label: "CPU Forensics", icon: "cpu" },
  { to: "/memory", label: "Memory", icon: "memory" },
  { to: "/services", label: "Services", icon: "services", soon: true },
  { to: "/health", label: "System Health", icon: "health", soon: true },
  { to: "/files", label: "File Audit", icon: "files", soon: true },
  { to: "/events", label: "Events", icon: "events", soon: true },
  { to: "/settings", label: "Settings", icon: "settings", soon: true },
];

export function normalize(path: string): string {
  const p = path.length > 1 ? path.replace(/\/+$/, "") : path;
  return p === "" ? "/" : p;
}
