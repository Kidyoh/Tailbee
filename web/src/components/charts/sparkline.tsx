import { useEffect, useRef } from "react";
import uPlot from "uplot";
import { lttb } from "@/lib/lttb";
import { cn } from "@/lib/utils";
import { useChartTheme } from "./theme";

interface Props {
  /** x values in ms */
  xs: number[];
  ys: number[];
  /** CSS token name, e.g. "--accent" */
  colorToken?: string;
  color?: string;
  height?: number;
  className?: string;
  kind?: "line" | "bars";
  ariaLabel: string;
  /** Called with the hovered point (in data units), or null when the cursor leaves. */
  onHover?: (point: { x: number; y: number } | null) => void;
  maxPoints?: number;
}

/** Tiny uPlot chart for KPI cards and live rates. Downsamples long series with LTTB. */
export function Sparkline({ xs, ys, colorToken = "--accent", color, height = 36, className, kind = "line", ariaLabel, onHover, maxPoints = 240 }: Props) {
  const el = useRef<HTMLDivElement>(null);
  const plot = useRef<uPlot | null>(null);
  const theme = useChartTheme();
  const hover = useRef(onHover);
  hover.current = onHover;

  const stroke = color ?? (getComputedStyle(document.documentElement).getPropertyValue(colorToken).trim() || theme.accent);

  useEffect(() => {
    const node = el.current!;
    const opts: uPlot.Options = {
      width: node.clientWidth || 120,
      height,
      padding: [2, 0, 0, 0],
      legend: { show: false },
      cursor: {
        y: false,
        x: true,
        points: { size: 5, fill: stroke, stroke },
        drag: { x: false, y: false },
      },
      select: { show: false, left: 0, top: 0, width: 0, height: 0 },
      axes: [{ show: false }, { show: false }],
      scales: { x: { time: false }, y: { range: (_u, _min, max) => [0, Math.max(1, max * 1.1)] } },
      series: [
        {},
        {
          stroke,
          width: 1.5,
          fill: `color-mix(in oklch, ${stroke} 18%, transparent)`,
          points: { show: false },
          ...(kind === "bars" ? { paths: uPlot.paths.bars!({ size: [0.7, 8] }), fill: stroke, width: 0 } : {}),
        },
      ],
      hooks: {
        setCursor: [
          (u) => {
            const i = u.cursor.idx;
            hover.current?.(i == null ? null : { x: u.data[0][i]!, y: (u.data[1]?.[i] as number | null | undefined) ?? 0 });
          },
        ],
      },
    };
    const u = new uPlot(opts, [[], []], node);
    plot.current = u;
    const ro = new ResizeObserver(() => u.setSize({ width: node.clientWidth, height }));
    ro.observe(node);
    const leave = () => hover.current?.(null);
    node.addEventListener("mouseleave", leave);
    return () => {
      node.removeEventListener("mouseleave", leave);
      ro.disconnect();
      u.destroy();
      plot.current = null;
    };
  }, [height, stroke, kind]);

  useEffect(() => {
    const [dx, dy] = xs.length > maxPoints ? lttb(xs, ys, maxPoints) : [xs, ys];
    plot.current?.setData([dx, dy]);
  }, [xs, ys, maxPoints, stroke]);

  return <div ref={el} role="img" aria-label={ariaLabel} className={cn("w-full overflow-hidden", className)} style={{ height }} />;
}
