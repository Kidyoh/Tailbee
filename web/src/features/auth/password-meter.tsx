import { cn } from "@/lib/utils";

/** Rough strength estimate: length and character variety (no composition rules enforced). */
export function passwordScore(pw: string): number {
  if (pw.length < 10) return pw.length ? 1 : 0;
  const kinds = [/[a-z]/, /[A-Z]/, /\d/, /[^A-Za-z0-9]/].filter((r) => r.test(pw)).length;
  return Math.min(4, 1 + (pw.length >= 14 ? 1 : 0) + (pw.length >= 20 ? 1 : 0) + (kinds >= 3 ? 1 : 0));
}

const LABEL = ["", "Too short", "Okay", "Good", "Strong"];
const COLOR = ["", "bg-error", "bg-warn", "bg-info", "bg-success"];

export function PasswordMeter({ value }: { value: string }) {
  const score = passwordScore(value);
  return (
    <div className="flex items-center gap-2" aria-live="polite">
      <div className="flex flex-1 gap-1">
        {[1, 2, 3, 4].map((i) => (
          <span key={i} className={cn("h-1 flex-1 rounded-full transition-colors duration-300", i <= score ? COLOR[score] : "bg-surface-3")} />
        ))}
      </div>
      <span className="w-16 text-right text-2xs text-fg-subtle">{value ? LABEL[score] : "10+ chars"}</span>
    </div>
  );
}
