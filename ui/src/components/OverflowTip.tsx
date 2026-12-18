import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { clippedNear, clippedWithin, namedNear, tipBeside, tipPosition } from "../lib/overflowTip";

const HOVER_DELAY_MS = 300;

interface Tip {
  el: HTMLElement;
  text: string;
  beside: boolean;
}

function tipFor(target: EventTarget | null, within: boolean): Tip | null {
  const named = namedNear(target);
  if (named) return { el: named, text: named.dataset.tip ?? "", beside: true };
  const clipped = within && target instanceof Element ? clippedWithin(target) : clippedNear(target);
  const text = clipped?.textContent?.trim();
  return clipped && text ? { el: clipped, text, beside: false } : null;
}

export function OverflowTip() {
  const [tip, setTip] = useState<Tip | null>(null);
  const [pos, setPos] = useState<{ left: number; top: number } | null>(null);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let timer = 0;
    let current: HTMLElement | null = null;
    const set = (next: Tip | null, delay: number) => {
      if ((next?.el ?? null) === current) return;
      current = next?.el ?? null;
      window.clearTimeout(timer);
      if (!next) return setTip(null);
      timer = window.setTimeout(() => setTip(next), delay);
    };
    const onOver = (e: PointerEvent) => e.pointerType !== "touch" && set(tipFor(e.target, false), HOVER_DELAY_MS);
    const onFocus = (e: FocusEvent) => set(tipFor(e.target, true), 0);
    const hide = () => set(null, 0);
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && current && hide();
    document.addEventListener("pointerover", onOver);
    document.addEventListener("focusin", onFocus);
    document.addEventListener("focusout", hide);
    document.addEventListener("keydown", onKey, true);
    window.addEventListener("scroll", hide, true);
    window.addEventListener("blur", hide);
    document.documentElement.addEventListener("pointerleave", hide);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("pointerover", onOver);
      document.removeEventListener("focusin", onFocus);
      document.removeEventListener("focusout", hide);
      document.removeEventListener("keydown", onKey, true);
      window.removeEventListener("scroll", hide, true);
      window.removeEventListener("blur", hide);
      document.documentElement.removeEventListener("pointerleave", hide);
    };
  }, []);

  useLayoutEffect(() => {
    const box = ref.current;
    if (!tip || !box) return setPos(null);
    const view = { width: window.innerWidth, height: window.innerHeight };
    const anchor = tip.el.getBoundingClientRect();
    const size = box.getBoundingClientRect();
    setPos(tip.beside ? tipBeside(anchor, size, view, getComputedStyle(tip.el).direction === "rtl") : tipPosition(anchor, size, view));
  }, [tip]);

  if (!tip) return null;
  return (
    <div ref={ref} className="overflow-tip" aria-hidden="true" dir="auto" style={pos ? { left: pos.left, top: pos.top } : { visibility: "hidden" }}>
      {tip.text}
    </div>
  );
}
