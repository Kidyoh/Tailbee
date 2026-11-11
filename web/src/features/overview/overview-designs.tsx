// Three candidate layouts for the overview, switchable for review (see DesignSwitcher).
// Once one is chosen the others and the switcher go.
import { useNavigate } from "@tanstack/react-router";
import { Activity, AlertTriangle, ArrowRight, CheckCircle2, Cpu, Flame, GitCommitHorizontal, MemoryStick, RotateCcw, Siren } from "lucide-react";
import { useMemo } from "react";
import { Sparkline } from "@/components/charts/sparkline";
import { ContainerTag } from "@/components/log/container-tag";
import { RelativeTime } from "@/components/log/relative-time";
import { containerStatus, StatusDot } from "@/components/log/status-dot";
import { Button } from "@/components/ui/button";
import { LazyMount } from "@/components/ui/lazy-mount";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { Skeleton } from "@/components/ui/skeleton";
import type { Container } from "@/lib/api/client";
import { useEvents, useHistogram, useIncidents, useOverview } from "@/lib/api/queries";
import { formatBytes, formatCompact, formatDuration, formatPercent, formatRate } from "@/lib/format";
import { EVENT_STYLE, SEVERITY_VAR } from "@/lib/intel";
import { activeContainers, useLive } from "@/lib/live";
import { useResolvedRange } from "@/lib/time-range";
import { useUI, withHost } from "@/lib/ui-store";
import { useUsage, type ContainerUsage } from "@/lib/usage";
import { cn } from "@/lib/utils";
import { ContainersPanel, FleetPanel, HeatmapPanel, IncidentsPanel, KpiStrip, NoisyPatterns, RecentErrors, VolumePanel } from "./overview-page";
import { ResourcesPanel, Ring, sumSeries, tone } from "./resources-panel";

// ---- shared data ----

/** Live usage by source ID, filtered to the selected host. */
function useUsageBySource() {
  const usage = useUsage();
  const host = useUI((s) => s.host);
  return useMemo(() => {
    const m = new Map<number, ContainerUsage>();
    for (const h of usage.data?.hosts ?? []) {
      if (host && h.name !== host) continue;
      for (const c of h.containers ?? []) m.set(c.sourceId, c);
    }
    return m;
  }, [usage.data, host]);
}

type Health = "incident" | "failing" | "noisy" | "healthy" | "stopped";

/** How a container is doing, the same way the fleet hexes colour it. */
function healthOf(c: Container, errors: number, inIncident: boolean): Health {
  if (c.state !== "running" && c.state !== "paused" && c.state !== "restarting") return "stopped";
  if (inIncident) return "incident";
  if (c.state === "restarting" || c.health === "unhealthy") return "failing";
  if (errors > 0) return "noisy";
  return "healthy";
}

const HEALTH_COLOR: Record<Health, string> = {
  incident: "var(--critical)",
  failing: "var(--error)",
  noisy: "var(--warn)",
  healthy: "var(--success)",
  stopped: "var(--debug)",
};
const HEALTH_LABEL: Record<Health, string> = { incident: "In an incident", failing: "Failing", noisy: "Logging errors", healthy: "Healthy", stopped: "Stopped" };
const HEALTH_RANK: Record<Health, number> = { incident: 0, failing: 1, noisy: 2, healthy: 3, stopped: 4 };

// =====================================================================================
// Design 1 · Pulse: a status headline, then what changed, then the details.
// =====================================================================================

