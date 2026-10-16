import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export interface TooltipRow {
  label: ReactNode;
  value: ReactNode;
  color?: string;
  muted?: boolean;
}

/** Positioned tooltip inside a chart container; flips to stay within bounds. */
export function ChartTooltip({
  x,
  y,
  width,
  title,
  rows,
  footer,
  className,
}: {
  x: number;
  y: number;
  width: number;
  title?: ReactNode;
  rows?: TooltipRow[];
  footer?: ReactNode;
  className?: string;
}) {
  const flip = x > width - 220;
  return (
    <div
      role="tooltip"
      className={cn(
        "pointer-events-none absolute z-20 min-w-40 max-w-80 rounded-lg border border-border bg-surface-3/95 px-2.5 py-2 text-xs shadow-pop backdrop-blur-sm",
        className,
      )}
      style={{ left: flip ? undefined : x + 14, right: flip ? width - x + 14 : undefined, top: Math.max(4, y - 12) }}
    >
      {title && <div className="mb-1 text-fg-muted">{title}</div>}
      {rows?.map((r, i) => (
        <div key={i} className={cn("flex items-center justify-between gap-4 py-px", r.muted && "text-fg-subtle")}>
          <span className="flex min-w-0 items-center gap-1.5">
            {r.color && <span className="size-2 shrink-0 rounded-[2px]" style={{ background: r.color }} />}
            <span className="truncate">{r.label}</span>
          </span>
          <span className="tabular font-medium">{r.value}</span>
        </div>
      ))}
      {footer && <div className="mt-1 border-t border-border pt-1">{footer}</div>}
    </div>
  );
}
