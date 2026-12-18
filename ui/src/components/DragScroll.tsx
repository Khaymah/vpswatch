import { useEffect } from "react";
import { DRAG_SCROLL_SELECTOR, dragged, scrollable, wheelToInline } from "../lib/dragScroll";

export function DragScroll() {
  useEffect(() => {
    let el: HTMLElement | null = null;
    let startX = 0;
    let startScroll = 0;
    let active = false;

    const swallowClick = (e: MouseEvent) => {
      e.preventDefault();
      e.stopPropagation();
    };
    const onDown = (e: PointerEvent) => {
      if (e.pointerType !== "mouse" || e.button !== 0) return;
      const target = e.target instanceof Element ? e.target.closest(DRAG_SCROLL_SELECTOR) : null;
      if (!scrollable(target)) return;
      el = target;
      startX = e.clientX;
      startScroll = target.scrollLeft;
      active = false;
    };
    const onMove = (e: PointerEvent) => {
      if (!el) return;
      const dx = e.clientX - startX;
      if (!dragged(dx, active)) return;
      if (!active) {
        active = true;
        el.dataset.dragging = "";
      }
      el.scrollLeft = startScroll - dx;
      e.preventDefault();
    };
    const onUp = () => {
      if (!el) return;
      if (active) {
        delete el.dataset.dragging;
        window.addEventListener("click", swallowClick, { capture: true, once: true });
        window.setTimeout(() => window.removeEventListener("click", swallowClick, true), 0);
      }
      el = null;
      active = false;
    };
    const onWheel = (e: WheelEvent) => {
      const target = e.target instanceof Element ? e.target.closest(DRAG_SCROLL_SELECTOR) : null;
      if (!scrollable(target)) return;
      const delta = wheelToInline(e.deltaX, e.deltaY, getComputedStyle(target).direction === "rtl");
      if (delta === 0) return;
      target.scrollLeft += delta;
      e.preventDefault();
    };

    document.addEventListener("pointerdown", onDown);
    document.addEventListener("pointermove", onMove);
    document.addEventListener("pointerup", onUp);
    document.addEventListener("pointercancel", onUp);
    document.addEventListener("wheel", onWheel, { passive: false });
    return () => {
      document.removeEventListener("pointerdown", onDown);
      document.removeEventListener("pointermove", onMove);
      document.removeEventListener("pointerup", onUp);
      document.removeEventListener("pointercancel", onUp);
      document.removeEventListener("wheel", onWheel);
    };
  }, []);
  return null;
}
