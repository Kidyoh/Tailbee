import { describe, expect, it } from "vitest";
import { hexPath, hexSpiral, hexToPixel } from "./hex";

describe("hexSpiral", () => {
  it("fills rings in order without duplicates", () => {
    const cells = hexSpiral(19);
    expect(cells).toHaveLength(19);
    expect(new Set(cells.map((c) => `${c.q},${c.r}`)).size).toBe(19);
    expect(cells[0]).toEqual({ q: 0, r: 0 });
    // the first ring holds the six neighbours of the centre
    for (const c of cells.slice(1, 7)) expect(Math.max(Math.abs(c.q), Math.abs(c.r), Math.abs(-c.q - c.r))).toBe(1);
    for (const c of cells.slice(7)) expect(Math.max(Math.abs(c.q), Math.abs(c.r), Math.abs(-c.q - c.r))).toBe(2);
  });
  it("handles zero", () => {
    expect(hexSpiral(0)).toEqual([]);
  });
});

describe("hexToPixel", () => {
  it("places neighbours one hex width apart", () => {
    const [x0, y0] = hexToPixel(0, 0, 10);
    const [x1, y1] = hexToPixel(1, 0, 10);
    expect(Math.hypot(x1 - x0, y1 - y0)).toBeCloseTo(10 * Math.sqrt(3));
  });
});

describe("hexPath", () => {
  it("draws a closed path", () => {
    expect(hexPath(10)).toMatch(/^M.*Z$/);
    expect(hexPath(10, 2)).toContain("Q");
  });
});
