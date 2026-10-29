import { Sparkles } from "lucide-react";
import { useAuthStatus } from "@/lib/auth";

/** A slim notice on the public demo: what is real and what is not. */
export function DemoBanner() {
  const sandbox = useAuthStatus().data?.sandbox;
  if (!sandbox) return null;
  return (
    <div role="note" className="flex items-center justify-center gap-2 border-b border-accent/20 bg-accent-soft px-4 py-1.5 text-center text-xs text-fg-muted">
      <Sparkles className="size-3.5 shrink-0 text-accent" />
      <span>
        <span className="font-medium text-fg">Public demo</span> with simulated services. Explore freely: alerts are recorded but never sent, and
        everything you change resets daily.
      </span>
    </div>
  );
}
