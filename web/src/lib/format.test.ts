import { describe, expect, it } from "vitest";
import { formatBytes, formatCompact, formatDuration, formatPercent, formatRate, formatRelative, stripLeadingTimestamp } from "./format";

describe("format", () => {
  it("formats sizes and counts", () => {
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1536)).toBe("1.5 KB");
    expect(formatBytes(64 * 1024 * 1024)).toBe("64 MB");
    expect(formatCompact(9_999)).toBe("9,999");
    expect(formatCompact(123_456)).toBe("123.5K");
  });

  it("formats rates and percentages", () => {
    expect(formatRate(0)).toBe("0");
    expect(formatRate(0.123)).toBe("0.12");
    expect(formatRate(4.56)).toBe("4.6");
    expect(formatPercent(0.0004)).toBe("<0.1%");
    expect(formatPercent(0.083)).toBe("8.3%");
  });

  it("formats relative times and durations", () => {
    const now = 1_000_000_000_000;
    expect(formatRelative(now - 2000, now)).toBe("just now");
    expect(formatRelative(now - 125_000, now)).toBe("2m ago");
    expect(formatRelative(now - 3 * 3600_000, now)).toBe("3h ago");
    expect(formatDuration(3 * 3600_000 + 20 * 60_000)).toBe("3h 20m");
    expect(formatDuration(26 * 3600_000)).toBe("1d 2h");
  });

  it("strips leading timestamps for previews", () => {
    expect(stripLeadingTimestamp("2026-10-15 20:53:13.000 UTC [8916] ERROR: x")).toBe("[8916] ERROR: x");
    expect(stripLeadingTimestamp("2026-10-15T20:53:34.026Z DEBUG cache")).toBe("DEBUG cache");
    expect(stripLeadingTimestamp("no timestamp")).toBe("no timestamp");
  });
});
