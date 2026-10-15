import { useSyncExternalStore } from "react";
import { formatExact, formatRelative } from "@/lib/format";

// One shared 5s ticker for every relative timestamp on screen.
let now = Date.now();
const subs = new Set<() => void>();
setInterval(() => {
  now = Date.now();
  subs.forEach((f) => f());
}, 5000);

function subscribe(f: () => void) {
  subs.add(f);
  return () => subs.delete(f);
}

export function useNow(): number {
  return useSyncExternalStore(subscribe, () => now);
}

/** "2m ago", with the exact local time on hover. */
export function RelativeTime({ date, className }: { date: string | number | Date; className?: string }) {
  const n = useNow();
  const d = date instanceof Date ? date : new Date(date);
  return (
    <time dateTime={d.toISOString()} title={formatExact(d)} className={className}>
      {formatRelative(d, Math.max(n, Date.now() - 4000))}
    </time>
  );
}
