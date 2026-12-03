import { describe, expect, it } from "vitest";
import { serverError } from "./serverError";

describe("serverError", () => {
  it("recognises path rejections and keeps the path", () => {
    expect(serverError("/etc/ssl is under /etc, which cannot be set from the dashboard")).toEqual({ key: "srv.err.under", params: { p: "/etc/ssl", d: "/etc" } });
    expect(serverError("/home is too broad; pick a folder inside the user's home")).toEqual({ key: "srv.err.broad", params: { p: "/home" } });
    expect(serverError("/srv/x is a link: config: /root is under /root, which cannot be set from the dashboard")).toEqual({ key: "srv.err.link", params: { p: "/srv/x" } });
    expect(serverError("/home/a/.ssh/x goes through a hidden folder, which cannot be set from the dashboard")?.key).toBe("srv.err.hidden");
    expect(serverError("/var/lib/vpswatch is where vpswatch keeps its own files")?.key).toBe("srv.err.own");
  });

  it("recognises limits and request problems", () => {
    expect(serverError("at most 16 notification channels")).toEqual({ key: "srv.err.channels", params: { n: "16" } });
    expect(serverError("bad request body")?.key).toBe("srv.err.body");
    expect(serverError("files.watch_paths has more than 32 paths")).toEqual({ key: "srv.err.paths", params: { n: "32" } });
  });

  it("returns null for a message it does not know", () => {
    expect(serverError("something new")).toBeNull();
    expect(serverError("")).toBeNull();
  });
});
