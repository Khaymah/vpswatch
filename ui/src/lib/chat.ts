import { getFeed, refreshFeeds, setFeedData } from "./feed";
import { CHAT_EVERY_MS, CHATS_URL, chatUrl } from "./hooks";
import type { ChatConversation, ChatMessage, ChatSent } from "./types";
import { postJSON } from "./write";
import { explainErrorKey } from "./report";
import type { Key } from "../i18n";

export const CHAT_TIMEOUT_MS = 215_000;
export const CHAT_MAX = 4000;

export const CHAT_SCOPES = ["summary", "apps", "incidents", "events", "security", "app_errors", "processes"] as const;
export type ChatScope = (typeof CHAT_SCOPES)[number];
export const RISKY_SCOPES: readonly ChatScope[] = ["security", "app_errors", "processes"];
export const DEFAULT_SCOPES: ChatScope[] = CHAT_SCOPES.filter((s) => !RISKY_SCOPES.includes(s));

export type ChatBlock = { kind: "text"; text: string } | { kind: "code"; text: string };

export function chatBlocks(text: string): ChatBlock[] {
  const out: ChatBlock[] = [];
  const parts = text.split(/^```[^\n]*\n?/m);
  parts.forEach((part, i) => {
    const body = i % 2 === 1 ? part.replace(/\n+$/, "") : part.trim();
    if (body.trim() === "") return;
    out.push({ kind: i % 2 === 1 ? "code" : "text", text: body });
  });
  return out;
}

const CHAT_ERRORS: [string, Key][] = [
  ["limit of chat messages", "chat.err.hourly"],
  ["tool limit", "chat.err.tools"],
  ["history store", "chat.err.store"],
  ["between 1 and 4000", "chat.err.length"],
  ["not found", "chat.err.gone"],
];

export function chatErrorKey(message: string): Key | null {
  const m = message.toLowerCase();
  return CHAT_ERRORS.find(([fragment]) => m.includes(fragment))?.[1] ?? explainErrorKey(message);
}

export async function sendChat(current: ChatConversation | null, text: string, page: string, lang: "ar" | "en") {
  const r = await postJSON<ChatSent>("/api/chat/send", { conversation_id: current?.id ?? 0, text, page, lang }, CHAT_TIMEOUT_MS);
  if (r.kind === "ok") {
    const now = new Date().toISOString();
    const asked: ChatMessage = { id: 0, role: "user", text, at: now };
    const base: ChatConversation = current ?? { id: r.data.conversation_id, title: text.slice(0, 80), created_at: now, updated_at: now };
    const url = chatUrl(r.data.conversation_id);
    getFeed(url, CHAT_EVERY_MS);
    setFeedData((u) => u === url, { ...base, updated_at: now, messages: [...(base.messages ?? []), asked, r.data.message] });
    refreshFeeds((u) => u === CHATS_URL);
  }
  return r;
}

export async function deleteChats(id: number | "all") {
  const r = await postJSON<{ deleted: number }>("/api/chat/delete", id === "all" ? { all: true } : { id });
  if (r.kind === "ok") refreshFeeds((u) => u === CHATS_URL);
  return r;
}
