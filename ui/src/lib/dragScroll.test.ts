import { describe, expect, it } from "vitest";
import { DRAG_THRESHOLD_PX, dragged, wheelToInline } from "./dragScroll";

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
