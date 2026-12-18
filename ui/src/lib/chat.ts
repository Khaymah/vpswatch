import { dataOf, getFeed, refreshFeeds, setFeedData } from "./feed";
import { CHAT_EVERY_MS, CHATS_URL, chatUrl, useSettingsView } from "./hooks";
import type { ChatConversation, ChatMessage, ChatSent } from "./types";
import { postJSON, readWrite, type WriteResult } from "./write";
import { explainErrorKey } from "./report";
import type { Key } from "../i18n";

export const CHAT_TIMEOUT_MS = 215_000;
export const CHAT_MAX = 4000;

export const CHAT_SCOPES = ["summary", "apps", "incidents", "events", "security", "app_errors", "processes"] as const;
export type ChatScope = (typeof CHAT_SCOPES)[number];
export const RISKY_SCOPES: readonly ChatScope[] = ["security", "app_errors", "processes"];
export const DEFAULT_SCOPES: ChatScope[] = CHAT_SCOPES.filter((s) => !RISKY_SCOPES.includes(s));

const CHAT_ERRORS: [string, Key][] = [
  ["limit of chat messages", "chat.err.hourly"],
  ["tool limit", "chat.err.tools"],
  ["still being written", "chat.err.busy"],
  ["history store", "chat.err.store"],
  ["between 1 and 4000", "chat.err.length"],
  ["not found", "chat.err.gone"],
];

export function chatErrorKey(message: string): Key | null {
  const m = message.toLowerCase();
  return CHAT_ERRORS.find(([fragment]) => m.includes(fragment))?.[1] ?? explainErrorKey(message);
}

export type ChatEvent = { type: "tool"; name: string } | { type: "text"; text: string };

type StreamLine = { event?: ChatEvent; result?: ChatSent; error?: { kind: "invalid" | "down"; message?: string } };

export async function readChatStream(body: ReadableStream<Uint8Array>, onEvent: (e: ChatEvent) => void): Promise<WriteResult<ChatSent>> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buf = "";
  const handle = (raw: string): WriteResult<ChatSent> | null => {
    if (raw.trim() === "") return null;
    let line: StreamLine;
    try {
      line = JSON.parse(raw) as StreamLine;
    } catch {
      return { kind: "down" };
    }
    if (line.event) onEvent(line.event);
    if (line.result) return { kind: "ok", data: line.result };
    if (line.error) return line.error.kind === "invalid" ? { kind: "invalid", message: line.error.message ?? "" } : { kind: "down" };
    return null;
  };
  try {
    for (;;) {
      const { done, value } = await reader.read();
      buf += decoder.decode(value, { stream: !done });
      const lines = buf.split("\n");
      buf = lines.pop() ?? "";
      for (const l of lines) {
        const r = handle(l);
        if (r) return r;
      }
      if (done) return handle(buf) ?? { kind: "unsure" };
    }
  } catch {
    return { kind: "unsure" };
  }
}

export async function streamChat(body: unknown, onEvent: (e: ChatEvent) => void): Promise<WriteResult<ChatSent>> {
  let res: Response;
  try {
    res = await fetch("/api/chat/send", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Vpswatch-Write": "1", Accept: "application/x-ndjson, application/json" },
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(CHAT_TIMEOUT_MS),
    });
  } catch (e) {
    return { kind: e instanceof DOMException && e.name === "TimeoutError" ? "unsure" : "down" };
  }
  if (!res.ok || !res.body || !(res.headers.get("Content-Type") ?? "").includes("ndjson")) return readWrite<ChatSent>(res);
  return readChatStream(res.body, onEvent);
}

export async function sendChat(current: ChatConversation | null, id: number | null, text: string, page: string, lang: "ar" | "en", onEvent: (e: ChatEvent) => void) {
  const r = await streamChat({ conversation_id: id ?? 0, text, page, lang }, onEvent);
  if (r.kind === "ok") {
    const now = new Date().toISOString();
    const asked: ChatMessage = { id: 0, role: "user", text, at: now };
    const base: ChatConversation = current ?? { id: r.data.conversation_id, title: text.slice(0, 80), created_at: now, updated_at: now };
    const url = chatUrl(r.data.conversation_id);
    getFeed(url, CHAT_EVERY_MS);
    setFeedData((u) => u === url, { ...base, updated_at: now, messages: [...(base.messages ?? []), asked, r.data.message] });
  }
  refreshFeeds((u) => u === CHATS_URL);
  return r;
}

export function useChatAvailable(): boolean {
  const ai = dataOf(useSettingsView())?.settings.ai;
  return Boolean(ai?.enabled && ai.key_set);
}

export async function deleteChats(id: number | "all") {
  const r = await postJSON<{ deleted: number }>("/api/chat/delete", id === "all" ? { all: true } : { id });
  if (r.kind === "ok") refreshFeeds((u) => u === CHATS_URL);
  return r;
}
