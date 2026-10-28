import { describe, expect, it } from "vitest";
import { addFilter, completionAt, quoteValue, textTerms, tokenize } from "./query-syntax";

const kinds = (q: string) => tokenize(q).filter((t) => t.kind !== "space").map((t) => `${t.kind}:${t.text}`);

describe("tokenize", () => {
  it("splits the spec example", () => {
    expect(kinds('level:error container:api "timeout" since:2h')).toEqual([
      "key:level:",
      "value:error",
      "key:container:",
      "value:api",
      'phrase:"timeout"',
      "key:since:",
      "value:2h",
    ]);
  });

  it("handles negation, regex, quoted values and URLs", () => {
    expect(kinds('-healthz /time(d)?out/i msg:"a b" http://x')).toEqual([
      "negate:-",
      "text:healthz",
      "regex:/time(d)?out/i",
      "key:msg:",
      'value:"a b"',
      "text:http://x",
    ]);
  });

  it("marks unterminated quotes and regexes as errors", () => {
    expect(kinds('"open')).toEqual(['error:"open']);
    expect(kinds("/abc")).toEqual(["error:/abc"]);
  });

  it("covers the whole input without gaps", () => {
    const q = 'a  -b:"c d"  /e/ f';
    const toks = tokenize(q);
    expect(toks.map((t) => t.text).join("")).toBe(q);
  });

  it("resolves key aliases", () => {
    expect(tokenize("c:api")[0]!.key).toBe("container");
    expect(tokenize("user_id:4")[0]!.key).toBe("field:user_id");
  });
});

describe("completionAt", () => {
  it("completes keys while typing a word", () => {
    expect(completionAt("lev", 3)).toEqual({ type: "key", prefix: "lev", start: 0, end: 3 });
  });

  it("completes values after a colon and inside lists", () => {
    expect(completionAt("level:", 6)).toMatchObject({ type: "value", key: "level", prefix: "" });
    expect(completionAt("container:api,wo", 16)).toMatchObject({ type: "value", key: "container", prefix: "wo", start: 14 });
  });
});

describe("helpers", () => {
  it("quotes only when needed", () => {
    expect(quoteValue("api")).toBe("api");
    expect(quoteValue("a b")).toBe('"a b"');
    expect(quoteValue('say "hi"')).toBe('"say \\"hi\\""');
  });

  it("extracts positive text terms", () => {
    expect(textTerms('level:error timeout -noise "conn reset" pre*')).toEqual(["timeout", "conn reset", "pre"]);
  });

  it("adds and flips filters", () => {
    expect(addFilter("timeout", "status", "500")).toBe("timeout status:500");
    expect(addFilter("timeout status:500", "status", "500", true)).toBe("timeout -status:500");
    expect(addFilter("", "msg", "a b")).toBe('msg:"a b"');
  });
});
