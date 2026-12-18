import { describe, expect, it } from "vitest";
import { blockedKey, commandLine, findAction, parseActionProposal } from "./actions";
import { serverError } from "./serverError";
import type { ActionsView } from "./types";

const view = (over: Partial<ActionsView>): ActionsView => ({ available: true, items: [], history: [], ssh: true, ...over });

describe("actions", () => {
  it("joins steps into one command line", () => {
    expect(commandLine([["nginx", "-t", "-c", "/etc/nginx/nginx.conf"], ["systemctl", "reload", "nginx.service"]])).toBe("nginx -t -c /etc/nginx/nginx.conf && systemctl reload nginx.service");
  });

  it("blocks remote sessions before anything else", () => {
    expect(blockedKey(view({ ssh: false }))).toBe("actions.blocked.remote");
    expect(blockedKey(view({ ssh: false, available: false, reason: "no_file" }))).toBe("actions.blocked.remote");
    expect(blockedKey(view({}))).toBeNull();
    expect(blockedKey(view({ available: false, reason: "listener" }))).toBe("actions.blocked.listener");
    expect(blockedKey(view({ available: false }))).toBe("actions.blocked.noExecutor");
  });

  it("accepts only a bare listed id in a proposal", () => {
    expect(parseActionProposal('{"id":"restart-shop"}')).toBe("restart-shop");
    for (const bad of ["", "nope", "[]", '{"id":"A B"}', '{"id":"x","steps":[["rm"]]}', '{"id":3}', '{"cmd":"reboot"}']) {
      expect(parseActionProposal(bad)).toBeNull();
    }
    const v = view({ items: [{ id: "redis", verb: "unit_restart", target: "redis.service", steps: [["systemctl"]], hash: "h" }] });
    expect(findAction(v, "redis")?.target).toBe("redis.service");
    expect(findAction(v, "ghost")).toBeNull();
    expect(findAction(undefined, "redis")).toBeNull();
  });

  it("maps executor refusals to messages", () => {
    expect(serverError("actions_ssh_only")?.key).toBe("srv.err.sshOnly");
    expect(serverError("at most 10 actions an hour")).toEqual({ key: "srv.err.actionHourly", params: { n: "10" } });
    expect(serverError('"redis" ran less than 2m0s ago')?.key).toBe("srv.err.actionGap");
    expect(serverError("this confirmation expired; press the button again")?.key).toBe("srv.err.actionExpired");
    expect(serverError("the pm2 daemon of deploy is not running; start it as deploy first")?.key).toBe("srv.err.pm2Down");
  });
});
