/** A run of text with ANSI SGR styling applied. */
export interface AnsiSpan {
  text: string;
  classes: string[];
  style?: { color?: string; background?: string };
}

interface State {
  bold: boolean;
  dim: boolean;
  italic: boolean;
  underline: boolean;
  fg?: number | string; // 0-7 class index, or css color
  bg?: number | string;
}

const ESC_RE = /\x1b\[([0-9;]*)([A-Za-z])|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-Z\\-_]/g;

function color256(n: number): string {
  if (n < 16) {
    const base = [
      "#4b5563", "#ef4444", "#22c55e", "#eab308", "#3b82f6", "#d946ef", "#06b6d4", "#d1d5db",
      "#6b7280", "#f87171", "#4ade80", "#facc15", "#60a5fa", "#e879f9", "#22d3ee", "#f9fafb",
    ];
    return base[n]!;
  }
  if (n < 232) {
    const v = n - 16;
    const c = (x: number) => (x === 0 ? 0 : 55 + x * 40);
    return `rgb(${c(Math.floor(v / 36))},${c(Math.floor(v / 6) % 6)},${c(v % 6)})`;
  }
  const g = 8 + (n - 232) * 10;
  return `rgb(${g},${g},${g})`;
}

function applySgr(params: number[], st: State) {
  for (let i = 0; i < params.length; i++) {
    const p = params[i]!;
    if (p === 0) {
      st.bold = st.dim = st.italic = st.underline = false;
      st.fg = st.bg = undefined;
    } else if (p === 1) st.bold = true;
    else if (p === 2) st.dim = true;
    else if (p === 3) st.italic = true;
    else if (p === 4) st.underline = true;
    else if (p === 22) st.bold = st.dim = false;
    else if (p === 23) st.italic = false;
    else if (p === 24) st.underline = false;
    else if (p >= 30 && p <= 37) st.fg = p - 30;
    else if (p >= 90 && p <= 97) st.fg = p - 90;
    else if (p === 39) st.fg = undefined;
    else if (p >= 40 && p <= 47) st.bg = p - 40;
    else if (p >= 100 && p <= 107) st.bg = p - 100;
    else if (p === 49) st.bg = undefined;
    else if (p === 38 || p === 48) {
      let c: string | undefined;
      if (params[i + 1] === 5 && params[i + 2] !== undefined) {
        c = color256(params[i + 2]!);
        i += 2;
      } else if (params[i + 1] === 2 && params[i + 4] !== undefined) {
        c = `rgb(${params[i + 2]},${params[i + 3]},${params[i + 4]})`;
        i += 4;
      }
      if (p === 38) st.fg = c;
      else st.bg = c;
    }
  }
}

function spanFor(text: string, st: State): AnsiSpan {
  const classes: string[] = [];
  const style: AnsiSpan["style"] = {};
  if (st.bold) classes.push("ansi-bold");
  if (st.dim) classes.push("ansi-dim");
  if (st.italic) classes.push("ansi-italic");
  if (st.underline) classes.push("ansi-underline");
  if (typeof st.fg === "number") classes.push(`ansi-fg-${st.fg}`);
  else if (st.fg) style.color = st.fg;
  if (typeof st.bg === "number") classes.push(`ansi-bg-${st.bg}`);
  else if (st.bg) style.background = st.bg;
  return style.color || style.background ? { text, classes, style } : { text, classes };
}

export function hasAnsi(s: string): boolean {
  return s.includes("\x1b");
}

/** Splits a line into styled spans. Non-SGR escape sequences are dropped. */
export function parseAnsi(input: string): AnsiSpan[] {
  if (!hasAnsi(input)) return [{ text: input, classes: [] }];
  const spans: AnsiSpan[] = [];
  const st: State = { bold: false, dim: false, italic: false, underline: false };
  let last = 0;
  ESC_RE.lastIndex = 0;
  for (let m = ESC_RE.exec(input); m; m = ESC_RE.exec(input)) {
    if (m.index > last) spans.push(spanFor(input.slice(last, m.index), st));
    if (m[2] === "m") {
      const params = (m[1] || "0").split(";").map((x) => (x === "" ? 0 : parseInt(x, 10)));
      applySgr(params, st);
    }
    last = ESC_RE.lastIndex;
  }
  if (last < input.length) spans.push(spanFor(input.slice(last), st));
  return spans;
}

export function stripAnsi(input: string): string {
  return hasAnsi(input) ? input.replace(ESC_RE, "") : input;
}
