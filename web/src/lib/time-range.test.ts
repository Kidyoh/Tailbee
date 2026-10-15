import { describe, expect, it } from "vitest";
import { LIVE_WINDOW_MS, refreshInterval, resolveRange } from "./time-range";

describe("time range", () => {
  const now = 1_700_000_000_000;
  it("resolves live, relative and absolute ranges", () => {
    expect(resolveRange({ kind: "live" }, now)).toEqual({ from: now - LIVE_WINDOW_MS, to: now });
    expect(resolveRange({ kind: "relative", preset: "1h" }, now)).toEqual({ from: now - 3600_000, to: now });
    expect(resolveRange({ kind: "absolute", from: 1, to: 2 }, now)).toEqual({ from: 1, to: 2 });
  });

  it("refreshes rolling ranges only", () => {
    expect(refreshInterval({ kind: "live" })).toBe(5000);
    expect(refreshInterval({ kind: "relative", preset: "7d" })).toBe(60_000);
    expect(refreshInterval({ kind: "absolute", from: 1, to: 2 })).toBe(0);
  });
});
