import { useEffect, useRef, useState } from "react";
import { CopyLine } from "../CopyLine";
import { WriteNotice } from "../settings/WriteNotice";
import { CHAT_MAX, chatBlocks, chatErrorKey, deleteChats, sendChat } from "../../lib/chat";
import { dataOf } from "../../lib/feed";
import { useChat, useChats, useSettingsView } from "../../lib/hooks";
import { useNav } from "../../lib/router";
import { useSheets } from "../../lib/sheets";
import { useWrite, type WriteState } from "../../lib/useWrite";
import { relative } from "../../lib/format";
import type { ChatMessage } from "../../lib/types";
import { getLang, t } from "../../i18n";

const chatId = (id: string): number | null => (/^[1-9][0-9]*$/.test(id) ? Number(id) : null);

export function useChatAvailable(): boolean {
  const ai = dataOf(useSettingsView())?.settings.ai;
  return Boolean(ai?.enabled && ai.key_set);
}

export function ChatTitle({ id }: { id: string }) {
  const n = chatId(id);
  const list = dataOf(useChats(n !== null)) ?? [];
  const found = list.find((c) => c.id === n);
  return <>{found ? found.title : t("chat.new")}</>;
}

function Inline({ text }: { text: string }) {
  return (
    <>
      {text.split(/\*\*(.+?)\*\*/g).map((part, i) => (i % 2 === 1 ? <b key={i}>{part}</b> : part))}
    </>
  );
}

function Message({ m }: { m: ChatMessage }) {
  if (m.role === "user") {
    return (
      <div className="chat-msg chat-user" dir="auto">
        {m.text}
      </div>
    );
  }
  return (
    <div className="chat-msg chat-bot">
      <div className="explain-body" dir="auto">
        {chatBlocks(m.text).map((b, i) =>
          b.kind === "code" ? (
            <div key={i} className="chat-cmd">
              <span className="chat-cmd-note">{t("chat.suggested")}</span>
              <CopyLine text={b.text} />
            </div>
          ) : (
            <p key={i}>
              <Inline text={b.text} />
            </p>
          ),
        )}
      </div>
      {(m.tools?.length ?? 0) > 0 && (
        <details className="tech-details">
          <summary>{t("chat.readData")}</summary>
          <p className="insight-id mono" dir="ltr">
            {[...new Set(m.tools)].join(" · ")}
            {m.model ? ` · ${m.model}` : ""}
          </p>
        </details>
      )}
    </div>
  );
}

function ChatError({ w }: { w: WriteState }) {
  const fail = w.fail;
  if (!fail) return null;
  const key = fail.kind === "invalid" ? chatErrorKey(fail.message) : null;
  if (!key) return <WriteNotice fail={fail} />;
  return (
    <div className="notice" data-tone="bad" role="alert">
      <p>{t(key)}</p>
    </div>
  );
}

function History({ current, onPick }: { current: number | null; onPick: (id: string) => void }) {
  const list = dataOf(useChats(true)) ?? [];
  if (list.length === 0) return null;
  return (
    <details className="chat-history">
      <summary>{t("chat.history", { n: list.length })}</summary>
      <ul>
        {list.map((c) => (
          <li key={c.id}>
            <button type="button" className="chat-history-item" aria-current={c.id === current || undefined} onClick={() => onPick(String(c.id))}>
              <span dir="auto">{c.title}</span>
              <small>{relative(c.updated_at)}</small>
            </button>
          </li>
        ))}
      </ul>
    </details>
  );
}

export function ChatSheet({ id }: { id: string }) {
  const n = chatId(id);
  const feed = useChat(n);
  const conv = n === null ? null : (dataOf(feed) ?? null);
  const { loc } = useNav();
  const { stack, replace, truncate } = useSheets();
  const available = useChatAvailable();
  const w = useWrite();
  const del = useWrite();
  const [text, setText] = useState("");
  const [asked, setAsked] = useState("");
  const [confirm, setConfirm] = useState(false);
  const end = useRef<HTMLDivElement>(null);
  const messages = conv?.messages ?? [];
  const waiting = n !== null && !conv;

  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [messages.length, asked]);

  const swap = (to: string) => {
    w.reset();
    replace([...stack.slice(0, -1), { kind: "chat", id: to }]);
  };
  const page = [loc.path, ...stack.filter((s) => s.kind !== "chat").map((s) => `${s.kind}:${s.id}`)].join(" ");
  const send = async () => {
    const q = text.trim();
    if (!q || w.busy || waiting) return;
    setAsked(q);
    const r = await w.run(sendChat(conv, q, page, getLang()));
    setAsked("");
    if (r.kind !== "ok") return;
    setText("");
    if (r.data.conversation_id !== n) swap(String(r.data.conversation_id));
  };
  const remove = async () => {
    if (n === null) return;
    const r = await del.run(deleteChats(n));
    if (r.kind === "ok") truncate(stack.length - 1);
  };

  return (
    <div className="chat">
      <div className="btn-row chat-top">
        {n !== null && (
          <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={() => swap("new")}>
            {t("chat.newBtn")}
          </button>
        )}
        {n !== null && !confirm && (
          <button type="button" className="btn btn-danger edge-light btn-sm" onClick={() => setConfirm(true)}>
            {t("chat.delete")}
          </button>
        )}
      </div>
      {confirm && (
        <div className="notice" data-tone="warn" role="alertdialog" aria-label={t("chat.delete")}>
          <p>{t("chat.deleteBody")}</p>
          <div className="btn-row">
            <button type="button" className="btn btn-danger edge-light btn-sm" disabled={del.busy} onClick={() => void remove()}>
              {t("chat.deleteYes")}
            </button>
            <button type="button" className="btn btn-ghost edge-light btn-sm" onClick={() => setConfirm(false)}>
              {t("common.cancel")}
            </button>
          </div>
          <ChatError w={del} />
        </div>
      )}
      <History current={n} onPick={swap} />
      <p className="chat-note">{t("chat.note")}</p>
      {n !== null && feed.status === "loading" && <p className="explain-busy">{t("sheet.loading")}</p>}
      {n !== null && feed.status === "error" && !conv && <p className="notice" data-tone="bad">{t("chat.err.gone")}</p>}
      <div className="chat-log" aria-live="polite">
        {messages.map((m, i) => (
          <Message key={`${i}:${m.id}`} m={m} />
        ))}
        {asked && (
          <>
            <div className="chat-msg chat-user" dir="auto">
              {asked}
            </div>
            <p className="explain-busy" role="status">
              {t("chat.thinking")}
            </p>
          </>
        )}
        <div ref={end} />
      </div>
      <ChatError w={w} />
      {available ? (
        <form
          className="chat-form"
          onSubmit={(e) => {
            e.preventDefault();
            void send();
          }}
        >
          <textarea
            className="input"
            dir="auto"
            rows={3}
            maxLength={CHAT_MAX}
            aria-label={t("chat.ask")}
            placeholder={t("chat.placeholder")}
            value={text}
            disabled={w.busy || waiting}
            onChange={(e) => {
              w.reset();
              setText(e.target.value);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                void send();
              }
            }}
          />
          <button type="submit" className="btn btn-aurora btn-sm" disabled={w.busy || waiting || text.trim() === ""} aria-busy={w.busy}>
            {w.busy ? t("chat.sending") : t("chat.send")}
          </button>
        </form>
      ) : (
        <p className="notice" data-tone="warn">
          {t("chat.off")}
        </p>
      )}
    </div>
  );
}
