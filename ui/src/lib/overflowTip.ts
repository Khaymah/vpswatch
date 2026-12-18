export interface Box {
  left: number;
  top: number;
  bottom: number;
  width: number;
}

export const TIP_GAP = 6;
export const TIP_MARGIN = 8;

export function tipPosition(anchor: Box, tip: { width: number; height: number }, view: { width: number; height: number }): { left: number; top: number } {
  const center = anchor.left + anchor.width / 2;
  const maxLeft = Math.max(TIP_MARGIN, view.width - tip.width - TIP_MARGIN);
  const left = Math.min(Math.max(center - tip.width / 2, TIP_MARGIN), maxLeft);
  const below = anchor.bottom + TIP_GAP;
  const top = below + tip.height + TIP_MARGIN <= view.height ? below : Math.max(TIP_MARGIN, anchor.top - TIP_GAP - tip.height);
  return { left, top };
}

export function tipBeside(anchor: Box, tip: { width: number; height: number }, view: { width: number; height: number }, rtl: boolean): { left: number; top: number } {
  const right = anchor.left + anchor.width;
  const after = rtl ? anchor.left - TIP_GAP - tip.width : right + TIP_GAP;
  const left = Math.min(Math.max(after, TIP_MARGIN), Math.max(TIP_MARGIN, view.width - tip.width - TIP_MARGIN));
  const middle = anchor.top + (anchor.bottom - anchor.top) / 2 - tip.height / 2;
  const top = Math.min(Math.max(middle, TIP_MARGIN), Math.max(TIP_MARGIN, view.height - tip.height - TIP_MARGIN));
  return { left, top };
}

export function namedNear(target: EventTarget | null): HTMLElement | null {
  const el = target instanceof Element ? target.closest("[data-tip]") : null;
  if (!(el instanceof HTMLElement) || !el.dataset.tip) return null;
  const label = el.querySelector(".label");
  return !label || getComputedStyle(label).display === "none" ? el : null;
}

export function isClipped(el: Element): el is HTMLElement {
  if (!(el instanceof HTMLElement) || el.hasAttribute("title")) return false;
  const s = getComputedStyle(el);
  if (s.textOverflow === "ellipsis") return el.scrollWidth > el.clientWidth + 1;
  return s.webkitLineClamp !== "" && s.webkitLineClamp !== "none" && el.scrollHeight > el.clientHeight + 1;
}

export function clippedNear(target: EventTarget | null, depth = 4): HTMLElement | null {
  let el = target instanceof Element ? target : null;
  for (let i = 0; el && i < depth; i++, el = el.parentElement) {
    if (isClipped(el)) return el;
  }
  return null;
}

export function clippedWithin(root: Element): HTMLElement | null {
  if (isClipped(root)) return root;
  for (const el of root.querySelectorAll("*")) {
    if (isClipped(el)) return el;
  }
  return null;
}
