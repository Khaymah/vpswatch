import { describe, expect, it } from "vitest";
import { buildFiles, buildNotify, buildProblems, buildProjects, filesDraft, notifyDraft, problemsDraft } from "./settingsBuild";
import {
  channelFromForm,
  cleanPath,
  emptyChannel,
  exportText,
  formFromChannel,
  fromLines,
  hasErrors,
  needsOnboarding,
  parseImport,
  projectsByApp,
  removeChannel,
  secretError,
  suggestId,
  upsertChannel,
  validateChannel,
} from "./settings";
import type { ChannelSettings, SettingsData, SettingsView } from "./types";

const SLACK_HOOK = "https://hooks.slack.com/services/example";
const DISCORD_HOOK = "https://discord.com/api/webhooks/1/example";
const FAKE_AI_KEY = `${["sk", "ant"].join("-")}-example-not-a-real-key-000000`;

const channel = (over: Partial<ChannelSettings> = {}): ChannelSettings => ({ id: "discord", type: "discord", name: "Team", enabled: true, min_severity: "", kinds: null, language: "", quiet_from: "", quiet_to: "", chat_id: "", secret_set: true, ...over });

const base = (): SettingsData => ({
  language: "ar",
  onboarded: false,
  spike: { threshold_pct: 80, min_pct: 50, delta_pct: 30, hysteresis_pct: 10, sustain_ns: 5e9, recover_ns: 10e9 },
  alerts: { min_severity: "warning", cooldown_ns: 30 * 60e9, max_per_hour: 20, channels: [channel()], digest: { enabled: false, weekday: 0, hour: 9 } },
  files: { extra_roots: null, watch_paths: ["/etc"], audit_every_ns: 6 * 3600e9 },
  inventory: { panel: "auto", nginx_conf_dirs: null },
  insights: { unused_after_days: 14, ignored: null },
  projects: null,
  watches: null,
  update: { channel: "auto" },
  checks: { sites: true, backup_dirs: null },
  ai: { enabled: false, model: "claude-opus-5-5", private_paths: null, chat_scopes: null, key_set: false },
});

describe("channel payload", () => {
  it("keeps secret_set and omits secret when the field is left empty", () => {
    const form = formFromChannel(channel());
    const out = channelFromForm(form);
    expect(out.secret_set).toBe(true);
    expect("secret" in out).toBe(false);
  });

  it("sends the secret only when a new one was typed", () => {
    const form = { ...formFromChannel(channel()), secret: ` ${DISCORD_HOOK} ` };
    expect(channelFromForm(form).secret).toBe(DISCORD_HOOK);
  });

  it("clears chat_id for channels other than telegram", () => {
    const form = { ...formFromChannel(channel()), chat_id: "123" };
    expect(channelFromForm(form).chat_id).toBe("");
  });

  it("upserts and removes channels while leaving the other settings untouched", () => {
    const s = base();
    const added = upsertChannel(s, { ...emptyChannel("slack", ["discord"]), secret: SLACK_HOOK });
    expect(added.alerts.channels?.map((c) => c.id)).toEqual(["discord", "slack"]);
    expect(added.spike).toEqual(s.spike);
    const edited = upsertChannel(added, { ...formFromChannel(channel()), name: "Ops" });
    expect(edited.alerts.channels?.[0]?.name).toBe("Ops");
    expect(edited.alerts.channels?.[0]?.secret_set).toBe(true);
    expect(removeChannel(edited, "discord").alerts.channels?.map((c) => c.id)).toEqual(["slack"]);
  });

  it("suggests a free id", () => {
    expect(suggestId("discord", [])).toBe("discord");
    expect(suggestId("discord", ["discord"])).toBe("discord-2");
  });
});

