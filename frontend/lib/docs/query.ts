/*
 * A TypeScript port of Tailbee's query language (internal/storage/query: query.go and
 * match.go), used by the docs playground. It follows the Go parser term by term, including
 * its error messages; regexes use JavaScript syntax instead of Go's RE2.
 */

export const LEVELS = ["unknown", "trace", "debug", "info", "warn", "error", "fatal"] as const;
export type Level = (typeof LEVELS)[number];

const LEVEL_ALIASES: Record<string, Level> = {
  trace: "trace", trc: "trace", verbose: "trace",
  debug: "debug", dbg: "debug", d: "debug",
  info: "info", inf: "info", information: "info", notice: "info", i: "info", log: "info",
  warn: "warn", warning: "warn", wrn: "warn", w: "warn",
  error: "error", err: "error", e: "error", crit: "error", critical: "error", alert: "error", severe: "error",
  fatal: "fatal", panic: "fatal", emerg: "fatal", emergency: "fatal", ftl: "fatal", f: "fatal",
  unknown: "unknown", none: "unknown",
};

export type Key = "level" | "container" | "project" | "service" | "image" | "host" | "stream" | "request_id" | "template" | "field";

const KEY_ALIASES: Record<string, Key> = {
  level: "level", lvl: "level", severity: "level",
  container: "container", c: "container", name: "container",
  project: "project", compose: "project",
  service: "service", svc: "service",
  image: "image", host: "host", stream: "stream",
  template: "template", pattern: "template",
  request_id: "request_id", rid: "request_id", trace: "request_id", trace_id: "request_id", req: "request_id",
};

export type Cmp = "=" | ">" | ">=" | "<" | "<=";

export interface Filter {
  kind: "filter";
  key: Key;
  field?: string;
  values: string[];
  cmp: Cmp;
  negate: boolean;
  levels?: Level[];
  span: [number, number];
}
export interface Text {
  kind: "text";
  value: string;
  phrase: boolean;
  prefix: boolean;
  negate: boolean;
  span: [number, number];
}
export interface Regex {
  kind: "regex";
  source: string;
  re: RegExp;
  negate: boolean;
  span: [number, number];
}
export interface TimeBound {
  kind: "time";
  bound: "since" | "until";
  raw: string;
  at: Date;
  span: [number, number];
}
export type Term = Filter | Text | Regex | TimeBound;

export interface Query {
  terms: Term[];
}

export class QueryError extends Error {
  constructor(
    message: string,
    public pos: number,
    public end: number,
  ) {
    super(message);
  }
}

const isSpace = (c: string | undefined) => c === " " || c === "\t" || c === "\n" || c === "\r";
const isIdent = (s: string) => /^[\p{L}_@][\p{L}\p{N}_@.-]*$/u.test(s);

export function parseDuration(s: string): number | null {
  if (!s) return null;
  const unit = s[s.length - 1];
  if (unit === "d" || unit === "w") {
    const n = Number(s.slice(0, -1));
    if (!Number.isFinite(n) || s.length < 2) return null;
    return n * 86_400_000 * (unit === "w" ? 7 : 1);
  }
  // Go durations: 1h30m, 90s, 500ms…
  const re = /(\d+(?:\.\d+)?)(ns|us|µs|ms|s|m|h)/g;
  let total = 0;
  let consumed = 0;
  let m: RegExpExecArray | null;
  const mult: Record<string, number> = { ns: 1e-6, us: 1e-3, µs: 1e-3, ms: 1, s: 1e3, m: 6e4, h: 36e5 };
  while ((m = re.exec(s))) {
    if (m.index !== consumed) return null;
    total += Number(m[1]) * mult[m[2]!]!;
    consumed = m.index + m[0].length;
  }
  return consumed === s.length && consumed > 0 ? total : null;
}

function parseTime(v: string, now: Date): Date {
  if (v === "now") return now;
  const d = parseDuration(v);
  if (d !== null) return new Date(now.getTime() - d);
  if (/^\d{4}-\d{2}-\d{2}([T ]\d{2}:\d{2}(:\d{2}(\.\d+)?)?)?(Z|[+-]\d{2}:\d{2})?$/.test(v)) {
    const iso = v.replace(" ", "T");
    const t = new Date(/Z|[+-]\d{2}:\d{2}$/.test(iso) || iso.length === 10 ? (iso.length === 10 ? `${iso}T00:00:00Z` : iso) : `${iso}Z`);
    if (!Number.isNaN(t.getTime())) return t;
  }
  throw new Error(`invalid time "${v}" (use 2h, 7d, or 2006-01-02T15:04)`);
}

