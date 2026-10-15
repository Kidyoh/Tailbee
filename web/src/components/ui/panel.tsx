import type { HTMLAttributes, ReactNode } from "react";
import { cn } from "@/lib/utils";

export function Panel({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return <section className={cn("surface flex min-w-0 flex-col", className)} {...props} />;
}

export function PanelHeader({ title, description, actions, className }: { title: ReactNode; description?: ReactNode; actions?: ReactNode; className?: string }) {
  return (
    <header className={cn("flex min-h-11 items-center gap-3 border-b border-border px-4 py-2", className)}>
      <div className="min-w-0 flex-1">
        <h2 className="truncate text-sm font-medium text-fg">{title}</h2>
        {description && <p className="truncate text-xs text-fg-subtle">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 items-center gap-1">{actions}</div>}
    </header>
  );
}
