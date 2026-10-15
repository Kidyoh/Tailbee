import { ChevronRight } from "lucide-react";
import { memo } from "react";
import { ContainerTag } from "@/components/log/container-tag";
import { JsonTree, looksLikeJson } from "@/components/log/json-tree";
import { LevelBadge } from "@/components/log/level";
import { Message, type Highlight } from "@/components/log/message";
import type { Entry } from "@/lib/api/client";
import { formatClock, formatExact } from "@/lib/format";
import { cn } from "@/lib/utils";

export const ROW_HEIGHT = 22;

const HIDDEN_KEYS = new Set(["level", "lvl", "severity", "msg", "message", "time", "ts", "timestamp", "@timestamp"]);

/** One-line summary of a JSON line: the message first, then dim key=value pairs. */
function JsonSummary({ e, highlights }: { e: Entry; highlights: Highlight[] }) {
  const f = e.fields ?? {};
  const msg = f.msg ?? f.message;
  const rest = Object.entries(f).filter(([k]) => !HIDDEN_KEYS.has(k));
  if (msg === undefined) return <Message text={e.message} highlights={highlights} />;
  return (
    <>
      <span className="text-fg">
        <Message text={msg} highlights={highlights} />
      </span>
      {rest.map(([k, v]) => (
        <span key={k} className="ml-2.5">
          <span className="text-fg-subtle">{k}=</span>
          <span className="text-fg-muted">
            <Message text={v} highlights={highlights} />
          </span>
        </span>
      ))}
    </>
  );
}

export interface LogRowProps {
  entry: Entry;
  showContainer: boolean;
  expanded: boolean;
  fresh?: boolean;
  selected?: boolean;
  highlights: Highlight[];
  onToggle: (id: number) => void;
  onOpen: (id: number) => void;
}

export const LogRow = memo(function LogRow({ entry: e, showContainer, expanded, fresh, selected, highlights, onToggle, onOpen }: LogRowProps) {
  const ts = new Date(e.ts);
  const json = looksLikeJson(e.message);
  const levelTone = e.level === "error" || e.level === "fatal" ? "bg-error-soft/50" : e.level === "warn" ? "bg-warn-soft/40" : "";
  return (
    <div
      role="row"
      tabIndex={0}
      aria-selected={selected}
      onClick={() => onOpen(e.id)}
      onKeyDown={(ev) => {
        if (ev.key === "Enter") onOpen(e.id);
        if (ev.key === "ArrowRight" && json && !expanded) onToggle(e.id);
        if (ev.key === "ArrowLeft" && expanded) onToggle(e.id);
      }}
      className={cn(
        "group cursor-default border-l-2 border-transparent font-mono text-xs hover:bg-surface-2 focus-visible:bg-surface-2 focus-visible:outline-none",
        levelTone,
        selected && "border-l-accent bg-accent-soft",
        fresh && "animate-fade-in",
      )}
    >
      <div className="flex items-center gap-2.5 pr-3" style={{ height: ROW_HEIGHT }}>
        <span className="w-[96px] shrink-0 pl-2 tabular text-fg-subtle" title={formatExact(ts)}>
          {formatClock(ts)}
        </span>
        {showContainer && <ContainerTag name={e.container} className="w-28 shrink-0 font-sans text-xs" />}
        <LevelBadge level={e.level} />
        <span className="flex w-4 shrink-0 justify-center">
          {json && (
            <button
              aria-label={expanded ? "Collapse JSON" : "Expand JSON"}
              aria-expanded={expanded}
              onClick={(ev) => {
                ev.stopPropagation();
                onToggle(e.id);
              }}
              className="rounded-sm text-fg-subtle hover:bg-surface-3 hover:text-fg"
            >
              <ChevronRight className={cn("size-3.5 transition-transform", expanded && "rotate-90")} />
            </button>
          )}
        </span>
        <span className={cn("min-w-0 flex-1 truncate whitespace-pre", e.stream === "stderr" && !json ? "text-fg" : "text-fg/90")}>
          {json ? <JsonSummary e={e} highlights={highlights} /> : <Message text={e.message} highlights={highlights} />}
        </span>
      </div>
      {expanded && json && (
        <div className="cursor-auto pb-2 pl-[160px] pr-4" onClick={(ev) => ev.stopPropagation()}>
          <JsonTree text={e.message} />
        </div>
      )}
    </div>
  );
});
