import { useMemo } from "react";
import type { HistogramBody } from "@/lib/api/client";
import { formatAxisTime, formatExact, formatNumber } from "@/lib/format";
import { EChart, type EChartsOption } from "./echart";
import { LEVEL_ORDER, useChartTheme } from "./theme";

interface Props {
  data: HistogramBody | undefined;
  kind?: "area" | "bar";
  className?: string;
  onRangeSelect?: (from: number, to: number) => void;
  /** Called with the bucket start time when a bucket is clicked. */
  onBucketClick?: (ts: number, stepMs: number, level?: string) => void;
  ariaLabel?: string;
}

/** Stacked log volume by level over time. Brush to set the global time range. */
export function VolumeChart({ data, kind = "area", className, onRangeSelect, onBucketClick, ariaLabel = "Log volume by level over time" }: Props) {
  const theme = useChartTheme();

  const option = useMemo<EChartsOption>(() => {
    const from = data ? new Date(data.from).getTime() : 0;
    const step = data?.stepMs ?? 60_000;
    const span = (data?.buckets ?? 0) * step;
    const now = Date.now();
    const series = [...(data?.series ?? [])]
      .filter((s) => s.total > 0)
      .sort((a, b) => LEVEL_ORDER.indexOf(b.key) - LEVEL_ORDER.indexOf(a.key)); // least severe at the bottom
    return {
      animationDurationUpdate: 300,
      animationEasingUpdate: "cubicOut",
      aria: { enabled: true, decal: { show: false } },
      grid: { left: 44, right: 12, top: 12, bottom: 24 },
      tooltip: {
        trigger: "axis",
        backgroundColor: theme.surface3,
        borderColor: theme.border,
        textStyle: { color: theme.fg, fontSize: 12, fontFamily: "Geist Variable, sans-serif" },
        axisPointer: { type: kind === "bar" ? "shadow" : "line", lineStyle: { color: theme.fgSubtle }, shadowStyle: { color: theme.dark ? "rgba(255,255,255,0.04)" : "rgba(0,0,0,0.04)" } },
        formatter: (params: unknown) => {
          const ps = (params as { axisValue: number; seriesName: string; value: [number, number]; color: string }[]).slice().reverse();
          if (!ps.length) return "";
          const t = ps[0]!.value[0];
          const total = ps.reduce((n, p) => n + (p.value[1] ?? 0), 0);
          const rows = ps
            .filter((p) => p.value[1] > 0)
            .map((p) => `<div style="display:flex;gap:12px;justify-content:space-between"><span><span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${p.color};margin-right:6px"></span>${p.seriesName}</span><b style="font-variant-numeric:tabular-nums">${formatNumber(p.value[1])}</b></div>`)
            .join("");
          return `<div style="min-width:150px"><div style="color:${theme.fgMuted};margin-bottom:4px">${formatExact(new Date(t))}</div>${rows}<div style="display:flex;justify-content:space-between;border-top:1px solid ${theme.border};margin-top:4px;padding-top:4px"><span>Total</span><b style="font-variant-numeric:tabular-nums">${formatNumber(total)}</b></div></div>`;
        },
      },
      xAxis: {
        type: "time",
        min: from,
        max: from + span,
        axisLine: { lineStyle: { color: theme.border } },
        axisTick: { show: false },
        splitLine: { show: false },
        axisLabel: { color: theme.fgSubtle, fontSize: 11, hideOverlap: true, formatter: (v: number) => formatAxisTime(v, span) },
      },
      yAxis: {
        type: "value",
        minInterval: 1,
        splitNumber: 3,
        axisLabel: { color: theme.fgSubtle, fontSize: 11, formatter: (v: number) => (v >= 1000 ? `${Math.round(v / 100) / 10}k` : String(v)) },
        splitLine: { lineStyle: { color: theme.border, type: [3, 3] } },
      },
      series: series.map((s) => ({
        name: s.key,
        type: kind === "bar" ? "bar" : "line",
        stack: "total",
        barWidth: "70%",
        barCategoryGap: "20%",
        showSymbol: false,
        smooth: 0.2,
        lineStyle: { width: 1.25, color: theme.levels[s.key] },
        areaStyle: kind === "area" ? { color: theme.levels[s.key], opacity: theme.dark ? 0.28 : 0.2 } : undefined,
        itemStyle: { color: theme.levels[s.key], borderRadius: 0 },
        emphasis: { focus: "series" },
        // The bucket containing "now" is still filling; for areas, end the line before it
        // instead of drawing a misleading drop to zero.
        data: (s.counts ?? []).map((c, i) => [from + i * step + (kind === "bar" ? step / 2 : 0), kind === "area" && from + (i + 1) * step > now ? null : c]),
      })),
    };
  }, [data, theme, kind]);

  return (
    <EChart
      option={option}
      ariaLabel={ariaLabel}
      className={className}
      {...(onRangeSelect ? { onBrush: onRangeSelect } : {})}
      {...(onBucketClick && data
        ? {
            onClick: (p) => {
              const v = p.value as [number, number];
              const step = data.stepMs;
              onBucketClick(kind === "bar" ? v[0] - step / 2 : v[0], step, p.seriesName);
            },
          }
        : {})}
    />
  );
}