function StatusHero() {
  const { from, to, refreshMs } = useResolvedRange();
  const navigate = useNavigate();
  const overview = useOverview({ from, to }, refreshMs);
  const incidents = useIncidents({ from, to });
  const all = useLive((s) => s.containers);
  const rate = useLive((s) => s.rate);
  const usage = useUsage();
  const ongoing = useMemo(
    () =>
      (incidents.data ?? [])
        .filter((i) => i.ongoing)
        .sort((a, b) => ["low", "medium", "high", "critical"].indexOf(b.severity) - ["low", "medium", "high", "critical"].indexOf(a.severity)),
    [incidents.data],
  );
  const active = activeContainers(all);
  const failing = active.filter((c) => c.state === "restarting" || c.health === "unhealthy");
  const lead = ongoing[0];
  const tone_ = lead ? SEVERITY_VAR[lead.severity] ?? "var(--error)" : failing.length ? "var(--warn)" : "var(--success)";
  const hosts = usage.data?.hosts ?? [];
  const cpus = hosts.reduce((n, h) => n + h.cpus, 0);
  const cpu = hosts.reduce((n, h) => n + h.cpu, 0);
  const mem = hosts.reduce((n, h) => n + h.mem, 0);
  const memUsed = hosts.reduce((n, h) => n + h.memUsed, 0);

  const stats: { label: string; value: string }[] = [
    { label: "log rate", value: `${formatRate(rate)}/s` },
    { label: "errors", value: overview.data ? formatPercent(overview.data.rangeLines ? overview.data.rangeErrors / overview.data.rangeLines : 0) : "–" },
    { label: "healthy", value: `${active.length - failing.length}/${active.length}` },
    ...(cpus ? [{ label: "CPU", value: formatPercent(cpu / (cpus * 100)) }] : []),
    ...(mem ? [{ label: "memory", value: formatPercent(memUsed / mem) }] : []),
  ];

  return (
    <section
      className="relative overflow-hidden rounded-2xl border p-5 md:p-7"
      style={{ borderColor: `color-mix(in oklch, ${tone_} 35%, var(--border))`, background: `linear-gradient(120deg, color-mix(in oklch, ${tone_} 10%, var(--surface-1)), var(--surface-1) 60%)` }}
    >
      <div aria-hidden className="pointer-events-none absolute -left-24 -top-24 size-72 rounded-full opacity-25 blur-3xl" style={{ background: tone_ }} />
      <div className="relative flex flex-col gap-5 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex min-w-0 items-start gap-4">
          <span className="relative mt-1 flex size-12 shrink-0 items-center justify-center rounded-2xl text-white shadow-sm [&_svg]:size-6" style={{ background: tone_ }}>
            {lead ? <Siren /> : failing.length ? <AlertTriangle /> : <CheckCircle2 />}
            {(lead || failing.length > 0) && <span className="absolute inset-0 animate-ping-soft rounded-2xl" style={{ background: tone_, opacity: 0.35 }} />}
          </span>
          <div className="min-w-0">
            <p className="text-xs font-medium uppercase tracking-wider" style={{ color: tone_ }}>
              {lead ? `${ongoing.length} ongoing incident${ongoing.length > 1 ? "s" : ""}` : failing.length ? "Needs attention" : "All systems normal"}
            </p>
            <h1 className="mt-1 text-balance text-2xl font-semibold tracking-tight md:text-3xl">
              {lead ? lead.title : failing.length ? `${failing.map((c) => c.name).join(", ")} ${failing.length > 1 ? "are" : "is"} unhealthy` : `${active.length} containers running smoothly`}
            </h1>
            <p className="mt-1.5 text-sm text-fg-muted">
              {lead ? (
                <>
                  Started <RelativeTime date={lead.start} /> · {(lead.containers ?? []).slice(0, 4).join(", ")}
                </>
              ) : failing.length ? (
                "Restarting or failing their health checks. No incident yet: Tailbee opens one if errors spike or they crash-loop."
              ) : (
                "No ongoing incidents. Tailbee groups error spikes, crash loops and OOM kills here the moment they start."
              )}
            </p>
            {!lead && failing.length > 0 && (
              <Button variant="secondary" size="sm" className="mt-3" onClick={() => void navigate({ to: "/logs", search: { c: failing[0]!.name } })}>
                Open {failing[0]!.name} logs
                <ArrowRight />
              </Button>
            )}
            {lead && (
              <Button variant="primary" size="sm" className="mt-3" onClick={() => void navigate({ to: "/incidents/$id", params: { id: String(lead.id) } })}>
                Investigate
                <ArrowRight />
              </Button>
            )}
          </div>
        </div>
        <dl className="grid shrink-0 grid-cols-3 gap-x-6 gap-y-3 sm:grid-cols-5">
          {stats.map((s) => (
            <div key={s.label}>
              <dt className="text-2xs uppercase tracking-wider text-fg-subtle">{s.label}</dt>
              <dd className="text-xl font-semibold tabular tracking-tight">{s.value}</dd>
            </div>
          ))}
        </dl>
      </div>
    </section>
  );
}

