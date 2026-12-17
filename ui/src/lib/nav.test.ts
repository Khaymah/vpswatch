import { describe, expect, it } from "vitest";
import { appLink, legacyAppPath } from "./nav";

describe("app links", () => {
  it("opens the app sheet on the apps page", () => {
    expect(appLink("pm2:api server")).toBe("/apps?s=app:pm2%3Aapi%20server");
  });

  it("sends the old /app?id= link to the sheet", () => {
    expect(legacyAppPath("?id=systemd%3Anginx")).toBe("/apps?s=app:systemd%3Anginx");
  });

  it("falls back to the list without an id", () => {
    expect(legacyAppPath("")).toBe("/apps");
  });
});
