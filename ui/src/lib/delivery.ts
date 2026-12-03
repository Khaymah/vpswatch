import type { Key } from "../i18n";

const RULES: [RegExp, Key][] = [
  [/(HTTP|status) 404/i, "channel.fail.gone"],
  [/(HTTP|status) 40[13]/i, "channel.fail.denied"],
  [/(HTTP|status) 400/i, "channel.fail.rejected"],
  [/(HTTP|status) 429/i, "channel.fail.busy"],
  [/(HTTP|status) 5\d\d/i, "channel.fail.service"],
  [/timed out|could not connect/i, "channel.fail.network"],
  [/not on the public internet/i, "channel.fail.private"],
  [/no address or credential/i, "channel.fail.noSecret"],
  [/bad address|chat id/i, "channel.fail.address"],
];

export function deliveryHint(error: string | null | undefined): Key {
  const text = error ?? "";
  for (const [re, key] of RULES) if (re.test(text)) return key;
  return "channel.fail.other";
}
