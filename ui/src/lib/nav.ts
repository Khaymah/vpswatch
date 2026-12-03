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
  { to: "/services", label: "Services", icon: "services" },
  { to: "/health", label: "System Health", icon: "health" },
  { to: "/files", label: "File Audit", icon: "files" },
  { to: "/events", label: "Events", icon: "events" },
  { to: "/settings", label: "Settings", icon: "settings" },
];

export function normalize(path: string): string {
  const p = path.length > 1 ? path.replace(/\/+$/, "") : path;
  return p === "" ? "/" : p;
}

export function groupLink(key: string): string {
  if (key.startsWith("host:")) return `/health?mount=${encodeURIComponent(key.slice(5))}#disks`;
  return `/services?key=${encodeURIComponent(key)}`;
}
