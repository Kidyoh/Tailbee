import type { EChartsCoreOption, EChartsType } from "echarts/core";
import { useEffect, useRef, useState } from "react";
import { cn } from "@/lib/utils";

export type EChartsOption = EChartsCoreOption;

let loader: Promise<typeof import("./echarts-setup")> | null = null;
const loadECharts = () => (loader ??= import("./echarts-setup"));

interface Props {
  option: EChartsOption;
  className?: string;
  ariaLabel: string;
  /** Enables horizontal brushing on a time x-axis; called with the selected [from, to] in ms. */
  onBrush?: (from: number, to: number) => void;
  onClick?: (params: { value: unknown; seriesName?: string; dataIndex: number }) => void;
}

/** Thin ECharts wrapper: lazy-loaded, canvas renderer, resize-aware, optional brush-to-zoom. */
export function EChart({ option, className, ariaLabel, onBrush, onClick }: Props) {
  const el = useRef<HTMLDivElement>(null);
  const chart = useRef<EChartsType | null>(null);
  const [ready, setReady] = useState(false);
  const handlers = useRef({ onBrush, onClick });
  handlers.current = { onBrush, onClick };

  useEffect(() => {
    let disposed = false;
    let ro: ResizeObserver | undefined;
    void loadECharts().then(({ echarts }) => {
      if (disposed || !el.current) return;
      const c = echarts.init(el.current, undefined, { renderer: "canvas" });
      chart.current = c;
      ro = new ResizeObserver(() => c.resize());
      ro.observe(el.current);
      c.on("brushEnd", (p: unknown) => {
        const area = (p as { areas?: { coordRange?: [number, number] }[] }).areas?.[0];
        if (area?.coordRange && handlers.current.onBrush) {
          const [a, b] = area.coordRange;
          handlers.current.onBrush(Math.min(a, b), Math.max(a, b));
        }
        c.dispatchAction({ type: "brush", areas: [] });
      });
      c.on("click", (p: unknown) => handlers.current.onClick?.(p as { value: unknown; seriesName?: string; dataIndex: number }));
      setReady(true);
    });
    return () => {
      disposed = true;
      ro?.disconnect();
      chart.current?.dispose();
      chart.current = null;
    };
  }, []);

  useEffect(() => {
    const c = chart.current;
    if (!c || !ready) return;
    c.setOption(
      {
        ...(onBrush
          ? {
              brush: {
                xAxisIndex: 0,
                brushType: "lineX",
                brushMode: "single",
                throttleType: "debounce",
                outOfBrush: { colorAlpha: 0.35 },
                brushStyle: { borderWidth: 1, color: "rgba(124,92,240,0.12)", borderColor: "rgba(124,92,240,0.6)" },
              },
            }
          : {}),
        ...option,
      },
      { notMerge: false, lazyUpdate: true, replaceMerge: ["series"] },
    );
    if (onBrush) {
      c.dispatchAction({ type: "takeGlobalCursor", key: "brush", brushOption: { brushType: "lineX", brushMode: "single" } });
    }
  }, [option, onBrush, ready]);

  // ECharts' aria module writes a generated data description onto the inner element; the
  // outer figure carries the human label.
  return (
    <div role="figure" aria-label={ariaLabel} className={cn("relative h-full w-full", onBrush && "cursor-crosshair", className)}>
      {!ready && <div className="skeleton absolute inset-0" aria-hidden />}
      <div ref={el} className="h-full w-full" />
    </div>
  );
}
