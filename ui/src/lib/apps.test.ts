import { describe, expect, it } from "vitest";
import apps from "../../fixtures/apps.json";
import overview from "../../fixtures/overview.json";
import { matchesFilter, matchesQuery } from "./apps";
import { attentionInsights, cleanupInsights, infoInsights, insightsForApp } from "./insights";
import type { App, Insight } from "./types";

const list = apps as unknown as App[];
const insights = overview.insights as unknown as Insight[];
const names = (xs: App[]) => xs.map((a) => a.name).sort();

describe("app filters", () => {
  it("running", () => {
    expect(matchesFilter(list.find((a) => a.name === "shop-api")!, "running")).toBe(true);
    expect(names(list.filter((a) => matchesFilter(a, "running")))).not.toContain("old-api");
  });
  it("stopped includes failed units", () => {
    expect(names(list.filter((a) => matchesFilter(a, "stopped")))).toEqual(["backup", "old-api"]);
  });
  it("sites without an app are broken sites only", () => {
    expect(names(list.filter((a) => matchesFilter(a, "broken")))).toEqual(["ghost.example.com", "old.example.com"]);
  });
  it("unused", () => {
    expect(names(list.filter((a) => matchesFilter(a, "unused")))).toEqual(["blog"]);
  });
  it("all keeps everything", () => {
    expect(list.filter((a) => matchesFilter(a, "all"))).toHaveLength(list.length);
  });
});

describe("app search", () => {
  it("matches by name", () => {
    expect(names(list.filter((a) => matchesQuery(a, "SHOP")))).toEqual(["shop-api"]);
  });
  it("matches by domain", () => {
    expect(names(list.filter((a) => matchesQuery(a, "crm.example")))).toEqual(["crm"]);
  });
  it("empty query matches all and tolerates spaces", () => {
    expect(list.filter((a) => matchesQuery(a, "  "))).toHaveLength(list.length);
    expect(list.filter((a) => matchesQuery(a, "zzz"))).toHaveLength(0);
  });
  it("copes with apps that have no domains", () => {
    const bare = { ...list[0]!, domains: null } as App;
    expect(matchesQuery(bare, "nothing")).toBe(false);
  });
});

describe("insight helpers", () => {
  it("splits attention from information, keeping the given order", () => {
    expect(attentionInsights(insights).map((i) => i.id)).toEqual(["broken_sites", "failed_units", "disk_filling", "memory_leak:shop-api", "stopped_apps", "pressure:memory"]);
    expect(infoInsights(insights).map((i) => i.id)).toEqual(["unused_apps", "disk_waste"]);
  });
  it("finds what can be freed", () => {
    expect(cleanupInsights(insights).map((i) => i.id)).toEqual(["disk_filling", "unused_apps", "disk_waste"]);
  });
  it("maps insights to the app they mention", () => {
    expect(insightsForApp(insights, "pm2:www:shop-api").map((i) => i.id)).toEqual(["memory_leak:shop-api"]);
    expect(insightsForApp(insights, "pm2:www:old-api").map((i) => i.id)).toEqual(["stopped_apps"]);
    expect(insightsForApp(insights, "missing")).toEqual([]);
  });
  it("tolerates insights without items", () => {
    const bare = [{ ...insights[0]!, items: null }] as Insight[];
    expect(insightsForApp(bare, "x")).toEqual([]);
  });
});
