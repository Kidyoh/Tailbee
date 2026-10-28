import { useEffect } from "react";
import { create } from "zustand";
import type { Container, ContainersEvent, Incident, IncidentEvent, MetricsEvent } from "./api/client";
import { queryClient } from "./query-client";
import { useEventStream, type StreamStatus } from "./sse";
import { toast } from "./toast";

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
  /** Error+fatal lines per source in the last 10s. */
  perSourceErrors: Record<string, number>;
  /** Bumped per source whenever new errors arrive; drives pulse animations. */
  errorPulse: Record<string, number>;
  points: LivePoint[];
  status: StreamStatus;
  /** Ongoing incidents announced on the stream since the page loaded. */
  incidents: Record<number, Incident>;
  onContainers: (e: ContainersEvent) => void;
  onMetrics: (e: MetricsEvent) => void;
  onIncident: (e: IncidentEvent) => void;
  setStatus: (s: StreamStatus) => void;
}

/** Shared state from the /stream/live connection (opened once by the app shell). */
export const useLive = create<LiveState>((set, get) => ({
  containers: null,
  rate: 0,
  errorRate: 0,
  perSource: {},
  perSourceErrors: {},
  errorPulse: {},
  points: [],
  status: "connecting",
  incidents: {},
  onContainers: (e) => set({ containers: e.containers ?? [] }),
  onMetrics: (e) => {
    const p = e.point;
    const { points, perSourceErrors: prevErr, errorPulse } = get();
    const next: LivePoint = { ts: p.ts * 1000, total: p.total, errors: p.errors, warns: p.warns };
    const last = points[points.length - 1];
    const updated = last && last.ts === next.ts ? [...points.slice(0, -1), next] : [...points.slice(-(HISTORY - 1)), next];
    const errs = e.perSourceErrors ?? {};
    let pulse = errorPulse;
    for (const [id, n] of Object.entries(errs)) {
      if (n > (prevErr[id] ?? 0)) pulse = { ...pulse, [id]: (pulse[id] ?? 0) + 1 };
    }
    set({ rate: e.rate, errorRate: e.errorRate, perSource: e.perSource ?? {}, perSourceErrors: errs, errorPulse: pulse, points: updated });
  },
  onIncident: (e) => {
    const incidents = { ...get().incidents };
    if (e.action === "resolved" || !e.incident.ongoing) delete incidents[e.incident.id];
    else incidents[e.incident.id] = e.incident;
    set({ incidents });
  },
  setStatus: (status) => set({ status }),
}));

let invalidateTimer: ReturnType<typeof setTimeout> | undefined;
/** Coalesces bursts of anomaly events into one refetch of the intelligence views. */
function invalidateIntel() {
  clearTimeout(invalidateTimer);
  invalidateTimer = setTimeout(() => {
    for (const k of ["anomalies", "incidents", "incident", "overview", "alert-history"]) void queryClient.invalidateQueries({ queryKey: [k] });
  }, 400);
}

const TONE: Record<string, "info" | "warn" | "error" | "critical"> = { low: "info", medium: "warn", high: "error", critical: "critical" };

/** Opens the live connection; mount once in the shell. */
export function useLiveConnection() {
  const { onContainers, onMetrics, onIncident } = useLive.getState();
  const status = useEventStream("/api/v1/stream/live", {
    containers: (d) => onContainers(d as ContainersEvent),
    metrics: (d) => onMetrics(d as MetricsEvent),
    anomaly: () => invalidateIntel(),
    incident: (d) => {
      const e = d as IncidentEvent;
      onIncident(e);
      invalidateIntel();
      // only announce incidents that have earned a title (grouped, not a lone low anomaly)
      if (e.action === "opened" && e.incident.title) {
        toast({
          title: e.incident.title,
          description: e.incident.summary || (e.incident.containers ?? []).join(", "),
          tone: TONE[e.incident.severity] ?? "warn",
          href: `/incidents/${e.incident.id}`,
          ttl: 10_000,
        });
      }
    },
  });
  useEffect(() => useLive.getState().setStatus(status), [status]);
}

/** Containers that are not removed, sorted by project then name. */
export function activeContainers(cs: Container[] | null): Container[] {
  return (cs ?? []).filter((c) => c.state !== "removed");
}