describe("channel validation", () => {
  const ok = { ...emptyChannel("discord", []), secret: DISCORD_HOOK };

  it("accepts a valid new channel", () => {
    expect(hasErrors(validateChannel(ok, []))).toBe(false);
  });

  it("checks the id slug and uniqueness", () => {
    expect(validateChannel({ ...ok, id: "Bad Id" }, []).id).toBe("channel.err.id");
    expect(validateChannel({ ...ok, id: "-x" }, []).id).toBe("channel.err.id");
    expect(validateChannel({ ...ok, id: "a".repeat(33) }, []).id).toBe("channel.err.id");
    expect(validateChannel({ ...ok, id: "discord" }, ["discord"]).id).toBe("channel.err.idTaken");
    expect(validateChannel({ ...ok, id: "discord", isNew: false }, ["discord"]).id).toBeUndefined();
  });

  it("requires quiet hours as a pair in HH:MM", () => {
    expect(validateChannel({ ...ok, quiet_from: "23:00" }, []).quiet).toBe("channel.err.quietPair");
    expect(validateChannel({ ...ok, quiet_to: "07:00" }, []).quiet).toBe("channel.err.quietPair");
    expect(validateChannel({ ...ok, quiet_from: "24:00", quiet_to: "07:00" }, []).quiet).toBe("channel.err.quietFormat");
    expect(validateChannel({ ...ok, quiet_from: "23:00", quiet_to: "7:00" }, []).quiet).toBe("channel.err.quietFormat");
    expect(validateChannel({ ...ok, quiet_from: "23:00", quiet_to: "07:30" }, []).quiet).toBeUndefined();
  });

  it("checks the telegram chat id only for enabled telegram channels", () => {
    const tg = { ...emptyChannel("telegram", []), secret: "123456789:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" };
    expect(validateChannel(tg, []).chat_id).toBe("channel.err.chatId");
    expect(validateChannel({ ...tg, chat_id: "-1001234567" }, []).chat_id).toBeUndefined();
    expect(validateChannel({ ...tg, chat_id: "@my_channel" }, []).chat_id).toBeUndefined();
    expect(validateChannel({ ...tg, chat_id: "@abc" }, []).chat_id).toBe("channel.err.chatId");
    expect(validateChannel({ ...tg, enabled: false }, []).chat_id).toBeUndefined();
    expect(validateChannel({ ...ok, chat_id: "" }, []).chat_id).toBeUndefined();
  });

  it("checks secret shapes per channel type", () => {
    expect(secretError("telegram", "nope")).toBe("channel.err.secretTelegram");
    expect(secretError("telegram", "123456789:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")).toBeNull();
    expect(secretError("discord", "https://example.com/api/webhooks/1")).toBe("channel.err.secretDiscord");
    expect(secretError("discord", "http://discord.com/api/webhooks/1")).toBe("channel.err.secretUrl");
    expect(secretError("slack", "https://hooks.slack.com/services/T/B/x")).toBeNull();
    expect(secretError("slack", "https://hooks.slack.com/other")).toBe("channel.err.secretSlack");
    expect(secretError("webhook", "https://example.com/hook")).toBeNull();
    expect(secretError("webhook", "https://u:p@example.com/hook")).toBe("channel.err.secretUrl");
    expect(secretError("webhook", "https://example.com/a b")).toBe("channel.err.secretShape");
    expect(secretError("webhook", "")).toBeNull();
  });

  it("demands a secret for new channels only", () => {
    expect(validateChannel({ ...ok, secret: "" }, []).secret).toBe("channel.err.secretRequired");
    expect(validateChannel({ ...formFromChannel(channel()), secret: "" }, ["discord"]).secret).toBeUndefined();
  });
});

