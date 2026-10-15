import { BarChart, HeatmapChart, LineChart } from "echarts/charts";
import { AriaComponent, BrushComponent, GridComponent, MarkAreaComponent, TooltipComponent, VisualMapComponent } from "echarts/components";
import * as echarts from "echarts/core";
import { CanvasRenderer } from "echarts/renderers";
import { useEffect, useRef } from "react";
import { cn } from "@/lib/utils";

echarts.use([LineChart, BarChart, HeatmapChart, GridComponent, TooltipComponent, BrushComponent, MarkAreaComponent, VisualMapComponent, AriaComponent, CanvasRenderer]);

export type EChartsOption = echarts.EChartsCoreOption;

interface Props {
  option: EChartsOption;
  className?: string;
  ariaLabel: string;
  /** Enables horizontal brushing on a time x-axis; called with the selected [from, to] in ms. */
  onBrush?: (from: number, to: number) => void;
  onClick?: (params: { value: unknown; seriesName?: string; dataIndex: number }) => void;
}

/** Thin ECharts wrapper: canvas renderer, resize-aware, optional brush-to-zoom. */
export function EChart({ option, className, ariaLabel, onBrush, onClick }: Props) {
  const el = useRef<HTMLDivElement>(null);
  const chart = useRef<echarts.ECharts | null>(null);
  const handlers = useRef({ onBrush, onClick });
  handlers.current = { onBrush, onClick };

  useEffect(() => {
    const c = echarts.init(el.current!, undefined, { renderer: "canvas" });
    chart.current = c;
    const ro = new ResizeObserver(() => c.resize());
    ro.observe(el.current!);
    c.on("brushEnd", (p: unknown) => {
      const area = (p as { areas?: { coordRange?: [number, number] }[] }).areas?.[0];
      if (area?.coordRange && handlers.current.onBrush) {
        const [a, b] = area.coordRange;
        handlers.current.onBrush(Math.min(a, b), Math.max(a, b));
      }
      c.dispatchAction({ type: "brush", areas: [] });
    });
    c.on("click", (p: unknown) => handlers.current.onClick?.(p as { value: unknown; seriesName?: string; dataIndex: number }));
    return () => {
      ro.disconnect();
      c.dispose();
      chart.current = null;
    };
  }, []);

  useEffect(() => {
    const c = chart.current;
    if (!c) return;
    c.setOption(
      {
        ...(onBrush ? { brush: { xAxisIndex: 0, brushType: "lineX", brushMode: "single", throttleType: "debounce", outOfBrush: { colorAlpha: 0.35 }, brushStyle: { borderWidth: 1, color: "rgba(124,92,240,0.12)", borderColor: "rgba(124,92,240,0.6)" } } } : {}),
        ...option,
      },
      { notMerge: false, lazyUpdate: true, replaceMerge: ["series"] },
    );
    if (onBrush) {
      c.dispatchAction({ type: "takeGlobalCursor", key: "brush", brushOption: { brushType: "lineX", brushMode: "single" } });
    }
  }, [option, onBrush]);

  // ECharts' aria module writes a generated data description onto the inner element; the
  // outer figure carries the human label.
  return (
    <div role="figure" aria-label={ariaLabel} className={cn("h-full w-full", onBrush && "cursor-crosshair", className)}>
      <div ref={el} className="h-full w-full" />
    </div>
  );
}
