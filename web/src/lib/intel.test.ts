import { describe, expect, it } from "vitest";
import { levelTimeData, mergeSpans, severityRank, templateParts } from "./intel";

describe("templateParts", () => {
  it("splits variables from literals", () => {
    expect(templateParts("GET /users/<NUM> took <NUM>ms from <IP>")).toEqual([
      { text: "GET /users/", variable: false },
      { text: "<NUM>", variable: true },
      { text: " took ", variable: false },
      { text: "<NUM>", variable: true },
      { text: "ms from ", variable: false },
      { text: "<IP>", variable: true },
    ]);
  });
  it("leaves plain text alone", () => {
    expect(templateParts("ready")).toEqual([{ text: "ready", variable: false }]);
  });
});

describe("levelTimeData", () => {
  it("folds fatal into error and orders errors first", () => {
    const d = levelTimeData({
      buckets: 2,
      from: "2026-01-01T00:00:00Z",
      fromRollups: false,
      partial: false,
      sampleRate: 1,
      stepMs: 60_000,
      tookMs: 1,
      total: [3, 3],
      series: [
        { key: "info", label: "info", total: 2, counts: [1, 1] },
        { key: "fatal", label: "fatal", total: 1, counts: [1, 0] },
        { key: "error", label: "error", total: 3, counts: [1, 2] },
      ],
    });
    expect(d?.series.map((s) => s.key)).toEqual(["error", "info"]);
    expect(d?.series[0]?.values).toEqual([2, 2]);
  });
});

describe("severityRank", () => {
  it("orders severities", () => {
    expect(severityRank("critical")).toBeGreaterThan(severityRank("high"));
    expect(severityRank("bogus")).toBe(0);
  });
});

describe("mergeSpans", () => {
  it("merges overlaps and keeps the worst severity", () => {
    expect(
      mergeSpans([
        { from: 10, to: 20, severity: "low" },
        { from: 0, to: 5, severity: "medium" },
        { from: 15, to: 30, severity: "critical" },
        { from: 40, to: 50, severity: "high" },
      ]),
    ).toEqual([
      { from: 0, to: 5, severity: "medium" },
      { from: 10, to: 30, severity: "critical" },
      { from: 40, to: 50, severity: "high" },
    ]);
  });
});
