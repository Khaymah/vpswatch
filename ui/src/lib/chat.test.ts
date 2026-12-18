import { describe, expect, it } from "vitest";
import { chatErrorKey, readChatStream, type ChatEvent } from "./chat";

function stream(chunks: string[]): ReadableStream<Uint8Array> {
  const enc = new TextEncoder();
  return new ReadableStream({
    start(c) {
      for (const ch of chunks) c.enqueue(enc.encode(ch));
      c.close();
    },
  });
}

describe("readChatStream", () => {
  it("passes events in order and returns the result, across split chunks", async () => {
    const events: ChatEvent[] = [];
    const r = await readChatStream(
      stream(['{"event":{"type":"tool","name":"list_apps"}}\n{"ev', 'ent":{"type":"text","text":"مر"}}\n{"event":{"type":"text","text":"حبا"}}\n', '{"result":{"conversation_id":3,"message":{"id":1,"role":"assistant","text":"مرحبا","at":""}}}']),
      (e) => events.push(e),
    );
    expect(events.map((e) => (e.type === "text" ? e.text : e.name)).join("|")).toBe("list_apps|مر|حبا");
    expect(r.kind === "ok" && r.data.conversation_id).toBe(3);
  });

  it("maps a stream error and a stream that stops early", async () => {
    expect(await readChatStream(stream(['{"error":{"kind":"invalid","message":"the hourly limit of chat messages is reached"}}\n']), () => undefined)).toEqual({
      kind: "invalid",
      message: "the hourly limit of chat messages is reached",
    });
    expect(await readChatStream(stream(['{"error":{"kind":"down"}}']), () => undefined)).toEqual({ kind: "down" });
    expect(await readChatStream(stream(['{"event":{"type":"tool","name":"x"}}\n']), () => undefined)).toEqual({ kind: "unsure" });
  });
});

describe("chatErrorKey", () => {
  it("maps chat errors before the shared AI ones", () => {
    expect(chatErrorKey("the hourly limit of chat messages is reached, try again later")).toBe("chat.err.hourly");
    expect(chatErrorKey("another chat answer is still being written, wait for it")).toBe("chat.err.busy");
    expect(chatErrorKey("the AI assistant is turned off in Settings")).toBe("ai.err.off");
    expect(chatErrorKey("not found")).toBe("chat.err.gone");
    expect(chatErrorKey("something else")).toBeNull();
  });
});
