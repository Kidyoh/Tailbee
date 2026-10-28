import { useNavigate, useSearch as useRouteSearch } from "@tanstack/react-router";
import { ArrowDownRight, ArrowUpRight, BellPlus, GitCompareArrows, LayoutGrid, Search, Sparkles, SunMedium, Table2, X } from "lucide-react";
import { useMemo, useState } from "react";
import { DivergingBar } from "@/components/charts/diverging-bar";
import { PatternSunburst, PatternTreemap } from "@/components/charts/pattern-map";
import { Sparkline } from "@/components/charts/sparkline";
import { TimeSeriesChart } from "@/components/charts/time-series";
import { TemplateText } from "@/components/intel/template-text";
import { ContainerTag } from "@/components/log/container-tag";
import { LEVEL_VAR, LevelBadge } from "@/components/log/level";
import { RelativeTime } from "@/components/log/relative-time";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { Segmented } from "@/components/ui/segmented";
import { Skeleton } from "@/components/ui/skeleton";
import type { CompareItem, Template } from "@/lib/api/client";
import { useCompareTemplates, useTemplate, useTemplates } from "@/lib/api/queries";
import { formatCompact, formatDuration, formatNumber, formatPercent, formatRate } from "@/lib/format";
import { rangeLabel, useResolvedRange } from "@/lib/time-range";
import { useUI, withHost } from "@/lib/ui-store";
import { cn } from "@/lib/utils";

type View = "treemap" | "sunburst" | "table";
type MinLevel = "all" | "warn" | "error";

export function PatternsPage() {
  const search = useRouteSearch({ from: "/patterns" });
  const navigate = useNavigate({ from: "/patterns" });
  const view: View = search.view ?? "treemap";
  const selected = search.t ?? null;
  const [filter, setFilter] = useState("");
  const [minLevel, setMinLevel] = useState<MinLevel>("all");
  const host = useUI((s) => s.host);
  const { from, to, range } = useResolvedRange();
  const q = withHost(search.q ?? "", host);
  const res = useTemplates({ q, from, to, buckets: 30, limit: 1000, ...(minLevel !== "all" ? { minLevel } : {}) });

  const templates = useMemo(() => {
    const f = filter.trim().toLowerCase();
    return (res.data?.templates ?? []).filter((t) => t.count > 0 && (!f || t.text.toLowerCase().includes(f) || t.container.toLowerCase().includes(f)));
  }, [res.data, filter]);
  const fresh = useMemo(() => (res.data?.templates ?? []).filter((t) => t.isNew).sort((a, b) => new Date(b.firstSeen).getTime() - new Date(a.firstSeen).getTime()), [res.data]);
  const total = templates.reduce((a, t) => a + t.count, 0);

  const set = (patch: Partial<typeof search>) => void navigate({ search: (s) => ({ ...s, ...patch }) });
  const select = (t: Template | null) => set({ t: t?.id });
  const setContainer = (name: string) => set({ q: search.q === `container:${name}` ? undefined : `container:${name}` });

  return (
    <div className="mx-auto flex max-w-[1600px] flex-col gap-4 p-4 md:p-6">
      <header className="flex flex-wrap items-end gap-3">
        <div className="mr-auto">
          <h1 className="text-xl font-semibold tracking-tight">Patterns</h1>
          <p className="text-sm text-fg-muted">
            {res.data ? (
              <>
                <span className="tabular font-medium text-fg">{formatNumber(templates.length)}</span> templates mined from{" "}
                <span className="tabular font-medium text-fg">{formatCompact(total)}</span> lines · {rangeLabel(range)}
              </>
            ) : (
              "Every line is clustered into a template as it arrives"
            )}
          </p>
        </div>
        {search.q && (
          <button onClick={() => set({ q: undefined })} className="flex h-8 items-center gap-1.5 rounded-md border border-border bg-accent-soft px-2 font-mono text-xs text-accent hover:border-accent">
            {search.q}
            <X className="size-3.5" />
          </button>
        )}
        <div className="relative w-full sm:w-64">
          <Search className="pointer-events-none absolute left-2.5 top-2 size-4 text-fg-subtle" />
          <Input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="Filter patterns…" className="pl-8" aria-label="Filter patterns" />
        </div>
        <Segmented<MinLevel>
          label="Minimum level"
          value={minLevel}
          onChange={setMinLevel}
          options={[
            { value: "all", label: "All" },
            { value: "warn", label: "Warn+" },
            { value: "error", label: "Error+" },
          ]}
        />
        <Segmented<View>
          label="View"
          value={view}
          onChange={(v) => set({ view: v })}
          options={[
            { value: "treemap", label: <LayoutGrid />, title: "Treemap" },
            { value: "sunburst", label: <SunMedium />, title: "Sunburst" },
            { value: "table", label: <Table2 />, title: "Table only" },
          ]}
        />
        <Button variant={search.compare ? "primary" : "secondary"} onClick={() => set({ compare: search.compare ? undefined : true })} aria-pressed={!!search.compare}>
          <GitCompareArrows />
          Compare
        </Button>
      </header>

      {search.compare ? (
        <ComparePanel q={q} from={from} to={to} onSelect={(id) => set({ t: id })} />
      ) : (
        <>
          {view !== "table" && (
            <div className="grid gap-4 xl:grid-cols-[1fr_340px]">
              <Panel>
                <PanelHeader
                  title={view === "treemap" ? "Pattern map" : "Pattern sunburst"}
                  description="Area is line count, colour is level · click a pattern to inspect, a container to filter"
                />
                <div className="p-2">
                  {res.isLoading ? (
                    <Skeleton className="h-[420px] w-full" />
                  ) : templates.length === 0 ? (
                    <EmptyPatterns />
                  ) : view === "treemap" ? (
                    <PatternTreemap templates={templates.slice(0, 300)} height={420} selected={selected} onSelect={select} onContainer={setContainer} />
                  ) : (
                    <PatternSunburst templates={templates.slice(0, 400)} height={420} selected={selected} onSelect={select} onContainer={setContainer} />
                  )}
                </div>
              </Panel>
              <NewPatterns items={fresh} onSelect={select} loading={res.isLoading} />
            </div>
          )}
          <PatternTable templates={templates} total={total} selected={selected} onSelect={select} loading={res.isLoading} />
        </>
      )}

      {selected !== null && <TemplateDetail id={selected} onClose={() => select(null)} />}
    </div>
  );
}

