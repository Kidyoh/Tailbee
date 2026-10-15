import { useNavigate } from "@tanstack/react-router";
import { Activity, AlertTriangle, ArrowRight, Boxes, Database, FlaskConical, HeartPulse, Siren } from "lucide-react";
import { useMemo, useState } from "react";
import { Sparkline } from "@/components/charts/sparkline";
import { VolumeChart } from "@/components/charts/volume-chart";
import { ContainerTag } from "@/components/log/container-tag";
import { LEVEL_VAR } from "@/components/log/level";
import { Message } from "@/components/log/message";
import { RelativeTime } from "@/components/log/relative-time";
import { containerStatus, StatusDot } from "@/components/log/status-dot";
import { Button } from "@/components/ui/button";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { Skeleton } from "@/components/ui/skeleton";
import { Tooltip } from "@/components/ui/tooltip";
import { useHistogram, useInfo, useOverview, useSearch, useSetDemo } from "@/lib/api/queries";
import { formatBytes, formatClock, formatCompact, formatDuration, formatNumber, formatPercent, formatRate, stripLeadingTimestamp } from "@/lib/format";
import { activeContainers, useLive } from "@/lib/live";
import { rangeLabel, useResolvedRange, useTimeRange } from "@/lib/time-range";
import { useUI, withHost } from "@/lib/ui-store";
import { EmptyState } from "./empty-state";
import { KpiCard, KpiSkeleton } from "./kpi-card";

export function OverviewPage() {
  const containers = useLive((s) => s.containers);
  if (containers !== null && activeContainers(containers).length === 0) {
    return (
      <div className="p-4 md:p-6">
        <EmptyState />
      </div>
    );
  }
  return (
    <div className="mx-auto flex max-w-[1600px] flex-col gap-4 p-4 md:p-6">
      <DemoBanner />
      <KpiStrip />
      <VolumePanel />
      <div className="grid gap-4 lg:grid-cols-5">
        <ContainersPanel className="lg:col-span-3" />
        <RecentErrors className="lg:col-span-2" />
      </div>
    </div>
  );
}

function DemoBanner() {
  const info = useInfo();
  const setDemo = useSetDemo();
  if (!info.data?.demo) return null;
  return (
    <div className="flex items-center gap-3 rounded-lg border border-accent/30 bg-accent-soft px-4 py-2 text-sm animate-fade-in">
      <FlaskConical className="size-4 shrink-0 text-accent" />
      <span className="min-w-0 flex-1">
        <span className="font-medium">Demo mode.</span> <span className="text-fg-muted">Five simulated services with an incident (latency → errors → restart loop) every few minutes.</span>
      </span>
      <Button variant="ghost" size="sm" onClick={() => setDemo.mutate(false)} disabled={setDemo.isPending}>
        Stop demo
      </Button>
    </div>
  );
}

function useHover() {
  return useState<{ x: number; y: number } | null>(null);
}

function KpiStrip() {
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
        chart={<Sparkline ariaLabel="Log rate per container" xs={rates.map((_, i) => i)} ys={rates} kind="bars" colorToken="--fg-subtle" />}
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
        chart={<Sparkline ariaLabel="Lines per second, live" xs={liveXs} ys={liveTotals} colorToken="--accent" onHover={setRateHover} />}
      />
      <KpiCard
        label="Errors"
        icon={<AlertTriangle />}
        value={errHover ? formatCompact(errHover.y) : formatPercent(errorRatio)}
        unit={errHover ? `in ${stepLabel}` : "of lines"}
        tone={errorRatio > 0.05 ? "error" : errorRatio > 0.01 ? "warn" : undefined}
        sub={errHover ? `at ${formatClock(new Date(errHover.x), false)}` : `${formatCompact(d.rangeErrors)} errors · ${formatRate(live.errorRate * 60)}/min now`}
        chart={<Sparkline ariaLabel={`Errors per ${stepLabel}`} xs={sparkXs} ys={errors} colorToken="--error" kind="bars" onHover={setErrHover} />}
      />
      <KpiCard
        label="Active incidents"
        icon={<Siren />}
        value="0"
        sub={
          <Tooltip content="Anomaly detection and incident grouping arrive in milestone 2">
            <span>Detection arrives in M2</span>
          </Tooltip>
        }
        chart={<Sparkline ariaLabel="Incidents" xs={sparkXs} ys={sparkXs.map(() => 0)} colorToken="--success" />}
      />
      <KpiCard
        label="Stored"
        icon={<Database />}
        value={formatBytes(d.storage.bytes)}
        sub={volHover ? `${formatCompact(volHover.y)} lines by ${formatClock(new Date(volHover.x), false)}` : `${formatCompact(d.storage.lines)} lines`}
        chart={<Sparkline ariaLabel="Lines stored over the selected range" xs={sparkXs} ys={cumulative} colorToken="--info" onHover={setVolHover} />}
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

function VolumePanel() {
  const { from, to } = useResolvedRange();
  const range = useTimeRange((s) => s.range);
  const setAbsolute = useTimeRange((s) => s.setAbsolute);
  const host = useUI((s) => s.host);
  const hist = useHistogram({ q: withHost("", host), from, to, buckets: 120 });
  const navigate = useNavigate();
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
        description={`${rangeLabel(range)} · ${formatNumber(total)} lines · drag to zoom, click a bar to inspect`}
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
      <div className="h-[260px] px-2 pb-2 pt-1">
        {hist.data ? (
          <VolumeChart
            data={hist.data}
            onRangeSelect={setAbsolute}
            onBucketClick={(ts, step, level) => {
              setAbsolute(ts, ts + step);
              void navigate({ to: "/explore", search: level && level !== "unknown" ? { q: `level:${level}` } : {} });
            }}
          />
        ) : (
          <Skeleton className="h-full w-full" />
        )}
      </div>
    </Panel>
  );
}

function ContainersPanel({ className }: { className?: string }) {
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

function RecentErrors({ className }: { className?: string }) {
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
