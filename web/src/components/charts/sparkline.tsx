import { max } from "d3-array";
import { scaleLinear } from "d3-scale";
import { area, curveMonotoneX, line } from "d3-shape";
import { useId, useMemo, useState } from "react";
import { lttb } from "@/lib/lttb";
import { cn } from "@/lib/utils";
import { useSize } from "./use-size";

interface Props {
  xs: number[];
  ys: number[];
  color?: string;
  height?: number;
  className?: string;
  kind?: "area" | "bars" | "line";
  ariaLabel: string;
  onHover?: (point: { x: number; y: number } | null) => void;
  maxPoints?: number;
  /** Highlight the last point with a dot (live series). */
  live?: boolean;
  /** Fixed top of the y axis (e.g. 100 for percentages); default fits the data. */
  yMax?: number;
}

/** Tiny SVG chart for KPI cards, table rows and live rates. Long series are LTTB-downsampled. */
export function Sparkline({ xs, ys, color = "var(--accent)", height = 36, className, kind = "area", ariaLabel, onHover, maxPoints = 160, live, yMax }: Props) {
  const [ref, { width }] = useSize<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const gradId = useId().replace(/:/g, "");

  const [dx, dy] = useMemo(() => (xs.length > maxPoints && kind !== "bars" ? lttb(xs, ys, maxPoints) : [xs, ys]), [xs, ys, maxPoints, kind]);
  const pad = 2;
  const x = useMemo(() => scaleLinear().domain([dx[0] ?? 0, dx[dx.length - 1] ?? 1]).range([pad, Math.max(pad + 1, width - pad)]), [dx, width]);
  const y = useMemo(
    () => scaleLinear().domain([0, yMax && yMax > 0 ? Math.max(yMax, max(dy) ?? 0) : Math.max(1, (max(dy) ?? 1) * 1.12)]).range([height - 1, 3]),
    [dy, height, yMax],
  );

  const n = dx.length;
  const pathArea = useMemo(
    () =>
      area<number>()
        .x((_, i) => x(dx[i]!))
        .y0(height)
        .y1((d) => y(d))
        .curve(curveMonotoneX)(dy) ?? "",
    [dx, dy, x, y, height],
  );
  const pathLine = useMemo(
    () =>
      line<number>()
        .x((_, i) => x(dx[i]!))
        .y((d) => y(d))
        .curve(curveMonotoneX)(dy) ?? "",
    [dx, dy, x, y],
  );

  const pick = (e: React.PointerEvent) => {
    if (n === 0) return;
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const v = x.invert(e.clientX - rect.left);
    let best = 0;
    for (let i = 1; i < n; i++) if (Math.abs(dx[i]! - v) < Math.abs(dx[best]! - v)) best = i;
    setHover(best);
    onHover?.({ x: dx[best]!, y: dy[best]! });
  };

  const bw = n > 0 ? Math.max(1, ((width - pad * 2) / n) * 0.7) : 0;
  const hi = hover ?? (live ? n - 1 : null);

  return (
    <div
      ref={ref}
      role="img"
      aria-label={ariaLabel}
      className={cn("relative w-full", className)}
      style={{ height }}
      onPointerMove={pick}
      onPointerLeave={() => {
        setHover(null);
        onHover?.(null);
      }}
    >
      {width > 0 && n > 0 && (
        <svg width={width} height={height} className="block overflow-visible">
          <defs>
            <linearGradient id={gradId} x1="0" x2="0" y1="0" y2="1">
              <stop offset="0%" stopColor={color} stopOpacity={0.32} />
              <stop offset="100%" stopColor={color} stopOpacity={0.02} />
            </linearGradient>
          </defs>
          {kind === "bars" ? (
            dy.map((v, i) => (
              <rect
                key={i}
                x={x(dx[i]!) - bw / 2}
                y={y(v)}
                width={bw}
                height={Math.max(v > 0 ? 1.5 : 0, height - 1 - y(v))}
                rx={Math.min(1.5, bw / 2)}
                fill={color}
                opacity={hover === null || hover === i ? 1 : 0.45}
              />
            ))
          ) : (
            <>
              {kind === "area" && <path d={pathArea} fill={`url(#${gradId})`} className="chart-morph" />}
              <path d={pathLine} fill="none" stroke={color} strokeWidth={1.5} strokeLinejoin="round" className="chart-morph" />
            </>
          )}
          {hi !== null && kind !== "bars" && dx[hi] !== undefined && (
            <g transform={`translate(${x(dx[hi]!)},${y(dy[hi]!)})`}>
              {live && hover === null && <circle r={5} fill={color} opacity={0.25} className="animate-ping-soft" />}
              <circle r={2.6} fill={color} stroke="var(--surface-1)" strokeWidth={1.5} />
            </g>
          )}
        </svg>
      )}
    </div>
  );
}