describe("section builders", () => {
  it("builds notifications from the latest settings without touching channels", () => {
    const latest = base();
    const d = { ...notifyDraft(latest), cooldownMin: "45", digestEnabled: true, weekday: "5", hour: "18" };
    const r = buildNotify(latest, d);
    expect(r.ok).toBe(true);
    if (r.ok) {
      expect(r.settings.alerts.cooldown_ns).toBe(45 * 60e9);
      expect(r.settings.alerts.digest).toEqual({ enabled: true, weekday: 5, hour: 18 });
      expect(r.settings.alerts.channels).toBe(latest.alerts.channels);
    }
  });

  it("rejects out of range numbers with a specific message key", () => {
    const latest = base();
    expect(buildNotify(latest, { ...notifyDraft(latest), cooldownMin: "0" })).toEqual({ ok: false, error: "settings.err.cooldown" });
    expect(buildNotify(latest, { ...notifyDraft(latest), maxPerHour: "1001" })).toEqual({ ok: false, error: "settings.err.maxPerHour" });
    expect(buildNotify(latest, { ...notifyDraft(latest), hour: "24" })).toEqual({ ok: false, error: "settings.err.digest" });
    expect(buildProblems(latest, { ...problemsDraft(latest), hysteresisPct: "51" })).toEqual({ ok: false, error: "settings.err.spikePct" });
    expect(buildProblems(latest, { ...problemsDraft(latest), sustainSec: "0" })).toEqual({ ok: false, error: "settings.err.spikeSeconds" });
    expect(buildProblems(latest, { ...problemsDraft(latest), unusedDays: "366" })).toEqual({ ok: false, error: "settings.err.unusedDays" });
  });

  it("round-trips the spike draft in the units the server expects", () => {
    const latest = base();
    const r = buildProblems(latest, problemsDraft(latest));
    expect(r.ok && r.settings.spike).toEqual(latest.spike);
  });

  it("parses one path per line and refuses unclean paths", () => {
    expect(fromLines(" /a \n\n/a\n/b\r\n")).toEqual(["/a", "/b"]);
    expect(cleanPath("/var/www")).toBe(true);
    expect(cleanPath("var/www")).toBe(false);
    expect(cleanPath("/var/../etc")).toBe(false);
    expect(cleanPath("/var/www/")).toBe(false);
    expect(cleanPath("/var//www")).toBe(false);
    const latest = base();
    expect(buildFiles(latest, { ...filesDraft(latest), watchPaths: "/etc\nrelative" })).toEqual({ ok: false, error: "settings.err.path" });
    expect(buildFiles(latest, { ...filesDraft(latest), auditMin: "5" })).toEqual({ ok: false, error: "settings.err.audit" });
    const r = buildFiles(latest, { extraRoots: "/srv", watchPaths: "/etc\n/var/www", auditMin: "60" });
    expect(r.ok && r.settings.files).toEqual({ extra_roots: ["/srv"], watch_paths: ["/etc", "/var/www"], audit_every_ns: 3600e9 });
  });

  it("builds projects, dropping blank names and refusing duplicates", () => {
    const latest = base();
    const r = buildProjects(latest, [{ name: " Shop ", apps: ["a"] }, { name: "", apps: [] }]);
    expect(r.ok && r.settings.projects).toEqual([{ name: "Shop", apps: ["a"] }]);
    expect(buildProjects(latest, [{ name: "A", apps: [] }, { name: "A", apps: [] }])).toEqual({ ok: false, error: "project.err.dup" });
  });

  it("maps apps to their projects", () => {
    const m = projectsByApp([{ name: "Shop", apps: ["a", "b"] }, { name: "Blog", apps: ["a"] }]);
    expect(m.get("a")).toEqual(["Shop", "Blog"]);
    expect(m.get("c")).toBeUndefined();
  });
});

describe("import and export", () => {
  it("rejects anything that is not a JSON object", () => {
    expect(parseImport("nope", base())).toEqual({ ok: false, reason: "json" });
    expect(parseImport("[]", base())).toEqual({ ok: false, reason: "shape" });
    expect(parseImport("3", base())).toEqual({ ok: false, reason: "shape" });
    expect(parseImport("null", base())).toEqual({ ok: false, reason: "shape" });
  });

  it("merges an imported object over the current settings", () => {
    const r = parseImport('{"language":"en"}', base());
    expect(r.ok && r.settings.language).toBe("en");
    expect(r.ok && r.settings.alerts.max_per_hour).toBe(20);
  });

  it("accepts a file wrapped in a settings key", () => {
    const r = parseImport('{"settings":{"language":"en"}}', base());
    expect(r.ok && r.settings.language).toBe("en");
  });

  it("exports settings without secret values", () => {
    const s = base();
    s.alerts.channels = [channel({ secret: DISCORD_HOOK })];
    s.ai = { ...s.ai, key_set: true, key: FAKE_AI_KEY };
    const text = exportText(s);
    expect(text).not.toContain("webhooks");
    expect(text).not.toContain("not-a-real-key");
    expect(JSON.parse(text).alerts.channels[0].secret_set).toBe(true);
  });

  it("keeps current channels and nested values that a partial file leaves out", () => {
    const s = base();
    s.alerts.channels = [channel(), channel({ id: "slack", type: "slack", name: "Ops" })];
    const r = parseImport('{"alerts":{"max_per_hour":5,"digest":{"enabled":true}}}', s);
    expect(r.ok && r.settings.alerts.channels?.map((c) => c.id)).toEqual(["discord", "slack"]);
    expect(r.ok && r.settings.alerts.max_per_hour).toBe(5);
    expect(r.ok && r.settings.alerts.cooldown_ns).toBe(30 * 60e9);
    expect(r.ok && r.settings.alerts.digest).toEqual({ enabled: true, weekday: 0, hour: 9 });
    expect(r.ok && r.changed).toEqual(["alerts"]);
  });

  it("merges channels by id and never trusts secret_set from the file", () => {
    const s = base();
    s.alerts.channels = [channel(), channel({ id: "slack", type: "slack", name: "Ops" })];
    const file = { alerts: { channels: [{ id: "discord", type: "discord", name: "Renamed", enabled: false, secret_set: false }, { id: "tg", type: "telegram", name: "New", enabled: true, chat_id: "-100123", secret_set: true }] } };
    const r = parseImport(JSON.stringify(file), s);
    const list = r.ok ? (r.settings.alerts.channels ?? []) : [];
    expect(list.map((c) => c.id)).toEqual(["discord", "slack", "tg"]);
    expect(list[0]).toMatchObject({ name: "Renamed", enabled: false, secret_set: true });
    expect(list[1]).toMatchObject({ name: "Ops", secret_set: true });
    expect(list[2]).toMatchObject({ name: "New", secret_set: false });
  });

  it("reports nothing to change for the file it just exported", () => {
    const s = base();
    const r = parseImport(exportText(s), s);
    expect(r.ok && r.changed).toEqual([]);
  });

  it("rejects wrong shapes and ignores keys it does not know", () => {
    expect(parseImport('{"alerts":[]}', base())).toEqual({ ok: false, reason: "shape" });
    expect(parseImport('{"language":3}', base())).toEqual({ ok: false, reason: "shape" });
    expect(parseImport('{"alerts":{"channels":[{"name":"no id"}]}}', base())).toEqual({ ok: false, reason: "shape" });
    expect(parseImport('{"projects":{}}', base())).toEqual({ ok: false, reason: "shape" });
    const r = parseImport('{"onboarded":true,"web":{"listen":":80"},"ai":{"key_set":true,"enabled":true}}', base());
    expect(r.ok && r.settings.onboarded).toBe(false);
    expect(r.ok && "web" in r.settings).toBe(false);
    expect(r.ok && r.settings.ai).toMatchObject({ enabled: true, key_set: false });
  });
});

