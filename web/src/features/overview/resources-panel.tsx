import { useNavigate } from "@tanstack/react-router";
import { ArrowDown, ArrowUp, ChevronDown, Cpu, HardDrive, MemoryStick } from "lucide-react";
import { useMemo, useState } from "react";
import { Sparkline } from "@/components/charts/sparkline";
import { ContainerTag } from "@/components/log/container-tag";
import { Segmented } from "@/components/ui/segmented";
import { formatBytes } from "@/lib/format";
import { useUI } from "@/lib/ui-store";
import { cn } from "@/lib/utils";
import { useUsage, type ContainerUsage, type HostUsage } from "@/lib/usage";

type Sort = "cpu" | "mem";
type Row = ContainerUsage & { host: string };

const STEP_S = 5; // seconds between samples
const CPU_COLOR = "var(--accent)";
const MEM_COLOR = "var(--info)";

const pct = (v: number) => `${v < 10 ? v.toFixed(1) : Math.round(v)}%`;
const perSec = (b: number) => (b < 1 ? "0 B/s" : `${formatBytes(Math.round(b))}/s`);
const ago = (i: number, n: number) => {
  const s = (n - 1 - i) * STEP_S;
  return s === 0 ? "now" : s < 60 ? `${s}s ago` : `${Math.floor(s / 60)}m ${s % 60 ? `${s % 60}s ` : ""}ago`;
};

/** Warn and error colours as a value nears its ceiling. */
export function tone(ratio: number, base: string) {
  return ratio >= 0.9 ? "var(--error)" : ratio >= 0.75 ? "var(--warn)" : base;
}

/** Sums series of different lengths, aligned on their latest sample. */
export function sumSeries(series: number[][]): number[] {
  const len = Math.max(0, ...series.map((s) => s.length));
  const out = new Array<number>(len).fill(0);
  for (const s of series) for (let i = 0; i < s.length; i++) out[len - s.length + i]! += s[i]!;
  return out;
}

/** A ring that fills to ratio, with the value in the middle. */
export function Ring({ ratio, color, label, value, sub }: { ratio: number; color: string; label: string; value: string; sub: string }) {
  const r = 38;
  const c = 2 * Math.PI * r;
  const f = Math.max(0, Math.min(1, ratio));
  return (
    <div className="relative size-28 shrink-0" role="meter" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(f * 100)}>
      <svg viewBox="0 0 96 96" className="size-full -rotate-90">
        <circle cx="48" cy="48" r={r} fill="none" stroke="var(--surface-3)" strokeWidth="9" />
        <circle
          cx="48"
          cy="48"
          r={r}
          fill="none"
          stroke={color}
          strokeWidth="9"
          strokeLinecap="round"
          strokeDasharray={c}
          strokeDashoffset={c * (1 - f)}
          className="transition-[stroke-dashoffset,stroke] duration-700 ease-(--ease-soft)"
        />
      </svg>
      <div className="absolute inset-0 flex flex-col items-center justify-center">
        <span className="text-2xl font-semibold tabular tracking-tight">{value}</span>
        <span className="text-2xs text-fg-subtle">{sub}</span>
      </div>
    </div>
  );
}

function HostBars({ hosts, value, cap, fmt, color }: { hosts: HostUsage[]; value: (h: HostUsage) => number; cap: (h: HostUsage) => number; fmt: (h: HostUsage) => string; color: string }) {
  if (hosts.length < 2) return null;
  return (
    <ul className="mt-4 flex flex-col gap-1.5 border-t border-border pt-3">
      {hosts.map((h) => {
        const c = cap(h);
        const ratio = c ? value(h) / c : 0;
        return (
          <li key={h.name} className="grid grid-cols-[minmax(0,6rem)_1fr_8.5rem] items-center gap-2 text-xs">
            <span className="truncate text-fg-muted">{h.name}</span>
            <div className="h-1.5 overflow-hidden rounded-full bg-surface-3">
              <div className="h-full rounded-full transition-[width] duration-500 ease-(--ease-soft)" style={{ width: `${Math.min(1, ratio) * 100}%`, background: tone(ratio, color) }} />
            </div>
            <span className="truncate text-right tabular text-fg-subtle">{fmt(h)}</span>
          </li>
        );
      })}
    </ul>
  );
}