function splitValues(v: string): string[] {
  return v
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

function resolveLevels(cmp: Cmp, value: string): Level[] {
  const named: Level[] = [];
  for (const v of splitValues(value)) {
    const l = LEVEL_ALIASES[v.toLowerCase()];
    if (!l) throw new Error(`unknown level "${v}"`);
    named.push(l);
  }
  if (cmp === "=") return named;
  if (named.length !== 1) throw new Error("level comparison needs a single level");
  const pivot = LEVELS.indexOf(named[0]!);
  return LEVELS.filter((l, i) => l !== "unknown" && ((cmp === ">=" && i >= pivot) || (cmp === ">" && i > pivot) || (cmp === "<=" && i <= pivot) || (cmp === "<" && i < pivot)));
}

export function parse(src: string, now = new Date()): Query {
  const terms: Term[] = [];
  let i = 0;

  const quoted = (): string => {
    const start = i;
    i++;
    let b = "";
    while (i < src.length) {
      const c = src[i]!;
      if (c === "\\" && i + 1 < src.length) {
        b += src[i + 1];
        i += 2;
        continue;
      }
      if (c === '"') {
        i++;
        return b;
      }
      b += c;
      i++;
    }
    throw new QueryError("unterminated quote", start, src.length);
  };

  const regex = (start: number, negate: boolean) => {
    i++;
    let b = "";
    let closed = false;
    while (i < src.length) {
      const c = src[i]!;
      if (c === "\\" && src[i + 1] === "/") {
        b += "/";
        i += 2;
        continue;
      }
      if (c === "/") {
        closed = true;
        i++;
        break;
      }
      b += c;
      i++;
    }
    if (!closed) throw new QueryError("unterminated regex", start, src.length);
    let flags = "";
    while (i < src.length && !isSpace(src[i])) {
      if (src[i] !== "i") throw new QueryError(`unknown regex flag "${src[i]}"`, i, i + 1);
      flags = "i";
      i++;
    }
    let re: RegExp;
    try {
      re = new RegExp(b, flags);
    } catch (e) {
      throw new QueryError(`invalid regex: ${(e as Error).message}`, start, i);
    }
    terms.push({ kind: "regex", source: b, re, negate, span: [start, i] });
  };

  const filter = (start: number, rawKey: string, negate: boolean) => {
    const keyEnd = i;
    let raw: string;
    if (src[i] === '"') raw = quoted();
    else {
      const vs = i;
      while (i < src.length && !isSpace(src[i])) i++;
      raw = src.slice(vs, i);
    }
    if (!raw) throw new QueryError(`missing value for "${rawKey}"`, start, keyEnd);
    const lower = rawKey.toLowerCase();
    const fail = (msg: string) => new QueryError(msg, start, i);
    if (["since", "from", "after", "until", "to", "before"].includes(lower)) {
      try {
        terms.push({ kind: "time", bound: ["since", "from", "after"].includes(lower) ? "since" : "until", raw, at: parseTime(raw, now), span: [start, i] });
      } catch (e) {
        throw fail((e as Error).message);
      }
      return;
    }
    const f: Filter = { kind: "filter", key: KEY_ALIASES[lower] ?? "field", values: [], cmp: "=", negate, span: [start, i] };
    if (f.key === "field") f.field = rawKey.replace(/^json\./, "").replace(/^field\./, "");
    let value = raw;
    for (const op of [">=", "<=", ">", "<"] as const) {
      if (value.startsWith(op)) {
        f.cmp = op;
        value = value.slice(op.length);
        break;
      }
    }
    if (!value) throw fail(`missing value for "${rawKey}"`);
    if (f.key === "level") {
      try {
        f.levels = resolveLevels(f.cmp, value);
      } catch (e) {
        throw fail((e as Error).message);
      }
      f.values = [value];
    } else if (f.cmp !== "=") {
      if (f.key !== "field") throw fail(`comparison not supported for "${rawKey}"`);
      if (!Number.isFinite(Number(value))) throw fail(`comparison needs a number, got "${value}"`);
      f.values = [value];
    } else f.values = splitValues(value);
    if (f.key === "template" && f.values.some((v) => !/^-?\d+$/.test(v))) throw fail("template needs a numeric id");
    if (f.key === "stream" && f.values.some((v) => v !== "stdout" && v !== "stderr")) throw fail("stream must be stdout or stderr");
    terms.push(f);
  };

  while (true) {
    while (i < src.length && isSpace(src[i])) i++;
    if (i >= src.length) break;
    const start = i;
    let negate = false;
    if (src[i] === "-" && i + 1 < src.length && !isSpace(src[i + 1])) {
      negate = true;
      i++;
    }
    if (src[i] === '"') {
      const v = quoted();
      if (v) terms.push({ kind: "text", value: v, phrase: true, prefix: false, negate, span: [start, i] });
      continue;
    }
    if (src[i] === "/") {
      regex(start, negate);
      continue;
    }
    const ws = i;
    while (i < src.length && !isSpace(src[i]) && src[i] !== ":" && src[i] !== '"') i++;
    if (src[i] === ":" && i > ws && isIdent(src.slice(ws, i)) && !(src[i + 1] === "/" && src[i + 2] === "/")) {
      const key = src.slice(ws, i);
      i++;
      filter(start, key, negate);
      continue;
    }
    while (i < src.length && !isSpace(src[i])) i++;
    const word = src.slice(ws, i);
    const prefix = word.endsWith("*") && word.length > 1;
    terms.push({ kind: "text", value: prefix ? word.slice(0, -1) : word, phrase: false, prefix, negate, span: [start, i] });
  }
  return { terms };
}

/* ------------------------------------------------------------------ matching */

export interface Entry {
  ts: Date;
  container: string;
  project: string;
  service: string;
  image: string;
  host: string;
  stream: "stdout" | "stderr";
  level: Level;
  message: string;
  requestId?: string;
  templateId?: number;
  fields: Record<string, string>;
}

export function wildcard(pattern: string, s: string): boolean {
  if (!pattern.includes("*")) return pattern.toLowerCase() === s.toLowerCase();
  const p = pattern.toLowerCase().split("*");
  let rest = s.toLowerCase();
  if (!rest.startsWith(p[0]!)) return false;
  rest = rest.slice(p[0]!.length);
  for (const part of p.slice(1, -1)) {
    const idx = rest.indexOf(part);
    if (idx < 0) return false;
    rest = rest.slice(idx + part.length);
  }
  return rest.endsWith(p[p.length - 1]!);
}

function compareField(f: Filter, value: string | undefined): boolean {
  if (value === undefined) return false;
  if (f.cmp === "=") return f.values.some((v) => wildcard(v, value));
  const a = Number(value);
  const b = Number(f.values[0]);
  if (!Number.isFinite(a) || !Number.isFinite(b) || value === "") return false;
  return f.cmp === ">" ? a > b : f.cmp === ">=" ? a >= b : f.cmp === "<" ? a < b : a <= b;
}

/**
 * "history" is stored search: words go through SQLite FTS5 (unicode61 tokenizer), so they
 * match whole words, or word prefixes with a trailing *. "live" is the live-tail matcher,
 * which looks for the text anywhere in the line.
 */
export type Mode = "history" | "live";

const words = (s: string) =>
  s
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean);

