import { brushX, type BrushBehavior } from "d3-brush";
import { scaleLinear, scaleTime } from "d3-scale";
import { select } from "d3-selection";
import { area, curveMonotoneX, line, stack, stackOrderNone, type SeriesPoint } from "d3-shape";
import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from "react";
import { formatExact, formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";
import { XTimeAxis, YGrid } from "./axes";
import { ChartTooltip, type TooltipRow } from "./chart-tooltip";
import { useSize } from "./use-size";

export interface Series {
  key: string;
  label: string;
  /** Any CSS color, including var(--token). */
  color: string;
  values: number[];
}

export interface TimeData {
  from: number;
  stepMs: number;
  series: Series[];
}

/** A point annotation (deploy, restart, OOM...). */
export interface Marker {
  ts: number;
  label: string;
  color: string;
  shape?: "diamond" | "circle" | "triangle";
  detail?: string;
}

/** A shaded time band (incident, anomaly). */
export interface Band {
  from: number;
  to: number;
  label?: string;
  color: string;
  onClick?: () => void;
}

interface Props {
  data: TimeData | undefined;
  mode?: "area" | "bar" | "line";
  height: number;
  ariaLabel: string;
  className?: string;
  /** Drag across the plot to select a range. */
  onRangeSelect?: (from: number, to: number) => void;
  /** Click a bucket (with the series under the pointer for bars). */
  onBucketClick?: (ts: number, stepMs: number, seriesKey?: string) => void;
  markers?: Marker[];
  bands?: Band[];
  threshold?: { value: number; label: string };
  /** Times of threshold crossings (alert previews). */
  fires?: number[];
  yFormat?: (v: number) => string;
  /** Hide the trailing bucket that is still filling. */
  hidePartial?: boolean;
  tooltipExtra?: (bucket: number) => ReactNode;
}

const MARGIN = { top: 10, right: 12, bottom: 24, left: 40 };

/**
 * Stacked time series (area, bars or lines) drawn with D3 scales and shapes. Supports a
 * crosshair tooltip, brush-to-zoom, bucket clicks, annotation markers, shaded bands and a
 * threshold line. Colors are CSS values so the chart follows the theme without re-rendering.
 */
export function TimeSeriesChart({
  data,
  mode = "area",
  height,
  ariaLabel,
  className,
  onRangeSelect,
  onBucketClick,
  markers = [],
  bands = [],
  threshold,
  fires = [],
  yFormat,
  hidePartial = true,
  tooltipExtra,
}: Props) {
  const [ref, { width }] = useSize<HTMLDivElement>();
  const brushRef = useRef<SVGGElement>(null);
  const [hover, setHover] = useState<{ i: number; px: number; py: number; key?: string } | null>(null);
  // read by the brush handler at click time without re-binding the brush on every move
  const hoverKey = useRef<string | undefined>(undefined);
  hoverKey.current = hover?.key;
  const clipId = useId().replace(/:/g, "");
  // annotation rows above the plot: band labels, then marker glyphs
  const labelRow = bands.some((b) => b.label) ? 18 : 0;
  const markerRow = markers.length ? 14 : 0;
  const top = MARGIN.top + labelRow + markerRow;
  const iw = Math.max(0, width - MARGIN.left - MARGIN.right);
  const ih = Math.max(0, height - top - MARGIN.bottom);

  const model = useMemo(() => {
    if (!data || data.series.length === 0) return null;
    const n = Math.max(...data.series.map((s) => s.values.length));
    const now = Date.now();
    const keys = data.series.map((s) => s.key);
    const rows = Array.from({ length: n }, (_, i) => {
      const r: Record<string, number> = { i };
      for (const s of data.series) r[s.key] = s.values[i] ?? 0;
      return r;
    });
    const stacked = stack<Record<string, number>>().keys(keys).order(stackOrderNone)(rows);
    const totals = rows.map((r) => keys.reduce((a, k) => a + (r[k] ?? 0), 0));
    const maxY = mode === "line" ? Math.max(1, ...data.series.flatMap((s) => s.values)) : Math.max(1, ...totals);
    const partialFrom = hidePartial ? n - (data.from + n * data.stepMs > now ? 1 : 0) : n;
    return { n, keys, stacked, totals, maxY: Math.max(maxY, threshold ? threshold.value * 1.15 : 0), partialFrom };
  }, [data, mode, hidePartial, threshold]);

  const x = useMemo(
    () => scaleTime().domain([new Date(data?.from ?? 0), new Date((data?.from ?? 0) + (model?.n ?? 1) * (data?.stepMs ?? 1))]).range([0, iw]),
    [data, model, iw],
  );
  const y = useMemo(() => scaleLinear().domain([0, (model?.maxY ?? 1) * 1.08]).nice(4).range([ih, 0]), [model, ih]);

  // Brush: drag to select a range; a click without dragging selects the bucket.
  useEffect(() => {
    const g = brushRef.current;
    if (!g || !data || iw <= 0 || ih <= 0 || (!onRangeSelect && !onBucketClick)) return;
    const b: BrushBehavior<unknown> = brushX().extent([
      [0, 0],
      [iw, ih],
    ]);
    b.on("end", (ev: { selection: [number, number] | null; sourceEvent?: MouseEvent }) => {
      if (!ev.sourceEvent) return;
      if (ev.selection && onRangeSelect) {
        const [a, c] = ev.selection;
        if (c - a > 3) onRangeSelect(x.invert(a).getTime(), x.invert(c).getTime());
        select(g).call(b.move as never, null);
      } else if (!ev.selection && onBucketClick) {
        const rect = g.getBoundingClientRect();
        const px = ev.sourceEvent.clientX - rect.left;
        const i = Math.floor((x.invert(px).getTime() - data.from) / data.stepMs);
        if (i >= 0 && model && i < model.n) onBucketClick(data.from + i * data.stepMs, data.stepMs, hoverKey.current);
      }
    });
    select(g).call(b as never);
    select(g).selectAll(".selection").attr("fill", "var(--accent)").attr("fill-opacity", 0.14).attr("stroke", "var(--accent)").attr("stroke-opacity", 0.7);
    select(g).selectAll(".overlay").attr("cursor", onRangeSelect ? "crosshair" : "pointer");
    return () => {
      select(g).on(".brush", null);
    };
  }, [data, iw, ih, x, onRangeSelect, onBucketClick, model]);

  const onMove = (e: React.PointerEvent<SVGGElement>) => {
    if (!data || !model) return;
    const rect = (e.currentTarget as SVGGElement).getBoundingClientRect();
    const px = e.clientX - rect.left;
    const py = e.clientY - rect.top;
    const i = Math.floor((x.invert(px).getTime() - data.from) / data.stepMs);
    if (i < 0 || i >= model.n) return setHover(null);
    // which stacked series is under the pointer (for bars)
    let key: string | undefined;
    const v = y.invert(py);
    for (const s of model.stacked) {
      const p = s[i];
      if (p && v >= p[0] && v <= p[1]) key = s.key;
    }
    setHover({ i, px, py, ...(key ? { key } : {}) });
  };

  const bw = data && model ? Math.max(1, (iw / model.n) * 0.78) : 0;
  const labelled = bands
    .filter((b) => b.label)
    .map((b) => ({ b, x0: Math.max(0, x(new Date(b.from))) }))
    .filter((l) => l.x0 < iw)
    .sort((a, b) => a.x0 - b.x0)
    .map((l, i, all) => ({ ...l, room: (all[i + 1]?.x0 ?? iw + MARGIN.right) - l.x0 - 3 }));
  const colorOf = (k: string) => data?.series.find((s) => s.key === k)?.color ?? "var(--accent)";

  const tooltip = (() => {
    if (!hover || !data || !model) return null;
    const ts = data.from + hover.i * data.stepMs;
    const rows: TooltipRow[] = [...data.series]
      .reverse()
      .filter((s) => (s.values[hover.i] ?? 0) > 0 || data.series.length <= 3)
      .map((s) => ({ label: s.label, value: (yFormat ?? formatNumber)(s.values[hover.i] ?? 0), color: s.color }));
    return (
      <ChartTooltip
        x={hover.px + MARGIN.left}
        y={hover.py + top}
        width={width}
        title={`${formatExact(new Date(ts))}${data.stepMs >= 60_000 ? ` · ${Math.round(data.stepMs / 60_000)}m` : ""}`}
        rows={rows}
        footer={
          <>
            {mode !== "line" && data.series.length > 1 && (
              <div className="flex justify-between">
                <span>Total</span>
                <span className="tabular font-medium">{formatNumber(model.totals[hover.i] ?? 0)}</span>
              </div>
            )}
            {tooltipExtra?.(hover.i)}
          </>
        }
      />
    );
  })();

  const hoverMarker = hover ? markers.find((m) => Math.abs(x(new Date(m.ts)) - hover.px) < 6) : undefined;

  return (
    <div ref={ref} role="figure" aria-label={ariaLabel} className={cn("relative select-none", className)} style={{ height }} onPointerLeave={() => setHover(null)}>
      {width > 0 && model && data && (
        <svg width={width} height={height} className="block overflow-visible">
          <defs>
            <clipPath id={clipId}>
              <rect width={iw} height={ih + 1} />
            </clipPath>
          </defs>
          <g transform={`translate(${MARGIN.left},${top})`}>
            <YGrid y={y} width={iw} {...(yFormat ? { format: yFormat } : {})} />
            {/* bands */}
            <g clipPath={`url(#${clipId})`}>
              {bands.map((b, i) => {
                const x0 = Math.max(0, x(new Date(b.from)));
                const x1 = Math.min(iw, x(new Date(b.to)));
                if (x1 <= 0 || x0 >= iw) return null;
                return <rect key={i} x={x0} y={0} width={Math.max(2, x1 - x0)} height={ih} fill={b.color} fillOpacity={0.09} />;
              })}
            </g>
            <g clipPath={`url(#${clipId})`}>
              {mode === "area" &&
                model.stacked.map((s) => {
                  const gen = area<SeriesPoint<Record<string, number>>>()
                    .defined((_, i) => i < model.partialFrom)
                    .x((_, i) => x(new Date(data.from + i * data.stepMs + data.stepMs / 2)))
                    .y0((d) => y(d[0]))
                    .y1((d) => y(d[1]))
                    .curve(curveMonotoneX);
                  const top = line<SeriesPoint<Record<string, number>>>()
                    .defined((_, i) => i < model.partialFrom)
                    .x((_, i) => x(new Date(data.from + i * data.stepMs + data.stepMs / 2)))
                    .y((d) => y(d[1]))
                    .curve(curveMonotoneX);
                  return (
                    <g key={s.key}>
                      <path d={gen(s) ?? ""} fill={colorOf(s.key)} fillOpacity={0.22} className="chart-morph" />
                      <path d={top(s) ?? ""} fill="none" stroke={colorOf(s.key)} strokeWidth={1.4} className="chart-morph" />
                    </g>
                  );
                })}
              {mode === "line" &&
                data.series.map((s) => {
                  const gen = line<number>()
                    .defined((_, i) => i < model.partialFrom)
                    .x((_, i) => x(new Date(data.from + i * data.stepMs + data.stepMs / 2)))
                    .y((d) => y(d))
                    .curve(curveMonotoneX);
                  return <path key={s.key} d={gen(s.values) ?? ""} fill="none" stroke={s.color} strokeWidth={1.6} className="chart-morph" />;
                })}
              {mode === "bar" &&
                model.stacked.map((s) => (
                  <g key={s.key} fill={colorOf(s.key)}>
                    {s.map((p, i) => {
                      const h = y(p[0]) - y(p[1]);
                      if (h <= 0) return null;
                      return (
                        <rect
                          key={i}
                          x={x(new Date(data.from + i * data.stepMs)) + (iw / model.n - bw) / 2}
                          y={y(p[1])}
                          width={bw}
                          height={Math.max(0.5, h)}
                          opacity={hover && hover.i !== i ? 0.55 : 1}
                          className="transition-[y,height,opacity] duration-300 ease-(--ease-soft)"
                        />
                      );
                    })}
                  </g>
                ))}
            </g>
            {threshold && (
              <g>
                <title>{`Threshold ${threshold.value}`}</title>
                <line x2={iw} y1={y(threshold.value)} y2={y(threshold.value)} stroke="var(--error)" strokeDasharray="5 4" strokeWidth={1.25} />
                <text x={iw - 4} y={y(threshold.value) - 5} textAnchor="end" className="fill-error text-[11px] font-medium">
                  {threshold.label}
                </text>
              </g>
            )}
            {fires.map((f, i) => {
              const fx = x(new Date(f));
              if (fx < 0 || fx > iw) return null;
              return <path key={i} d={`M${fx - 4},${-6} L${fx + 4},${-6} L${fx},${1} Z`} fill="var(--error)" />;
            })}
            {/* band labels and markers sit above the plot */}
            {labelled.map(({ b, x0, room }, i) => {
              // labels shrink to the space before the next band; a bare dot when there is none
              const chars = Math.floor((room - 18) / 5.8);
              const text = chars >= 4 ? (b.label!.length > chars ? b.label!.slice(0, chars - 1) + "…" : b.label!) : "";
              const w = text ? Math.min(room - 2, text.length * 5.8 + 18) : 14;
              return (
                <g key={`bl${i}`} transform={`translate(${x0},${-top + 2})`} className={b.onClick ? "cursor-pointer" : undefined} onClick={b.onClick}>
                  <title>{b.label}</title>
                  <rect height={14} width={w} rx={4} fill={b.color} fillOpacity={0.16} />
                  <circle cx={7} cy={7} r={2.5} fill={b.color} />
                  {text && (
                    <text x={13} y={10.5} className="text-[10px] font-medium" fill={b.color}>
                      {text}
                    </text>
                  )}
                </g>
              );
            })}
            {markers.map((m, i) => {
              const mx = x(new Date(m.ts));
              if (mx < 0 || mx > iw) return null;
              const s = 4.5;
              const shape =
                m.shape === "circle" ? (
                  <circle r={s - 0.5} />
                ) : m.shape === "triangle" ? (
                  <path d={`M0,${-s} L${s},${s - 1} L${-s},${s - 1} Z`} />
                ) : (
                  <path d={`M0,${-s} L${s},0 L0,${s} L${-s},0 Z`} />
                );
              return (
                <g key={`m${i}`} transform={`translate(${mx},0)`}>
                  <title>{m.detail ? `${m.label} — ${m.detail}` : m.label}</title>
                  <line y1={-markerRow / 2 - 2} y2={ih} stroke={m.color} strokeOpacity={0.55} strokeDasharray="2 3" />
                  <g transform={`translate(0,${-markerRow / 2 - 2})`} fill={m.color} stroke="var(--surface-1)" strokeWidth={1.5}>
                    {shape}
                  </g>
                </g>
              );
            })}
            {hover && (
              <line x1={hover.px} x2={hover.px} y2={ih} stroke="var(--fg-subtle)" strokeOpacity={0.6} pointerEvents="none" />
            )}
            <XTimeAxis x={x} height={ih} />
            <g ref={brushRef} onPointerMove={onMove} onPointerLeave={() => setHover(null)} />
          </g>
        </svg>
      )}
      {!data && <div className="skeleton absolute inset-0" />}
      {tooltip}
      {hoverMarker && hover && (
        <div className="pointer-events-none absolute z-30 rounded-md border border-border bg-surface-3 px-2 py-1 text-xs shadow-pop" style={{ left: Math.min(width - 200, hover.px + MARGIN.left + 8), top: 0 }}>
          <span className="font-medium" style={{ color: hoverMarker.color }}>
            {hoverMarker.label}
          </span>
          {hoverMarker.detail && <span className="text-fg-muted"> · {hoverMarker.detail}</span>}
        </div>
      )}
    </div>
  );
}
