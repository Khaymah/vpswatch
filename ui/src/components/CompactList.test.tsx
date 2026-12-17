import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CompactList } from "./CompactList";

const row = (g: { key: string; items: number[] }) => ({ title: g.key, value: `${g.items.length}` });

describe("CompactList", () => {
  it("shows one row per group with a repeat count", () => {
    const html = renderToString(<CompactList items={[1, 2, 3, 4]} keyOf={String} groupBy={(n) => (n % 2 ? "odd" : "even")} row={row} label="l" empty="none" />);
    expect(html.match(/class="clist-row"/g)).toHaveLength(2);
    expect(html).toContain("×<!-- -->2");
    expect(html).not.toContain("none");
  });

  it("renders a window of a long list and reserves space for the rest", () => {
    const items = Array.from({ length: 500 }, (_, i) => i);
    const html = renderToString(<CompactList items={items} keyOf={String} row={row} label="l" empty="none" />);
    const rows = html.match(/class="clist-row"/g) ?? [];
    expect(rows.length).toBeGreaterThan(0);
    expect(rows.length).toBeLessThan(30);
    expect(html).toContain('aria-setsize="500"');
    expect(html).toMatch(/padding-bottom:\d+px/);
  });

  it("shows the empty line when there is nothing to list", () => {
    expect(renderToString(<CompactList items={[]} keyOf={String} row={row} label="l" empty="none" />)).toContain("none");
  });
});
