import { Link, useNavigate, useParams } from "@tanstack/react-router";
import { ArrowLeft, BellPlus, Check, Search } from "lucide-react";
import { useMemo } from "react";
import { Swimlanes } from "@/components/charts/swimlanes";
import { TimeSeriesChart, type Band, type Marker } from "@/components/charts/time-series";
import { incidentDuration } from "@/components/intel/incident-card";
import { SeverityBadge, StatusPill } from "@/components/intel/severity";
import { ContainerTag } from "@/components/log/container-tag";
import { LevelBadge } from "@/components/log/level";
import { Message } from "@/components/log/message";
import { Button } from "@/components/ui/button";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { Skeleton } from "@/components/ui/skeleton";
import type { Anomaly, LogEvent } from "@/lib/api/client";
import { useHistogram, useIncident, useResolveIncident, useSearch } from "@/lib/api/queries";
import { formatClock, formatDuration, formatExact, stripLeadingTimestamp } from "@/lib/format";
import { EVENT_STYLE, KIND_LABEL, levelTimeData, mergeSpans, SEVERITY_VAR } from "@/lib/intel";
import { useCanEdit } from "@/lib/auth";
import { useTimeRange } from "@/lib/time-range";
import { useUI } from "@/lib/ui-store";
import { AnomalyRow } from "./anomaly-list";

type FeedItem = { ts: number; kind: "event"; e: LogEvent } | { ts: number; kind: "anomaly"; a: Anomaly };

