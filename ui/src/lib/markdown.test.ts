import { describe, expect, it } from "vitest";
import { parseInline, parseMarkdown } from "./markdown";

describe("parseMarkdown", () => {
  it("reads headings, lists, tables, code and paragraphs", () => {
    const src = [
      "## السبب",
      "المعالج مشغول.",
      "سطر ثانٍ",
      "",
      "- أول",
      "- ثاني",
      "  تكملة",
      "1. خطوة",
      "2. خطوة تانية",
      "",
      "| app | cpu |",
      "|---|---:|",
      "| `api` | 40% |",
      "",
      "```bash",
      "pm2 logs api",
      "```",
      "---",
      "### ملاحظة ##",
    ].join("\n");
    expect(parseMarkdown(src)).toEqual([
      { kind: "heading", level: 2, text: "السبب" },
      { kind: "para", text: "المعالج مشغول.\nسطر ثانٍ" },
      { kind: "list", ordered: false, items: ["أول", "ثاني تكملة"] },
      { kind: "list", ordered: true, items: ["خطوة", "خطوة تانية"] },
      { kind: "table", head: ["app", "cpu"], rows: [["`api`", "40%"]] },
      { kind: "code", text: "pm2 logs api", lang: "bash" },
      { kind: "rule" },
      { kind: "heading", level: 3, text: "ملاحظة" },
    ]);
  });

  it("keeps an unclosed fence and treats a lone pipe line as text", () => {
    expect(parseMarkdown("```\nls -la\n")).toEqual([{ kind: "code", text: "ls -la" }]);
    expect(parseMarkdown("a | b")).toEqual([{ kind: "para", text: "a | b" }]);
    expect(parseMarkdown("")).toEqual([]);
  });
});

describe("parseInline", () => {
  it("splits bold and code spans and leaves markup-like text as text", () => {
    expect(parseInline("run `pm2 ls` **now** <script>")).toEqual([
      { kind: "text", text: "run " },
      { kind: "code", text: "pm2 ls" },
      { kind: "text", text: " " },
      { kind: "bold", text: "now" },
      { kind: "text", text: " <script>" },
    ]);
  });
});
