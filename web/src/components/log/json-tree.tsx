import { ChevronRight } from "lucide-react";
import { useState } from "react";
import { cn } from "@/lib/utils";

type Json = null | boolean | number | string | Json[] | { [k: string]: Json };

function Value({ v }: { v: Json }) {
  if (v === null) return <span className="text-fg-subtle">null</span>;
  if (typeof v === "boolean") return <span className="text-[oklch(0.66_0.17_320)]">{String(v)}</span>;
  if (typeof v === "number") return <span className="text-info">{v}</span>;
  if (typeof v === "string") return <span className="text-success break-all">"{v}"</span>;
  return null;
}

function Node({ name, v, depth, onPick }: { name: string; v: Json; depth: number; onPick?: (path: string, value: string) => void; path: string }) {
  const [open, setOpen] = useState(depth < 2);
  const isObj = v !== null && typeof v === "object";
  if (!isObj) {
    return (
      <div className="flex gap-1.5 py-px pl-4">
        <span className="shrink-0 text-fg-muted">{name}:</span>
        <button
          className="min-w-0 text-left hover:underline disabled:no-underline"
          disabled={!onPick}
          onClick={() => onPick?.(name, v === null ? "null" : String(v))}
          title={onPick ? "Filter by this value" : undefined}
        >
          <Value v={v} />
        </button>
      </div>
    );
  }
  const entries = Array.isArray(v) ? v.map((x, i) => [String(i), x] as const) : Object.entries(v);
  return (
    <div>
      <button className="flex items-center gap-0.5 py-px text-fg-muted hover:text-fg" onClick={() => setOpen(!open)} aria-expanded={open}>
        <ChevronRight className={cn("size-3.5 transition-transform", open && "rotate-90")} />
        <span>{name}</span>
        <span className="text-fg-subtle">{Array.isArray(v) ? `[${v.length}]` : `{${entries.length}}`}</span>
      </button>
      {open && (
        <div className="ml-[7px] border-l border-border pl-1">
          {entries.map(([k, x]) => (
            <Node key={k} name={k} v={x} depth={depth + 1} path={k} />
          ))}
        </div>
      )}
    </div>
  );
}

/** Collapsible tree view for a JSON log line. Leaf values can be clicked to filter. */
export function JsonTree({ text, onPick, className }: { text: string; onPick?: (key: string, value: string) => void; className?: string }) {
  let parsed: Json;
  try {
    parsed = JSON.parse(text) as Json;
  } catch {
    return <pre className={cn("whitespace-pre-wrap break-all font-mono text-xs", className)}>{text}</pre>;
  }
  if (parsed === null || typeof parsed !== "object") return <Value v={parsed} />;
  const entries = Object.entries(parsed);
  return (
    <div className={cn("font-mono text-xs leading-5", className)}>
      {entries.map(([k, v]) =>
        v !== null && typeof v === "object" ? (
          <Node key={k} name={k} v={v} depth={1} path={k} />
        ) : (
          <Node key={k} name={k} v={v} depth={1} path={k} {...(onPick ? { onPick } : {})} />
        ),
      )}
    </div>
  );
}

export function looksLikeJson(s: string): boolean {
  const t = s.trimStart();
  return t.startsWith("{") && s.trimEnd().endsWith("}");
}
