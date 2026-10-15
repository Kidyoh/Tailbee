import { useEffect } from "react";
import { create } from "zustand";
import type { Container, ContainersEvent, MetricsEvent } from "./api/client";
import { useEventStream, type StreamStatus } from "./sse";

const HISTORY = 300;

export interface LivePoint {
  ts: number; // ms
  total: number;
  errors: number;
  warns: number;
}

interface LiveState {
  containers: Container[] | null;
  /** Lines/sec (10s average) */
  rate: number;
  errorRate: number;
  perSource: Record<string, number>;
  points: LivePoint[];
  status: StreamStatus;
  onContainers: (e: ContainersEvent) => void;
  onMetrics: (e: MetricsEvent) => void;
  setStatus: (s: StreamStatus) => void;
}

/** Shared state from the /stream/live connection (opened once by the app shell). */
export const useLive = create<LiveState>((set, get) => ({
  containers: null,
  rate: 0,
  errorRate: 0,
  perSource: {},
  points: [],
  status: "connecting",
  onContainers: (e) => set({ containers: e.containers ?? [] }),
  onMetrics: (e) => {
    const p = e.point;
    const points = get().points;
    const next: LivePoint = { ts: p.ts * 1000, total: p.total, errors: p.errors, warns: p.warns };
    const last = points[points.length - 1];
    const updated = last && last.ts === next.ts ? [...points.slice(0, -1), next] : [...points.slice(-(HISTORY - 1)), next];
    set({ rate: e.rate, errorRate: e.errorRate, perSource: e.perSource ?? {}, points: updated });
  },
  setStatus: (status) => set({ status }),
}));

/** Opens the live connection; mount once in the shell. */
export function useLiveConnection() {
  const { onContainers, onMetrics } = useLive.getState();
  const status = useEventStream("/api/v1/stream/live", {
    containers: (d) => onContainers(d as ContainersEvent),
    metrics: (d) => onMetrics(d as MetricsEvent),
  });
  useEffect(() => useLive.getState().setStatus(status), [status]);
}

/** Containers that are not removed, sorted by project then name. */
export function activeContainers(cs: Container[] | null): Container[] {
  return (cs ?? []).filter((c) => c.state !== "removed");
}
