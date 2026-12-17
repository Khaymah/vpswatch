import { describe, expect, it } from "vitest";
import { parseSheets, pushSheet, sheetHref, sheetSearch } from "./sheets";

describe("parseSheets", () => {
  it("reads the stack in order and keeps ids with delimiters intact", () => {
    expect(parseSheets("?s=service:cron.service,app:a%2Cb%3Ac")).toEqual([
      { kind: "service", id: "cron.service" },
      { kind: "app", id: "a,b:c" },
    ]);
  });

  it("skips malformed entries and keeps only the newest three", () => {
    expect(parseSheets("?key=x&s=:x,Bad:y,app:,app:%E0,spike:1")).toEqual([{ kind: "spike", id: "1" }]);
    expect(parseSheets("?s=a:1,a:2,a:3,a:4").map((r) => r.id)).toEqual(["2", "3", "4"]);
    expect(parseSheets("?sort=cpu")).toEqual([]);
  });
});

describe("sheetSearch", () => {
  it("replaces only the stack and leaves other parameters alone", () => {
    expect(sheetSearch("?range=1h&s=app:x", [{ kind: "service", id: "a b" }])).toBe("?range=1h&s=service:a%20b");
    expect(sheetSearch("?s=app:x&range=1h", [])).toBe("?range=1h");
    expect(sheetSearch("?s=app:x", [])).toBe("");
  });

  it("round-trips through parseSheets", () => {
    const list = [{ kind: "app", id: "/srv/a,b" }, { kind: "service", id: "x:y" }];
    expect(parseSheets(sheetSearch("", list))).toEqual(list);
  });
});

describe("pushSheet", () => {
  it("ignores reopening the top sheet and drops the oldest past three", () => {
    const a = { kind: "app", id: "a" };
    expect(pushSheet([a], a)).toEqual([a]);
    const full = [a, { kind: "app", id: "b" }, { kind: "app", id: "c" }];
    expect(pushSheet(full, { kind: "app", id: "d" }).map((r) => r.id)).toEqual(["b", "c", "d"]);
  });
});

describe("sheetHref", () => {
  it("links a page with one sheet open", () => {
    expect(sheetHref("/services", { kind: "service", id: "nginx.service" })).toBe("/services?s=service:nginx.service");
  });
});
