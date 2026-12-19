import type { IconName } from "../components/Icon";
import type { Key } from "../i18n";

export interface NavItem {
  to: string;
  label: Key;
  icon: IconName;
}

export const NAV_MAIN: NavItem[] = [
  { to: "/", label: "nav.home", icon: "dashboard" },
  { to: "/apps", label: "nav.apps", icon: "services" },
  { to: "/security", label: "nav.security", icon: "eye" },
  { to: "/logs", label: "nav.logs", icon: "logs" },
  { to: "/files", label: "nav.files", icon: "files" },
  { to: "/report", label: "nav.report", icon: "load" },
  { to: "/chat", label: "nav.chat", icon: "chat" },
  { to: "/settings", label: "nav.settings", icon: "settings" },
];

export const NAV_TECH: NavItem[] = [
  { to: "/cpu", label: "nav.cpu", icon: "cpu" },
  { to: "/memory", label: "nav.memory", icon: "memory" },
  { to: "/services", label: "nav.services", icon: "disk" },
  { to: "/health", label: "nav.health", icon: "health" },
  { to: "/events", label: "nav.events", icon: "events" },
  { to: "/actions", label: "nav.actions", icon: "load" },
];

export const NAV: NavItem[] = [...NAV_MAIN, ...NAV_TECH];

export function normalize(path: string): string {
  const p = path.length > 1 ? path.replace(/\/+$/, "") : path;
  return p === "" ? "/" : p;
}

export function isTech(path: string): boolean {
  return NAV_TECH.some((n) => n.to === normalize(path));
}

export function groupLink(key: string): string {
  if (key.startsWith("host:")) return `/health?mount=${encodeURIComponent(key.slice(5))}#disks`;
  return `/services?s=service:${encodeURIComponent(key)}`;
}

export function appLink(id: string): string {
  return `/apps?s=app:${encodeURIComponent(id)}`;
}

export function legacyAppPath(search: string): string {
  const id = new URLSearchParams(search).get("id");
  return id ? appLink(id) : "/apps";
}
