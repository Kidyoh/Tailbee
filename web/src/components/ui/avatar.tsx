import { cn } from "@/lib/utils";

/** Initials in a tinted circle. */
export function Avatar({ name, className }: { name: string; className?: string }) {
  return (
    <span aria-hidden className={cn("flex size-8 shrink-0 items-center justify-center rounded-full bg-accent text-xs font-semibold text-accent-fg", className)}>
      {name.slice(0, 2).toUpperCase()}
    </span>
  );
}