/** A big card: ring with the current share, area chart of the last 5 minutes, and the top consumer. */
function UsageCard({
  icon,
  title,
  color,
  ratio,
  ringValue,
  ringSub,
  headline,
  detail,
  history,
  fmtPoint,
  top,
  footer,
}: {
  icon: React.ReactNode;
  title: string;
  color: string;
  ratio: number;
  ringValue: string;
  ringSub: string;
  headline: string;
  detail: string;
  history: number[];
  fmtPoint: (v: number) => string;
  top?: { name: string; value: string };
  footer?: React.ReactNode;
}) {
  const [hover, setHover] = useState<{ x: number; y: number } | null>(null);
  const xs = useMemo(() => history.map((_, i) => i), [history]);
  const shade = tone(ratio, color);
  return (
    <section className="relative overflow-hidden rounded-xl border border-border bg-surface-1 p-4 md:p-5">
      <div aria-hidden className="pointer-events-none absolute -right-16 -top-20 size-56 rounded-full opacity-[0.07] blur-2xl" style={{ background: shade }} />
      <header className="flex items-center gap-2.5">
        <span className="flex size-8 items-center justify-center rounded-lg [&_svg]:size-4" style={{ background: `color-mix(in oklch, ${shade} 14%, transparent)`, color: shade }}>
          {icon}
        </span>
        <div className="min-w-0">
          <h3 className="text-sm font-semibold">{title}</h3>
          <p className="truncate text-xs text-fg-subtle">{detail}</p>
        </div>
        <div className="ml-auto text-right text-xs tabular" aria-live="polite">
          {hover ? (
            <>
              <div className="font-medium">{fmtPoint(hover.y)}</div>
              <div className="text-fg-subtle">{ago(hover.x, history.length)}</div>
            </>
          ) : top ? (
            <>
              <div className="text-fg-subtle">busiest</div>
              <div className="font-medium">
                {top.name} · {top.value}
              </div>
            </>
          ) : null}
        </div>
      </header>
      <div className="mt-4 flex items-center gap-4 md:gap-6">
        <Ring ratio={ratio} color={shade} label={`${title} in use`} value={ringValue} sub={ringSub} />
        <div className="min-w-0 flex-1">
          <div className="mb-1 flex items-baseline justify-between gap-2">
            <span className="text-lg font-semibold tabular tracking-tight">{headline}</span>
            <span className="text-2xs uppercase tracking-wider text-fg-subtle">last 5 min</span>
          </div>
          <Sparkline xs={xs} ys={history} color={shade} height={96} kind="area" live onHover={setHover} ariaLabel={`${title}, last 5 minutes`} />
        </div>
      </div>
      {footer}
    </section>
  );
}

