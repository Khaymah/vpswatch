import { afterEach, describe, expect, it } from "vitest";
import { setLang, iso } from "../i18n";
import { describeCron } from "./cron";

afterEach(() => setLang("en"));

describe("describeCron in arabic", () => {
  const ar = (s: string) => {
    setLang("ar");
    return describeCron(s);
  };
  it("describes daily, hourly and minute steps", () => {
    expect(ar("0 3 * * *")).toBe(`كل يوم الساعة ${iso("3:00")}`);
    expect(ar("30 14 * * *")).toBe(`كل يوم الساعة ${iso("14:30")}`);
    expect(ar("*/5 * * * *")).toBe(`كل ${iso("5")} دقائق`);
    expect(ar("*/15 * * * *")).toBe(`كل ${iso("15")} دقيقة`);
    expect(ar("*/2 * * * *")).toBe("كل دقيقتين");
    expect(ar("* * * * *")).toBe("كل دقيقة");
    expect(ar("15 * * * *")).toBe(`كل ساعة عند الدقيقة ${iso("15")}`);
    expect(ar("0 * * * *")).toBe("كل ساعة");
  });
  it("describes weekly and monthly", () => {
    expect(ar("30 2 * * 0")).toBe(`كل أسبوع يوم ${iso("الأحد")} الساعة ${iso("2:30")}`);
    expect(ar("30 2 * * 7")).toBe(ar("30 2 * * 0"));
    expect(ar("0 4 1 * *")).toBe(`أول كل شهر الساعة ${iso("4:00")}`);
    expect(ar("0 4 15 * *")).toBe(`يوم ${iso("15")} من كل شهر الساعة ${iso("4:00")}`);
  });
  it("describes the aliases", () => {
    expect(ar("@reboot")).toBe("عند تشغيل السيرفر");
    expect(ar("@hourly")).toBe("كل ساعة");
    expect(ar("@daily")).toBe(`كل يوم الساعة ${iso("0:00")}`);
    expect(ar("@weekly")).toContain("كل أسبوع");
    expect(ar("@monthly")).toContain("أول كل شهر");
  });
});

describe("describeCron in english", () => {
  it("describes the common shapes", () => {
    setLang("en");
    expect(describeCron("0 3 * * *")).toBe("every day at 3:00");
    expect(describeCron("*/10 * * * *")).toBe("every 10 minutes");
    expect(describeCron("30 2 * * 1")).toBe("every week on Monday at 2:30");
    expect(describeCron("0 4 1 * *")).toBe("first of every month at 4:00");
    expect(describeCron("@reboot")).toBe("at server start");
  });
});

describe("describeCron rejects the rest", () => {
  it("returns null for shapes it does not cover or cannot read", () => {
    for (const s of ["0 3 * * 1-5", "0,30 * * * *", "0 3 * 6 *", "0 3 1 * 1", "61 3 * * *", "0 24 * * *", "0 3 32 * *", "*/0 * * * *", "*/60 * * * *", "0 3 * *", "@yearly", "", "a b c d e"]) {
      expect(describeCron(s), s).toBeNull();
    }
  });
});
