import { t } from "../i18n";
import { dataOf } from "../lib/feed";
import { ofOneCore, pct } from "../lib/format";
import { useLive } from "../lib/hooks";

export function useCores(): number {
  return dataOf(useLive())?.host.cpu_count ?? 0;
}

export function CpuPct({ value, core = false }: { value: number; core?: boolean }) {
  const cores = useCores();
  const one = ofOneCore(value, cores);
  const hint = one === null ? undefined : t("cpu.oneCoreHint", { v: pct(one), n: cores });
  return (
    <>
      <span className="num" title={hint}>{pct(value)}</span>
      {core && one !== null && value > 0 && <small className="core-sub num">{t("cpu.oneCore", { v: pct(one) })}</small>}
    </>
  );
}
