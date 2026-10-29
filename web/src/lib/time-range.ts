import { useEffect, useState } from "react";
import { create } from "zustand";
import { persist } from "zustand/middleware";

/**
 * The global time range. Every chart and query reads it; brushing any chart sets it.
 * "live" is a rolling window that refreshes often; relative presets roll too but refresh less.
 */
export type TimeRange =
  | { kind: "live" }
  | { kind: "relative"; preset: Preset }
  | { kind: "absolute"; from: number; to: number };

export const PRESETS = ["5m", "15m", "1h", "6h", "24h", "7d"] as const;
export type Preset = (typeof PRESETS)[number];

export const PRESET_MS: Record<Preset, number> = {
  "5m": 5 * 60_000,
  "15m": 15 * 60_000,
  "1h": 3600_000,
  "6h": 6 * 3600_000,
  "24h": 86400_000,
  "7d": 7 * 86400_000,
};

export const PRESET_LABEL: Record<Preset, string> = {
  "5m": "Last 5 minutes",
  "15m": "Last 15 minutes",
  "1h": "Last hour",
  "6h": "Last 6 hours",
  "24h": "Last 24 hours",
  "7d": "Last 7 days",
};

export const LIVE_WINDOW_MS = 15 * 60_000;

interface TimeRangeState {
  range: TimeRange;
  history: TimeRange[];
  setRange: (r: TimeRange) => void;
  setAbsolute: (from: number, to: number) => void;
  back: () => void;
}

export const useTimeRange = create<TimeRangeState>()(
  persist(
    (set, get) => ({
      range: { kind: "relative", preset: "1h" },
      history: [],
      setRange: (r) => set({ range: r, history: [...get().history.slice(-19), get().range] }),
      setAbsolute: (from, to) => {
        if (to - from < 1000) return;
        get().setRange({ kind: "absolute", from: Math.round(from), to: Math.round(to) });
      },
      back: () => {
        const h = get().history;
        const prev = h[h.length - 1];
        if (prev) set({ range: prev, history: h.slice(0, -1) });
      },
    }),
    { name: "tailbee-time-range", partialize: (s) => ({ range: s.range }) },
  ),
);

/** Refresh cadence for a range, in ms (0 = static). */
export function refreshInterval(r: TimeRange): number {
  if (r.kind === "live") return 5_000;
  if (r.kind === "relative") return PRESET_MS[r.preset] <= 3600_000 ? 15_000 : 60_000;
  return 0;
}

export function resolveRange(r: TimeRange, now: number): { from: number; to: number } {
  switch (r.kind) {
    case "live":
      return { from: now - LIVE_WINDOW_MS, to: now };
    case "relative":
      return { from: now - PRESET_MS[r.preset], to: now };
    case "absolute":
      return { from: r.from, to: r.to };
  }
}

export function rangeLabel(r: TimeRange): string {
  if (r.kind === "live") return "Live";
  if (r.kind === "relative") return PRESET_LABEL[r.preset];
  const f = new Date(r.from);
  const t = new Date(r.to);
  const sameDay = f.toDateString() === t.toDateString();
  const time = (d: Date) => d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const date = (d: Date) => d.toLocaleDateString([], { month: "short", day: "numeric" });
  return sameDay ? `${date(f)} ${time(f)} – ${time(t)}` : `${date(f)} ${time(f)} – ${date(t)} ${time(t)}`;
}

/**
 * Resolves the global range against a clock that ticks at the range's refresh cadence, so
 * query keys stay stable between refreshes.
 */
export function useResolvedRange(): { from: number; to: number; range: TimeRange; refreshMs: number } {
  const range = useTimeRange((s) => s.range);
  const refreshMs = refreshInterval(range);
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    setNow(Date.now());
    if (!refreshMs) return;
    const id = setInterval(() => setNow(Date.now()), refreshMs);
    return () => clearInterval(id);
  }, [range, refreshMs]);
  const { from, to } = resolveRange(range, now);
  return { from, to, range, refreshMs };
}

export const iso = (ms: number) => new Date(ms).toISOString();
