import { cn } from "@/lib/utils";

export type DotStatus = "running" | "unhealthy" | "restarting" | "stopped" | "removed";

export function containerStatus(c: { state: string; health?: string }): DotStatus {
  if (c.state === "removed") return "removed";
  if (c.state === "restarting") return "restarting";
  if (c.state !== "running" && c.state !== "paused") return "stopped";
  if (c.health === "unhealthy") return "unhealthy";
  return "running";
}

const COLOR: Record<DotStatus, string> = {
  running: "text-success bg-success",
  unhealthy: "text-error bg-error",
  restarting: "text-warn bg-warn",
  stopped: "text-fg-subtle bg-fg-subtle/60",
  removed: "text-fg-subtle bg-transparent border border-fg-subtle/60",
};

const LABEL: Record<DotStatus, string> = {
  running: "Running",
  unhealthy: "Unhealthy",
  restarting: "Restarting",
  stopped: "Stopped",
  removed: "Removed",
};

export function StatusDot({ status, pulse, className }: { status: DotStatus; pulse?: boolean; className?: string }) {
  return (
    <span
      role="img"
      aria-label={LABEL[status]}
      title={LABEL[status]}
      className={cn("inline-block size-2 shrink-0 rounded-full", COLOR[status], pulse && status !== "stopped" && status !== "removed" && "animate-pulse-dot", className)}
    />
  );
}
