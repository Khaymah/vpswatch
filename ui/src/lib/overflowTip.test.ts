import { describe, expect, it } from "vitest";
import { TIP_GAP, TIP_MARGIN, tipPosition } from "./overflowTip";

const view = { width: 1000, height: 800 };
const tip = { width: 200, height: 40 };

describe("tipPosition", () => {
  it("centres under the anchor", () => {
    expect(tipPosition({ left: 400, top: 100, bottom: 120, width: 200 }, tip, view)).toEqual({ left: 400, top: 120 + TIP_GAP });
  });

  it("keeps the tip inside the left and right edges", () => {
    expect(tipPosition({ left: 0, top: 100, bottom: 120, width: 40 }, tip, view).left).toBe(TIP_MARGIN);
    expect(tipPosition({ left: 960, top: 100, bottom: 120, width: 40 }, tip, view).left).toBe(view.width - tip.width - TIP_MARGIN);
  });

  it("flips above when there is no room below", () => {
    expect(tipPosition({ left: 400, top: 760, bottom: 780, width: 200 }, tip, view).top).toBe(760 - TIP_GAP - tip.height);
  });

  it("never goes off the top on a tiny viewport", () => {
    expect(tipPosition({ left: 0, top: 10, bottom: 30, width: 100 }, tip, { width: 300, height: 60 }).top).toBe(TIP_MARGIN);
  });
});
