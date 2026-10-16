import { scaleBand, scaleSqrt, scaleTime } from "d3-scale";
import { useMemo, useState } from "react";
import { formatExact, formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";
import { XTimeAxis } from "./axes";
import { ChartTooltip } from "./chart-tooltip";
import { useSize } from "./use-size";

export interface HeatRow {
  key: string;
  label: string;
  values: number[];
  /** Optional secondary series shown in the tooltip, e.g. total lines. */
  context?: number[];
}

interface Props {
  rows: HeatRow[];
  from: number;
  stepMs: number;
  color?: string;
  ariaLabel: string;
  rowHeight?: number;
  className?: string;
  onCellClick?: (row: HeatRow, ts: number, stepMs: number) => void;
  valueLabel?: string;
}


/**
 * Rows × time density grid. Cell opacity follows a sqrt scale of the count, so a single
 * error is visible next to a storm of thousands; empty cells keep a faint tile so the grid
 * reads as a calendar of quiet and busy periods.
 */
export function Heatmap({ rows, from, stepMs, color = "var(--error)", ariaLabel, rowHeight = 22, className, onCellClick, valueLabel = "errors" }: Props) {
  const [ref, { width }] = useSize<HTMLDivElement>();
  const [hover, setHover] = useState<{ r: number; c: number; px: number; py: number } | null>(null);
  const n = Math.max(0, ...rows.map((r) => r.values.length));
  const LABEL_W = width < 520 ? 76 : 132;
  const iw = Math.max(0, width - LABEL_W - 8);
  const height = rows.length * rowHeight + 22;

  const x = useMemo(() => scaleBand<number>().domain(Array.from({ length: n }, (_, i) => i)).range([0, iw]).paddingInner(0.12), [n, iw]);
  const y = useMemo(() => scaleBand<string>().domain(rows.map((r) => r.key)).range([0, rows.length * rowHeight]).paddingInner(0.18), [rows, rowHeight]);
  const t = useMemo(() => scaleTime().domain([new Date(from), new Date(from + n * stepMs)]).range([0, iw]), [from, n, stepMs, iw]);
  const max = Math.max(1, ...rows.flatMap((r) => r.values));
  const op = useMemo(() => scaleSqrt().domain([0, max]).range([0.12, 1]).clamp(true), [max]);
  const r = Math.min(3, x.bandwidth() / 3);

  const hoverRow = hover ? rows[hover.r] : undefined;
  return (
    <div ref={ref} role="figure" aria-label={ariaLabel} className={cn("relative select-none", className)} style={{ height }} onPointerLeave={() => setHover(null)}>
      {width > 0 && (
        <svg width={width} height={height} className="block">
          {rows.map((row, ri) => (
            <g key={row.key} transform={`translate(0,${y(row.key) ?? 0})`}>
              <text x={LABEL_W - 10} y={y.bandwidth() / 2} dy="0.35em" textAnchor="end" className={cn("text-[11.5px] font-mono", hover?.r === ri ? "fill-fg" : "fill-fg-muted")}>
                {row.label.length > (LABEL_W < 100 ? 9 : 17) ? row.label.slice(0, LABEL_W < 100 ? 8 : 16) + "…" : row.label}
              </text>
              <g transform={`translate(${LABEL_W},0)`}>
                {row.values.map((v, ci) => (
                  <rect
                    key={ci}
                    x={x(ci)}
                    width={x.bandwidth()}
                    height={y.bandwidth()}
                    rx={r}
                    fill={v > 0 ? color : "var(--surface-3)"}
                    fillOpacity={v > 0 ? op(v) : 0.7}
                    stroke={hover && hover.r === ri && hover.c === ci ? "var(--fg)" : "none"}
                    strokeWidth={1.25}
                    className={cn("chart-fade", onCellClick && v > 0 && "cursor-pointer")}
                    onPointerEnter={(e) => {
                      const rect = (e.currentTarget.ownerSVGElement as SVGSVGElement).getBoundingClientRect();
                      setHover({ r: ri, c: ci, px: e.clientX - rect.left, py: e.clientY - rect.top });
                    }}
                    onClick={() => onCellClick?.(row, from + ci * stepMs, stepMs)}
                  />
                ))}
              </g>
            </g>
          ))}
          <g transform={`translate(${LABEL_W},${rows.length * rowHeight - 4})`}>
            <XTimeAxis x={t} height={0} />
          </g>
        </svg>
      )}
      {hover && hoverRow && (
        <ChartTooltip
          x={hover.px}
          y={hover.py}
          width={width}
          title={`${formatExact(new Date(from + hover.c * stepMs))} · ${Math.max(1, Math.round(stepMs / 60_000))}m`}
          rows={[
            { label: hoverRow.label, value: `${formatNumber(hoverRow.values[hover.c] ?? 0)} ${valueLabel}`, color },
            ...(hoverRow.context ? [{ label: "all lines", value: formatNumber(hoverRow.context[hover.c] ?? 0), muted: true }] : []),
          ]}
          footer={onCellClick && (hoverRow.values[hover.c] ?? 0) > 0 ? <span className="text-fg-subtle">Click to open these lines</span> : undefined}
        />
      )}
    </div>
  );
}

/** Small legend ramp matching Heatmap's opacity scale. */
export function HeatLegend({ max, color = "var(--error)", label }: { max: number; color?: string; label: string }) {
  return (
    <span className="flex items-center gap-1.5 text-2xs text-fg-subtle">
      0
      <span className="flex gap-0.5">
        {[0.12, 0.3, 0.5, 0.75, 1].map((o) => (
          <span key={o} className="size-2.5 rounded-[2px]" style={{ background: color, opacity: o }} />
        ))}
      </span>
      {formatNumber(max)} {label}
    </span>
  );
}
