import { t, type Key } from "../i18n";

export function wasteLabel(kind: string): string {
  const key = `waste.${kind}` as Key;
  const label = t(key);
  return label === key ? kind : label;
}
