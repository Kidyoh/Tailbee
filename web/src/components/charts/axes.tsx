import type { ScaleLinear, ScaleTime } from "d3-scale";
import { formatAxisTime } from "@/lib/format";

export function compactTick(v: number): string {
  if (v >= 1_000_000) return `${+(v / 1_000_000).toFixed(1)}M`;
  if (v >= 1000) return `${+(v / 1000).toFixed(1)}k`;
  return String(+v.toFixed(2));
}

/** Horizontal gridlines with left tick labels. */
export function YGrid({ y, width, ticks = 4, format = compactTick }: { y: ScaleLinear<number, number>; width: number; ticks?: number; format?: (v: number) => string }) {
  return (
    <g aria-hidden>
      {y.ticks(ticks).map((t) => (
        <g key={t} transform={`translate(0,${y(t)})`}>
          <line x2={width} stroke="var(--border)" strokeDasharray={t === 0 ? undefined : "3 3"} />
          <text x={-8} dy="0.32em" textAnchor="end" className="fill-fg-subtle text-[11px] tabular">
            {format(t)}
          </text>
        </g>
      ))}
    </g>
  );
}

/** Bottom time axis with labels adapted to the span. */
export function XTimeAxis({ x, height, ticks }: { x: ScaleTime<number, number>; height: number; ticks?: number }) {
  const [d0, d1] = x.domain() as [Date, Date];
  const span = d1.getTime() - d0.getTime();
  const width = x.range()[1]!;
  const n = ticks ?? Math.max(2, Math.floor(width / 90));
  return (
    <g aria-hidden transform={`translate(0,${height})`}>
      {x.ticks(n).map((t) => (
        <text key={t.getTime()} x={x(t)} y={16} textAnchor="middle" className="fill-fg-subtle text-[11px] tabular">
          {formatAxisTime(t.getTime(), span)}
        </text>
      ))}
    </g>
  );
}