describe("onboarding trigger", () => {
  const view = (writable: boolean, onboarded: boolean): SettingsView => ({ settings: { ...base(), onboarded }, locked: { mode: "", listen: "", public_url: "", config_path: "", state_dir: "", store_path: "" }, channels: null, insight_kinds: null, writable, needs_restart: false, restart_command: "", revision: "r1" });
  it("shows only for writable, not yet onboarded installs", () => {
    expect(needsOnboarding(view(true, false))).toBe(true);
    expect(needsOnboarding(view(true, true))).toBe(false);
    expect(needsOnboarding(view(false, false))).toBe(false);
    expect(needsOnboarding(undefined)).toBe(false);
  });
});

describe("checks section", () => {
  it("builds the payload from the draft and rejects bad folders", async () => {
    const { buildChecks, checksDraft } = await import("./settingsBuild");
    const s = base();
    expect(checksDraft(s)).toEqual({ sites: true, backupDirs: "" });
    const ok = buildChecks(s, { sites: false, backupDirs: "/www/backup\n\n/srv/dumps\n/www/backup" });
    expect(ok).toMatchObject({ ok: true });
    if (ok.ok) expect(ok.settings.checks).toEqual({ sites: false, backup_dirs: ["/www/backup", "/srv/dumps"] });
    expect(buildChecks(s, { sites: true, backupDirs: "relative/dir" })).toEqual({ ok: false, error: "settings.err.path" });
    expect(buildChecks(s, { sites: true, backupDirs: Array.from({ length: 33 }, (_, i) => `/d${i}`).join("\n") })).toEqual({ ok: false, error: "settings.err.pathsCount" });
  });
});

describe("durations that the form rounds", () => {
  it("are sent back unchanged unless the shown number was edited", async () => {
    const { buildNotify, buildProblems, notifyDraft, problemsDraft } = await import("./settingsBuild");
    const s = base();
    s.alerts.cooldown_ns = 90e9;
    s.spike.sustain_ns = 1.5e9;
    const n = buildNotify(s, { ...notifyDraft(s), maxPerHour: "7" });
    expect(n.ok && n.settings.alerts.cooldown_ns).toBe(90e9);
    const p = buildProblems(s, { ...problemsDraft(s), unusedDays: "30" });
    expect(p.ok && p.settings.spike.sustain_ns).toBe(1.5e9);
    const edited = buildNotify(s, { ...notifyDraft(s), cooldownMin: "5" });
    expect(edited.ok && edited.settings.alerts.cooldown_ns).toBe(5 * 60e9);
  });
});
