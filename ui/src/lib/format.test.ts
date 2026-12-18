import { describe, expect, it } from "vitest";
import { afterEach, beforeEach } from "vitest";
import { iso, setLang } from "../i18n";
import { bytes, durNs, durationSec, futureSpan, isZeroTime, rate, relative, since, until, ofOneCore, uptime } from "./format";

describe("bytes", () => {
  it("handles zero, negative and NaN", () => {
    expect(bytes(0)).toBe("0 B");
    expect(bytes(-5)).toBe("0 B");
    expect(bytes(Number.NaN)).toBe("0 B");
    expect(bytes(Number.POSITIVE_INFINITY)).toBe("0 B");
  });
  it("formats unit boundaries", () => {
    expect(bytes(1023)).toBe("1023 B");
    expect(bytes(1024)).toBe("1.00 KiB");
    expect(bytes(1048575)).toBe("1.00 MiB");
    expect(bytes(1048576)).toBe("1.00 MiB");
    expect(bytes(1e12)).toBe("931 GiB");
  });
});

describe("rate", () => {
  it("appends /s", () => {
    expect(rate(2048)).toBe("2.00 KiB/s");
    expect(rate(0)).toBe("0 B/s");
  });
});

describe("durNs", () => {
  it("formats magnitudes", () => {
    expect(durNs(0)).toBe("0");
    expect(durNs(Number.NaN)).toBe("0");
    expect(durNs(500e3)).toBe("500µs");
    expect(durNs(250e6)).toBe("250ms");
    expect(durNs(1.5e9)).toBe("1.5s");
    expect(durNs(30 * 60e9)).toBe("30m");
    expect(durNs(6 * 3600e9)).toBe("6h");
    expect(durNs(72 * 3600e9)).toBe("3d");
  });
});

describe("time helpers", () => {
  const now = Date.parse("2026-12-03T12:00:00Z");
  it("detects zero time", () => {
    expect(isZeroTime("0001-01-01T00:00:00Z")).toBe(true);
    expect(isZeroTime(undefined)).toBe(true);
    expect(isZeroTime("")).toBe(true);
    expect(isZeroTime("2026-12-03T12:00:00Z")).toBe(false);
  });
  it("formats relative past", () => {
    expect(relative("0001-01-01T00:00:00Z", now)).toBe("never");
    expect(relative("2026-12-03T11:59:58Z", now)).toBe("just now");
    expect(relative("2026-12-03T11:59:30Z", now)).toBe("30s ago");
    expect(relative("2026-12-03T11:55:00Z", now)).toBe("5m ago");
    expect(relative("2026-12-03T09:30:00Z", now)).toBe("2h ago");
    expect(relative("2026-12-01T10:00:00Z", now)).toBe("2d ago");
    expect(relative("garbage", now)).toBe("unknown");
    expect(relative("2026-12-03T12:10:00Z", now)).toBe("just now");
  });
  it("formats until future", () => {
    expect(until(undefined, now)).toBe("none");
    expect(until("2026-12-03T11:00:00Z", now)).toBe("due");
    expect(until("2026-12-03T12:00:30Z", now)).toBe("in 30s");
    expect(until("2026-12-03T12:05:00Z", now)).toBe("in 5m");
    expect(until("2026-12-03T14:30:00Z", now)).toBe("in 2h");
    expect(until("2026-12-05T14:00:00Z", now)).toBe("in 2d");
    expect(until("garbage", now)).toBe("unknown");
  });
});

