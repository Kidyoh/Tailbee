import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function KpiCard({
  label,
  value,
  unit,
  sub,
  tone,
  chart,
  icon,
}: {
  label: string;
  value: ReactNode;
  unit?: string;
  sub?: ReactNode;
  tone?: "error" | "warn" | "success";
  chart?: ReactNode;
  icon?: ReactNode;
}) {
  return (
    <div className="surface flex min-w-0 flex-col gap-1 px-4 pb-2 pt-3">
      <div className="flex h-4 items-center gap-1.5 text-xs text-fg-muted">
        {icon && <span className="text-fg-subtle [&_svg]:size-3.5">{icon}</span>}
        {label}
      </div>
      <div className="flex h-8 items-baseline gap-1">
        <span
          className={cn(
            "tabular text-2xl font-semibold",
            tone === "error" && "text-error",
            tone === "warn" && "text-warn",
            tone === "success" && "text-success",
          )}
        >
          {value}
        </span>
        {unit && <span className="text-sm text-fg-subtle">{unit}</span>}
      </div>
      <div className="h-4 truncate text-xs text-fg-subtle">{sub}</div>
      <div className="-mx-1 mt-1 h-9">{chart}</div>
    </div>
  );
}

/** Same box model as KpiCard so nothing shifts when data arrives. */
export function KpiSkeleton() {
  return (
    <div className="surface flex min-w-0 flex-col gap-1 px-4 pb-2 pt-3" aria-hidden>
      <div className="flex h-4 items-center">
        <div className="skeleton h-3 w-20" />
      </div>
      <div className="flex h-8 items-center">
        <div className="skeleton h-6 w-24" />
      </div>
      <div className="flex h-4 items-center">
        <div className="skeleton h-3 w-28" />
      </div>
      <div className="-mx-1 mt-1 h-9">
        <div className="skeleton h-full w-full" />
      </div>
    </div>
  );
}
