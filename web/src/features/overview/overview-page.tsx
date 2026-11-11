import { useNavigate } from "@tanstack/react-router";
import { Activity, AlertTriangle, ArrowRight, Boxes, Database, HeartPulse, Siren } from "lucide-react";
import { useMemo, useState } from "react";
import { Heatmap, HeatLegend, type HeatRow } from "@/components/charts/heatmap";
import { FLEET_COLOR, FLEET_LABEL, HexFleet, type FleetHealth } from "@/components/charts/hex-fleet";
import { Sparkline } from "@/components/charts/sparkline";
import { TimeSeriesChart, type Band, type Marker } from "@/components/charts/time-series";
import { IncidentCard } from "@/components/intel/incident-card";
import { TemplateText } from "@/components/intel/template-text";
import { ContainerTag } from "@/components/log/container-tag";
import { LEVEL_VAR } from "@/components/log/level";
import { Message } from "@/components/log/message";
import { RelativeTime } from "@/components/log/relative-time";
import { containerStatus, StatusDot } from "@/components/log/status-dot";
import { Button } from "@/components/ui/button";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { LazyMount } from "@/components/ui/lazy-mount";
import { Skeleton } from "@/components/ui/skeleton";
import { useEvents, useHistogram, useIncidents, useOverview, useSearch, useTemplates } from "@/lib/api/queries";
import { formatBytes, formatClock, formatCompact, formatDuration, formatNumber, formatPercent, formatRate, stripLeadingTimestamp } from "@/lib/format";
import { activeContainers, useLive } from "@/lib/live";
import { rangeLabel, useResolvedRange, useTimeRange } from "@/lib/time-range";
import { EVENT_STYLE, levelTimeData, SEVERITY_VAR } from "@/lib/intel";
import { useUI, withHost } from "@/lib/ui-store";
import { EmptyState } from "./empty-state";
import { KpiCard, KpiSkeleton } from "./kpi-card";
import { ResourcesPanel } from "./resources-panel";
import { DesignBento, DesignPulse, DesignServices, DesignSwitcher, readDesign, type Design } from "./overview-designs";

export function OverviewPage() {
  const containers = useLive((s) => s.containers);
  const [design, setDesign] = useState<Design>(readDesign);
  if (containers !== null && activeContainers(containers).length === 0) {
    return (
      <div className="p-4 md:p-6">
        <EmptyState />
      </div>
    );
  }
  const Candidate = { pulse: DesignPulse, bento: DesignBento, services: DesignServices, current: null }[design];
  return (
    <div className="mx-auto flex max-w-[1600px] flex-col gap-4 p-4 pb-20 md:p-6 md:pb-20">
      <DesignSwitcher value={design} onChange={setDesign} />
      {Candidate ? <Candidate /> : <CurrentDesign />}
    </div>
  );
}

function CurrentDesign() {
  return (
    <>
      <KpiStrip />
      <VolumePanel />
      <ResourcesPanel />
      <LazyMount minHeight={368} className="grid gap-4 lg:grid-cols-5">
        <FleetPanel className="lg:col-span-2" />
        <HeatmapPanel className="lg:col-span-3" />
      </LazyMount>
      <LazyMount minHeight={420} className="grid gap-4 lg:grid-cols-5">
        <IncidentsPanel className="lg:col-span-2" />
        <NoisyPatterns className="lg:col-span-3" />
      </LazyMount>
      <LazyMount minHeight={420} className="grid gap-4 lg:grid-cols-5">
        <ContainersPanel className="lg:col-span-3" />
        <RecentErrors className="lg:col-span-2" />
      </LazyMount>
    </>
  );
}

function useHover() {
  return useState<{ x: number; y: number } | null>(null);
}

