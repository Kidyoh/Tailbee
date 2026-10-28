import type { HistogramBody } from "./api/client";
import type { TimeData } from "@/components/charts/time-series";

export type Severity = "low" | "medium" | "high" | "critical";

export const SEVERITIES: Severity[] = ["low", "medium", "high", "critical"];

export const SEVERITY_VAR: Record<string, string> = {
  low: "var(--info)",
  medium: "var(--warn)",
  high: "var(--error)",
  critical: "var(--critical)",
};

export const SEVERITY_SOFT: Record<string, string> = {
  low: "bg-info-soft text-info",
  medium: "bg-warn-soft text-warn",
  high: "bg-error-soft text-error",
  critical: "bg-critical-soft text-critical",
};

export function severityRank(s: string): number {
  return Math.max(0, SEVERITIES.indexOf(s as Severity));
}

export const KIND_LABEL: Record<string, string> = {
  error_spike: "Error spike",
  template_spike: "Pattern spike",
  new_template: "New pattern",
  silent: "Went silent",
  restart_loop: "Restart loop",
  oom: "OOM kill",
  crash: "Crash",
};

export const EVENT_STYLE: Record<string, { color: string; shape: "diamond" | "circle" | "triangle"; label: string }> = {
  deploy: { color: "var(--accent)", shape: "diamond", label: "Deploy" },
  oom: { color: "var(--critical)", shape: "triangle", label: "OOM kill" },
  die: { color: "var(--error)", shape: "triangle", label: "Exited" },
  restart: { color: "var(--warn)", shape: "circle", label: "Restart" },
  start: { color: "var(--success)", shape: "circle", label: "Started" },
  stop: { color: "var(--debug)", shape: "circle", label: "Stopped" },
  health: { color: "var(--warn)", shape: "circle", label: "Health" },
  create: { color: "var(--debug)", shape: "circle", label: "Created" },
  destroy: { color: "var(--debug)", shape: "circle", label: "Removed" },
};

const LEVEL_ORDER = ["error", "warn", "info", "debug"] as const;
const LEVEL_COLOR: Record<string, string> = {
  error: "var(--error)",
  warn: "var(--warn)",
  info: "var(--info)",
  debug: "var(--debug)",
  other: "var(--border-strong)",
};

/**
 * Converts a level-grouped histogram into stacked chart data. Fatal folds into error and
 * trace/unknown into "other"; errors stack at the bottom so they stay visible under volume.
 */
export function levelTimeData(h: HistogramBody | undefined): TimeData | undefined {
  if (!h) return undefined;
  const n = h.buckets || (h.total?.length ?? 0);
  const sums: Record<string, number[]> = {};
  const add = (k: string, vs: number[]) => {
    const a = (sums[k] ??= new Array<number>(n).fill(0));
    vs.forEach((v, i) => (a[i] = (a[i] ?? 0) + v));
  };
  for (const s of h.series ?? []) {
    const k = s.key === "fatal" ? "error" : s.key === "trace" || s.key === "unknown" ? (s.key === "trace" ? "debug" : "other") : s.key;
    add(k, s.counts ?? []);
  }
  const keys = [...LEVEL_ORDER, "other"].filter((k) => sums[k]?.some((v) => v > 0));
  return {
    from: new Date(h.from).getTime(),
    stepMs: h.stepMs,
    series: keys.map((k) => ({ key: k, label: k, color: LEVEL_COLOR[k]!, values: sums[k]! })),
  };
}

/** Splits a template into literal and variable parts for highlighting. */
export function templateParts(text: string): { text: string; variable: boolean }[] {
  const out: { text: string; variable: boolean }[] = [];
  const re = /<(?:NUM|IP|UUID|HEX|TS|ID|\*)>/g;
  let last = 0;
  for (let m = re.exec(text); m; m = re.exec(text)) {
    if (m.index > last) out.push({ text: text.slice(last, m.index), variable: false });
    out.push({ text: m[0], variable: true });
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push({ text: text.slice(last), variable: false });
  return out;
}

/** Merges overlapping [from, to] spans, keeping the highest severity of each merged run. */
export function mergeSpans(spans: { from: number; to: number; severity: string }[], gapMs = 0): { from: number; to: number; severity: string }[] {
  const sorted = [...spans].sort((a, b) => a.from - b.from);
  const out: { from: number; to: number; severity: string }[] = [];
  for (const s of sorted) {
    const last = out[out.length - 1];
    if (last && s.from <= last.to + gapMs) {
      last.to = Math.max(last.to, s.to);
      if (severityRank(s.severity) > severityRank(last.severity)) last.severity = s.severity;
    } else out.push({ ...s });
  }
  return out;
}
