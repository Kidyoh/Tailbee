import { ChevronRight, Hash, Type } from "lucide-react";
import { useState } from "react";
import { ContainerTag } from "@/components/log/container-tag";
import { LEVEL_VAR } from "@/components/log/level";
import { Skeleton } from "@/components/ui/skeleton";
import type { FieldStat, HistogramBody } from "@/lib/api/client";
import { formatCompact } from "@/lib/format";
import { cn } from "@/lib/utils";

interface Facet {
  value: string;
  count: number;
  color?: string;
  render?: React.ReactNode;
}

function FacetBars({ items, total, onPick }: { items: Facet[]; total: number; onPick: (value: string, negate: boolean) => void }) {
  const max = Math.max(1, ...items.map((i) => i.count));
  return (
    <ul className="flex flex-col gap-px">
      {items.map((it) => (
        <li key={it.value}>
          <button
            onClick={(e) => onPick(it.value, e.altKey || e.shiftKey)}
            title={`${it.value} — ${it.count} (${Math.round((it.count / Math.max(1, total)) * 100)}%). Click to filter, Alt+click to exclude.`}
            className="group relative flex h-6 w-full items-center gap-2 overflow-hidden rounded-sm px-1.5 text-left text-xs hover:bg-surface-2"
          >
            <span
              aria-hidden
              className="absolute inset-y-0.5 left-0 rounded-sm opacity-20 transition-[width] duration-300 group-hover:opacity-30"
              style={{ width: `${(it.count / max) * 100}%`, background: it.color ?? "var(--accent)" }}
            />
            <span className="relative min-w-0 flex-1 truncate font-mono">{it.render ?? it.value}</span>
            <span className="relative tabular text-2xs text-fg-subtle">{formatCompact(it.count)}</span>
          </button>
        </li>
      ))}
    </ul>
  );
}

function Section({ title, children, defaultOpen = true, icon }: { title: string; children: React.ReactNode; defaultOpen?: boolean; icon?: React.ReactNode }) {
  const [open, setOpen] = useState(defaultOpen);
  return (
    <div className="border-b border-border/70 px-2 py-1.5 last:border-0">
      <button onClick={() => setOpen(!open)} aria-expanded={open} className="flex h-7 w-full items-center gap-1.5 rounded-sm px-1 text-xs font-medium text-fg-muted hover:text-fg">
        <ChevronRight className={cn("size-3.5 transition-transform", open && "rotate-90")} />
        {icon}
        <span className="truncate">{title}</span>
      </button>
      {open && <div className="pb-1 pl-1">{children}</div>}
    </div>
  );
}

export function FieldSidebar({
  levels,
  sources,
  fields,
  sampled,
  loading,
  onPick,
}: {
  levels: HistogramBody | undefined;
  sources: HistogramBody | undefined;
  fields: FieldStat[];
  sampled: number;
  loading: boolean;
  onPick: (key: string, value: string, negate: boolean) => void;
}) {
  const levelItems: Facet[] = (levels?.series ?? []).map((s) => ({ value: s.key, count: s.total, color: LEVEL_VAR[s.key] ?? "var(--accent)" }));
  const levelTotal = levelItems.reduce((n, i) => n + i.count, 0);
  const sourceItems: Facet[] = (sources?.series ?? []).slice(0, 12).map((s) => ({
    value: s.label,
    count: s.total,
    render: <ContainerTag name={s.label} className="font-sans" />,
  }));
  const sourceTotal = sourceItems.reduce((n, i) => n + i.count, 0);

  return (
    <aside aria-label="Fields" className="flex min-h-0 flex-col overflow-y-auto">
      <Section title="Level">
        {levels ? <FacetBars items={levelItems} total={levelTotal} onPick={(v, n) => onPick("level", v, n)} /> : <Skeleton className="h-24" />}
      </Section>
      <Section title="Container">
        {sources ? <FacetBars items={sourceItems} total={sourceTotal} onPick={(v, n) => onPick("container", v, n)} /> : <Skeleton className="h-24" />}
      </Section>
      <div className="px-3 pb-1 pt-3 text-2xs font-medium uppercase tracking-wider text-fg-subtle">
        Fields {sampled > 0 && <span className="normal-case tracking-normal">· from {formatCompact(sampled)} recent lines</span>}
      </div>
      {loading && fields.length === 0 && (
        <div className="flex flex-col gap-2 px-3 py-2">
          {Array.from({ length: 6 }, (_, i) => (
            <Skeleton key={i} className="h-5" />
          ))}
        </div>
      )}
      {!loading && fields.length === 0 && <p className="px-3 py-2 text-xs text-fg-subtle">No structured fields in these lines. JSON and logfmt keys appear here automatically.</p>}
      {fields.map((f, i) => (
        <Section
          key={f.name}
          title={f.name}
          defaultOpen={i < 4}
          icon={f.numeric ? <Hash className="size-3 text-fg-subtle" /> : <Type className="size-3 text-fg-subtle" />}
        >
          <FacetBars items={(f.top ?? []).map((t) => ({ value: t.value, count: t.count }))} total={f.count} onPick={(v, n) => onPick(f.name, v, n)} />
          {f.distinct > (f.top?.length ?? 0) && <p className="px-1.5 pt-0.5 text-2xs text-fg-subtle">{f.distinct >= 500 ? "500+" : f.distinct} distinct values</p>}
        </Section>
      ))}
    </aside>
  );
}
