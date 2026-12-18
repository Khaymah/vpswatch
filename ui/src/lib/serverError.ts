import type { Key } from "../i18n";

interface Rule {
  re: RegExp;
  key: Key;
  names: string[];
}

const RULES: Rule[] = [
  { re: /^(\S+) is a link: /, key: "srv.err.link", names: ["p"] },
  { re: /^(\S+) is too broad/, key: "srv.err.broad", names: ["p"] },
  { re: /^(\S+) is under (\S+), which cannot be set/, key: "srv.err.under", names: ["p", "d"] },
  { re: /^(\S+) goes through a hidden folder/, key: "srv.err.hidden", names: ["p"] },
  { re: /^(\S+) is where vpswatch keeps/, key: "srv.err.own", names: ["p"] },
  { re: /whole disk cannot be used/, key: "srv.err.wholeDisk", names: [] },
  { re: /must be a clean absolute path/, key: "srv.err.path", names: [] },
  { re: /has more than (\d+) paths/, key: "srv.err.paths", names: ["n"] },
  { re: /at most (\d+) notification channels/, key: "srv.err.channels", names: ["n"] },
  { re: /at most (\d+) projects/, key: "srv.err.projects", names: ["n"] },
  { re: /at most (\d+) ignored insights/, key: "srv.err.ignored", names: ["n"] },
  { re: /channel id \S+ is used twice/, key: "srv.err.channelTwice", names: [] },
  { re: /needs a unique plain name/, key: "srv.err.project", names: [] },
  { re: /bad request body|settings are required/, key: "srv.err.body", names: [] },
  { re: /unknown channel|no such channel/, key: "srv.err.noChannel", names: [] },
  { re: /cross-origin write refused|missing write header/, key: "srv.err.origin", names: [] },
  { re: /agent\.state_dir is empty or not writable/, key: "srv.err.stateDir", names: [] },
  { re: /^actions_ssh_only$/, key: "srv.err.sshOnly", names: [] },
  { re: /another action is running/, key: "srv.err.actionBusy", names: [] },
  { re: /at most (\d+) actions an hour/, key: "srv.err.actionHourly", names: ["n"] },
  { re: /ran less than \S+ ago/, key: "srv.err.actionGap", names: [] },
  { re: /this confirmation expired/, key: "srv.err.actionExpired", names: [] },
  { re: /the action changed since it was shown/, key: "srv.err.actionChanged", names: [] },
  { re: /the pm2 daemon of \S+ is not running/, key: "srv.err.pm2Down", names: [] },
];

export function serverError(message: string): { key: Key; params: Record<string, string> } | null {
  for (const rule of RULES) {
    const m = rule.re.exec(message);
    if (!m) continue;
    const params: Record<string, string> = {};
    rule.names.forEach((name, i) => {
      params[name] = m[i + 1] ?? "";
    });
    return { key: rule.key, params };
  }
  return null;
}
