import { Fragment, type ReactNode } from "react";
import { CopyLine } from "../CopyLine";
import { parseInline, parseMarkdown } from "../../lib/markdown";
import { t } from "../../i18n";

export type AppRef = (name: string) => string | null;

function Inline({ text, app, onApp }: { text: string; app: AppRef; onApp: (id: string) => void }) {
  return (
    <>
      {parseInline(text).map((p, i) => {
        if (p.kind === "bold") return <b key={i}>{p.text}</b>;
        if (p.kind === "text") return p.text;
        const id = app(p.text);
        return id ? (
          <button key={i} type="button" className="md-app" dir="ltr" title={t("chat.openApp", { name: p.text })} onClick={() => onApp(id)}>
            {p.text}
          </button>
        ) : (
          <code key={i} className="md-code" dir="ltr">
            {p.text}
          </code>
        );
      })}
    </>
  );
}

export function Markdown({ text, app, onApp, block }: { text: string; app: AppRef; onApp: (id: string) => void; block?: (lang: string, text: string) => ReactNode | undefined }) {
  const inline = (s: string) => <Inline text={s} app={app} onApp={onApp} />;
  return (
    <div className="md" dir="auto">
      {parseMarkdown(text).map((b, i) => {
        switch (b.kind) {
          case "heading":
            return b.level === 2 ? <h3 key={i}>{inline(b.text)}</h3> : <h4 key={i}>{inline(b.text)}</h4>;
          case "para":
            return <p key={i}>{inline(b.text)}</p>;
          case "list": {
            const items = b.items.map((it, j) => <li key={j}>{inline(it)}</li>);
            return b.ordered ? <ol key={i}>{items}</ol> : <ul key={i}>{items}</ul>;
          }
          case "table":
            return (
              <div key={i} className="md-table">
                <table>
                  <thead>
                    <tr>
                      {b.head.map((h, j) => (
                        <th key={j}>{inline(h)}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {b.rows.map((r, j) => (
                      <tr key={j}>
                        {r.map((c, k) => (
                          <td key={k}>{inline(c)}</td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            );
          case "code": {
            const special = b.lang ? block?.(b.lang, b.text) : undefined;
            if (special !== undefined) return <Fragment key={i}>{special}</Fragment>;
            return (
              <div key={i} className="chat-cmd">
                <span className="chat-cmd-note">{t("chat.suggested")}</span>
                <CopyLine text={b.text} />
              </div>
            );
          }
          case "rule":
            return <hr key={i} />;
        }
      })}
    </div>
  );
}
