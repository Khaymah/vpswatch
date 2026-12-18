import { useEffect, useMemo, useRef, useState } from "react";
import { Icon } from "../components/Icon";
import { Markdown } from "../components/chat/Markdown";
import { WatchProposal } from "../components/watch/WatchProposal";
import { ActionProposal } from "../components/actions/ActionProposal";
import { WriteNotice } from "../components/settings/WriteNotice";
import { CHAT_MAX, chatErrorKey, deleteChats, sendChat, useChatAvailable, type ChatEvent } from "../lib/chat";
import { dataOf } from "../lib/feed";
import { useApps, useChat, useChats, useOverview } from "../lib/hooks";
import { Link, useNav } from "../lib/router";
import { useSheets } from "../lib/sheets";
import { useWrite, type WriteState } from "../lib/useWrite";
import { relative } from "../lib/format";
import type { ChatMessage } from "../lib/types";
import { getLang, t, type Key } from "../i18n";

const idOf = (v: string | null): number | null => (v && /^[1-9][0-9]*$/.test(v) ? Number(v) : null);

interface Draft {
  question: string;
  tools: string[];
  text: string;
}

function toolLabel(name: string): string {
  const key = `chat.tool.${name}` as Key;
  const label = t(key);
  return label === key ? name : label;
}

function useAppRef() {
  const apps = dataOf(useApps()) ?? [];
  const { open } = useSheets();
  const byName = useMemo(() => {
    const m = new Map<string, string>();
    for (const a of apps) {
      m.set(a.name.toLowerCase(), a.id);
      m.set(a.id.toLowerCase(), a.id);
      for (const d of a.domains ?? []) m.set(d.name.toLowerCase(), a.id);
    }
    return m;
  }, [apps]);
  const names = useMemo(() => new Map(apps.map((a) => [a.id, a.name])), [apps]);
  return { app: (s: string) => byName.get(s.trim().toLowerCase()) ?? null, onApp: (id: string) => open("app", id), name: (id: string) => names.get(id) ?? null };
}

function useBlock(live: boolean) {
  const ref = useAppRef();
  return (lang: string, text: string) => {
    if (lang === "vpswatch-watch") return <WatchProposal json={text} appName={ref.name} live={live} />;
    if (lang === "vpswatch-action") return <ActionProposal json={text} live={live} />;
    return undefined;
  };
}

function Bubble({ m }: { m: ChatMessage }) {
  const ref = useAppRef();
  const block = useBlock(false);
  if (m.role === "user") {
    return (
      <div className="chat-msg chat-user" dir="auto">
        {m.text}
      </div>
    );
  }
  return (
    <div className="chat-msg chat-bot">
      <Markdown text={m.text} app={ref.app} onApp={ref.onApp} block={block} />
      {(m.tools?.length ?? 0) > 0 && (
        <details className="chat-read">
          <summary>{t("chat.readData")}</summary>
          <div className="chat-steps">
            {[...new Set(m.tools)].map((n) => (
              <span key={n} className="chat-step is-done">
                <Icon name="check" size={13} />
                {toolLabel(n)}
              </span>
            ))}
          </div>
        </details>
      )}
    </div>
  );
}