export function KpiStrip() {
  const { from, to, refreshMs } = useResolvedRange();
  const overview = useOverview({ from, to }, refreshMs);
  const live = useLive();
  const all = live.containers;
  const containers = useMemo(() => activeContainers(all), [all]);
  const [rateHover, setRateHover] = useHover();
  const [errHover, setErrHover] = useHover();
  const [volHover, setVolHover] = useHover();

  const d = overview.data;
  // Seed with the server's per-second history, then extend with points from the live stream.
  const livePoints = useMemo(() => {
    const seed = (d?.live ?? []).map((p) => ({ ts: p.ts * 1000, total: p.total }));
    const lastSeed = seed.length ? seed[seed.length - 1]!.ts : 0;
    return [...seed, ...live.points.filter((p) => p.ts > lastSeed)].slice(-300);
  }, [d?.live, live.points]);
  const liveXs = useMemo(() => livePoints.map((p) => p.ts), [livePoints]);
  const liveTotals = useMemo(() => livePoints.map((p) => p.total), [livePoints]);
  const sparkXs = useMemo(() => (d ? d.spark.lines?.map((_, i) => new Date(d.spark.from).getTime() + i * d.spark.stepMs) ?? [] : []), [d]);
  const errors = useMemo(() => d?.spark.errors ?? [], [d]);
  const cumulative = useMemo(() => {
    let n = 0;
    return (d?.spark.lines ?? []).map((v) => (n += v));
  }, [d]);
  const rates = useMemo(() => containers.map((c) => live.perSource[String(c.sourceId)] ?? 0).sort((a, b) => b - a), [containers, live.perSource]);

  if (!d || all === null) {
    return (
      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
        {Array.from({ length: 6 }, (_, i) => (
          <KpiSkeleton key={i} />
        ))}
      </div>
    );
  }

  const running = d.containers.running;
  const unhealthy = d.containers.unhealthy;
  const errorRatio = d.rangeLines ? d.rangeErrors / d.rangeLines : 0;
  const stepLabel = formatDuration(d.spark.stepMs);

  return (
    <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6" aria-label="Key metrics">
      <KpiCard
        label="Containers"
        icon={<Boxes />}
        value={formatNumber(d.containers.total)}
        sub={`${running} running${d.containers.stopped ? ` · ${d.containers.stopped} stopped` : ""}`}
        chart={<Sparkline ariaLabel="Log rate per container" xs={rates.map((_, i) => i)} ys={rates} kind="bars" color="var(--fg-subtle)" />}
      />
      <KpiCard
        label="Health"
        icon={<HeartPulse />}
        value={unhealthy ? formatNumber(unhealthy) : formatNumber(d.containers.healthy)}
        unit={unhealthy ? "unhealthy" : "healthy"}
        tone={unhealthy ? "error" : "success"}
        sub={unhealthy ? `${d.containers.healthy} healthy` : "All running containers healthy"}
        chart={<HealthBar healthy={d.containers.healthy} unhealthy={unhealthy} stopped={d.containers.stopped} />}
      />
      <KpiCard
        label="Log rate"
        icon={<Activity />}
        value={formatRate(rateHover ? rateHover.y : live.rate)}
        unit="lines/s"
        sub={rateHover ? `at ${formatClock(new Date(rateHover.x), false)}` : "live · last 5 minutes"}
        chart={<Sparkline ariaLabel="Lines per second, live" xs={liveXs} ys={liveTotals} color="var(--accent)" onHover={setRateHover} />}
      />
      <KpiCard
        label="Errors"
        icon={<AlertTriangle />}
        value={errHover ? formatCompact(errHover.y) : formatPercent(errorRatio)}
        unit={errHover ? `in ${stepLabel}` : "of lines"}
        tone={errorRatio > 0.05 ? "error" : errorRatio > 0.01 ? "warn" : undefined}
        sub={errHover ? `at ${formatClock(new Date(errHover.x), false)}` : `${formatCompact(d.rangeErrors)} errors · ${formatRate(live.errorRate * 60)}/min now`}
        chart={<Sparkline ariaLabel={`Errors per ${stepLabel}`} xs={sparkXs} ys={errors} color="var(--error)" kind="bars" onHover={setErrHover} />}
      />
      <IncidentKpi sparkXs={sparkXs} stepMs={d.spark.stepMs} active={d.incidents} />
      <KpiCard
        label="Stored"
        icon={<Database />}
        value={formatBytes(d.storage.bytes)}
        sub={volHover ? `${formatCompact(volHover.y)} lines by ${formatClock(new Date(volHover.x), false)}` : `${formatCompact(d.storage.lines)} lines`}
        chart={<Sparkline ariaLabel="Lines stored over the selected range" xs={sparkXs} ys={cumulative} color="var(--info)" onHover={setVolHover} />}
      />
    </div>
  );
}

