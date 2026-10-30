import { useCallback, useEffect, useRef, useState } from "react";
import type { Entry, LogsEvent } from "@/lib/api/client";
import { useEventStream, type StreamStatus } from "@/lib/sse";

export const DEFAULT_MAX_LINES = 100_000;

/** How far back a late line may be slotted in: lines from other hosts arrive in batches. */
const REORDER_WINDOW = 5_000;

/**
 * Appends e, or slots it in by timestamp among the most recent lines when it arrives late
 * (agents on other hosts send in batches), so the merged tail reads in time order.
 */
export function insertInOrder(b: Entry[], e: Entry) {
  const last = b[b.length - 1];
  const t = Date.parse(e.ts);
  if (!last) {
    b.push(e);
    return;
  }
  if (Date.parse(last.ts) <= t) {
    b.push(e);
    return;
  }
  let i = b.length - 1;
  const stop = Math.max(0, b.length - REORDER_WINDOW);
  while (i > stop && Date.parse(b[i - 1]!.ts) > t) i--;
  b.splice(i, 0, e);
}

export interface LogStream {
  entries: Entry[];
  version: number;
  status: StreamStatus;
  /** Lines received while paused, not yet shown. */
  pending: number;
  /** Lines the server skipped because this client fell behind. */
  dropped: number;
  /** Highest id that was already on screen before the latest batch (for enter animations). */
  freshAfter: number;
  /** Lines received while the view was scrolled away from the bottom. */
  unseen: number;
  markSeen: () => void;
  clear: () => void;
}

/**
 * Live tail of logs matching `q`. Entries live in a mutable buffer (capped at maxLines) and
 * re-renders are coalesced to one per animation frame, so high-volume streams stay smooth.
 */
export function useLogStream(q: string, opts: { paused: boolean; following: boolean; maxLines?: number; backfill?: number; enabled?: boolean }): LogStream {
  const { paused, following, maxLines = DEFAULT_MAX_LINES, backfill = 500, enabled = true } = opts;
  const buf = useRef<Entry[]>([]);
  const pendingBuf = useRef<Entry[]>([]);
  const [version, setVersion] = useState(0);
  const [dropped, setDropped] = useState(0);
  const [unseen, setUnseen] = useState(0);
  const freshAfter = useRef(0);
  const frame = useRef(0);
  const pausedRef = useRef(paused);
  pausedRef.current = paused;
  const followingRef = useRef(following);
  followingRef.current = following;

  const bump = useCallback(() => {
    if (frame.current) return;
    frame.current = requestAnimationFrame(() => {
      frame.current = 0;
      setVersion((v) => v + 1);
    });
  }, []);

  const append = useCallback(
    (batch: Entry[]) => {
      const b = buf.current;
      freshAfter.current = b.length ? b[b.length - 1]!.id : 0;
      for (const e of batch) insertInOrder(b, e);
      if (b.length > maxLines) b.splice(0, b.length - Math.floor(maxLines * 0.9));
      if (!followingRef.current) setUnseen((n) => n + batch.length);
      bump();
    },
    [maxLines, bump],
  );

  // Reset when the query changes.
  useEffect(() => {
    buf.current = [];
    pendingBuf.current = [];
    freshAfter.current = 0;
    setDropped(0);
    setUnseen(0);
    bump();
  }, [q, bump]);

  // Flush lines buffered during a pause.
  useEffect(() => {
    if (!paused && pendingBuf.current.length) {
      const p = pendingBuf.current;
      pendingBuf.current = [];
      append(p);
    }
  }, [paused, append]);

  useEffect(() => () => cancelAnimationFrame(frame.current), []);

  const url = enabled ? `/api/v1/stream/logs?backfill=${backfill}&q=${encodeURIComponent(q)}` : null;
  const status = useEventStream(url, {
    logs: (d) => {
      const ev = d as LogsEvent;
      const entries = ev.entries ?? [];
      if (ev.backfill) {
        buf.current = entries;
        freshAfter.current = Number.MAX_SAFE_INTEGER; // don't animate history
        bump();
        return;
      }
      if (pausedRef.current) {
        pendingBuf.current.push(...entries);
        bump();
        return;
      }
      append(entries);
    },
    dropped: (d) => setDropped((n) => n + ((d as { count: number }).count ?? 0)),
  });

  return {
    entries: buf.current,
    version,
    status,
    pending: pendingBuf.current.length,
    dropped,
    freshAfter: freshAfter.current,
    unseen,
    markSeen: useCallback(() => setUnseen(0), []),
    clear: useCallback(() => {
      buf.current = [];
      pendingBuf.current = [];
      setUnseen(0);
      bump();
    }, [bump]),
  };
}