function Live({ d }: { d: Draft }) {
  const ref = useAppRef();
  const block = useBlock(true);
  const writing = d.text.trim() !== "";
  return (
    <>
      <div className="chat-msg chat-user" dir="auto">
        {d.question}
      </div>
      <div className="chat-msg chat-bot is-live" aria-busy="true">
        <div className="chat-steps" role="status">
          {d.tools.map((n, i) => (
            <span key={i} className={`chat-step ${writing || i < d.tools.length - 1 ? "is-done" : "is-busy"}`}>
              <Icon name={writing || i < d.tools.length - 1 ? "check" : "clock"} size={13} />
              {toolLabel(n)}
            </span>
          ))}
          {!writing && d.tools.length === 0 && <span className="chat-step is-busy">{t("chat.thinkingShort")}</span>}
        </div>
        {writing ? <Markdown text={d.text} app={ref.app} onApp={ref.onApp} block={block} /> : <p className="chat-wait">{t("chat.wait")}</p>}
      </div>
    </>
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

function starters(from: string, hasProblems: boolean, appName: string | null): string[] {
  const out: string[] = [];
  if (appName) out.push(t("chat.q.app", { name: appName }));
  if (hasProblems) out.push(t("chat.q.top"));
  if (from.startsWith("/cpu")) out.push(t("chat.q.spike"));
  if (from.startsWith("/memory")) out.push(t("chat.q.ram"));
  for (const k of ["chat.q.slow", "chat.q.ram", "chat.q.day", "chat.q.unused"] as Key[]) {
    const q = t(k);
    if (!out.includes(q)) out.push(q);
  }
  return out.slice(0, 4);
}

export function Chat() {
  const { loc, navigate } = useNav();
  const params = new URLSearchParams(loc.search);
  const n = idOf(params.get("c"));
  const from = params.get("from") ?? "";
  const available = useChatAvailable();
  const list = dataOf(useChats(true)) ?? [];
  const feed = useChat(n);
  const conv = n === null ? null : (dataOf(feed) ?? null);
  const waiting = n !== null && !conv;
  const overview = dataOf(useOverview());
  const apps = dataOf(useApps()) ?? [];
  const fromApp = /(?:^|\s)app:(\S+)/.exec(from)?.[1];
  const appName = fromApp ? (apps.find((a) => a.id === decodeURIComponent(fromApp))?.name ?? null) : null;
  const w = useWrite();
  const del = useWrite();
  const [text, setText] = useState("");
  const [draft, setDraft] = useState<Draft | null>(null);
  const [confirm, setConfirm] = useState(false);
  const [side, setSide] = useState(false);
  const end = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLTextAreaElement>(null);
  const messages = conv?.messages ?? [];

  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [messages.length, draft?.text, draft?.tools.length]);

  const go = (id: number | null) => {
    w.reset();
    setConfirm(false);
    setSide(false);
    const q = new URLSearchParams();
    if (id !== null) q.set("c", String(id));
    if (from) q.set("from", from);
    const s = q.toString();
    navigate(`/chat${s ? `?${s}` : ""}`, { replace: id !== null && n === null });
  };

  const send = async (raw: string) => {
    const q = raw.trim();
    if (!q || w.busy || waiting || !available) return;
    const live: Draft = { question: q, tools: [], text: "" };
    setDraft(live);
    setText("");
    const on = (e: ChatEvent) => {
      if (e.type === "tool") {
        live.tools = [...live.tools, e.name];
        live.text = "";
      } else live.text += e.text;
      setDraft({ ...live });
    };
    const r = await w.run(sendChat(conv, n, q, from || "/chat", getLang(), on));
    setDraft(null);
    if (r.kind !== "ok") {
      setText(q);
      return;
    }
    if (r.data.conversation_id !== n) go(r.data.conversation_id);
    box.current?.focus();
  };

  const remove = async () => {
    if (n === null) return;
    const r = await del.run(deleteChats(n));
    if (r.kind === "ok") go(null);
  };

  const empty = n === null && !draft;
  return (
    <div className={`page-fit chat-page ${side ? "side-open" : ""}`} onKeyDown={(e) => e.key === "Escape" && side && setSide(false)}>
      {side && <button type="button" className="chat-scrim" aria-label={t("common.close")} onClick={() => setSide(false)} />}
      <aside className="chat-side card edge-light" aria-label={t("chat.historyLabel")}>
        <button type="button" className="btn btn-aurora btn-sm chat-new" disabled={w.busy} onClick={() => go(null)}>
          {t("chat.newBtn")}
        </button>
        {list.length === 0 ? (
          <p className="chat-note">{t("chat.noHistory")}</p>
        ) : (
          <ul className="chat-list">
            {list.map((c) => (
              <li key={c.id}>
                <button type="button" className="chat-list-item" aria-current={c.id === n ? "true" : undefined} disabled={w.busy} onClick={() => go(c.id)}>
                  <span dir="auto">{c.title}</span>
                  <small>{relative(c.updated_at)}</small>
                </button>
              </li>
            ))}
          </ul>
        )}
        <p className="chat-note">{t("chat.kept")}</p>
      </aside>
      <section className="chat-main card edge-light">
        <header className="chat-head">
          <button type="button" className="icon-btn chat-side-btn" aria-expanded={side} aria-label={t("chat.historyLabel")} onClick={() => setSide((v) => !v)}>
            <Icon name="menu" size={16} />
          </button>
          <h2 dir="auto">{conv?.title ?? t("chat.new")}</h2>
          {n !== null && !confirm && (
            <button type="button" className="btn btn-ghost edge-light btn-sm" disabled={w.busy} onClick={() => setConfirm(true)}>
              {t("chat.delete")}
            </button>
          )}
        </header>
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
        <div className="chat-scroll" aria-live="polite">
          {empty && (
            <div className="chat-hello">
              <span className="chat-hello-mark">
                <Icon name="chat" size={26} />
              </span>
              <h3>{t("chat.helloTitle")}</h3>
              <p>{t("chat.note")}</p>
              {available && (
                <div className="chat-starters">
                  {starters(from, (overview?.insights?.length ?? 0) > 0, appName).map((q) => (
                    <button key={q} type="button" className="chat-starter edge-light" dir="auto" onClick={() => void send(q)}>
                      {q}
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}
          {n !== null && feed.status === "loading" && <p className="chat-wait">{t("sheet.loading")}</p>}
          {n !== null && feed.status === "error" && !conv && <p className="notice" data-tone="bad">{t("chat.err.gone")}</p>}
          {messages.map((m, i) => (
            <Bubble key={`${i}:${m.id}`} m={m} />
          ))}
          {draft && <Live d={draft} />}
          <div ref={end} />
        </div>
        <ChatError w={w} />
        {available ? (
          <form
            className="chat-compose"
            onSubmit={(e) => {
              e.preventDefault();
              void send(text);
            }}
          >
            <textarea
              ref={box}
              className="input"
              dir="auto"
              rows={1}
              maxLength={CHAT_MAX}
              aria-label={t("chat.ask")}
              placeholder={t("chat.placeholder")}
              value={text}
              disabled={w.busy || waiting}
              onChange={(e) => {
                w.reset();
                setText(e.target.value);
                e.target.style.height = "auto";
                e.target.style.height = `${Math.min(e.target.scrollHeight, 200)}px`;
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing && window.matchMedia("(hover: hover)").matches) {
                  e.preventDefault();
                  void send(text);
                }
              }}
            />
            <button type="submit" className="btn btn-aurora chat-send" disabled={w.busy || waiting || text.trim() === ""} aria-busy={w.busy} aria-label={t("chat.send")}>
              <Icon name="send" size={18} />
            </button>
          </form>
        ) : (
          <div className="notice" data-tone="warn">
            <p>{t("chat.off")}</p>
            <Link to="/settings" className="btn btn-ghost edge-light btn-sm">
              {t("nav.settings")}
            </Link>
          </div>
        )}
      </section>
    </div>
  );
}