describe("arabic output", () => {
  const now = Date.parse("2026-12-03T12:00:00Z");
  const FSI = "\u2068";
  const PDI = "\u2069";
  beforeEach(() => setLang("ar"));
  afterEach(() => setLang("en"));

  it("isolates values so units never flip", () => {
    expect(bytes(1536)).toBe(`${FSI}1.50 KiB${PDI}`);
    expect(rate(2048)).toBe(`${FSI}2.00 KiB/s${PDI}`);
  });
  it("uses correct arabic number forms", () => {
    expect(relative("2026-12-03T11:59:00Z", now)).toContain("دقيقة");
    expect(relative("2026-12-03T11:58:00Z", now)).toBe("منذ دقيقتين");
    expect(relative("2026-12-03T11:57:00Z", now)).toContain("دقائق");
    expect(relative("2026-12-03T11:00:00Z", now)).toBe("منذ ساعة");
    expect(relative("2026-12-01T12:00:00Z", now)).toBe("منذ يومين");
    expect(relative("2026-11-23T12:00:00Z", now)).toContain("أيام");
    expect(relative("2026-11-10T12:00:00Z", now)).toContain("يوماً");
    expect(relative("0001-01-01T00:00:00Z", now)).toBe("لم يحدث بعد");
  });
  it("adds the at-least marker only when the start is inexact", () => {
    expect(since("2026-12-01T12:00:00Z", true, now)).toBe("منذ يومين");
    expect(since("2026-12-01T12:00:00Z", false, now)).toContain("على الأقل");
  });
  it("formats future spans", () => {
    expect(futureSpan(18 * 86400)).toContain("خلال");
  });
});

describe("since", () => {
  const now = Date.parse("2026-12-03T12:00:00Z");
  it("reads english", () => {
    expect(since("2026-12-01T12:00:00Z", true, now)).toBe("2d ago");
    expect(since("2026-12-01T12:00:00Z", false, now)).toBe("2d ago or longer");
    expect(since("0001-01-01T00:00:00Z", true, now)).toBe("unknown");
  });
});

describe("uptime", () => {
  const ago = (sec: number) => new Date(Date.now() - sec * 1000).toISOString();
  afterEach(() => setLang("en"));
  it("keeps the compact form in english", () => {
    setLang("en");
    expect(uptime(ago(32 * 86400 + 14 * 3600 + 120))).toBe("32d 14h");
  });
  it("spells days and hours in arabic", () => {
    setLang("ar");
    expect(uptime(ago(32 * 86400 + 14 * 3600 + 120))).toBe(`${iso("32")} يوماً و${iso("14")} ساعة`);
    expect(uptime(ago(1 * 86400 + 3600 + 120))).toBe("يوم وساعة");
    expect(uptime(ago(2 * 86400 + 2 * 3600 + 120))).toBe("يومان وساعتان");
    expect(uptime(ago(5 * 86400 + 3 * 3600 + 120))).toBe(`${iso("5")} أيام و${iso("3")} ساعات`);
    expect(uptime(ago(7 * 86400 + 120))).toBe(`${iso("7")} أيام`);
  });
});

describe("durationSec", () => {
  afterEach(() => setLang("en"));
  it("stays compact in english", () => {
    setLang("en");
    expect(durationSec(45)).toBe("45s");
    expect(durationSec(1200)).toBe("20m 0s");
    expect(durationSec(3780)).toBe("1h 3m");
  });
  it("uses arabic words and drops empty parts", () => {
    setLang("ar");
    expect(durationSec(1200)).toBe("20 دقيقة");
    expect(durationSec(1205)).toBe("20 دقيقة و5 ثوان");
    expect(durationSec(120)).toBe("دقيقتان");
    expect(durationSec(3780)).toBe("ساعة و3 دقائق");
    expect(durationSec(0)).toBe("0 ثانية");
  });
});

describe("ofOneCore", () => {
  it("scales a whole-server share to one core like htop", () => {
    expect(ofOneCore(25, 4)).toBe(100);
    expect(ofOneCore(2.5, 8)).toBe(20);
  });
  it("has nothing to add on one core or unknown cores", () => {
    expect(ofOneCore(50, 1)).toBeNull();
    expect(ofOneCore(50, 0)).toBeNull();
    expect(ofOneCore(Number.NaN, 4)).toBeNull();
  });
});