function HealthBar({ healthy, unhealthy, stopped }: { healthy: number; unhealthy: number; stopped: number }) {
  const total = Math.max(1, healthy + unhealthy + stopped);
  const seg = (n: number, color: string, label: string) =>
    n > 0 && (
      <div title={`${n} ${label}`} className="h-full first:rounded-l-sm last:rounded-r-sm" style={{ width: `${(n / total) * 100}%`, background: color }} />
    );
  return (
    <div className="flex h-full flex-col justify-end px-1 pb-1.5">
      <div className="flex h-2 w-full gap-0.5 overflow-hidden" role="img" aria-label={`${healthy} healthy, ${unhealthy} unhealthy, ${stopped} stopped`}>
        {seg(healthy, "var(--success)", "healthy")}
        {seg(unhealthy, "var(--error)", "unhealthy")}
        {seg(stopped, "var(--border-strong)", "stopped")}
      </div>
    </div>
  );
}

export function VolumePanel() {
  const { from, to } = useResolvedRange();
  const range = useTimeRange((s) => s.range);
  const setAbsolute = useTimeRange((s) => s.setAbsolute);
  const host = useUI((s) => s.host);
  const hist = useHistogram({ q: withHost("", host), from, to, buckets: 120 });
  const incidents = useIncidents({ from, to });
  const events = useEvents({ from, to }, "deploy,oom");
  const navigate = useNavigate();
  const data = useMemo(() => levelTimeData(hist.data), [hist.data]);
  const bands = useMemo<Band[]>(
    () =>
      (incidents.data ?? [])
        .filter((i) => i.title)
        .map((i) => ({
          from: new Date(i.start).getTime(),
          to: i.ongoing ? Date.now() : new Date(i.end).getTime() || new Date(i.lastSeen).getTime(),
          label: i.title,
          color: SEVERITY_VAR[i.severity] ?? "var(--warn)",
          onClick: () => void navigate({ to: "/incidents/$id", params: { id: String(i.id) } }),
        })),
    [incidents.data, navigate],
  );
  const markers = useMemo<Marker[]>(
    () =>
      (events.data ?? []).map((e) => ({
        ts: new Date(e.ts).getTime(),
        label: `${EVENT_STYLE[e.kind]?.label ?? e.kind} · ${e.container}`,
        color: EVENT_STYLE[e.kind]?.color ?? "var(--accent)",
        shape: EVENT_STYLE[e.kind]?.shape ?? "circle",
        detail: e.message,
      })),
    [events.data],
  );
  const totals = useMemo(() => {
    const m: Record<string, number> = {};
    for (const s of hist.data?.series ?? []) m[s.key] = s.total;
    return m;
  }, [hist.data]);
  const total = Object.values(totals).reduce((a, b) => a + b, 0);

  return (
    <Panel>
      <PanelHeader
        title="Log volume"
        description={`${rangeLabel(range)} · ${formatNumber(total)} lines · drag to zoom, click to inspect · ◆ deploys ▲ OOM kills`}
        actions={
          <div className="hidden items-center gap-3 sm:flex">
            {["error", "warn", "info", "debug"].map((l) => (
              <span key={l} className="flex items-center gap-1.5 text-xs text-fg-muted">
                <span className="size-2 rounded-[2px]" style={{ background: LEVEL_VAR[l] }} />
                {l}
                <span className="tabular text-fg-subtle">{formatCompact((totals[l] ?? 0) + (l === "error" ? (totals.fatal ?? 0) : 0))}</span>
              </span>
            ))}
          </div>
        }
      />
      <div className="px-2 pb-2 pt-1">
        <TimeSeriesChart
          data={data}
          mode="area"
          height={272}
          ariaLabel="Log volume by level over time"
          bands={bands}
          markers={markers}
          onRangeSelect={setAbsolute}
          onBucketClick={(ts, step, level) => {
            setAbsolute(ts, ts + step);
            void navigate({ to: "/explore", search: level && level !== "other" ? { q: `level:${level}` } : {} });
          }}
        />
      </div>
    </Panel>
  );
}