function EmptyPatterns() {
  return (
    <div className="flex h-[420px] flex-col items-center justify-center gap-1 text-center">
      <span className="text-sm text-fg-muted">No patterns in this range</span>
      <span className="text-xs text-fg-subtle">Widen the time range or clear filters.</span>
    </div>
  );
}

function NewPatterns({ items, onSelect, loading }: { items: Template[]; onSelect: (t: Template) => void; loading: boolean }) {
  return (
    <Panel className="max-h-[478px]">
      <PanelHeader
        title={
          <span className="flex items-center gap-1.5">
            <Sparkles className="size-3.5 text-accent" />
            New patterns
          </span>
        }
        description="First seen in this range"
        actions={<span className="tabular text-xs text-fg-subtle">{items.length}</span>}
      />
      <ul className="min-h-0 flex-1 overflow-y-auto py-1">
        {loading &&
          Array.from({ length: 6 }, (_, i) => (
            <li key={i} className="px-4 py-2">
              <Skeleton className="h-8 w-full" />
            </li>
          ))}
        {!loading && items.length === 0 && <li className="px-4 py-10 text-center text-xs text-fg-subtle">Nothing new. Every line matches a pattern seen before.</li>}
        {items.map((t) => (
          <li key={t.id} className="animate-fade-in">
            <button onClick={() => onSelect(t)} className="relative flex w-full flex-col gap-1 py-2 pl-5 pr-4 text-left hover:bg-surface-2">
              <span className="absolute bottom-0 left-2 top-0 w-px bg-border" />
              <span className="absolute left-[5px] top-3 size-[7px] rounded-full ring-2 ring-surface-1" style={{ background: LEVEL_VAR[t.level] }} />
              <span className="flex items-center gap-2 text-2xs">
                <ContainerTag name={t.container} />
                <RelativeTime date={t.firstSeen} className="ml-auto text-fg-subtle" />
              </span>
              <TemplateText text={t.text} clamp className="text-fg-muted" />
            </button>
          </li>
        ))}
      </ul>
    </Panel>
  );
}

