import { useEffect } from "react";
import { DRAG_SCROLL_SELECTOR, dragged, revealDelta, scrollable, wheelToInline } from "../lib/dragScroll";

const PRESSED = '.seg-btn[aria-pressed="true"]';

const touched = new WeakSet<Element>();

function reveal(btn: Element) {
  const box = btn.closest(DRAG_SCROLL_SELECTOR);
  if (!scrollable(box)) return;
  const d = revealDelta(btn.getBoundingClientRect(), box.getBoundingClientRect());
  if (d !== 0) box.scrollLeft += d;
}

function revealIn(node: Node | null, force: boolean) {
  const el = node instanceof Element ? node : node?.parentElement;
  const box = el?.closest(DRAG_SCROLL_SELECTOR);
  if (!box || (!force && touched.has(box))) return;
  const btn = box.querySelector(PRESSED);
  if (btn) requestAnimationFrame(() => reveal(btn));
}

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
      touched.add(target);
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
      touched.add(target);
      target.scrollLeft += delta;
      e.preventDefault();
    };

    const observer = new MutationObserver((records) => {
      for (const r of records) {
        if (r.type === "attributes") {
          if (r.target instanceof Element && r.target.matches(PRESSED)) revealIn(r.target, true);
          continue;
        }
        revealIn(r.target, false);
        r.addedNodes.forEach((n) => {
          if (n instanceof Element) n.querySelectorAll(PRESSED).forEach((b) => revealIn(b, false));
        });
      }
    });
    observer.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ["aria-pressed"] });
    const revealAll = () => document.querySelectorAll(PRESSED).forEach((b) => revealIn(b, false));
    revealAll();
    void document.fonts?.ready.then(revealAll);
    const markTouched = (e: Event) => {
      const box = e.target instanceof Element ? e.target.closest(DRAG_SCROLL_SELECTOR) : null;
      if (box) touched.add(box);
    };
    document.addEventListener("touchstart", markTouched, { passive: true });

    document.addEventListener("pointerdown", onDown);
    document.addEventListener("pointermove", onMove);
    document.addEventListener("pointerup", onUp);
    document.addEventListener("pointercancel", onUp);
    document.addEventListener("wheel", onWheel, { passive: false });
    return () => {
      observer.disconnect();
      document.removeEventListener("touchstart", markTouched);
      document.removeEventListener("pointerdown", onDown);
      document.removeEventListener("pointermove", onMove);
      document.removeEventListener("pointerup", onUp);
      document.removeEventListener("pointercancel", onUp);
      document.removeEventListener("wheel", onWheel);
    };
  }, []);
  return null;
}
