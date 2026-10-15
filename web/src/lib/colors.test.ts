import { describe, expect, it } from "vitest";
import { containerHue, cssColorToHex, oklchToHex } from "./colors";

describe("colors", () => {
  it("converts OKLCH to sRGB hex", () => {
    expect(oklchToHex(1, 0, 0)).toBe("#ffffff");
    expect(oklchToHex(0, 0, 0)).toBe("#000000");
    expect(oklchToHex(0.628, 0.2577, 29.23)).toBe("#ff0000");
  });

  it("parses computed token strings", () => {
    expect(cssColorToHex("oklch(1 0 0)")).toBe("#ffffff");
    expect(cssColorToHex(" oklch(0 0 0 / 0.5) ")).toBe("#00000080");
    expect(cssColorToHex("#abc")).toBe("#abc");
  });

  it("assigns stable container hues outside the error red range", () => {
    expect(containerHue("api")).toBe(containerHue("api"));
    const hues = ["api", "worker", "db", "cache", "gateway", "x", "y", "z"].map(containerHue);
    for (const h of hues) expect(h < 15 || h > 40).toBe(true);
  });
});
