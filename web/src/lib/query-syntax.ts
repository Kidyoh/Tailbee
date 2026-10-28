/**
 * Client-side tokenizer for the query language (mirrors internal/storage/query on the
 * server). Used for syntax highlighting and autocomplete only; the server is authoritative.
 */

export type TokenKind = "key" | "value" | "text" | "phrase" | "regex" | "negate" | "space" | "error";

export interface Token {
  kind: TokenKind;
  text: string;
  start: number;
  end: number;
  /** For key/value tokens, the canonical key name. */
  key?: string;
}

export const KEY_ALIASES: Record<string, string> = {
  level: "level", lvl: "level", severity: "level",
  container: "container", c: "container", name: "container",
  project: "project", compose: "project",
  service: "service", svc: "service",
  image: "image", host: "host", stream: "stream",
  request_id: "request_id", rid: "request_id", trace: "request_id", trace_id: "request_id", req: "request_id",
  since: "since", from: "since", after: "since",
  until: "until", to: "until", before: "until",
};

export const KNOWN_KEYS = ["level", "container", "project", "service", "image", "host", "stream", "request_id", "since", "until"];
export const LEVELS = ["fatal", "error", "warn", "info", "debug", "trace", "unknown"] as const;
export type Level = (typeof LEVELS)[number];

const isSpace = (c: string) => c === " " || c === "\t" || c === "\n";
const IDENT_RE = /^[A-Za-z_@][\w.@-]*$/;

export function tokenize(src: string): Token[] {
  const out: Token[] = [];
  let i = 0;
  const push = (kind: TokenKind, start: number, end: number, key?: string) =>
    out.push({ kind, text: src.slice(start, end), start, end, ...(key ? { key } : {}) });

  const readQuoted = (from: number): number => {
    let j = from + 1;
    while (j < src.length && src[j] !== '"') j += src[j] === "\\" ? 2 : 1;
    return Math.min(j + 1, src.length);
  };

  while (i < src.length) {
    if (isSpace(src[i]!)) {
      const s = i;
      while (i < src.length && isSpace(src[i]!)) i++;
      push("space", s, i);
      continue;
    }
    if (src[i] === "-" && i + 1 < src.length && !isSpace(src[i + 1]!)) {
      push("negate", i, i + 1);
      i++;
    }
    const s = i;
    if (src[i] === '"') {
      i = readQuoted(i);
      push(src[i - 1] === '"' && i - s > 1 ? "phrase" : "error", s, i);
      continue;
    }
    if (src[i] === "/") {
      let j = i + 1;
      while (j < src.length && src[j] !== "/") j += src[j] === "\\" ? 2 : 1;
      if (j >= src.length) {
        push("error", s, src.length);
        i = src.length;
        continue;
      }
      j++;
      while (j < src.length && !isSpace(src[j]!)) j++;
      push("regex", s, j);
      i = j;
      continue;
    }
    let j = i;
    while (j < src.length && !isSpace(src[j]!) && src[j] !== ":" && src[j] !== '"') j++;
    const word = src.slice(i, j);
    if (src[j] === ":" && IDENT_RE.test(word) && !(src[j + 1] === "/" && src[j + 2] === "/")) {
      const key = KEY_ALIASES[word.toLowerCase()] ?? `field:${word}`;
      push("key", i, j + 1, key);
      let k = j + 1;
      if (src[k] === '"') k = readQuoted(k);
      else while (k < src.length && !isSpace(src[k]!)) k++;
      if (k > j + 1) push("value", j + 1, k, key);
      i = k;
      continue;
    }
    while (j < src.length && !isSpace(src[j]!)) j++;
    push("text", i, j);
    i = j;
  }
  return out;
}

/** Context for autocomplete at a caret position. */
export type CompletionContext =
  | { type: "key"; prefix: string; start: number; end: number }
  | { type: "value"; key: string; prefix: string; start: number; end: number };

export function completionAt(src: string, caret: number): CompletionContext | null {
  const tokens = tokenize(src);
  for (let i = 0; i < tokens.length; i++) {
    const t = tokens[i]!;
    if (caret < t.start || caret > t.end) continue;
    if (t.kind === "key" && caret === t.end) {
      const next = tokens[i + 1];
      const end = next && next.kind === "value" ? next.end : caret;
      return { type: "value", key: t.key!, prefix: "", start: caret, end };
    }
    if (t.kind === "value") {
      // complete the last comma-separated item
      const before = src.slice(t.start, caret);
      const comma = before.lastIndexOf(",");
      const start = comma >= 0 ? t.start + comma + 1 : t.start;
      return { type: "value", key: t.key!, prefix: src.slice(start, caret).replace(/^[<>]=?/, ""), start, end: t.end };
    }
    if (t.kind === "text" && caret === t.end) {
      return { type: "key", prefix: t.text, start: t.start, end: t.end };
    }
  }
  return null;
}

/** Quotes a value for insertion into a query if needed. */
export function quoteValue(v: string): string {
  return /^[^\s"]+$/.test(v) && !v.includes(",") ? v : `"${v.replace(/(["\\])/g, "\\$1")}"`;
}

/** Plain text and phrase terms (for highlighting matches in results). */
export function textTerms(src: string): string[] {
  const tokens = tokenize(src);
  const out: string[] = [];
  for (let i = 0; i < tokens.length; i++) {
    const t = tokens[i]!;
    if (tokens[i - 1]?.kind === "negate") continue;
    if (t.kind === "text") out.push(t.text.replace(/\*$/, ""));
    if (t.kind === "phrase") out.push(t.text.slice(1, -1));
  }
  return out.filter((s) => s.length > 1);
}

/** Appends a key:value filter (or replaces the same filter) and returns the new query. */
export function addFilter(src: string, key: string, value: string, negate = false): string {
  const term = `${negate ? "-" : ""}${key}:${quoteValue(value)}`;
  const opposite = `${negate ? "" : "-"}${key}:${quoteValue(value)}`;
  const parts = src.trim().split(/\s+/).filter((p) => p && p !== term && p !== opposite);
  return [...parts, term].join(" ");
}