export function IncidentPage() {
  const { id } = useParams({ from: "/incidents/$id" });
  const res = useIncident(Number(id));
  const navigate = useNavigate();
  const setAbsolute = useTimeRange((s) => s.setAbsolute);
  const resolve = useResolveIncident();
  const canEdit = useCanEdit();
  const openContext = useUI((s) => s.openContext);

  const d = res.data;
  const inc = d?.incident;
  const from = d ? new Date(d.from).getTime() : 0;
  const to = d ? new Date(d.to).getTime() : 0;
  const containers = useMemo(() => inc?.containers ?? [], [inc]);
  const scope = containers.length ? `container:${containers.join(",")}` : "";

  const hist = useHistogram({ q: scope, from, to, buckets: 90 }, { enabled: !!d });
  const samples = useSearch({ q: `${scope} level:>=warn`.trim(), from, to }, 14, !!d);
  const sampleEntries = samples.data?.pages[0]?.entries ?? [];

  const bands = useMemo<Band[]>(
    () =>
      mergeSpans(
        (d?.anomalies ?? []).map((a) => ({
          from: new Date(a.start).getTime(),
          to: a.ongoing ? Date.now() : new Date(a.end).getTime() || new Date(a.lastSeen).getTime(),
          severity: a.severity,
        })),
      ).map((s) => ({ from: s.from, to: s.to, color: SEVERITY_VAR[s.severity] ?? "var(--warn)" })),
    [d],
  );
  const markers = useMemo<Marker[]>(
    () =>
      (d?.events ?? [])
        .filter((e) => e.kind !== "create" && e.kind !== "destroy")
        .map((e) => ({
          ts: new Date(e.ts).getTime(),
          label: `${EVENT_STYLE[e.kind]?.label ?? e.kind} · ${e.container}`,
          color: EVENT_STYLE[e.kind]?.color ?? "var(--accent)",
          shape: EVENT_STYLE[e.kind]?.shape ?? "circle",
          detail: e.message,
        })),
    [d],
  );
  const feed = useMemo<FeedItem[]>(
    () =>
      [
        ...(d?.events ?? []).map((e) => ({ ts: new Date(e.ts).getTime(), kind: "event" as const, e })),
        ...(d?.anomalies ?? []).map((a) => ({ ts: new Date(a.start).getTime(), kind: "anomaly" as const, a })),
      ].sort((a, b) => a.ts - b.ts),
    [d],
  );

  if (res.isError) {
    return (
      <div className="flex flex-col items-center gap-2 p-16 text-center">
        <span className="text-sm text-fg-muted">Incident not found</span>
        <Link to="/anomalies" className="text-sm text-accent hover:underline">
          Back to anomalies
        </Link>
      </div>
    );
  }

  return (
    <div className="mx-auto flex max-w-[1600px] flex-col gap-4 p-4 md:p-6">
      <Link to="/anomalies" className="flex w-fit items-center gap-1 text-xs text-fg-muted hover:text-fg">
        <ArrowLeft className="size-3.5" />
        Anomalies & incidents
      </Link>
      {!inc ? (
        <Skeleton className="h-28 w-full" />
      ) : (
        <header className="surface relative overflow-hidden p-5 pl-6">
          <span className="absolute inset-y-0 left-0 w-1.5" style={{ background: SEVERITY_VAR[inc.severity] }} />
          <div className="flex flex-col gap-4 lg:flex-row lg:items-start">
            <div className="min-w-0 flex-1">
              <div className="mb-2 flex flex-wrap items-center gap-2">
                <SeverityBadge severity={inc.severity} />
                <StatusPill status={inc.status} ongoing={inc.ongoing} />
                <span className="text-xs text-fg-subtle">Incident #{inc.id}</span>
              </div>
              <h1 className="text-xl font-semibold tracking-tight">{inc.title || `Incident #${inc.id}`}</h1>
              {inc.summary && <p className="mt-1 line-clamp-4 max-w-3xl whitespace-pre-line text-sm text-fg-muted">{inc.summary}</p>}
              <div className="mt-3 flex flex-wrap items-center gap-x-5 gap-y-2 text-xs text-fg-muted">
                <span>
                  Started <span className="tabular text-fg">{formatExact(new Date(inc.start))}</span>
                </span>
                <span>
                  Duration <span className="tabular text-fg">{formatDuration(incidentDuration(inc))}</span>
                  {inc.ongoing && " so far"}
                </span>
                <span>
                  <span className="tabular text-fg">{inc.anomalies}</span> anomalies
                </span>
                <span className="flex flex-wrap items-center gap-2">
                  {containers.map((c) => (
                    <ContainerTag key={c} name={c} />
                  ))}
                </span>
              </div>
            </div>
            <div className="flex shrink-0 flex-wrap gap-2">
              <Button
                onClick={() => {
                  setAbsolute(from, to);
                  void navigate({ to: "/explore", search: { q: scope } });
                }}
              >
                <Search />
                View logs
              </Button>
              <Button className={canEdit ? undefined : "hidden"} onClick={() => void navigate({ to: "/alerts", search: { tab: "rules", newAnomaly: true } })}>
                <BellPlus />
                Alert me next time
              </Button>
              {inc.status === "open" && canEdit && (
                <Button variant="primary" disabled={resolve.isPending} onClick={() => resolve.mutate(inc.id)}>
                  <Check />
                  Resolve
                </Button>
              )}
            </div>
          </div>
        </header>
      )}

      <Panel>
        <PanelHeader title="What happened" description="Log volume for the affected containers · shaded spans are anomalies · markers are lifecycle events" />
        <div className="px-2 pb-2 pt-1">
          <TimeSeriesChart
            data={levelTimeData(hist.data)}
            mode="bar"
            height={240}
            ariaLabel="Incident log volume"
            bands={bands}
            markers={markers}
            hidePartial={false}
            onRangeSelect={(f, t) => {
              setAbsolute(f, t);
              void navigate({ to: "/explore", search: { q: scope } });
            }}
          />
        </div>
      </Panel>

      {d && containers.length > 0 && (d.anomalies?.length ?? 0) > 0 && (
        <Panel>
          <PanelHeader title="By container" description="How the incident spread" />
          <div className="px-3 pb-3 pt-1">
            <Swimlanes lanes={containers} anomalies={d.anomalies ?? []} events={d.events ?? []} from={from} to={to} />
          </div>
        </Panel>
      )}

      <div className="grid gap-4 lg:grid-cols-2">
        <Panel>
          <PanelHeader title="Timeline" description="Events and detections in order" />
          <ol className="relative flex flex-col gap-0.5 px-4 py-3">
            {!d && <Skeleton className="h-40 w-full" />}
            {feed.length > 0 && <span className="absolute bottom-5 left-[25px] top-5 w-px bg-border" />}
            {feed.map((f, i) => {
              const color = f.kind === "event" ? (EVENT_STYLE[f.e.kind]?.color ?? "var(--accent)") : (SEVERITY_VAR[f.a.severity] ?? "var(--warn)");
              return (
                <li key={i} className="relative flex items-start gap-3 py-1.5">
                  <span className="relative z-10 mt-1 flex size-[11px] shrink-0 items-center justify-center rounded-full ring-4 ring-surface-1" style={{ background: color }} />
                  <span className="w-16 shrink-0 tabular text-xs text-fg-subtle">{formatClock(new Date(f.ts), false)}</span>
                  <span className="min-w-0 flex-1 text-sm">
                    {f.kind === "event" ? (
                      <>
                        <span className="font-medium" style={{ color }}>
                          {EVENT_STYLE[f.e.kind]?.label ?? f.e.kind}
                        </span>{" "}
                        <ContainerTag name={f.e.container} className="align-middle text-xs" />
                        {f.e.message && <span className="block truncate text-xs text-fg-subtle">{f.e.message}</span>}
                      </>
                    ) : (
                      <>
                        <span className="font-medium" style={{ color }}>
                          {KIND_LABEL[f.a.kind] ?? f.a.kind}
                        </span>{" "}
                        <span className="text-fg-muted">{f.a.title}</span>
                      </>
                    )}
                  </span>
                </li>
              );
            })}
          </ol>
        </Panel>
        <Panel>
          <PanelHeader title="Sample lines" description="Warnings and errors from the affected containers" />
          <ul className="flex flex-col py-1">
            {samples.isLoading &&
              Array.from({ length: 6 }, (_, i) => (
                <li key={i} className="px-4 py-2">
                  <Skeleton className="h-4 w-full" />
                </li>
              ))}
            {!samples.isLoading && sampleEntries.length === 0 && <li className="px-4 py-8 text-center text-xs text-fg-subtle">No warnings or errors in this window.</li>}
            {sampleEntries.map((e) => (
              <li key={e.id}>
                <button onClick={() => openContext(e.id)} className="flex w-full items-start gap-2 px-4 py-1.5 text-left hover:bg-surface-2">
                  <LevelBadge level={e.level} className="mt-0.5" />
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-2 text-2xs">
                      <ContainerTag name={e.container} />
                      <span className="ml-auto tabular text-fg-subtle">{formatClock(new Date(e.ts), false)}</span>
                    </span>
                    <span className="block truncate font-mono text-xs text-fg-muted">
                      <Message text={stripLeadingTimestamp(e.message)} />
                    </span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </Panel>
      </div>

      {d && (d.anomalies?.length ?? 0) > 0 && (
        <Panel>
          <PanelHeader title="Anomalies" description="Mark one expected to stop similar detections from opening incidents" />
          <ul className="flex flex-col">
            {(d.anomalies ?? []).map((a) => (
              <AnomalyRow key={a.id} a={a} />
            ))}
          </ul>
        </Panel>
      )}
    </div>
  );
}