const EVENT_ICON: Record<string, React.ReactNode> = {
  deploy: <GitCommitHorizontal />,
  oom: <Flame />,
  die: <AlertTriangle />,
  restart: <RotateCcw />,
};

/** Deploys, crashes, restarts and incidents in one timeline, newest first. */
function ChangeFeed({ className }: { className?: string }) {
  const { from, to } = useResolvedRange();
  const host = useUI((s) => s.host);
  const navigate = useNavigate();
  const events = useEvents({ q: withHost("", host), from, to });
  const incidents = useIncidents({ from, to });
  const items = useMemo(() => {
    const ev = (events.data ?? [])
      .filter((e) => e.kind in EVENT_ICON)
      .map((e) => ({ key: `e${e.id}`, ts: new Date(e.ts).getTime(), color: EVENT_STYLE[e.kind]?.color ?? "var(--debug)", icon: EVENT_ICON[e.kind], title: `${e.container} · ${EVENT_STYLE[e.kind]?.label ?? e.kind}`, detail: e.message, go: () => void navigate({ to: "/logs", search: { c: e.container } }) }));
    const inc = (incidents.data ?? [])
      .filter((i) => i.title)
      .map((i) => ({ key: `i${i.id}`, ts: new Date(i.start).getTime(), color: SEVERITY_VAR[i.severity] ?? "var(--error)", icon: <Siren />, title: i.title, detail: i.ongoing ? "ongoing" : `lasted ${formatDuration(new Date(i.end || i.lastSeen).getTime() - new Date(i.start).getTime())}`, go: () => void navigate({ to: "/incidents/$id", params: { id: String(i.id) } }) }));
    return [...ev, ...inc].sort((a, b) => b.ts - a.ts).slice(0, 30);
  }, [events.data, incidents.data, navigate]);

  return (
    <Panel className={cn("flex flex-col lg:h-[338px]", className)}>
      <PanelHeader title="What changed" description="Deploys, crashes, restarts and incidents" />
      <ol className="relative flex min-h-0 flex-1 flex-col overflow-y-auto px-4 pb-2 pt-1">
        {events.isLoading && Array.from({ length: 5 }, (_, i) => <Skeleton key={i} className="my-1.5 h-9 w-full" />)}
        {!events.isLoading && items.length === 0 && <li className="py-10 text-center text-sm text-fg-subtle">Nothing changed in this range</li>}
        {items.map((it, idx) => (
          <li key={it.key} className="relative flex gap-3 pb-3">
            {idx < items.length - 1 && <span aria-hidden className="absolute left-[13px] top-7 h-[calc(100%-1.25rem)] w-px bg-border" />}
            <span className="z-[1] mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full [&_svg]:size-3.5" style={{ background: `color-mix(in oklch, ${it.color} 14%, var(--surface-1))`, color: it.color }}>
              {it.icon}
            </span>
            <button onClick={it.go} className="min-w-0 flex-1 rounded-md text-left hover:bg-surface-2 focus-visible:bg-surface-2 focus-visible:outline-none">
              <div className="flex items-baseline justify-between gap-2">
                <span className="truncate text-sm font-medium">{it.title}</span>
                <RelativeTime date={it.ts} className="shrink-0 text-2xs text-fg-subtle" />
              </div>
              <p className="truncate text-xs text-fg-muted">{it.detail}</p>
            </button>
          </li>
        ))}
      </ol>
    </Panel>
  );
}

