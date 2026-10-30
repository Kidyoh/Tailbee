import { describe, expect, it } from "vitest";
import type { Entry } from "@/lib/api/client";
import { insertInOrder } from "./use-log-stream";

const e = (id: number, ts: string) => ({ id, ts }) as Entry;

describe("insertInOrder", () => {
  it("appends lines in order and slots late ones by time", () => {
    const b: Entry[] = [];
    for (const x of [e(1, "2026-10-29T10:00:01Z"), e(2, "2026-10-29T10:00:03Z"), e(3, "2026-10-29T10:00:02.5Z"), e(4, "2026-10-29T10:00:04Z"), e(5, "2026-10-29T10:00:00.9Z")]) insertInOrder(b, x);
    expect(b.map((x) => x.id)).toEqual([5, 1, 3, 2, 4]);
  });
  it("compares fractional seconds of different lengths by time", () => {
    const b = [e(1, "2026-10-29T10:00:02.245Z")];
    insertInOrder(b, e(2, "2026-10-29T10:00:02.3Z"));
    expect(b.map((x) => x.id)).toEqual([1, 2]);
  });
});

describe("insertInOrder with whole seconds", () => {
  it("puts 10:00:02 before 10:00:02.9", () => {
    const b = [e(1, "2026-10-29T10:00:02.9Z")];
    insertInOrder(b, e(2, "2026-10-29T10:00:02Z"));
    expect(b.map((x) => x.id)).toEqual([2, 1]);
  });
});
