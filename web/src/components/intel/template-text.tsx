import { templateParts } from "@/lib/intel";
import { cn } from "@/lib/utils";

const VAR_STYLE: Record<string, string> = {
  "<NUM>": "text-info bg-info-soft",
  "<IP>": "text-[oklch(0.62_0.14_200)] bg-[oklch(0.62_0.14_200/0.12)]",
  "<UUID>": "text-accent bg-accent-soft",
  "<HEX>": "text-accent bg-accent-soft",
  "<ID>": "text-accent bg-accent-soft",
  "<TS>": "text-warn bg-warn-soft",
  "<*>": "text-fg-muted bg-surface-3",
};

/** A template with its variable slots rendered as tinted chips. */
export function TemplateText({ text, className, clamp }: { text: string; className?: string; clamp?: boolean }) {
  return (
    <span className={cn("font-mono text-xs break-all", clamp && "line-clamp-2", className)}>
      {templateParts(text).map((p, i) =>
        p.variable ? (
          <span key={i} className={cn("mx-px rounded-[3px] px-[3px] text-[10.5px] font-medium", VAR_STYLE[p.text] ?? VAR_STYLE["<*>"])}>
            {p.text.slice(1, -1)}
          </span>
        ) : (
          <span key={i}>{p.text}</span>
        ),
      )}
    </span>
  );
}