export function DesignPulse() {
  return (
    <>
      <StatusHero />
      <div className="grid gap-4 lg:grid-cols-5">
        <div className="lg:col-span-3">
          <VolumePanel />
        </div>
        <ChangeFeed className="lg:col-span-2" />
      </div>
      <ResourcesPanel />
      <LazyMount minHeight={420} className="grid gap-4 lg:grid-cols-5">
        <IncidentsPanel className="lg:col-span-2" />
        <NoisyPatterns className="lg:col-span-3" />
      </LazyMount>
      <LazyMount minHeight={420}>
        <ContainersPanel />
      </LazyMount>
    </>
  );
}

// =====================================================================================
// Design 2 · Bento: everything at a glance, densely tiled.
// =====================================================================================

function ResourceTiles({ className }: { className?: string }) {
  const usage = useUsage();
  const host = useUI((s) => s.host);
  const hosts = (usage.data?.hosts ?? []).filter((h) => !host || h.name === host);
  const rows = hosts.flatMap((h) => h.containers ?? []);
  const cpus = hosts.reduce((n, h) => n + h.cpus, 0);
  const cpu = hosts.reduce((n, h) => n + h.cpu, 0);
  const mem = hosts.reduce((n, h) => n + h.mem, 0);
  const memUsed = hosts.reduce((n, h) => n + h.memUsed, 0);
  const cpuHist = sumSeries(rows.map((r) => r.cpuHistory ?? []));
  const memHist = sumSeries(rows.map((r) => r.memHistory ?? []));
  const xs = cpuHist.map((_, i) => i);
  const cpuR = cpus ? cpu / (cpus * 100) : 0;
  const memR = mem ? memUsed / mem : 0;
  const tile = (title: string, icon: React.ReactNode, ratio: number, color: string, ring: string, sub: string, hist: number[]) => (
    <div className="flex items-center gap-3 rounded-xl bg-surface-2/60 p-3">
      <div className="scale-[0.72] -m-3">
        <Ring ratio={ratio} color={tone(ratio, color)} label={title} value={ring} sub={sub} />
      </div>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5 text-xs font-medium text-fg-muted [&_svg]:size-3.5">
          {icon}
          {title}
        </div>
        <Sparkline xs={xs} ys={hist} color={tone(ratio, color)} height={44} live ariaLabel={`${title}, last 5 minutes`} />
      </div>
    </div>
  );
  if (!usage.data?.enabled || hosts.length === 0) return null;
  return (
    <Panel className={className}>
      <PanelHeader title="Resources" description={`Live · ${hosts.length > 1 ? `${hosts.length} hosts` : hosts[0]!.name}`} />
      <div className="flex flex-col gap-2 px-3 pb-3">
        {tile("CPU", <Cpu />, cpuR, "var(--accent)", cpus ? formatPercent(cpuR) : `${Math.round(cpu)}%`, cpus ? `of ${cpus} cores` : "of a core", cpuHist)}
        {tile("Memory", <MemoryStick />, memR, "var(--info)", mem ? formatPercent(memR) : formatBytes(memUsed), mem ? `of ${formatBytes(mem)}` : "in use", memHist)}
      </div>
    </Panel>
  );
}

export function DesignBento() {
  return (
    <>
      <KpiStrip />
      <div className="grid gap-3 lg:grid-cols-12">
        <div className="lg:col-span-8">
          <VolumePanel />
        </div>
        <ResourceTiles className="lg:col-span-4" />
      </div>
      <LazyMount minHeight={368} className="grid gap-3 lg:grid-cols-12">
        <FleetPanel className="lg:col-span-4" />
        <HeatmapPanel className="lg:col-span-8" />
      </LazyMount>
      <LazyMount minHeight={420} className="grid gap-3 lg:grid-cols-12">
        <IncidentsPanel className="lg:col-span-4" />
        <RecentErrors className="lg:col-span-4" />
        <NoisyPatterns className="lg:col-span-4" />
      </LazyMount>
    </>
  );
}

// =====================================================================================
// Design 3 · Services: one card per container, the ones that need you first.
// =====================================================================================

