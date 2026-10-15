import { describe, expect, it } from "vitest";
import { lttb } from "./lttb";

describe("lttb", () => {
  it("keeps first and last points and the requested size", () => {
    const xs = Array.from({ length: 10_000 }, (_, i) => i);
    const ys = xs.map((x) => Math.sin(x / 100) * 10);
    const [ox, oy] = lttb(xs, ys, 200);
    expect(ox).toHaveLength(200);
    expect(oy).toHaveLength(200);
    expect(ox[0]).toBe(0);
    expect(ox[199]).toBe(9_999);
    // x stays monotonic
    for (let i = 1; i < ox.length; i++) expect(ox[i]!).toBeGreaterThan(ox[i - 1]!);
  });

  it("preserves spikes", () => {
    const xs = Array.from({ length: 1000 }, (_, i) => i);
    const ys = xs.map((x) => (x === 517 ? 1000 : 1));
    const [, oy] = lttb(xs, ys, 50);
    expect(Math.max(...oy)).toBe(1000);
  });

  it("returns input when already small", () => {
    expect(lttb([1, 2, 3], [4, 5, 6], 10)).toEqual([[1, 2, 3], [4, 5, 6]]);
  });
});
