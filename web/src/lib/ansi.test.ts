import { describe, expect, it } from "vitest";
import { parseAnsi, stripAnsi } from "./ansi";

describe("parseAnsi", () => {
  it("returns plain text untouched", () => {
    expect(parseAnsi("hello")).toEqual([{ text: "hello", classes: [] }]);
  });

  it("maps SGR colors and resets", () => {
    const spans = parseAnsi("\x1b[31mERROR\x1b[0m boom");
    expect(spans).toEqual([
      { text: "ERROR", classes: ["ansi-fg-1"] },
      { text: " boom", classes: [] },
    ]);
  });

  it("handles bold, bright colors and combined params", () => {
    const [s] = parseAnsi("\x1b[1;92mok");
    expect(s!.classes).toEqual(["ansi-bold", "ansi-fg-2"]);
  });

  it("supports 256-color and truecolor", () => {
    expect(parseAnsi("\x1b[38;5;208mx")[0]!.style?.color).toMatch(/^rgb\(/);
    expect(parseAnsi("\x1b[38;2;10;20;30mx")[0]!.style?.color).toBe("rgb(10,20,30)");
  });

  it("drops non-SGR escapes", () => {
    expect(stripAnsi("\x1b[2K\x1b[1Gprogress\x1b]0;title\x07")).toBe("progress");
  });
});
