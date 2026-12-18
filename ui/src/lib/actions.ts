import { refreshFeeds } from "./feed";
import { postJSON, type WriteResult } from "./write";
import type { Key } from "../i18n";
import type { ActionItem, ActionPrepared, ActionRecord, ActionsView, ActionVerb } from "./types";

export const ACTIONS_URL = "/api/actions";
export const ACTIONS_EVERY_MS = 60_000;
export const ACTIONS_FILE = "/etc/vpswatch/actions.yaml";
const RUN_TIMEOUT_MS = 115_000;
const ID_RE = /^[a-z0-9][a-z0-9_-]{0,39}$/;

export const VERB_KEY: Record<ActionVerb, Key> = {
  pm2_restart: "actions.verb.pm2_restart",
  unit_restart: "actions.verb.unit_restart",
  nginx_reload: "actions.verb.nginx_reload",
};

export function commandLine(steps: string[][]): string {
  return steps.map((s) => s.join(" ")).join(" && ");
}

export function blockedKey(v: ActionsView): Key | null {
  if (!v.ssh) return "actions.blocked.remote";
  if (v.available) return null;
  switch (v.reason) {
    case "no_file":
      return "actions.blocked.noFile";
    case "invalid":
      return "actions.blocked.invalid";
    case "listener":
      return "actions.blocked.listener";
    case "no_executor":
      return "actions.blocked.noExecutor";
  }
  return "actions.blocked.noExecutor";
}

export function parseActionProposal(json: string): string | null {
  try {
    const v: unknown = JSON.parse(json);
    if (!v || typeof v !== "object" || Array.isArray(v)) return null;
    const keys = Object.keys(v);
    const id = (v as { id?: unknown }).id;
    if (keys.length !== 1 || typeof id !== "string" || !ID_RE.test(id)) return null;
    return id;
  } catch {
    return null;
  }
}

export function findAction(v: ActionsView | undefined, id: string): ActionItem | null {
  return v?.items.find((a) => a.id === id) ?? null;
}

const isActionsData = (url: string) => url.startsWith(ACTIONS_URL) || url.startsWith("/api/events") || url.startsWith("/api/overview");

export const prepareAction = (id: string): Promise<WriteResult<ActionPrepared>> => postJSON<ActionPrepared>("/api/actions/prepare", { id });

export async function runAction(id: string, nonce: string, source: "dashboard" | "chat"): Promise<WriteResult<ActionRecord>> {
  const r = await postJSON<ActionRecord>("/api/actions/run", { id, nonce, source }, RUN_TIMEOUT_MS);
  refreshFeeds(isActionsData);
  return r;
}
