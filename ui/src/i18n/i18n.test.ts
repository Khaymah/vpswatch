import { afterEach, describe, expect, it } from "vitest";
import { ar } from "./ar";
import { en } from "./en";
import { countForm, getLang, iso, isolateLatin, setLang, t, tx } from "./index";

afterEach(() => setLang("en"));

describe("string tables", () => {
  it("have the same keys in both languages", () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(ar).sort());
  });
  it("never leave a value empty", () => {
    for (const [k, v] of Object.entries(ar)) expect(v, k).not.toBe("");
    for (const [k, v] of Object.entries(en)) expect(v, k).not.toBe("");
  });
  it("use the same placeholders in both languages", () => {
    const names = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
    for (const k of Object.keys(ar) as (keyof typeof ar)[]) if (!k.startsWith("rel.")) expect(names(ar[k]), k).toEqual(names(en[k]));
  });
  it("keep the agreed arabic vocabulary", () => {
    expect(ar["nav.home"]).toBe("الرئيسية");
    expect(ar["nav.apps"]).toBe("التطبيقات");
    expect(ar["nav.security"]).toBe("الأمان");
    expect(ar["sec.state.attention"]).toBe("يحتاج انتباهك");
    expect(ar["sec.state.pending"]).toBe("لم نتحقق بعد");
    expect(ar["nav.files"]).toBe("الملفات");
    expect(ar["nav.report"]).toBe("التقرير");
    expect(ar["ai.explain"]).toBe("اشرح لي");
    expect(ar["ai.title"]).toBe("الشرح بالذكاء الاصطناعي");
    expect(ar["nav.settings"]).toBe("الإعدادات");
    expect(ar["common.details"]).toBe("تفاصيل تقنية");
    expect(ar["home.attention"]).toBe("ما يحتاج انتباهك");
    expect(ar["home.cleanup"]).toBe("ما يمكن حذفه أو إيقافه");
    expect(ar["home.capacity"]).toBe("السعة");
    expect(ar["common.copy"]).toBe("نسخ");
    expect(ar["common.copied"]).toBe("تم النسخ");
    expect(ar["state.app.running"]).toBe("يعمل");
    expect(ar["state.app.stopped"]).toBe("متوقف");
    expect(ar["state.app.failed"]).toBe("فشل");
    expect(ar["state.app.broken"]).toBe("موقع بلا تطبيق");
    expect(ar["event.agent_started"]).toBe("بدأ برنامج المراقبة");
    expect(ar["state.agentDown"]).toBe("برنامج المراقبة لا يستجيب");
    expect(ar["settings.agent"]).toBe("برنامج المراقبة");
  });
  it("never uses the unexplained word for the agent", () => {
    for (const [k, v] of Object.entries(ar)) expect(v, k).not.toContain("وكيل");
  });
});

describe("t", () => {
  it("fills placeholders and isolates them only in arabic", () => {
    setLang("en");
    expect(t("rel.past.minute.many", { n: 5 })).toBe("5m ago");
    setLang("ar");
    expect(t("rel.past.minute.many", { n: 5 })).toBe(`منذ ${iso("5")} دقيقة`);
  });
  it("sets direction and language on the document", () => {
    setLang("ar");
    expect(getLang()).toBe("ar");
    setLang("en");
    expect(getLang()).toBe("en");
  });
});

describe("tx", () => {
  it("picks the current language and falls back", () => {
    const text = { ar: "مرحبا", en: "Hello" };
    setLang("ar");
    expect(tx(text)).toBe("مرحبا");
    setLang("en");
    expect(tx(text)).toBe("Hello");
    expect(tx({ ar: "فقط", en: "" })).toBe("فقط");
    expect(tx(null)).toBe("");
    expect(tx(undefined)).toBe("");
  });
  it("passes through a plain string from an older agent", () => {
    expect(tx("grew 5 MiB")).toBe("grew 5 MiB");
    setLang("ar");
    expect(tx("grew")).toBe(isolateLatin("grew"));
  });
});

describe("countForm", () => {
  it("follows arabic plural rules", () => {
    setLang("ar");
    expect([1, 2, 3, 10, 11, 40].map(countForm)).toEqual(["1", "2", "few", "few", "many", "many"]);
    setLang("en");
    expect([1, 2].map(countForm)).toEqual(["1", "many"]);
  });
});

describe("isolateLatin", () => {
  const FSI = "\u2068";
  const PDI = "\u2069";
  it("keeps paths, numbers with units and names as left-to-right islands", () => {
    const out = isolateLatin("القرص /opt/claude-code ممتلئ بنسبة 93%.");
    expect(out).toContain(`${FSI}/opt/claude-code${PDI}`);
    expect(out).toContain(`${FSI}93%${PDI}.`);
  });
  it("joins a number and its unit", () => {
    expect(isolateLatin("يحجز 1.7 GiB من الذاكرة")).toContain(`${FSI}1.7 GiB${PDI}`);
  });
  it("leaves the sentence punctuation outside", () => {
    expect(isolateLatin("شغّل pm2.")).toBe(`شغّل ${FSI}pm2${PDI}.`);
  });
  it("does not touch arabic-only text", () => {
    expect(isolateLatin("السيرفر يعمل بشكل جيد")).toBe("السيرفر يعمل بشكل جيد");
  });
  it("is applied by tx only in arabic", () => {
    const text = { ar: "المنفذ 9999", en: "Port 9999" };
    setLang("ar");
    expect(tx(text)).toContain(FSI);
    setLang("en");
    expect(tx(text)).toBe("Port 9999");
  });
});

describe("review regressions", () => {
  const FSI = "\u2068";
  const PDI = "\u2069";
  it("keeps the dot of a dotfile inside the island", () => {
    expect(isolateLatin("الملف .env هنا")).toBe(`الملف ${FSI}.env${PDI} هنا`);
  });
  it("stays fast on a long run of dots", () => {
    const hostile = `a${".".repeat(200000)}b ${"x.".repeat(50000)}`;
    const start = performance.now();
    isolateLatin(hostile);
    expect(performance.now() - start).toBeLessThan(500);
  });
  it("uses the few form again after a hundred", () => {
    setLang("ar");
    expect(countForm(103)).toBe("few");
    expect(countForm(111)).toBe("many");
    expect(countForm(100)).toBe("many");
  });
});
