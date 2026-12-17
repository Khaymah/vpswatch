import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { clippedNear, clippedWithin, tipPosition } from "../lib/overflowTip";

const HOVER_DELAY_MS = 300;

export function OverflowTip() {
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [pos, setPos] = useState<{ left: number; top: number } | null>(null);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let timer = 0;
    let current: HTMLElement | null = null;
    const set = (el: HTMLElement | null, delay: number) => {
      if (el === current) return;
      current = el;
      window.clearTimeout(timer);
      if (!el) return setAnchor(null);
      timer = window.setTimeout(() => setAnchor(el), delay);
    };
    const onOver = (e: PointerEvent) => e.pointerType !== "touch" && set(clippedNear(e.target), HOVER_DELAY_MS);
    const onFocus = (e: FocusEvent) => set(e.target instanceof Element ? clippedWithin(e.target) : null, 0);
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
    const tip = ref.current;
    if (!anchor || !tip) return setPos(null);
    setPos(tipPosition(anchor.getBoundingClientRect(), tip.getBoundingClientRect(), { width: window.innerWidth, height: window.innerHeight }));
  }, [anchor]);

  const text = anchor?.textContent?.trim();
  if (!anchor || !text) return null;
  return (
    <div ref={ref} className="overflow-tip" aria-hidden="true" dir="auto" style={pos ? { left: pos.left, top: pos.top } : { visibility: "hidden" }}>
      {text}
    </div>
  );
}