function SummaryRibbon() {
  const { from, to, refreshMs } = useResolvedRange();
  const overview = useOverview({ from, to }, refreshMs);
  const rate = useLive((s) => s.rate);
  const all = useLive((s) => s.containers);
  const active = activeContainers(all);
  const d = overview.data;
  const items = [
    { icon: <Activity />, label: "Log rate", value: `${formatRate(rate)}/s` },
    { icon: <AlertTriangle />, label: "Errors", value: d ? `${formatCompact(d.rangeErrors)} · ${formatPercent(d.rangeLines ? d.rangeErrors / d.rangeLines : 0)}` : "–" },
    { icon: <Siren />, label: "Incidents", value: d ? String(d.incidents) : "–" },
    { icon: <CheckCircle2 />, label: "Running", value: `${active.filter((c) => c.state === "running").length} of ${active.length}` },
  ];
  return (
    <div className="grid grid-cols-2 gap-px overflow-hidden rounded-xl border border-border bg-border md:grid-cols-4">
      {items.map((it) => (
        <div key={it.label} className="flex items-center gap-3 bg-surface-1 px-4 py-3">
          <span className="text-fg-subtle [&_svg]:size-4">{it.icon}</span>
          <div>
            <div className="text-2xs uppercase tracking-wider text-fg-subtle">{it.label}</div>
            <div className="text-lg font-semibold tabular tracking-tight">{it.value}</div>
          </div>
        </div>
      ))}
    </div>
  );
}