/** One container: CPU and memory side by side, each with its own little area chart. */
function ContainerCard({ c, showHost }: { c: Row; showHost: boolean }) {
  const navigate = useNavigate();
  const xs = useMemo(() => (c.cpuHistory ?? []).map((_, i) => i), [c.cpuHistory]);
  const memRatio = c.memLimit ? c.mem / c.memLimit : 0;
  const memColor = tone(memRatio, MEM_COLOR);
  const open = () => void navigate({ to: "/logs", search: { c: c.name } });
  return (
    <article
      tabIndex={0}
      onClick={open}
      onKeyDown={(e) => e.key === "Enter" && open()}
      className="group flex cursor-pointer flex-col gap-3 rounded-xl border border-border bg-surface-1 p-3.5 transition-[border-color,box-shadow,translate] duration-200 hover:-translate-y-px hover:border-border-strong hover:shadow-sm focus-visible:border-accent focus-visible:outline-none"
    >
      <header className="flex min-w-0 items-center gap-2">
        <ContainerTag name={c.name} />
        {showHost && <span className="truncate text-2xs text-fg-subtle">on {c.host}</span>}
        {c.pids ? <span className="ml-auto shrink-0 text-2xs tabular text-fg-subtle">{c.pids} procs</span> : null}
      </header>
      <div className="grid grid-cols-2 gap-3">
        <div className="min-w-0">
          <div className="flex items-baseline justify-between gap-1 text-xs">
            <span className="text-fg-subtle">CPU</span>
            <span className="font-semibold tabular">{pct(c.cpu)}</span>
          </div>
          <Sparkline xs={xs} ys={c.cpuHistory ?? []} color={CPU_COLOR} height={40} live ariaLabel={`${c.name} CPU, last 5 minutes`} />
        </div>
        <div className="min-w-0">
          <div className="flex items-baseline justify-between gap-1 text-xs">
            <span className="text-fg-subtle">Memory</span>
            <span className="font-semibold tabular">{formatBytes(c.mem)}</span>
          </div>
          <Sparkline xs={xs} ys={c.memHistory ?? []} color={memColor} height={40} live ariaLabel={`${c.name} memory, last 5 minutes`} />
        </div>
      </div>
      {c.memLimit ? (
        <div className="flex items-center gap-2 text-2xs text-fg-subtle">
          <div className="h-1 flex-1 overflow-hidden rounded-full bg-surface-3">
            <div className="h-full rounded-full transition-[width] duration-500" style={{ width: `${Math.min(1, memRatio) * 100}%`, background: memColor }} />
          </div>
          <span className="tabular">
            {Math.round(memRatio * 100)}% of {formatBytes(c.memLimit)}
          </span>
        </div>
      ) : null}
      <footer className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-border pt-2.5 text-2xs tabular text-fg-subtle">
        <span className="inline-flex items-center gap-1 whitespace-nowrap" title="Network in / out">
          <ArrowDown className="size-3" aria-label="in" />
          {perSec(c.netRxRate)}
          <ArrowUp className="ml-1 size-3" aria-label="out" />
          {perSec(c.netTxRate)}
        </span>
        <span className="ml-auto inline-flex items-center gap-1 whitespace-nowrap" title="Disk read · write">
          <HardDrive className="size-3" aria-hidden />
          {perSec(c.blkReadRate)} · {perSec(c.blkWriteRate)}
        </span>
      </footer>
    </article>
  );
}

const SHOWN = 8;

