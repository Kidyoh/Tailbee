import { useNavigate } from "@tanstack/react-router";
import { ArrowDown, ArrowUp, Cpu, MemoryStick } from "lucide-react";
import { useMemo, useState } from "react";
import { Sparkline } from "@/components/charts/sparkline";
import { ContainerTag } from "@/components/log/container-tag";
import { Panel, PanelHeader } from "@/components/ui/panel";
import { Segmented } from "@/components/ui/segmented";
import { formatBytes } from "@/lib/format";
import { useUI } from "@/lib/ui-store";
import { useUsage, type ContainerUsage, type HostUsage } from "@/lib/usage";

type Sort = "cpu" | "mem";

const pct = (v: number) => `${v < 10 ? v.toFixed(1) : Math.round(v)}%`;
const perSec = (b: number) => (b < 1 ? "0 B/s" : `${formatBytes(Math.round(b))}/s`);

/** Colour by how close a value is to its ceiling. */
function tone(ratio: number) {
  return ratio >= 0.9 ? "var(--error)" : ratio >= 0.75 ? "var(--warn)" : "var(--accent)";
}

function Meter({ ratio, label }: { ratio: number; label: string }) {
  const r = Math.max(0, Math.min(1, ratio));
  return (
    <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-surface-3" role="meter" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(r * 100)}>
      <div className="h-full rounded-full transition-[width] duration-500 ease-(--ease-soft)" style={{ width: `${r * 100}%`, background: tone(r) }} />
    </div>
  );
}

function HostCard({ h }: { h: HostUsage }) {
  const cpuCap = h.cpus * 100;
  return (
    <div className="flex min-w-56 flex-1 flex-col gap-2 rounded-lg border border-border px-3 py-2.5">
      <div className="flex items-baseline justify-between gap-2">
        <span className="truncate text-sm font-medium">{h.name}</span>
        <span className="text-2xs text-fg-subtle">
          {h.containers?.length ?? 0} container{h.containers?.length === 1 ? "" : "s"}
        </span>
      </div>
      <div className="flex items-center gap-2 text-xs">
        <Cpu className="size-3.5 shrink-0 text-fg-subtle" aria-hidden />
        <Meter ratio={cpuCap ? h.cpu / cpuCap : 0} label={`${h.name} CPU`} />
        <span className="w-28 shrink-0 text-right tabular text-fg-muted">
          {cpuCap ? `${pct((h.cpu / cpuCap) * 100)} of ${h.cpus} CPU${h.cpus === 1 ? "" : "s"}` : pct(h.cpu)}
        </span>
      </div>
      <div className="flex items-center gap-2 text-xs">
        <MemoryStick className="size-3.5 shrink-0 text-fg-subtle" aria-hidden />
        <Meter ratio={h.mem ? h.memUsed / h.mem : 0} label={`${h.name} memory`} />
        <span className="w-28 shrink-0 text-right tabular text-fg-muted">
          {formatBytes(h.memUsed)}
          {h.mem ? ` of ${formatBytes(h.mem)}` : ""}
        </span>
      </div>
    </div>
  );
}

function Row({ c, host, showHost }: { c: ContainerUsage & { host: string }; host: string; showHost: boolean }) {
  const navigate = useNavigate();
  const xs = useMemo(() => (c.cpuHistory ?? []).map((_, i) => i), [c.cpuHistory]);
  const memRatio = c.memLimit ? c.mem / c.memLimit : 0;
  const open = () => void navigate({ to: "/logs", search: { c: c.name } });
  return (
    <tr tabIndex={0} onClick={open} onKeyDown={(e) => e.key === "Enter" && open()} className="cursor-default border-t border-border hover:bg-surface-2 focus-visible:bg-surface-2 focus-visible:outline-none">
      <td className="px-4 py-2">
        <ContainerTag name={c.name} />
        {showHost && <div className="mt-0.5 text-2xs text-fg-subtle">{host}</div>}
      </td>
      <td className="px-2 py-2">
        <div className="flex items-center gap-2">
          <Sparkline xs={xs} ys={c.cpuHistory ?? []} kind="line" height={22} className="hidden w-24 sm:block" ariaLabel={`${c.name} CPU, last 5 minutes`} live />
          <span className="w-12 text-right tabular text-xs">{pct(c.cpu)}</span>
        </div>
      </td>
      <td className="px-2 py-2">
        <div className="flex items-center gap-2">
          <Sparkline xs={xs} ys={c.memHistory ?? []} kind="line" height={22} color={tone(memRatio)} className="hidden w-24 sm:block" ariaLabel={`${c.name} memory, last 5 minutes`} live />
          <span className="w-28 text-right tabular text-xs" title={c.memLimit ? `${Math.round(memRatio * 100)}% of its limit` : undefined}>
            {formatBytes(c.mem)}
            {c.memLimit ? <span className="text-fg-subtle"> / {formatBytes(c.memLimit)}</span> : null}
          </span>
        </div>
      </td>
      <td className="hidden whitespace-nowrap px-2 py-2 text-right tabular text-xs text-fg-muted md:table-cell">
        <ArrowDown className="inline size-3 text-fg-subtle" aria-label="in" /> {perSec(c.netRxRate)} <ArrowUp className="ml-1 inline size-3 text-fg-subtle" aria-label="out" /> {perSec(c.netTxRate)}
      </td>
      <td className="hidden whitespace-nowrap px-4 py-2 text-right tabular text-xs text-fg-muted lg:table-cell">
        {perSec(c.blkReadRate)} · {perSec(c.blkWriteRate)}
      </td>
    </tr>
  );
}

/** Live CPU and memory per host and container, like docker stats across the fleet. */
export function ResourcesPanel({ className }: { className?: string }) {
  const usage = useUsage();
  const hostFilter = useUI((s) => s.host);
  const [sort, setSort] = useState<Sort>("cpu");
  const hosts = useMemo(() => (usage.data?.hosts ?? []).filter((h) => !hostFilter || h.name === hostFilter), [usage.data, hostFilter]);
  const rows = useMemo(
    () =>
      hosts
        .flatMap((h) => (h.containers ?? []).map((c) => ({ ...c, host: h.name })))
        .sort((a, b) => (sort === "cpu" ? b.cpu - a.cpu : b.mem - a.mem) || a.name.localeCompare(b.name))
        .slice(0, 10),
    [hosts, sort],
  );
  if (!usage.data?.enabled || hosts.length === 0) return null;
  const showHost = hosts.length > 1;

  return (
    <Panel className={className}>
      <PanelHeader
        title="Resources"
        description="Live CPU and memory · sampled every 5 s · last 5 minutes"
        actions={
          <Segmented
            label="Sort containers by"
            value={sort}
            onChange={(v) => setSort(v as Sort)}
            options={[
              { value: "cpu", label: "CPU" },
              { value: "mem", label: "Memory" },
            ]}
          />
        }
      />
      <div className="flex flex-wrap gap-3 px-4 pb-3">
        {hosts.map((h) => (
          <HostCard key={h.name} h={h} />
        ))}
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-2xs uppercase tracking-wider text-fg-subtle">
              <th className="px-4 py-2 font-medium">Container</th>
              <th className="px-2 py-2 font-medium">CPU</th>
              <th className="px-2 py-2 font-medium">Memory</th>
              <th className="hidden px-2 py-2 text-right font-medium md:table-cell">Network</th>
              <th className="hidden px-4 py-2 text-right font-medium lg:table-cell">Disk read · write</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((c) => (
              <Row key={c.sourceId} c={c} host={c.host} showHost={showHost} />
            ))}
          </tbody>
        </table>
      </div>
    </Panel>
  );
}
