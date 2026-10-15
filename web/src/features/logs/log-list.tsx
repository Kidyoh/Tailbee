import { useVirtualizer } from "@tanstack/react-virtual";
import { ArrowDown } from "lucide-react";
import { forwardRef, useCallback, useEffect, useImperativeHandle, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { Highlight } from "@/components/log/message";
import { Button } from "@/components/ui/button";
import type { Entry } from "@/lib/api/client";
import { formatCompact } from "@/lib/format";
import { useUI } from "@/lib/ui-store";
import { cn } from "@/lib/utils";
import { LogRow, ROW_HEIGHT } from "./log-row";

export interface LogListHandle {
  scrollToEnd: () => void;
}

interface Props {
  entries: Entry[];
  /** Bumped whenever entries is mutated in place. */
  version: number;
  showContainer: boolean;
  highlights: Highlight[];
  /** Live mode: stick to the bottom while following; reverse = newest first (search results). */
  mode: "tail" | "results";
  /** Entries newer than this id animate in. */
  freshAfter?: number;
  onReachEnd?: () => void;
  onFollowChange?: (following: boolean) => void;
  newCount?: number;
  empty?: ReactNode;
  footer?: ReactNode;
  className?: string;
  ariaLabel: string;
}

/**
 * Virtualized log list. Rows have a fixed height (expanded JSON rows are measured), so 100k+
 * lines scroll at 60fps. In tail mode the list follows new lines until the user scrolls up.
 */
export const LogList = forwardRef<LogListHandle, Props>(function LogList(
  { entries, version, showContainer, highlights, mode, freshAfter, onReachEnd, onFollowChange, newCount = 0, empty, footer, className, ariaLabel },
  ref,
) {
  const parent = useRef<HTMLDivElement>(null);
  const [expanded, setExpanded] = useState<Set<number>>(() => new Set());
  const [following, setFollowing] = useState(true);
  const followingRef = useRef(true);
  const openContext = useUI((s) => s.openContext);
  const selectedId = useUI((s) => s.contextEntryId);

  const virtualizer = useVirtualizer({
    count: entries.length,
    getScrollElement: () => parent.current,
    estimateSize: (i) => (expanded.has(entries[i]?.id ?? -1) ? 160 : ROW_HEIGHT),
    overscan: 20,
    getItemKey: (i) => entries[i]?.id ?? i,
  });

  const setFollow = useCallback(
    (f: boolean) => {
      if (followingRef.current === f) return;
      followingRef.current = f;
      setFollowing(f);
      onFollowChange?.(f);
    },
    [onFollowChange],
  );

  const scrollToEnd = useCallback(() => {
    if (entries.length) virtualizer.scrollToIndex(entries.length - 1, { align: "end" });
    setFollow(true);
  }, [entries.length, virtualizer, setFollow]);

  useImperativeHandle(ref, () => ({ scrollToEnd }), [scrollToEnd]);

  // Follow new lines in tail mode.
  useLayoutEffect(() => {
    if (mode === "tail" && followingRef.current && entries.length) {
      virtualizer.scrollToIndex(entries.length - 1, { align: "end" });
    }
  }, [version, entries.length, mode, virtualizer]);

  useEffect(() => {
    const el = parent.current;
    if (!el) return;
    let lastTop = el.scrollTop;
    const onScroll = () => {
      const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < ROW_HEIGHT * 2;
      if (mode === "tail") {
        if (el.scrollTop < lastTop - 4 && !atBottom) setFollow(false);
        else if (atBottom) setFollow(true);
      } else if (atBottom) {
        onReachEnd?.();
      }
      lastTop = el.scrollTop;
    };
    el.addEventListener("scroll", onScroll, { passive: true });
    return () => el.removeEventListener("scroll", onScroll);
  }, [mode, onReachEnd, setFollow]);

  const toggle = useCallback((id: number) => {
    setExpanded((s) => {
      const n = new Set(s);
      if (n.has(id)) n.delete(id);
      else n.add(id);
      return n;
    });
  }, []);

  const items = virtualizer.getVirtualItems();
  return (
    <div className={cn("relative min-h-0 flex-1", className)}>
      <div ref={parent} role="grid" aria-label={ariaLabel} aria-rowcount={entries.length} className="h-full overflow-y-auto overflow-x-hidden overscroll-contain" style={{ contain: "strict" }}>
        {entries.length === 0 && empty}
        <div style={{ height: virtualizer.getTotalSize(), position: "relative", width: "100%" }}>
          {items.map((vi) => {
            const e = entries[vi.index]!;
            return (
              <div key={vi.key} data-index={vi.index} ref={virtualizer.measureElement} style={{ position: "absolute", top: 0, left: 0, width: "100%", transform: `translateY(${vi.start}px)` }}>
                <LogRow
                  entry={e}
                  showContainer={showContainer}
                  expanded={expanded.has(e.id)}
                  fresh={freshAfter !== undefined && e.id > freshAfter}
                  selected={selectedId === e.id}
                  highlights={highlights}
                  onToggle={toggle}
                  onOpen={openContext}
                />
              </div>
            );
          })}
        </div>
        {footer}
      </div>
      {mode === "tail" && !following && (
        <Button variant="primary" size="sm" className="absolute bottom-3 right-4 shadow-pop" onClick={scrollToEnd}>
          <ArrowDown />
          Jump to live{newCount > 0 ? ` · ${formatCompact(newCount)} new` : ""}
        </Button>
      )}
    </div>
  );
});
