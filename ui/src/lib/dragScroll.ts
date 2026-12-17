export const DRAG_THRESHOLD_PX = 4;
export const DRAG_SCROLL_SELECTOR = ".seg";

export function scrollable(el: Element | null): el is HTMLElement {
  return el instanceof HTMLElement && el.scrollWidth > el.clientWidth + 1;
}

export function dragged(dx: number, active: boolean): boolean {
  return active || Math.abs(dx) > DRAG_THRESHOLD_PX;
}

export function wheelToInline(dx: number, dy: number, rtl: boolean): number {
  if (Math.abs(dx) >= Math.abs(dy)) return 0;
  return rtl ? -dy : dy;
}