function ServiceCard({
  c,
  health,
  incident,
  volume,
  errors,
  usage,
  lastEvent,
}: {
  c: Container;
  health: Health;
  incident?: { id: number; title: string };
  volume: number[];
  errors: number[];
  usage?: ContainerUsage;
  lastEvent?: { kind: string; ts: string };
}) {
  const navigate = useNavigate();
  const rate = useLive((s) => s.perSource[String(c.sourceId)] ?? 0);
  const xs = useMemo(() => volume.map((_, i) => i), [volume]);
  const errTotal = errors.reduce((a, b) => a + b, 0);
  const color = HEALTH_COLOR[health];
  const memR = usage?.memLimit ? usage.mem / usage.memLimit : 0;
  const open = () => void navigate({ to: "/logs", search: { c: c.name } });
  return (
    <article
      tabIndex={0}
      onClick={open}
      onKeyDown={(e) => e.key === "Enter" && open()}
      className="group relative flex cursor-pointer flex-col overflow-hidden rounded-xl border border-border bg-surface-1 transition-[border-color,box-shadow,translate] duration-200 hover:-translate-y-px hover:border-border-strong hover:shadow-sm focus-visible:border-accent focus-visible:outline-none"
    >
      <span aria-hidden className="h-1 w-full" style={{ background: color, opacity: health === "healthy" ? 0.55 : 1 }} />
      <div className="flex flex-col gap-3 p-4">
        <header className="flex items-start gap-2">
          <StatusDot status={containerStatus(c)} pulse={health === "incident" || health === "failing"} className="mt-1.5" />
          <div className="min-w-0 flex-1">
            <ContainerTag name={c.name} />
            <div className="truncate font-mono text-2xs text-fg-subtle">{c.image}</div>
          </div>
          <span className="shrink-0 rounded-full px-2 py-0.5 text-2xs font-medium" style={{ background: `color-mix(in oklch, ${color} 13%, transparent)`, color }}>
            {HEALTH_LABEL[health]}
          </span>
        </header>
        {incident && (
          <button
            onClick={(e) => {
              e.stopPropagation();
              void navigate({ to: "/incidents/$id", params: { id: String(incident.id) } });
            }}
            className="flex items-center gap-1.5 rounded-md bg-critical-soft px-2 py-1 text-left text-xs text-critical hover:underline"
          >
            <Siren className="size-3.5 shrink-0" />
            <span className="truncate">{incident.title}</span>
          </button>
        )}
        <div>
          <div className="flex items-baseline justify-between text-xs">
            <span className="text-fg-subtle">Logs</span>
            <span className="tabular">
              <b className="font-semibold">{formatRate(rate)}</b>
              <span className="text-fg-subtle">/s</span>
              {errTotal > 0 && <span className="ml-2 text-error">{formatCompact(errTotal)} errors</span>}
            </span>
          </div>
          <div className="relative">
            <Sparkline xs={xs} ys={volume} height={38} color="var(--fg-subtle)" ariaLabel={`${c.name} log volume`} />
            {errTotal > 0 && (
              <div className="pointer-events-none absolute inset-0">
                <Sparkline xs={xs} ys={errors} height={38} kind="line" color="var(--error)" yMax={Math.max(...volume, 1)} ariaLabel={`${c.name} errors`} />
              </div>
            )}
          </div>
        </div>
        <div className="grid grid-cols-2 gap-3 text-xs">
          <div>
            <div className="flex justify-between">
              <span className="text-fg-subtle">CPU</span>
              <span className="tabular font-medium">{usage ? `${usage.cpu < 10 ? usage.cpu.toFixed(1) : Math.round(usage.cpu)}%` : "–"}</span>
            </div>
            <div className="mt-1 h-1 overflow-hidden rounded-full bg-surface-3">
              <div className="h-full rounded-full" style={{ width: `${Math.min(100, usage?.cpu ?? 0)}%`, background: "var(--accent)" }} />
            </div>
          </div>
          <div>
            <div className="flex justify-between">
              <span className="text-fg-subtle">Memory</span>
              <span className="tabular font-medium">{usage ? formatBytes(usage.mem) : "–"}</span>
            </div>
            <div className="mt-1 h-1 overflow-hidden rounded-full bg-surface-3">
              <div className="h-full rounded-full" style={{ width: `${Math.min(1, memR) * 100}%`, background: tone(memR, "var(--info)") }} />
            </div>
          </div>
        </div>
        <footer className="flex items-center gap-3 border-t border-border pt-2.5 text-2xs text-fg-subtle">
          <span>{c.state === "running" && c.startedAt ? `up ${formatDuration(Date.now() - new Date(c.startedAt).getTime())}` : c.state}</span>
          {c.restartCount > 0 && <span className="text-warn">{c.restartCount} restarts</span>}
          {lastEvent && (
            <span className="ml-auto truncate">
              {EVENT_STYLE[lastEvent.kind]?.label ?? lastEvent.kind} <RelativeTime date={lastEvent.ts} />
            </span>
          )}
        </footer>
      </div>
    </article>
  );
}

