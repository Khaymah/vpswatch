import { describe, expect, it } from "vitest";
import { cliNote, serverNote } from "./versions";

describe("serverNote", () => {
  it("is current without a recorded state or when the agent already runs the latest", () => {
    expect(serverNote("v0.5.0-rc.8", undefined)).toEqual({ kind: "current" });
    expect(serverNote("v0.5.0-rc.9", { checked_at: "", latest: "v0.5.0-rc.9", installed: "v0.5.0-rc.9" })).toEqual({ kind: "current" });
  });

  it("reports a newer release, a rolled back one and a disabled channel", () => {
    expect(serverNote("v0.5.0-rc.8", { checked_at: "", latest: "v0.5.0-rc.9" })).toEqual({ kind: "available", version: "v0.5.0-rc.9" });
    expect(serverNote("v0.5.0-rc.8", { checked_at: "", latest: "v0.5.0-rc.9", failed: "v0.5.0-rc.9" })).toEqual({ kind: "failed", version: "v0.5.0-rc.9" });
    expect(serverNote("v0.5.0-rc.8", { checked_at: "", channel: "off" })).toEqual({ kind: "off" });
  });
});

describe("cliNote", () => {
  it("prefers an installed release waiting for the next launch over an available one", () => {
    expect(cliNote({ version: "v0.5.0-rc.8", latest: "v0.5.0-rc.9", installed: "v0.5.0-rc.9", checked_at: "" })).toEqual({ kind: "installed", version: "v0.5.0-rc.9" });
    expect(cliNote({ version: "v0.5.0-rc.8", latest: "v0.5.0-rc.9", checked_at: "" })).toEqual({ kind: "available", version: "v0.5.0-rc.9" });
    expect(cliNote({ version: "v0.5.0-rc.9", latest: "v0.5.0-rc.9", installed: "v0.5.0-rc.9", checked_at: "" })).toEqual({ kind: "current" });
  });
});
