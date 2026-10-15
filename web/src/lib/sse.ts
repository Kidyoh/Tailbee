import { useEffect, useRef, useState } from "react";

export type StreamStatus = "connecting" | "open" | "reconnecting" | "closed";

type Handlers = Record<string, (data: unknown) => void>;

/**
 * Subscribes to a Server-Sent Events endpoint and dispatches typed events by name.
 * EventSource reconnects on its own; the hook exposes the connection status.
 * Handlers are read through a ref so callers can pass inline functions.
 */
export function useEventStream(url: string | null, handlers: Handlers): StreamStatus {
  const [status, setStatus] = useState<StreamStatus>("connecting");
  const ref = useRef(handlers);
  ref.current = handlers;

  useEffect(() => {
    if (!url) {
      setStatus("closed");
      return;
    }
    setStatus("connecting");
    const es = new EventSource(url);
    es.onopen = () => setStatus("open");
    es.onerror = () => setStatus(es.readyState === EventSource.CLOSED ? "closed" : "reconnecting");
    const listeners: [string, (e: MessageEvent) => void][] = Object.keys(ref.current).map((name) => [
      name,
      (e: MessageEvent) => {
        try {
          ref.current[name]?.(JSON.parse(e.data as string));
        } catch {
          /* malformed event */
        }
      },
    ]);
    for (const [name, fn] of listeners) es.addEventListener(name, fn);
    return () => {
      for (const [name, fn] of listeners) es.removeEventListener(name, fn);
      es.close();
    };
    // Handler names are fixed per call site; handlers themselves are read through the ref.
  }, [url]);

  return status;
}