function ServiceGrid() {
  const { from, to } = useResolvedRange();
  const host = useUI((s) => s.host);
  const all = useLive((s) => s.containers);
  const liveErrors = useLive((s) => s.perSourceErrors);
  const usage = useUsageBySource();
  const incidents = useIncidents({ from, to });
  const volume = useHistogram({ q: withHost("", host), from, to, buckets: 40, groupBy: "source" });
  const errors = useHistogram({ q: withHost("level:>=error", host), from, to, buckets: 40, groupBy: "source" });
  const events = useEvents({ q: withHost("", host), from, to });

  const groups = useMemo(() => {
    const bySource = new Map<number, { id: number; title: string }>();
    for (const i of incidents.data ?? []) if (i.ongoing) for (const s of i.sourceIds ?? []) bySource.set(s, { id: i.id, title: i.title });
    const vol = new Map((volume.data?.series ?? []).map((s) => [s.label, s.counts ?? []]));
    const err = new Map((errors.data?.series ?? []).map((s) => [s.label, s.counts ?? []]));
    const last = new Map<number, { kind: string; ts: string }>();
    for (const e of events.data ?? []) {
      if (!(e.kind in EVENT_ICON) && e.kind !== "start") continue;
      const prev = last.get(e.sourceId);
      if (!prev || e.ts > prev.ts) last.set(e.sourceId, { kind: e.kind, ts: e.ts });
    }
    const n = volume.data?.buckets ?? 40;
    const cards = activeContainers(all)
      .filter((c) => !host || c.host === host)
      .map((c) => {
        const errs = err.get(c.name) ?? new Array<number>(n).fill(0);
        const health = healthOf(c, (liveErrors[String(c.sourceId)] ?? 0) + errs.slice(-3).reduce((a, b) => a + b, 0), bySource.has(c.sourceId));
        return { c, health, incident: bySource.get(c.sourceId), volume: vol.get(c.name) ?? new Array<number>(n).fill(0), errors: errs, usage: usage.get(c.sourceId), lastEvent: last.get(c.sourceId) };
      })
      .sort((a, b) => HEALTH_RANK[a.health] - HEALTH_RANK[b.health] || a.c.name.localeCompare(b.c.name));
    const by = new Map<string, typeof cards>();
    for (const card of cards) {
      const g = card.c.project || "standalone";
      by.set(g, [...(by.get(g) ?? []), card]);
    }
    return [...by.entries()].sort((a, b) => Math.min(...a[1].map((x) => HEALTH_RANK[x.health])) - Math.min(...b[1].map((x) => HEALTH_RANK[x.health])) || a[0].localeCompare(b[0]));
  }, [all, host, liveErrors, usage, incidents.data, volume.data, errors.data, events.data]);

  if (all === null) return <Skeleton className="h-64 w-full" />;
  return (
    <div className="flex flex-col gap-6">
      {groups.map(([group, cards]) => {
        const bad = cards.filter((x) => x.health === "incident" || x.health === "failing").length;
        return (
          <section key={group} className="flex flex-col gap-3">
            <header className="flex items-baseline gap-2">
              <h2 className="text-base font-semibold">{group}</h2>
              <span className="text-xs text-fg-subtle">
                {cards.length} container{cards.length === 1 ? "" : "s"}
                {bad > 0 && <span className="text-error"> · {bad} need attention</span>}
              </span>
            </header>
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
              {cards.map((x) => (
                <ServiceCard key={x.c.sourceId} {...x} />
              ))}
            </div>
          </section>
        );
      })}
    </div>
  );
}

export function DesignServices() {
  return (
    <>
      <SummaryRibbon />
      <ServiceGrid />
      <LazyMount minHeight={420} className="grid gap-4 lg:grid-cols-5">
        <div className="lg:col-span-3">
          <VolumePanel />
        </div>
        <IncidentsPanel className="lg:col-span-2" />
      </LazyMount>
    </>
  );
}

// ---- review switcher ----

export type Design = "current" | "pulse" | "bento" | "services";
export const DESIGNS: { value: Design; label: string }[] = [
  { value: "current", label: "Current" },
  { value: "pulse", label: "1 · Pulse" },
  { value: "bento", label: "2 · Bento" },
  { value: "services", label: "3 · Services" },
];

export function readDesign(): Design {
  const v = new URLSearchParams(window.location.search).get("design");
  return DESIGNS.some((d) => d.value === v) ? (v as Design) : "current";
}

/** A floating picker to compare the candidate designs (review only). */
export function DesignSwitcher({ value, onChange }: { value: Design; onChange: (d: Design) => void }) {
  return (
    <div role="radiogroup" aria-label="Overview design" className="fixed bottom-4 left-1/2 z-50 flex -translate-x-1/2 gap-1 rounded-full border border-border bg-surface-1/90 p-1 text-xs shadow-lg backdrop-blur">
      {DESIGNS.map((d) => (
        <button
          key={d.value}
          role="radio"
          aria-checked={value === d.value}
          onClick={() => {
            const u = new URL(window.location.href);
            u.searchParams.set("design", d.value);
            window.history.replaceState(window.history.state, "", u);
            onChange(d.value);
          }}
          className={cn("whitespace-nowrap rounded-full px-3 py-1.5 font-medium transition-colors", value === d.value ? "bg-accent text-accent-fg" : "text-fg-muted hover:text-fg")}
        >
          {d.label}
        </button>
      ))}
    </div>
  );
}
