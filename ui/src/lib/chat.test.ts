import { describe, expect, it } from "vitest";
import { chatBlocks, chatErrorKey } from "./chat";

describe("chatBlocks", () => {
  it("splits fenced commands from the prose", () => {
    const text = "The disk is full.\n\n```bash\nsudo du -sh /var/log\n```\n\nThen check again.";
    expect(chatBlocks(text)).toEqual([
      { kind: "text", text: "The disk is full." },
      { kind: "code", text: "sudo du -sh /var/log" },
      { kind: "text", text: "Then check again." },
    ]);
  });

  it("keeps an unclosed fence as code and drops empty parts", () => {
    expect(chatBlocks("```\nls\n")).toEqual([{ kind: "code", text: "ls" }]);
    expect(chatBlocks("")).toEqual([]);
  });
});

describe("chatErrorKey", () => {
  it("maps chat errors before the shared AI ones", () => {
    expect(chatErrorKey("the hourly limit of chat messages is reached, try again later")).toBe("chat.err.hourly");
    expect(chatErrorKey("the AI assistant is turned off in Settings")).toBe("ai.err.off");
    expect(chatErrorKey("not found")).toBe("chat.err.gone");
    expect(chatErrorKey("something else")).toBeNull();
  });
});