/** Live CPU and memory across hosts and containers, like docker stats with history. */
export function ResourcesPanel({ className }: { className?: string }) {
  const usage = useUsage();
  const hostFilter = useUI((s) => s.host);
  const [sort, setSort] = useState<Sort>("cpu");
  const [all, setAll] = useState(false);
  const hosts = useMemo(() => (usage.data?.hosts ?? []).filter((h) => !hostFilter || h.name === hostFilter), [usage.data, hostFilter]);
  const rows: Row[] = useMemo(
    () =>
      hosts
        .flatMap((h) => (h.containers ?? []).map((c) => ({ ...c, host: h.name })))
        .sort((a, b) => (sort === "cpu" ? b.cpu - a.cpu : b.mem - a.mem) || a.name.localeCompare(b.name)),
    [hosts, sort],
  );
  const totals = useMemo(() => {
    const cpus = hosts.reduce((n, h) => n + h.cpus, 0);
    const mem = hosts.reduce((n, h) => n + h.mem, 0);
    const cpu = hosts.reduce((n, h) => n + h.cpu, 0);
    const memUsed = hosts.reduce((n, h) => n + h.memUsed, 0);
    const cpuHist = sumSeries(rows.map((r) => r.cpuHistory ?? []));
    const memHist = sumSeries(rows.map((r) => r.memHistory ?? []));
    // CPU as a share of every core on these hosts, when known.
    const cpuShare = cpus ? cpuHist.map((v) => v / cpus) : cpuHist;
    const topCpu = rows.reduce<Row | null>((t, r) => (!t || r.cpu > t.cpu ? r : t), null);
    const topMem = rows.reduce<Row | null>((t, r) => (!t || r.mem > t.mem ? r : t), null);
    return { cpus, mem, cpu, memUsed, cpuShare, memHist, topCpu, topMem };
  }, [hosts, rows]);

  if (!usage.data?.enabled || hosts.length === 0) return null;
  const showHost = hosts.length > 1;
  const cpuRatio = totals.cpus ? totals.cpu / (totals.cpus * 100) : 0;
  const memRatio = totals.mem ? totals.memUsed / totals.mem : 0;
  const scope = hosts.length > 1 ? `${hosts.length} hosts` : hosts[0]!.name;
  const shown = all ? rows : rows.slice(0, SHOWN);

  return (
    <div className={cn("flex flex-col gap-4", className)}>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">Resources</h2>
          <p className="text-xs text-fg-subtle">Live CPU and memory · every 5 s · {scope}</p>
        </div>
        <Segmented
          label="Sort containers by"
          value={sort}
          onChange={(v) => setSort(v as Sort)}
          options={[
            { value: "cpu", label: "CPU" },
            { value: "mem", label: "Memory" },
          ]}
        />
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <UsageCard
          icon={<Cpu />}
          title="CPU"
          color={CPU_COLOR}
          ratio={cpuRatio}
          ringValue={totals.cpus ? pct(cpuRatio * 100) : pct(totals.cpu)}
          ringSub={totals.cpus ? `of ${totals.cpus} cores` : "of one core"}
          headline={`${(totals.cpu / 100).toFixed(totals.cpu < 1000 ? 2 : 1)} cores busy`}
          detail={`${rows.length} containers · ${scope}`}
          history={totals.cpuShare}
          fmtPoint={(v) => pct(v)}
          top={totals.topCpu ? { name: totals.topCpu.name, value: pct(totals.topCpu.cpu) } : undefined}
          footer={<HostBars hosts={hosts} value={(h) => h.cpu} cap={(h) => h.cpus * 100} fmt={(h) => (h.cpus ? `${pct(h.cpu / h.cpus)} of ${h.cpus}` : pct(h.cpu))} color={CPU_COLOR} />}
        />
        <UsageCard
          icon={<MemoryStick />}
          title="Memory"
          color={MEM_COLOR}
          ratio={memRatio}
          ringValue={totals.mem ? pct(memRatio * 100) : formatBytes(totals.memUsed)}
          ringSub={totals.mem ? `of ${formatBytes(totals.mem)}` : "in use"}
          headline={`${formatBytes(totals.memUsed)} in use`}
          detail={totals.mem ? `${formatBytes(Math.max(0, totals.mem - totals.memUsed))} free · ${scope}` : scope}
          history={totals.memHist}
          fmtPoint={(v) => formatBytes(Math.round(v))}
          top={totals.topMem ? { name: totals.topMem.name, value: formatBytes(totals.topMem.mem) } : undefined}
          footer={<HostBars hosts={hosts} value={(h) => h.memUsed} cap={(h) => h.mem} fmt={(h) => `${formatBytes(h.memUsed)}${h.mem ? ` of ${formatBytes(h.mem)}` : ""}`} color={MEM_COLOR} />}
        />
      </div>

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {shown.map((c) => (
          <ContainerCard key={c.sourceId} c={c} showHost={showHost} />
        ))}
      </div>
      {rows.length > SHOWN && (
        <button
          type="button"
          onClick={() => setAll((v) => !v)}
          className="mx-auto inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs text-fg-muted hover:bg-surface-2 hover:text-fg"
        >
          {all ? "Show fewer" : `Show all ${rows.length} containers`}
          <ChevronDown className={cn("size-3.5 transition-transform", all && "rotate-180")} />
        </button>
      )}
    </div>
  );
}
