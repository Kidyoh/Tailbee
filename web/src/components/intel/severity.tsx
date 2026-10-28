import { SEVERITY_SOFT, SEVERITY_VAR } from "@/lib/intel";
import { cn } from "@/lib/utils";

export function SeverityBadge({ severity, className }: { severity: string; className?: string }) {
  return (
    <span className={cn("inline-flex h-5 items-center gap-1 rounded-full px-2 text-[11px] font-medium capitalize", SEVERITY_SOFT[severity] ?? "bg-surface-3 text-fg-muted", className)}>
      <span className="size-1.5 rounded-full" style={{ background: SEVERITY_VAR[severity] ?? "var(--fg-subtle)" }} />
      {severity}
    </span>
  );
}

export function StatusPill({ status, ongoing }: { status: string; ongoing?: boolean }) {
  if (ongoing && status === "open") {
    return (
      <span className="inline-flex h-5 items-center gap-1.5 rounded-full bg-error-soft px-2 text-[11px] font-medium text-error">
        <span className="size-1.5 animate-pulse-dot rounded-full bg-error text-error" />
        Ongoing
      </span>
    );
  }
  const s: Record<string, string> = {
    open: "bg-warn-soft text-warn",
    resolved: "bg-success-soft text-success",
    expected: "bg-surface-3 text-fg-muted",
  };
  return <span className={cn("inline-flex h-5 items-center rounded-full px-2 text-[11px] font-medium capitalize", s[status] ?? "bg-surface-3 text-fg-muted")}>{status}</span>;
}
