export type Inline = { kind: "text" | "bold" | "code"; text: string };

export type MdBlock =
  | { kind: "heading"; level: 2 | 3; text: string }
  | { kind: "para"; text: string }
  | { kind: "list"; ordered: boolean; items: string[] }
  | { kind: "table"; head: string[]; rows: string[][] }
  | { kind: "code"; text: string; lang?: string }
  | { kind: "rule" };

const FENCE = /^\s*```\s*([\w-]*)/;
const HEADING = /^(#{1,6})\s+(.*)$/;
const BULLET = /^\s*[-*•]\s+(.*)$/;
const NUMBER = /^\s*\d+[.)]\s+(.*)$/;
const RULE = /^\s*(?:-{3,}|\*{3,}|_{3,})\s*$/;
const ROW = /^\s*\|.*\|\s*$/;
const DIVIDER = /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/;

const cells = (line: string): string[] =>
  line
    .trim()
    .replace(/^\||\|$/g, "")
    .split("|")
    .map((c) => c.trim());

export function parseMarkdown(src: string): MdBlock[] {
  const lines = src.replace(/\r\n?/g, "\n").split("\n");
  const out: MdBlock[] = [];
  let para: string[] = [];
  const flush = () => {
    if (para.length > 0) out.push({ kind: "para", text: para.join("\n") });
    para = [];
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]!;
    const fence = FENCE.exec(line);
    if (fence) {
      flush();
      const lang = fence[1];
      const body: string[] = [];
      while (++i < lines.length && !FENCE.test(lines[i]!)) body.push(lines[i]!);
      const text = body.join("\n").replace(/\n+$/, "");
      if (text.trim() !== "") out.push(lang ? { kind: "code", text, lang } : { kind: "code", text });
      continue;
    }
    if (line.trim() === "") {
      flush();
      continue;
    }
    const h = HEADING.exec(line);
    if (h) {
      flush();
      out.push({ kind: "heading", level: h[1]!.length <= 2 ? 2 : 3, text: h[2]!.replace(/\s*#+\s*$/, "") });
      continue;
    }
    if (RULE.test(line)) {
      flush();
      out.push({ kind: "rule" });
      continue;
    }
    if (ROW.test(line) && i + 1 < lines.length && DIVIDER.test(lines[i + 1]!)) {
      flush();
      const head = cells(line);
      const rows: string[][] = [];
      i += 1;
      while (i + 1 < lines.length && ROW.test(lines[i + 1]!)) rows.push(cells(lines[++i]!));
      out.push({ kind: "table", head, rows });
      continue;
    }
    const b = BULLET.exec(line) ?? NUMBER.exec(line);
    if (b) {
      flush();
      const ordered = !BULLET.test(line);
      const items = [b[1]!];
      while (i + 1 < lines.length) {
        const next = lines[i + 1]!;
        const m = ordered ? NUMBER.exec(next) : BULLET.exec(next);
        if (m) {
          items.push(m[1]!);
          i++;
        } else if (/^\s{2,}\S/.test(next) && !FENCE.test(next)) {
          items[items.length - 1] += ` ${next.trim()}`;
          i++;
        } else break;
      }
      out.push({ kind: "list", ordered, items });
      continue;
    }
    para.push(line);
  }
  flush();
  return out;
}

export function parseInline(text: string): Inline[] {
  const out: Inline[] = [];
  const re = /`([^`\n]+)`|\*\*([^*\n]+)\*\*/g;
  let at = 0;
  for (const m of text.matchAll(re)) {
    if (m.index > at) out.push({ kind: "text", text: text.slice(at, m.index) });
    out.push(m[1] !== undefined ? { kind: "code", text: m[1] } : { kind: "bold", text: m[2]! });
    at = m.index + m[0].length;
  }
  if (at < text.length) out.push({ kind: "text", text: text.slice(at) });
  return out;
}