function ftsMatch(t: Text, message: string): boolean {
  const want = words(t.value);
  if (!want.length) return true; // no indexable characters: the term is ignored
  const have = words(message);
  for (let i = 0; i + want.length <= have.length; i++) {
    if (want.every((w, j) => (t.prefix && j === want.length - 1 ? have[i + j]!.startsWith(w) : have[i + j] === w))) return true;
  }
  return false;
}

/** Whether one term matches an entry (ignoring negation). */
export function termMatches(t: Term, e: Entry, mode: Mode = "history"): boolean {
  switch (t.kind) {
    case "time":
      return t.bound === "since" ? e.ts >= t.at : e.ts <= t.at;
    case "text":
      return mode === "history" ? ftsMatch(t, e.message) : e.message.toLowerCase().includes(t.value.toLowerCase());
    case "regex":
      return t.re.test(e.message);
    case "filter":
      switch (t.key) {
        case "level":
          return t.levels!.includes(e.level);
        case "stream":
          return t.values.includes(e.stream);
        case "request_id":
          return compareField(t, e.requestId || undefined);
        case "template":
          return !!e.templateId && compareField(t, String(e.templateId));
        case "field":
          return compareField(t, e.fields[t.field!]);
        case "container":
          return t.values.some((v) => wildcard(v, e.container));
        default:
          return t.values.some((v) => wildcard(v, e[t.key as "project" | "service" | "image" | "host"]));
      }
  }
}

export function matches(q: Query, e: Entry, mode: Mode = "history"): boolean {
  return q.terms.every((t) => termMatches(t, e, mode) !== ("negate" in t && t.negate));
}

/** A plain-English description of a term, for the playground. */
export function explain(t: Term): string {
  const not = "negate" in t && t.negate;
  switch (t.kind) {
    case "time":
      return `${t.bound === "since" ? "at or after" : "at or before"} ${t.at.toISOString().replace(".000", "")}`;
    case "text":
      return `${not ? "does not contain" : "contains"} ${t.phrase ? "the phrase" : t.prefix ? "a word starting with" : "the word"} "${t.value}"`;
    case "regex":
      return `${not ? "does not match" : "matches"} the regular expression /${t.source}/${t.re.flags}`;
    case "filter": {
      const vals = t.values.join(" or ");
      const cmpWord: Record<Cmp, string> = { "=": "is", ">": "is more than", ">=": "is at least", "<": "is less than", "<=": "is at most" };
      if (t.key === "level") return `level ${not ? "is not" : "is"} ${t.levels!.join(", ") || "(none)"}`;
      const subject = t.key === "field" ? `field "${t.field}"` : t.key.replace("_", " ");
      return `${subject} ${not ? "is not" : cmpWord[t.cmp]} ${vals}${t.cmp === "=" && t.values.some((v) => v.includes("*")) ? " (* is a wildcard)" : ""}`;
    }
  }
}
