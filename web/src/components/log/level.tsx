import { cn } from "@/lib/utils";

const STYLES: Record<string, string> = {
  fatal: "bg-error text-white dark:text-[oklch(0.16_0.02_25)]",
  error: "bg-error-soft text-error",
  warn: "bg-warn-soft text-warn",
  info: "bg-info-soft text-info",
  debug: "bg-debug-soft text-debug",
  trace: "bg-debug-soft text-debug",
  unknown: "text-fg-subtle",
};

const SHORT: Record<string, string> = {
  fatal: "FTL",
  error: "ERR",
  warn: "WRN",
  info: "INF",
  debug: "DBG",
  trace: "TRC",
  unknown: "···",
};

/** Semantic level → CSS variable, for dots and chart series. */
export const LEVEL_VAR: Record<string, string> = {
  fatal: "var(--error)",
  error: "var(--error)",
  warn: "var(--warn)",
  info: "var(--info)",
  debug: "var(--debug)",
  trace: "var(--debug)",
  unknown: "var(--border-strong)",
};

export function LevelBadge({ level, className }: { level: string; className?: string }) {
  return (
    <span
      title={level}
      className={cn(
        "inline-flex h-4 w-8 shrink-0 items-center justify-center rounded-sm font-mono text-[10px] font-semibold leading-none tracking-wide",
        STYLES[level] ?? STYLES.unknown,
        className,
      )}
    >
      {SHORT[level] ?? level.slice(0, 3).toUpperCase()}
    </span>
  );
}