type SortKey = "count" | "first" | "container";

function PatternTable({ templates, total, selected, onSelect, loading }: { templates: Template[]; total: number; selected: number | null; onSelect: (t: Template) => void; loading: boolean }) {
  const [sort, setSort] = useState<SortKey>("count");
  const [limit, setLimit] = useState(100);
  const sorted = useMemo(() => {
    const s = [...templates];
    if (sort === "count") s.sort((a, b) => b.count - a.count);
    else if (sort === "first") s.sort((a, b) => new Date(b.firstSeen).getTime() - new Date(a.firstSeen).getTime());
    else s.sort((a, b) => a.container.localeCompare(b.container) || b.count - a.count);
    return s;
  }, [templates, sort]);
  const max = Math.max(1, ...templates.map((t) => t.count));
  const xs = useMemo(() => Array.from({ length: 64 }, (_, i) => i), []);
  return (
    <Panel>
      <PanelHeader
        title="All patterns"
        description="Variables are highlighted: NUM, IP, UUID, HEX, TS, ID and * for anything else"
        actions={
          <Segmented<SortKey>
            label="Sort"
            value={sort}
            onChange={setSort}
            options={[
              { value: "count", label: "Volume" },
              { value: "first", label: "Newest" },
              { value: "container", label: "Container" },
            ]}
          />
        }
      />
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-2xs uppercase tracking-wider text-fg-subtle">
              <th className="w-12 px-4 py-2 font-medium">Level</th>
              <th className="px-2 py-2 font-medium">Pattern</th>
              <th className="hidden px-2 py-2 font-medium lg:table-cell">Container</th>
              <th className="hidden w-32 px-2 py-2 font-medium md:table-cell">Trend</th>
              <th className="w-36 px-4 py-2 text-right font-medium">Lines</th>
            </tr>
          </thead>
          <tbody>
            {loading &&
              Array.from({ length: 8 }, (_, i) => (
                <tr key={i}>
                  <td colSpan={5} className="px-4 py-2">
                    <Skeleton className="h-5 w-full" />
                  </td>
                </tr>
              ))}
            {sorted.slice(0, limit).map((t) => (
              <tr
                key={t.id}
                tabIndex={0}
                onClick={() => onSelect(t)}
                onKeyDown={(e) => e.key === "Enter" && onSelect(t)}
                aria-selected={selected === t.id}
                className={cn("cursor-default border-t border-border hover:bg-surface-2 focus-visible:bg-surface-2 focus-visible:outline-none", selected === t.id && "bg-accent-soft")}
              >
                <td className="px-4 py-1.5 align-top">
                  <LevelBadge level={t.level} />
                </td>
                <td className="max-w-0 px-2 py-1.5">
                  <div className="flex items-start gap-2">
                    <TemplateText text={t.text} clamp className="min-w-0 flex-1" />
                    {t.isNew && <span className="shrink-0 rounded-sm bg-accent-soft px-1 text-[10px] font-medium text-accent">new</span>}
                  </div>
                  <div className="mt-0.5 lg:hidden">
                    <ContainerTag name={t.container} className="text-2xs" />
                  </div>
                </td>
                <td className="hidden px-2 py-1.5 text-xs lg:table-cell">
                  <ContainerTag name={t.container} />
                </td>
                <td className="hidden px-2 py-1 md:table-cell">
                  <Sparkline ariaLabel={`Trend for pattern ${t.id}`} xs={xs.slice(0, t.trend?.length ?? 0)} ys={t.trend ?? []} height={22} color={LEVEL_VAR[t.level]} kind="area" />
                </td>
                <td className="px-4 py-1.5">
                  <div className="flex flex-col items-end gap-1">
                    <span className="tabular text-xs">
                      <span className="font-medium">{formatCompact(t.count)}</span> <span className="text-fg-subtle">{formatPercent(t.count / Math.max(1, total))}</span>
                    </span>
                    <span className="h-1 w-24 overflow-hidden rounded-full bg-surface-3">
                      <span className="block h-full rounded-full" style={{ width: `${(t.count / max) * 100}%`, background: LEVEL_VAR[t.level] }} />
                    </span>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {sorted.length > limit && (
          <div className="flex justify-center border-t border-border p-2">
            <Button variant="ghost" size="sm" onClick={() => setLimit((l) => l + 200)}>
              Show more ({formatNumber(sorted.length - limit)} left)
            </Button>
          </div>
        )}
      </div>
    </Panel>
  );
}

function TemplateDetail({ id, onClose }: { id: number; onClose: () => void }) {
  const { from, to } = useResolvedRange();
  const res = useTemplate(id, { from, to });
  const navigate = useNavigate();
  const t = res.data?.template;
  const data = useMemo(
    () =>
      res.data && t
        ? { from: new Date(res.data.from).getTime(), stepMs: res.data.stepMs, series: [{ key: "lines", label: "lines", color: LEVEL_VAR[t.level] ?? "var(--accent)", values: t.trend ?? [] }] }
        : undefined,
    [res.data, t],
  );
  return (
    <Panel className="fixed inset-x-3 bottom-3 z-30 max-h-[70vh] shadow-pop animate-fade-in md:left-auto md:right-6 md:w-[640px]" aria-label="Pattern detail">
      <PanelHeader
        title={t ? <span className="flex items-center gap-2"><LevelBadge level={t.level} /><ContainerTag name={t.container} /> <span className="text-fg-subtle">pattern #{t.id}</span></span> : "Pattern"}
        actions={
          <Button variant="ghost" size="icon-sm" aria-label="Close pattern detail" onClick={onClose}>
            <X />
          </Button>
        }
      />
      <div className="flex flex-col gap-3 overflow-y-auto p-4">
        {!t ? (
          <Skeleton className="h-40 w-full" />
        ) : (
          <>
            <TemplateText text={t.text} className="text-sm leading-6" />
            <div className="grid grid-cols-3 gap-2 text-xs">
              <Stat label="In range" value={formatNumber(t.count)} />
              <Stat label="All time" value={formatCompact(t.total)} />
              <Stat label="First seen" value={<RelativeTime date={t.firstSeen} />} />
            </div>
            <TimeSeriesChart data={data} mode="bar" height={140} ariaLabel="Pattern volume over time" />
            {t.example && (
              <div className="rounded-md border border-border bg-surface-2 p-2">
                <div className="mb-1 text-2xs uppercase tracking-wider text-fg-subtle">Example</div>
                <pre className="whitespace-pre-wrap break-all font-mono text-xs text-fg-muted">{t.example}</pre>
              </div>
            )}
            <div className="flex flex-wrap gap-2">
              <Button variant="primary" onClick={() => void navigate({ to: "/explore", search: { q: `template:${t.id}` } })}>
                <Search />
                View lines
              </Button>
              <Button onClick={() => void navigate({ to: "/alerts", search: { tab: "rules", newQuery: `template:${t.id}` } })}>
                <BellPlus />
                Alert on this pattern
              </Button>
            </div>
          </>
        )}
      </div>
    </Panel>
  );
}

function Stat({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="rounded-md bg-surface-2 px-2.5 py-1.5">
      <div className="text-2xs text-fg-subtle">{label}</div>
      <div className="tabular font-medium">{value}</div>
    </div>
  );
}

type ChangeFilter = "all" | "appeared" | "grew" | "shrank" | "disappeared";

const CHANGE_STYLE: Record<string, string> = {
  appeared: "bg-error-soft text-error",
  grew: "bg-warn-soft text-warn",
  shrank: "bg-success-soft text-success",
  disappeared: "bg-info-soft text-info",
  steady: "bg-surface-3 text-fg-muted",
};

function ComparePanel({ q, from, to, onSelect }: { q: string; from: number; to: number; onSelect: (id: number) => void }) {
  const span = to - from;
  const [filter, setFilter] = useState<ChangeFilter>("all");
  const res = useCompareTemplates({ q, a: [from - span, from], b: [from, to] }, true);
  const items = useMemo(() => {
    const all = (res.data?.items ?? []).filter((i) => i.change !== "steady");
    return (filter === "all" ? all : all.filter((i) => i.change === filter)).sort((a, b) => Math.abs(b.rateB - b.rateA) - Math.abs(a.rateB - a.rateA));
  }, [res.data, filter]);
  const counts = useMemo(() => {
    const c: Record<string, number> = {};
    for (const i of res.data?.items ?? []) c[i.change] = (c[i.change] ?? 0) + 1;
    return c;
  }, [res.data]);
  const maxDelta = Math.max(1, ...items.map((i) => Math.abs(i.rateB - i.rateA)));
  return (
    <Panel>
      <PanelHeader
        title="What changed"
        description={`This ${formatDuration(span)} versus the ${formatDuration(span)} before it · rates are lines per minute`}
        actions={
          <Segmented<ChangeFilter>
            label="Change"
            value={filter}
            onChange={setFilter}
            options={(["all", "appeared", "grew", "shrank", "disappeared"] as const).map((v) => ({
              value: v,
              label: (
                <>
                  <span className="capitalize">{v}</span>
                  {v !== "all" && <span className="tabular text-fg-subtle">{counts[v] ?? 0}</span>}
                </>
              ),
            }))}
          />
        }
      />
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-2xs uppercase tracking-wider text-fg-subtle">
              <th className="w-24 px-4 py-2 font-medium">Change</th>
              <th className="px-2 py-2 font-medium">Pattern</th>
              <th className="hidden w-36 px-2 py-2 text-right font-medium md:table-cell">Before → after</th>
              <th className="w-36 px-4 py-2 font-medium">
                <span className="flex justify-between">
                  <ArrowDownRight className="size-3.5" />Δ<ArrowUpRight className="size-3.5" />
                </span>
              </th>
            </tr>
          </thead>
          <tbody>
            {res.isLoading &&
              Array.from({ length: 8 }, (_, i) => (
                <tr key={i}>
                  <td colSpan={4} className="px-4 py-2">
                    <Skeleton className="h-5 w-full" />
                  </td>
                </tr>
              ))}
            {!res.isLoading && items.length === 0 && (
              <tr>
                <td colSpan={4} className="px-4 py-12 text-center text-sm text-fg-subtle">
                  Nothing changed meaningfully between the two periods.
                </td>
              </tr>
            )}
            {items.slice(0, 200).map((i: CompareItem) => (
              <tr key={i.id} onClick={() => onSelect(i.id)} className="cursor-default border-t border-border hover:bg-surface-2">
                <td className="px-4 py-1.5">
                  <span className={cn("inline-flex h-5 items-center rounded-full px-2 text-[11px] font-medium capitalize", CHANGE_STYLE[i.change])}>{i.change}</span>
                </td>
                <td className="max-w-0 px-2 py-1.5">
                  <div className="flex items-center gap-2 text-2xs">
                    <LevelBadge level={i.level} />
                    <ContainerTag name={i.container} />
                  </div>
                  <TemplateText text={i.text} clamp className="mt-0.5 block" />
                </td>
                <td className="hidden px-2 py-1.5 text-right tabular text-xs md:table-cell">
                  <span className="text-fg-subtle">{formatRate(i.rateA)}</span> → <span className="font-medium">{formatRate(i.rateB)}</span>
                </td>
                <td className="px-4 py-1.5">
                  <DivergingBar value={i.rateB - i.rateA} max={maxDelta} width={128} ariaLabel={`Changed by ${formatRate(i.rateB - i.rateA)} lines per minute`} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Panel>
  );
}
