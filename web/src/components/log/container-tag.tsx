import { containerColor } from "@/lib/colors";
import { cn } from "@/lib/utils";

/** Container name with its stable identity color. */
export function ContainerTag({ name, className, dotOnly }: { name: string; className?: string; dotOnly?: boolean }) {
  const color = containerColor(name);
  return (
    <span className={cn("inline-flex min-w-0 items-center gap-1.5", className)} title={name}>
      <span aria-hidden className="size-2 shrink-0 rounded-[3px]" style={{ background: color }} />
      {!dotOnly && (
        <span className="truncate font-medium" style={{ color }}>
          {name}
        </span>
      )}
    </span>
  );
}
