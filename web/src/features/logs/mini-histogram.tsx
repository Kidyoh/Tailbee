import { useEffect, useRef, useState } from "react";
import uPlot from "uplot";
import { useChartTheme } from "@/components/charts/theme";
import type { Entry } from "@/lib/api/client";
import { formatClock } from "@/lib/format";

const WINDOW_S = 120;

function bucketize(entries: Entry[], now: number): [number[], number[], number[]] {
  const start = Math.floor(now / 1000) - WINDOW_S + 1;
  const xs = Array.from({ length: WINDOW_S }, (_, i) => start + i);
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
  return [xs, total, errors];
}

/** Per-second volume of the visible stream over the last two minutes; scrolls with time. */
export function MiniHistogram({ entries, paused }: { entries: Entry[]; paused: boolean }) {
  const el = useRef<HTMLDivElement>(null);
  const plot = useRef<uPlot | null>(null);
  const theme = useChartTheme();
  const entriesRef = useRef(entries);
  entriesRef.current = entries;
  const [hover, setHover] = useState<{ t: number; total: number; errors: number } | null>(null);

  useEffect(() => {
    const node = el.current!;
    const bars = uPlot.paths.bars!({ size: [0.8, 10], gap: 1 });
    const u = new uPlot(
      {
        width: node.clientWidth || 300,
        height: 40,
        padding: [4, 0, 0, 0],
        legend: { show: false },
        cursor: { y: false, points: { show: false }, drag: { x: false, y: false } },
        select: { show: false, left: 0, top: 0, width: 0, height: 0 },
        axes: [{ show: false }, { show: false }],
        scales: { x: { time: false }, y: { range: (_u, _min, max) => [0, Math.max(4, max * 1.1)] } },
        series: [
          {},
          { stroke: theme.levels.info, fill: theme.dark ? `${theme.levels.info}88` : `${theme.levels.info}66`, width: 0, paths: bars, points: { show: false } },
          { stroke: theme.levels.error, fill: theme.levels.error, width: 0, paths: bars, points: { show: false } },
        ],
        hooks: {
          setCursor: [
            (u) => {
              const i = u.cursor.idx;
              setHover(i == null ? null : { t: u.data[0][i]! * 1000, total: (u.data[1]?.[i] as number | undefined) ?? 0, errors: (u.data[2]?.[i] as number | undefined) ?? 0 });
            },
          ],
        },
      },
      bucketize(entriesRef.current, Date.now()),
      node,
    );
    plot.current = u;
    const ro = new ResizeObserver(() => u.setSize({ width: node.clientWidth, height: 40 }));
    ro.observe(node);
    const leave = () => setHover(null);
    node.addEventListener("mouseleave", leave);
    return () => {
      node.removeEventListener("mouseleave", leave);
      ro.disconnect();
      u.destroy();
    };
  }, [theme]);

  useEffect(() => {
    if (paused) return;
    const tick = () => plot.current?.setData(bucketize(entriesRef.current, Date.now()));
    tick();
    const id = setInterval(tick, 1000);
    return () => clearInterval(id);
  }, [paused]);

  return (
    <div className="relative">
      <div ref={el} role="img" aria-label="Lines per second over the last two minutes" className="w-full" />
      {hover && (
        <div className="pointer-events-none absolute right-1 top-0 rounded-sm bg-surface-3/90 px-1.5 font-mono text-2xs text-fg-muted">
          {formatClock(new Date(hover.t), false)} · {hover.total} lines{hover.errors ? ` · ${hover.errors} errors` : ""}
        </div>
      )}
    </div>
  );
}
