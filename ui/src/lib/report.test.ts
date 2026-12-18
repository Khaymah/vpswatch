import { describe, expect, it } from "vitest";
import { barWidth, explainErrorKey, isUnassigned, paragraphs, projectLabel, showProjects } from "./report";
import { AI_DEFAULT_MODEL, aiDraft, buildAI, clearKey, buildNotify, notifyDraft } from "./settingsBuild";
import type { SettingsData, ShareRow } from "./types";

const FAKE_KEY = "sk-ant-" + "x".repeat(30);

const row = (name: string, over: Partial<ShareRow> = {}): ShareRow => ({
  id: name,
  name,
  project: name,
  apps: 1,
  avg_cpu_pct: 0,
  cpu_share_pct: 0,
  avg_mem_bytes: 0,
  mem_share_pct: 0,
  disk_bytes: 0,
  disk_share_pct: 0,
  requests: 0,
  traffic_share_pct: 0,
  share_pct: 0,
  ...over,
});

const base = (over: Partial<SettingsData["ai"]> = {}): SettingsData => ({
  language: "ar",
  onboarded: true,
  spike: { threshold_pct: 80, min_pct: 50, delta_pct: 30, hysteresis_pct: 10, sustain_ns: 5e9, recover_ns: 10e9 },
  alerts: { min_severity: "warning", cooldown_ns: 30 * 60e9, max_per_hour: 20, channels: null, digest: { enabled: false, weekday: 0, hour: 9 } },
  files: { extra_roots: null, watch_paths: null, audit_every_ns: 6 * 3600e9 },
  inventory: { panel: "auto", nginx_conf_dirs: null },
  insights: { unused_after_days: 14, ignored: null },
  projects: null,
  watches: null,
  update: { channel: "auto" },
  checks: { sites: true, backup_dirs: null },
  ai: { enabled: true, model: "claude-opus-5-5", private_paths: ["/srv/acme"], chat_scopes: ["summary"], key_set: true, ...over },
});

describe("report rows", () => {
  it("labels a project with an empty name as unassigned", () => {
    expect(isUnassigned("  ")).toBe(true);
    expect(projectLabel("", "none")).toBe("none");
    expect(projectLabel(" Acme ", "none")).toBe("Acme");
  });

  it("shows the projects table only for several rows or a named project", () => {
    expect(showProjects([])).toBe(false);
    expect(showProjects([row("")])).toBe(false);
    expect(showProjects([row("Acme")])).toBe(true);
    expect(showProjects([row(""), row("")])).toBe(true);
  });

  it("keeps a visible sliver for a tiny share and caps at the full bar", () => {
    expect(barWidth(0)).toBe(0);
    expect(barWidth(0.2)).toBe(2);
    expect(barWidth(140)).toBe(100);
  });
});

describe("explain errors", () => {
  it("maps the known server messages to translation keys", () => {
    expect(explainErrorKey("AI explanations are turned off in Settings")).toBe("ai.err.off");
    expect(explainErrorKey("add your API key in Settings first")).toBe("ai.err.noKey");
    expect(explainErrorKey("the hourly limit of explanations is reached, try again later")).toBe("ai.err.hourly");
    expect(explainErrorKey("the API key was rejected")).toBe("ai.err.keyRejected");
    expect(explainErrorKey("the model name is not available to this key")).toBe("ai.err.modelUnavailable");
    expect(explainErrorKey("not found")).toBe("ai.err.gone");
  });

  it("returns null for anything else so the server text is shown", () => {
    expect(explainErrorKey("the AI service answered HTTP 529")).toBeNull();
    expect(explainErrorKey("")).toBeNull();
  });
});

describe("explanation text", () => {
  it("splits on blank lines and keeps single newlines", () => {
    expect(paragraphs("one\n\ntwo\n1. a\n2. b\n \n\n\nthree\n")).toEqual(["one", "two\n1. a\n2. b", "three"]);
    expect(paragraphs("  \n\n")).toEqual([]);
  });
});

describe("ai settings payload", () => {
  it("starts with an empty key and the stored model", () => {
    const d = aiDraft(base());
    expect(d.key).toBe("");
    expect(d.privatePaths).toBe("/srv/acme");
    expect(aiDraft(base({ model: "" })).model).toBe(AI_DEFAULT_MODEL);
  });

  it("keeps the stored key when the field is empty", () => {
    const b = buildAI(base(), { ...aiDraft(base()), enabled: false });
    expect(b.ok).toBe(true);
    if (!b.ok) return;
    expect("key" in b.settings.ai).toBe(false);
    expect(b.settings.ai.key_set).toBe(true);
    expect(b.settings.ai.enabled).toBe(false);
  });

  it("sends a trimmed key only when one was typed, and rejects a malformed one", () => {
    const typed = buildAI(base(), { ...aiDraft(base()), key: ` ${FAKE_KEY} ` });
    expect(typed.ok && typed.settings.ai.key).toBe(FAKE_KEY);
    expect(buildAI(base(), { ...aiDraft(base()), key: "nope" })).toEqual({ ok: false, error: "ai.err.key" });
  });

  it("clears the typed key after a save", () => {
    const d = { ...aiDraft(base()), key: FAKE_KEY };
    expect(clearKey(d).key).toBe("");
    expect(clearKey(d).model).toBe(d.model);
  });

  it("validates the model id and the private paths", () => {
    expect(buildAI(base(), { ...aiDraft(base()), model: "gpt-5" })).toEqual({ ok: false, error: "ai.err.model" });
    expect(buildAI(base(), { ...aiDraft(base()), privatePaths: "relative/path" })).toEqual({ ok: false, error: "settings.err.path" });
    const ok = buildAI(base(), { ...aiDraft(base()), model: "", privatePaths: "/a\n/a\n/b" });
    expect(ok.ok && ok.settings.ai.private_paths).toEqual(["/a", "/b"]);
    expect(ok.ok && ok.settings.ai.model).toBe(AI_DEFAULT_MODEL);
    expect(ok.ok && ok.settings.ai.chat_scopes).toEqual(["summary"]);
  });

  it("is kept, without any key, when another section is saved", () => {
    const s = base();
    const b = buildNotify(s, notifyDraft(s));
    expect(b.ok && b.settings.ai).toEqual(s.ai);
    expect(b.ok && "key" in b.settings.ai).toBe(false);
  });
});
