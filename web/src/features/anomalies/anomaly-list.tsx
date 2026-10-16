import { useNavigate } from "@tanstack/react-router";
import { BellPlus, Check, EyeOff, MoreHorizontal, Search } from "lucide-react";
import { Sparkline } from "@/components/charts/sparkline";
import { SeverityBadge, StatusPill } from "@/components/intel/severity";
import { TemplateText } from "@/components/intel/template-text";
import { ContainerTag } from "@/components/log/container-tag";
import { RelativeTime } from "@/components/log/relative-time";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import type { Anomaly } from "@/lib/api/client";
import { useMarkExpected, useResolveAnomaly } from "@/lib/api/queries";
import { formatDuration } from "@/lib/format";
import { KIND_LABEL, SEVERITY_VAR } from "@/lib/intel";
import { useCanEdit } from "@/lib/auth";
import { toast } from "@/lib/toast";
import { useTimeRange } from "@/lib/time-range";
import { cn } from "@/lib/utils";

function anomalyEnd(a: Anomaly): number {
  return a.ongoing ? Date.now() : new Date(a.end).getTime() || new Date(a.lastSeen).getTime();
}

/** Query that opens the log lines behind an anomaly. */
export function anomalyQuery(a: Anomaly): string {
  const cs = a.containers?.length ? `container:${a.containers.join(",")}` : "";
  if (a.templateId) return `template:${a.templateId}`;
  if (a.kind === "error_spike") return `${cs} level:>=error`.trim();
  return cs;
}

export function AnomalyActions({ a }: { a: Anomaly }) {
  const navigate = useNavigate();
  const setAbsolute = useTimeRange((s) => s.setAbsolute);
  const expected = useMarkExpected();
  const resolve = useResolveAnomaly();
  const canEdit = useCanEdit();
  const mark = (dur: string, label: string) =>
    expected.mutate(
      { id: a.id, ...(dur ? { for: dur } : {}) },
      { onSuccess: () => toast({ title: "Marked as expected", description: `Similar ${KIND_LABEL[a.kind]?.toLowerCase() ?? a.kind} anomalies are muted ${label}.`, tone: "success" }) },
    );
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon-sm" aria-label="Anomaly actions" onClick={(e) => e.stopPropagation()}>
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" onClick={(e) => e.stopPropagation()}>
        <DropdownMenuItem
          onSelect={() => {
            const s = new Date(a.start).getTime();
            setAbsolute(s - 5 * 60_000, anomalyEnd(a) + 5 * 60_000);
            void navigate({ to: "/explore", search: { q: anomalyQuery(a) } });
          }}
        >
          <Search />
          View log lines
        </DropdownMenuItem>
        {canEdit && (
          <DropdownMenuItem onSelect={() => void navigate({ to: "/alerts", search: { tab: "rules", newAnomaly: true } })}>
            <BellPlus />
            Create alert
          </DropdownMenuItem>
        )}
        {a.status === "open" && canEdit && (
          <>
            <DropdownMenuItem onSelect={() => resolve.mutate(a.id)}>
              <Check />
              Resolve
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuLabel>Mark expected</DropdownMenuLabel>
            {[
              ["1h", "for an hour"],
              ["24h", "for a day"],
              ["7d", "for a week"],
              ["", "permanently"],
            ].map(([d, l]) => (
              <DropdownMenuItem key={d} onSelect={() => mark(d!, l!)}>
                <EyeOff />
                <span className="first-letter:uppercase">{l}</span>
              </DropdownMenuItem>
            ))}
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function AnomalyRow({ a, selected, onSelect }: { a: Anomaly; selected?: boolean; onSelect?: () => void }) {
  const samples = a.samples ?? [];
  return (
    <li
      tabIndex={0}
      onClick={onSelect}
      onKeyDown={(e) => e.key === "Enter" && onSelect?.()}
      className={cn(
        "group relative flex cursor-default gap-3 border-t border-border py-2.5 pl-5 pr-3 first:border-t-0 hover:bg-surface-2 focus-visible:bg-surface-2 focus-visible:outline-none",
        selected && "bg-accent-soft hover:bg-accent-soft",
        a.status === "expected" && "opacity-60",
      )}
    >
      <span className="absolute bottom-2 left-2 top-2 w-[3px] rounded-full" style={{ background: SEVERITY_VAR[a.severity] }} />
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <span className="font-medium text-fg">{KIND_LABEL[a.kind] ?? a.kind}</span>
          <SeverityBadge severity={a.severity} />
          <StatusPill status={a.status} ongoing={a.ongoing} />
          <span className="ml-auto flex items-center gap-2 text-fg-subtle">
            <RelativeTime date={a.start} />
            <span className="tabular">· {formatDuration(anomalyEnd(a) - new Date(a.start).getTime())}</span>
          </span>
        </div>
        <div className="text-sm text-fg-muted">{a.title}</div>
        {a.templateText && <TemplateText text={a.templateText} clamp className="text-fg-subtle" />}
        <div className="flex items-center gap-2 text-xs">
          {(a.containers ?? []).slice(0, 4).map((c) => (
            <ContainerTag key={c} name={c} />
          ))}
        </div>
      </div>
      {samples.length >= 3 && (
        <div className="hidden w-28 shrink-0 self-center sm:block">
          <Sparkline ariaLabel="Recent per-minute values" xs={samples.map((_, i) => i)} ys={samples} height={30} color={SEVERITY_VAR[a.severity]} kind="bars" />
          <div className="mt-0.5 text-right text-[10px] tabular text-fg-subtle">
            {+a.value.toFixed(1)} vs {+a.baseline.toFixed(1)} baseline
          </div>
        </div>
      )}
      <div className="shrink-0 self-start opacity-70 group-hover:opacity-100">
        <AnomalyActions a={a} />
      </div>
    </li>
  );
}
