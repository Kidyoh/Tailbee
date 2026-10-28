import { scaleBand, scaleLinear } from "d3-scale";
import { useEffect, useRef, useState } from "react";
import { useSize } from "@/components/charts/use-size";
import type { Entry } from "@/lib/api/client";
import { formatClock } from "@/lib/format";

const WINDOW_S = 120;
const HEIGHT = 40;

function bucketize(entries: Entry[], now: number): { start: number; total: number[]; errors: number[] } {
  const start = Math.floor(now / 1000) - WINDOW_S + 1;
  const total = new Array<number>(WINDOW_S).fill(0);
  const errors = new Array<number>(WINDOW_S).fill(0);
  for (let i = entries.length - 1; i >= 0; i--) {
    const e = entries[i]!;
    const s = Math.floor(new Date(e.ts).getTime() / 1000);
    if (s < start - 5) break; // entries are roughly chronological
    const idx = s - start;
    if (idx < 0 || idx >= WINDOW_S) continue;
    total[idx]!++;
    if (e.level === "error" || e.level === "fatal") errors[idx]!++;
  }
  return { start, total, errors };
}

/** Per-second volume of the visible stream over the last two minutes; scrolls with time. */
export function MiniHistogram({ entries, paused }: { entries: Entry[]; paused: boolean }) {
  const [ref, { width }] = useSize<HTMLDivElement>();
  const entriesRef = useRef(entries);
  entriesRef.current = entries;
  const [data, setData] = useState(() => bucketize(entries, Date.now()));
  const [hover, setHover] = useState<number | null>(null);

  useEffect(() => {
    if (paused) return;
    const tick = () => setData(bucketize(entriesRef.current, Date.now()));
    tick();
    const id = setInterval(tick, 1000);
    return () => clearInterval(id);
  }, [paused]);

  const x = scaleBand<number>()
    .domain(Array.from({ length: WINDOW_S }, (_, i) => i))
    .range([0, width])
    .paddingInner(0.2);
  const y = scaleLinear()
    .domain([0, Math.max(4, ...data.total) * 1.1])
    .range([HEIGHT, 4]);

  return (
    <div
      ref={ref}
      className="relative"
      style={{ height: HEIGHT }}
      onPointerMove={(e) => {
        const r = e.currentTarget.getBoundingClientRect();
        setHover(Math.min(WINDOW_S - 1, Math.max(0, Math.floor(((e.clientX - r.left) / Math.max(1, width)) * WINDOW_S))));
      }}
      onPointerLeave={() => setHover(null)}
    >
      {width > 0 && (
        <svg width={width} height={HEIGHT} role="img" aria-label="Lines per second over the last two minutes" className="block">
          {data.total.map((t, i) =>
            t > 0 ? (
              <g key={i} opacity={hover === null || hover === i ? 1 : 0.5}>
                <rect x={x(i)} y={y(t)} width={x.bandwidth()} height={HEIGHT - y(t)} rx={1} fill="var(--info)" fillOpacity={0.45} />
                {(data.errors[i] ?? 0) > 0 && <rect x={x(i)} y={y(data.errors[i]!)} width={x.bandwidth()} height={HEIGHT - y(data.errors[i]!)} rx={1} fill="var(--error)" />}
              </g>
            ) : null,
          )}
        </svg>
      )}
      {hover !== null && (
        <div className="pointer-events-none absolute right-1 top-0 rounded-sm bg-surface-3/90 px-1.5 font-mono text-2xs text-fg-muted">
          {formatClock(new Date((data.start + hover) * 1000), false)} · {data.total[hover]} lines{data.errors[hover] ? ` · ${data.errors[hover]} errors` : ""}
        </div>
      )}
    </div>
  );
}
