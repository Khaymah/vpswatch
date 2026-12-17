import type { UpdateState } from "./types";
import type { CLIStatus } from "./opener";

export type VersionNote =
  | { kind: "current" }
  | { kind: "available"; version: string }
  | { kind: "installed"; version: string }
  | { kind: "failed"; version: string }
  | { kind: "off" };

export function serverNote(version: string, u: UpdateState | undefined): VersionNote {
  if (!u) return { kind: "current" };
  if (u.channel === "off") return { kind: "off" };
  if (u.failed && u.failed === u.latest) return { kind: "failed", version: u.failed };
  if (u.latest && u.latest !== version) return { kind: "available", version: u.latest };
  return { kind: "current" };
}

export function cliNote(s: CLIStatus): VersionNote {
  if (s.installed && s.installed !== s.version) return { kind: "installed", version: s.installed };
  if (s.latest && s.latest !== s.version) return { kind: "available", version: s.latest };
  return { kind: "current" };
}
