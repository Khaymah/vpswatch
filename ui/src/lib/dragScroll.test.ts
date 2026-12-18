import { describe, expect, it } from "vitest";
import { DRAG_THRESHOLD_PX, dragged, revealDelta, wheelToInline } from "./dragScroll";

describe("dragged", () => {
  it("starts only past the threshold, in either direction", () => {
    expect(dragged(DRAG_THRESHOLD_PX, false)).toBe(false);
    expect(dragged(DRAG_THRESHOLD_PX + 1, false)).toBe(true);
    expect(dragged(-(DRAG_THRESHOLD_PX + 1), false)).toBe(true);
  });

  it("stays dragging once started", () => {
    expect(dragged(0, true)).toBe(true);
  });
});

describe("wheelToInline", () => {
  it("turns a vertical wheel into inline scroll, flipped for RTL", () => {
    expect(wheelToInline(0, 40, false)).toBe(40);
    expect(wheelToInline(0, 40, true)).toBe(-40);
  });

  it("leaves a horizontal wheel to the browser", () => {
    expect(wheelToInline(30, 10, false)).toBe(0);
  });
});

describe("revealDelta", () => {
  const box = { left: 100, right: 300 };
  it("leaves a visible tab alone", () => expect(revealDelta({ left: 120, right: 180 }, box)).toBe(0));
  it("scrolls toward a tab cut on the right", () => expect(revealDelta({ left: 280, right: 340 }, box)).toBe(48));
  it("scrolls toward a tab cut on the left", () => expect(revealDelta({ left: 60, right: 120 }, box)).toBe(-48));
  it("ignores a tab wider than the strip", () => expect(revealDelta({ left: 0, right: 400 }, box)).toBe(0));
});
