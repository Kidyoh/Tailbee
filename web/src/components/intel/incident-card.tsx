import { Link } from "@tanstack/react-router";
import { Layers } from "lucide-react";
import { ContainerTag } from "@/components/log/container-tag";
import { RelativeTime } from "@/components/log/relative-time";
import type { Incident } from "@/lib/api/client";
import { formatDuration } from "@/lib/format";
import { SEVERITY_VAR } from "@/lib/intel";
import { cn } from "@/lib/utils";
import { SeverityBadge, StatusPill } from "./severity";

export function incidentDuration(i: Incident, now = Date.now()): number {
  const end = i.ongoing ? now : new Date(i.end).getTime() || new Date(i.lastSeen).getTime();
  return Math.max(0, end - new Date(i.start).getTime());
}

/** Compact incident summary linking to its detail page. */
export function IncidentCard({ incident: i, className }: { incident: Incident; className?: string }) {
  return (
    <Link
      to="/incidents/$id"
      params={{ id: String(i.id) }}
      className={cn("group relative flex gap-3 overflow-hidden rounded-lg border border-border bg-surface-1 p-3 pl-4 transition-colors hover:border-border-strong hover:bg-surface-2", className)}
    >
      <span className="absolute inset-y-0 left-0 w-1" style={{ background: SEVERITY_VAR[i.severity] }} />
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <div className="flex items-center gap-2">
          <SeverityBadge severity={i.severity} />
          <StatusPill status={i.status} ongoing={i.ongoing} />
          <RelativeTime date={i.start} className="ml-auto shrink-0 text-xs text-fg-subtle" />
        </div>
        <div className="line-clamp-2 text-sm font-medium text-fg group-hover:text-fg">{i.title || `Incident #${i.id}`}</div>
        {i.summary && <p className="line-clamp-2 whitespace-pre-line text-xs text-fg-muted">{i.summary}</p>}
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-fg-subtle">
          {(i.containers ?? []).slice(0, 3).map((c) => (
            <ContainerTag key={c} name={c} />
          ))}
          {(i.containers?.length ?? 0) > 3 && <span>+{(i.containers?.length ?? 0) - 3}</span>}
          <span className="ml-auto flex items-center gap-1 tabular">
            <Layers className="size-3" />
            {i.anomalies} · {formatDuration(incidentDuration(i))}
          </span>
        </div>
      </div>
    </Link>
  );
}
