import { useNavigate, useSearch as useRouteSearch } from "@tanstack/react-router";
import { Activity, Clock, Siren, Timer } from "lucide-react";
import { useMemo, useState } from "react";
import { Donut, type Slice } from "@/components/charts/donut";
import { Swimlanes } from "@/components/charts/swimlanes";
import { IncidentCard, incidentDuration } from "@/components/intel/incident-card";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { Segmented } from "@/components/ui/segmented";
import { Skeleton } from "@/components/ui/skeleton";
import { useAnomalies, useEvents, useIncidents } from "@/lib/api/queries";
import { formatDuration, formatNumber } from "@/lib/format";
import { KIND_LABEL, SEVERITIES, SEVERITY_VAR } from "@/lib/intel";
import { rangeLabel, useResolvedRange, useTimeRange } from "@/lib/time-range";
import { cn } from "@/lib/utils";
import { AnomalyRow } from "./anomaly-list";

const KIND_COLOR: Record<string, string> = {
  error_spike: "var(--error)",
  template_spike: "var(--warn)",
  new_template: "var(--accent)",
  silent: "var(--debug)",
  restart_loop: "oklch(0.66 0.17 320)",
  oom: "var(--critical)",
  crash: "oklch(0.62 0.14 200)",
};

export function AnomaliesPage() {
  const search = useRouteSearch({ from: "/anomalies" });
  const navigate = useNavigate({ from: "/anomalies" });
  const status = search.status ?? "all";
  const { from, to, range, refreshMs } = useResolvedRange();
  const setAbsolute = useTimeRange((s) => s.setAbsolute);
  const anomalies = useAnomalies({ from, to }, status === "open" ? "open" : "", refreshMs || 15_000);
  const incidents = useIncidents({ from, to }, status === "open" ? "open" : "", refreshMs || 15_000);
  const events = useEvents({ from, to }, "deploy,oom,die,restart");
  const [kind, setKind] = useState<string | null>(null);

  const list = useMemo(() => (anomalies.data ?? []).filter((a) => !kind || a.kind === kind), [anomalies.data, kind]);
  const titled = useMemo(() => (incidents.data ?? []).filter((i) => i.title), [incidents.data]);
  const lanes = useMemo(() => {
    const n = new Map<string, number>();
    for (const a of list) for (const c of a.containers ?? []) n.set(c, (n.get(c) ?? 0) + 1);
    return [...n.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([c]) => c);
  }, [list]);

  const kindSlices = useMemo<Slice[]>(() => {
    const n: Record<string, number> = {};
    for (const a of anomalies.data ?? []) n[a.kind] = (n[a.kind] ?? 0) + 1;
    return Object.entries(n)
      .sort((a, b) => b[1] - a[1])
      .map(([k, v]) => ({ key: k, label: KIND_LABEL[k] ?? k, value: v, color: KIND_COLOR[k] ?? "var(--accent)" }));
  }, [anomalies.data]);
  const sevSlices = useMemo<Slice[]>(() => {
    const n: Record<string, number> = {};
    for (const i of titled) n[i.severity] = (n[i.severity] ?? 0) + 1;
    return [...SEVERITIES].reverse().map((s) => ({ key: s, label: s[0]!.toUpperCase() + s.slice(1), value: n[s] ?? 0, color: SEVERITY_VAR[s]! }));
  }, [titled]);

  const ongoing = titled.filter((i) => i.ongoing).length;
  const resolved = titled.filter((i) => !i.ongoing);
  const mttr = resolved.length ? resolved.reduce((a, i) => a + incidentDuration(i), 0) / resolved.length : 0;
  const sorted = useMemo(
    () => [...list].sort((a, b) => Number(b.ongoing) - Number(a.ongoing) || new Date(b.start).getTime() - new Date(a.start).getTime()),
    [list],
  );

  return (
    <div className="mx-auto flex max-w-[1600px] flex-col gap-4 p-4 md:p-6">
      <header className="flex flex-wrap items-end gap-3">
        <div className="mr-auto">
          <h1 className="text-xl font-semibold tracking-tight">Anomalies & incidents</h1>
          <p className="text-sm text-fg-muted">Baselines learned per container and pattern · {rangeLabel(range)}</p>
        </div>
        <Segmented
          label="Status"
          value={status}
          onChange={(v) => void navigate({ search: (s) => ({ ...s, status: v === "all" ? undefined : v }) })}
          options={[
            { value: "all", label: "All" },
            { value: "open", label: "Open" },
          ]}
        />
      </header>

      <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
        <Stat icon={<Siren />} label="Ongoing incidents" value={formatNumber(ongoing)} tone={ongoing ? "error" : "success"} sub={ongoing ? "Needs attention" : "All clear"} />
        <Stat icon={<Activity />} label="Anomalies" value={formatNumber(anomalies.data?.length ?? 0)} sub={`${titled.length} incidents`} />
        <Stat icon={<Timer />} label="Mean time to recover" value={mttr ? formatDuration(mttr) : "–"} sub={`${resolved.length} resolved incidents`} />
        <Stat icon={<Clock />} label="Lifecycle events" value={formatNumber(events.data?.length ?? 0)} sub="Deploys, exits, restarts, OOM kills" />
      </div>

      <Panel>
        <PanelHeader
          title="Timeline"
          description="One lane per container · pills are anomalies sized by severity · drag to zoom"
          actions={
            <div className="hidden items-center gap-3 text-2xs text-fg-subtle md:flex">
              {SEVERITIES.map((s) => (
                <span key={s} className="flex items-center gap-1 capitalize">
                  <span className="size-2 rounded-full" style={{ background: SEVERITY_VAR[s] }} />
                  {s}
                </span>
              ))}
            </div>
          }
        />
        <div className="px-3 pb-3 pt-1">
          {anomalies.isLoading ? (
            <Skeleton className="h-56 w-full" />
          ) : lanes.length === 0 ? (
            <div className="flex h-40 flex-col items-center justify-center gap-1 text-center">
              <span className="text-sm text-fg-muted">No anomalies in this range</span>
              <span className="text-xs text-fg-subtle">Baselines are still learning, or everything is behaving.</span>
            </div>
          ) : (
            <Swimlanes
              lanes={lanes}
              anomalies={list}
              events={events.data ?? []}
              incidents={titled}
              from={from}
              to={to}
              selected={search.a ?? null}
              onSelect={(a) => void navigate({ search: (s) => ({ ...s, a: a.id }) })}
              onIncident={(i) => void navigate({ to: "/incidents/$id", params: { id: String(i.id) } })}
              onRangeSelect={setAbsolute}
            />
          )}
        </div>
      </Panel>

      <div className="grid gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
        <div className="flex flex-col gap-4">
          <Panel>
            <PanelHeader title="Breakdown" description="Click a kind to filter the list" />
            <div className="grid gap-6 p-4 sm:grid-cols-2 lg:grid-cols-1">
              <Donut slices={kindSlices} label="Anomalies by kind" onSelect={(k) => setKind((cur) => (cur === k ? null : k))} />
              <Donut slices={sevSlices} label="Incidents by severity" size={112} />
            </div>
          </Panel>
          <Panel>
            <PanelHeader title="Incidents" description="Anomalies within minutes of each other are grouped" actions={<span className="tabular text-xs text-fg-subtle">{titled.length}</span>} />
            <div className="flex flex-col gap-2 p-3">
              {incidents.isLoading && Array.from({ length: 3 }, (_, i) => <Skeleton key={i} className="h-24 w-full" />)}
              {!incidents.isLoading && titled.length === 0 && <p className="py-8 text-center text-xs text-fg-subtle">No incidents in this range.</p>}
              {titled.slice(0, 30).map((i) => (
                <IncidentCard key={i.id} incident={i} />
              ))}
            </div>
          </Panel>
        </div>
        <Panel>
          <PanelHeader
            title="Anomalies"
            description={kind ? `Showing ${KIND_LABEL[kind] ?? kind} only` : "Newest first, ongoing on top"}
            actions={
              kind ? (
                <button onClick={() => setKind(null)} className="rounded-md px-2 py-1 text-xs text-accent hover:bg-accent-soft">
                  Clear filter
                </button>
              ) : (
                <span className="tabular text-xs text-fg-subtle">{list.length}</span>
              )
            }
          />
          <ul className="flex flex-col">
            {anomalies.isLoading &&
              Array.from({ length: 6 }, (_, i) => (
                <li key={i} className="px-4 py-3">
                  <Skeleton className="h-14 w-full" />
                </li>
              ))}
            {sorted.slice(0, 200).map((a) => (
              <AnomalyRow key={a.id} a={a} selected={search.a === a.id} onSelect={() => void navigate({ search: (s) => ({ ...s, a: s.a === a.id ? undefined : a.id }) })} />
            ))}
          </ul>
        </Panel>
      </div>
    </div>
  );
}

function Stat({ icon, label, value, sub, tone }: { icon: React.ReactNode; label: string; value: string; sub: string; tone?: "error" | "success" }) {
  return (
    <div className="surface flex items-center gap-3 px-3 py-3 sm:px-4">
      <span className={cn("hidden size-9 sm:flex shrink-0 items-center justify-center rounded-lg bg-surface-2 text-fg-muted [&_svg]:size-4", tone === "error" && "bg-error-soft text-error", tone === "success" && "bg-success-soft text-success")}>{icon}</span>
      <div className="min-w-0">
        <div className="text-xs text-fg-muted">{label}</div>
        <div className="tabular text-xl font-semibold leading-7">{value}</div>
        <div className="truncate text-2xs text-fg-subtle">{sub}</div>
      </div>
    </div>
  );
}
