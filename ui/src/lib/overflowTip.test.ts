import { describe, expect, it } from "vitest";
import { TIP_GAP, TIP_MARGIN, tipBeside, tipPosition } from "./overflowTip";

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

describe("tipBeside", () => {
  const anchor = { left: 100, top: 200, bottom: 240, width: 44 };

  it("sits after the anchor in LTR and before it in RTL, centred vertically", () => {
    expect(tipBeside(anchor, tip, view, false)).toEqual({ left: 144 + TIP_GAP, top: 200 });
    expect(tipBeside({ ...anchor, left: 900 }, tip, view, true)).toEqual({ left: 900 - TIP_GAP - tip.width, top: 200 });
  });

  it("stays on screen at the edges", () => {
    expect(tipBeside({ ...anchor, left: 10 }, tip, view, true).left).toBe(TIP_MARGIN);
    expect(tipBeside({ ...anchor, top: 790, bottom: 800 }, tip, view, false).top).toBe(view.height - tip.height - TIP_MARGIN);
  });
});