export function ContainersPanel({ className }: { className?: string }) {
  const all = useLive((s) => s.containers);
  const perSource = useLive((s) => s.perSource);
  const host = useUI((s) => s.host);
  const navigate = useNavigate();
  const rows = useMemo(
    () =>
      activeContainers(all)
        .filter((c) => !host || c.host === host)
        .map((c) => ({ c, rate: perSource[String(c.sourceId)] ?? 0 }))
        .sort((a, b) => b.rate - a.rate || a.c.name.localeCompare(b.c.name)),
    [all, perSource, host],
  );
  const maxRate = Math.max(1, ...rows.map((r) => r.rate));

  return (
    <Panel className={className}>
      <PanelHeader title="Containers" description="Sorted by current log rate" />
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-2xs uppercase tracking-wider text-fg-subtle">
              <th className="px-4 py-2 font-medium">Name</th>
              <th className="hidden px-2 py-2 font-medium md:table-cell">Image</th>
              <th className="px-2 py-2 font-medium">Uptime</th>
              <th className="px-2 py-2 text-right font-medium">Restarts</th>
              <th className="w-40 px-4 py-2 font-medium">Log rate</th>
            </tr>
          </thead>
          <tbody>
            {all === null &&
              Array.from({ length: 5 }, (_, i) => (
                <tr key={i}>
                  <td colSpan={5} className="px-4 py-2">
                    <Skeleton className="h-4 w-full" />
                  </td>
                </tr>
              ))}
            {rows.slice(0, 12).map(({ c, rate }) => (
              <tr
                key={c.sourceId}
                tabIndex={0}
                onClick={() => void navigate({ to: "/logs", search: { c: c.name } })}
                onKeyDown={(e) => e.key === "Enter" && void navigate({ to: "/logs", search: { c: c.name } })}
                className="cursor-default border-t border-border hover:bg-surface-2 focus-visible:bg-surface-2 focus-visible:outline-none"
              >
                <td className="px-4 py-2">
                  <div className="flex items-center gap-2">
                    <StatusDot status={containerStatus(c)} pulse={c.state === "restarting" || c.health === "unhealthy"} />
                    <ContainerTag name={c.name} />
                  </div>
                </td>
                <td className="hidden max-w-48 truncate px-2 py-2 font-mono text-xs text-fg-subtle md:table-cell">{c.image}</td>
                <td className="whitespace-nowrap px-2 py-2 text-xs text-fg-muted">
                  {c.state === "running" && c.startedAt ? formatDuration(Date.now() - new Date(c.startedAt).getTime()) : <span className="capitalize">{c.state}</span>}
                </td>
                <td className={`px-2 py-2 text-right tabular text-xs ${c.restartCount > 0 ? "text-warn" : "text-fg-subtle"}`}>{c.restartCount}</td>
                <td className="px-4 py-2">
                  <div className="flex items-center gap-2">
                    <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-surface-3">
                      <div className="h-full rounded-full transition-[width] duration-500 ease-(--ease-soft)" style={{ width: `${(rate / maxRate) * 100}%`, background: "var(--accent)" }} />
                    </div>
                    <span className="w-12 text-right tabular text-xs text-fg-muted">{formatRate(rate)}/s</span>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Panel>
  );
}

export function RecentErrors({ className }: { className?: string }) {
  const { from, to } = useResolvedRange();
  const host = useUI((s) => s.host);
  const openContext = useUI((s) => s.openContext);
  const navigate = useNavigate();
  const q = withHost("level:>=error", host);
  const res = useSearch({ q, from, to }, 8);
  const entries = res.data?.pages[0]?.entries ?? [];

  return (
    <Panel className={className}>
      <PanelHeader
        title="Recent errors"
        description="Newest error and fatal lines in range"
        actions={
          <Button variant="ghost" size="sm" onClick={() => void navigate({ to: "/explore", search: { q } })}>
            Explore
            <ArrowRight />
          </Button>
        }
      />
      <ul className="flex flex-col py-1">
        {res.isLoading &&
          Array.from({ length: 6 }, (_, i) => (
            <li key={i} className="px-4 py-2">
              <Skeleton className="h-4 w-full" />
            </li>
          ))}
        {!res.isLoading && entries.length === 0 && (
          <li className="flex flex-col items-center gap-1 px-4 py-10 text-center">
            <span className="text-sm text-fg-muted">No errors in this range</span>
            <span className="text-xs text-fg-subtle">Nice. Errors and fatals will show up here as they happen.</span>
          </li>
        )}
        {entries.map((e) => (
          <li key={e.id}>
            <button onClick={() => openContext(e.id)} className="flex w-full flex-col gap-0.5 px-4 py-1.5 text-left hover:bg-surface-2">
              <span className="flex items-center gap-2 text-xs">
                <ContainerTag name={e.container} />
                <RelativeTime date={e.ts} className="ml-auto shrink-0 text-fg-subtle" />
              </span>
              <span className="truncate font-mono text-xs text-fg-muted">
                <Message text={e.fields?.msg ? `${e.fields.msg}${e.fields.error ? ` — ${e.fields.error}` : ""}` : stripLeadingTimestamp(e.message)} />
              </span>
            </button>
          </li>
        ))}
      </ul>
    </Panel>
  );
}

function IncidentKpi({ sparkXs, stepMs, active }: { sparkXs: number[]; stepMs: number; active: number }) {
  const { from, to } = useResolvedRange();
  const incidents = useIncidents({ from, to });
  const list = useMemo(() => (incidents.data ?? []).filter((i) => i.title), [incidents.data]);
  // incidents open in each sparkline bucket
  const ys = useMemo(
    () =>
      sparkXs.map((x) =>
        list.reduce((n, i) => {
          const s = new Date(i.start).getTime();
          const e = i.ongoing ? Date.now() : new Date(i.end).getTime() || new Date(i.lastSeen).getTime();
          return n + (s < x + stepMs && e >= x ? 1 : 0);
        }, 0),
      ),
    [sparkXs, list, stepMs],
  );
  const navigate = useNavigate();
  return (
    <button className="text-left" onClick={() => void navigate({ to: "/anomalies" })} title="Open anomalies and incidents">
      <KpiCard
        label="Active incidents"
        icon={<Siren />}
        value={formatNumber(active)}
        tone={active > 0 ? "error" : "success"}
        sub={`${list.length} in range${active ? "" : " · all clear"}`}
        chart={<Sparkline ariaLabel="Open incidents over the range" xs={sparkXs} ys={ys} color={active ? "var(--error)" : "var(--success)"} kind="area" />}
      />
    </button>
  );
}

export function FleetPanel({ className }: { className?: string }) {
  const all = useLive((s) => s.containers);
  const rates = useLive((s) => s.perSource);
  const errors = useLive((s) => s.perSourceErrors);
  const pulses = useLive((s) => s.errorPulse);
  const host = useUI((s) => s.host);
  const navigate = useNavigate();
  const { from, to } = useResolvedRange();
  const incidents = useIncidents({ from, to }, "open");
  const containers = useMemo(() => activeContainers(all).filter((c) => !host || c.host === host), [all, host]);
  const incidentSources = useMemo(() => new Set((incidents.data ?? []).filter((i) => i.ongoing).flatMap((i) => i.sourceIds ?? [])), [incidents.data]);
  const counts = useMemo(() => {
    const m: Partial<Record<FleetHealth, number>> = {};
    for (const c of containers) {
      const id = String(c.sourceId);
      const h: FleetHealth =
        c.state !== "running" && c.state !== "paused" && c.state !== "restarting"
          ? "stopped"
          : incidentSources.has(c.sourceId)
            ? "incident"
            : c.state === "restarting" || c.health === "unhealthy"
              ? "failing"
              : (errors[id] ?? 0) > 0
                ? "noisy"
                : "healthy";
      m[h] = (m[h] ?? 0) + 1;
    }
    return m;
  }, [containers, errors, incidentSources]);

  return (
    <Panel className={className}>
      <PanelHeader title="Fleet" description="Colour is health, inner size is log volume, rings pulse on new errors" />
      <div className="flex flex-1 flex-col px-3 pb-3">
        {all === null ? (
          <Skeleton className="m-1 h-[260px]" />
        ) : (
          <HexFleet
            containers={containers}
            rates={rates}
            errors={errors}
            pulses={pulses}
            incidentSources={incidentSources}
            height={260}
            onSelect={(c) => void navigate({ to: "/logs", search: { c: c.name } })}
          />
        )}
        <div className="flex flex-wrap justify-center gap-x-3 gap-y-1 pt-1 text-2xs text-fg-subtle">
          {(Object.keys(FLEET_COLOR) as FleetHealth[]).map((h) => (
            <span key={h} className="flex items-center gap-1">
              <span className="size-2 rounded-[2px]" style={{ background: FLEET_COLOR[h] }} />
              {FLEET_LABEL[h]}
              <span className="tabular">{counts[h] ?? 0}</span>
            </span>
          ))}
        </div>
      </div>
    </Panel>
  );
}

export function HeatmapPanel({ className }: { className?: string }) {
  const { from, to } = useResolvedRange();
  const host = useUI((s) => s.host);
  const all = useLive((s) => s.containers);
  const setAbsolute = useTimeRange((s) => s.setAbsolute);
  const navigate = useNavigate();
  const hist = useHistogram({ q: withHost("level:>=error", host), from, to, buckets: 48, groupBy: "source" });
  const rows = useMemo<HeatRow[]>(() => {
    const h = hist.data;
    if (!h) return [];
    const n = h.buckets || (h.total?.length ?? 0);
    const by = new Map((h.series ?? []).map((s) => [s.label, s]));
    const names = new Set([...activeContainers(all).filter((c) => !host || c.host === host).map((c) => c.name), ...by.keys()]);
    return [...names]
      .map((name) => {
        const s = by.get(name);
        return { key: name, label: name, values: s?.counts ?? new Array<number>(n).fill(0), total: s?.total ?? 0 };
      })
      .sort((a, b) => b.total - a.total || a.label.localeCompare(b.label))
      .slice(0, 12);
  }, [hist.data, all, host]);
  const max = Math.max(0, ...rows.flatMap((r) => r.values));

  return (
    <Panel className={className}>
      <PanelHeader title="Error heatmap" description="Errors per container over time · click a cell to open those lines" actions={max > 0 ? <HeatLegend max={max} label="errors" /> : undefined} />
      <div className="px-3 pb-3 pt-2">
        {!hist.data ? (
          <Skeleton className="h-[260px] w-full" />
        ) : rows.length === 0 ? (
          <div className="flex h-[260px] items-center justify-center text-sm text-fg-subtle">No containers in range</div>
        ) : (
          <Heatmap
            rows={rows}
            from={new Date(hist.data.from).getTime()}
            stepMs={hist.data.stepMs}
            ariaLabel="Errors per container over time"
            rowHeight={Math.max(22, Math.min(46, 250 / rows.length))}
            onCellClick={(row, ts, step) => {
              setAbsolute(ts, ts + step);
              void navigate({ to: "/explore", search: { q: `container:${row.label} level:>=error` } });
            }}
          />
        )}
      </div>
    </Panel>
  );
}

export function IncidentsPanel({ className }: { className?: string }) {
  const { from, to } = useResolvedRange();
  const incidents = useIncidents({ from, to });
  const navigate = useNavigate();
  const list = useMemo(
    () =>
      (incidents.data ?? [])
        .filter((i) => i.title)
        .sort((a, b) => Number(b.ongoing) - Number(a.ongoing) || new Date(b.start).getTime() - new Date(a.start).getTime())
        .slice(0, 4),
    [incidents.data],
  );
  return (
    <Panel className={className}>
      <PanelHeader
        title="Incidents"
        description="Correlated anomalies, newest first"
        actions={
          <Button variant="ghost" size="sm" onClick={() => void navigate({ to: "/anomalies" })}>
            All
            <ArrowRight />
          </Button>
        }
      />
      <div className="flex flex-col gap-2 p-3">
        {incidents.isLoading && Array.from({ length: 3 }, (_, i) => <Skeleton key={i} className="h-24 w-full" />)}
        {!incidents.isLoading && list.length === 0 && (
          <div className="flex flex-col items-center gap-1 py-10 text-center">
            <span className="text-sm text-fg-muted">No incidents in this range</span>
            <span className="text-xs text-fg-subtle">Error spikes, crash loops and OOM kills are grouped here as they happen.</span>
          </div>
        )}
        {list.map((i) => (
          <IncidentCard key={i.id} incident={i} />
        ))}
      </div>
    </Panel>
  );
}

export function NoisyPatterns({ className }: { className?: string }) {
  const { from, to } = useResolvedRange();
  const host = useUI((s) => s.host);
  const navigate = useNavigate();
  const res = useTemplates({ q: withHost("", host), from, to, buckets: 30, limit: 200 });
  const top = useMemo(() => [...(res.data?.templates ?? [])].sort((a, b) => b.count - a.count).slice(0, 7), [res.data]);
  const xs = useMemo(() => Array.from({ length: 31 }, (_, i) => i), []);
  const max = Math.max(1, ...top.map((t) => t.count));
  return (
    <Panel className={className}>
      <PanelHeader
        title="Noisiest patterns"
        description="Log templates mined from every line, by volume"
        actions={
          <Button variant="ghost" size="sm" onClick={() => void navigate({ to: "/patterns" })}>
            Patterns
            <ArrowRight />
          </Button>
        }
      />
      <ul className="flex flex-col py-1">
        {res.isLoading &&
          Array.from({ length: 6 }, (_, i) => (
            <li key={i} className="px-4 py-2">
              <Skeleton className="h-6 w-full" />
            </li>
          ))}
        {top.map((t) => (
          <li key={t.id}>
            <button
              onClick={() => void navigate({ to: "/patterns", search: { t: t.id } })}
              className="grid w-full grid-cols-[1fr_auto] items-center gap-x-4 px-4 py-1.5 text-left hover:bg-surface-2 md:grid-cols-[1fr_120px_64px]"
            >
              <span className="flex min-w-0 flex-col gap-0.5">
                <span className="flex items-center gap-2 text-2xs">
                  <span className="size-1.5 rounded-full" style={{ background: `var(--${t.level === "fatal" ? "error" : t.level === "unknown" || t.level === "trace" ? "debug" : t.level})` }} />
                  <ContainerTag name={t.container} />
                  {t.isNew && <span className="rounded-sm bg-accent-soft px-1 text-[10px] font-medium text-accent">new</span>}
                </span>
                <TemplateText text={t.text} className="truncate text-fg-muted" />
              </span>
              <span className="hidden md:block">
                <Sparkline ariaLabel={`Trend for pattern ${t.id}`} xs={xs.slice(0, t.trend?.length ?? 0)} ys={t.trend ?? []} height={24} color="var(--accent)" />
              </span>
              <span className="flex flex-col items-end gap-1">
                <span className="tabular text-xs font-medium">{formatCompact(t.count)}</span>
                <span className="h-1 w-14 overflow-hidden rounded-full bg-surface-3">
                  <span className="block h-full rounded-full bg-accent" style={{ width: `${(t.count / max) * 100}%` }} />
                </span>
              </span>
            </button>
          </li>
        ))}
      </ul>
    </Panel>
  );
}
