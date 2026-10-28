import { scaleSymlog } from "d3-scale";

/**
 * Horizontal bar centred on zero for a before→after change. Uses a symlog scale so a
 * template going from 2 to 20 lines/min is visible next to one going from 2k to 20k.
 */
export function DivergingBar({ value, max, width = 120, height = 14, ariaLabel }: { value: number; max: number; width?: number; height?: number; ariaLabel: string }) {
  const half = width / 2;
  const s = scaleSymlog().domain([0, Math.max(1, max)]).range([0, half - 2]).clamp(true);
  const w = Math.max(value === 0 ? 0 : 2, s(Math.abs(value)));
  const color = value > 0 ? "var(--error)" : "var(--success)";
  return (
    <svg width={width} height={height} role="img" aria-label={ariaLabel} className="block">
      <rect x={0} y={height / 2 - 0.5} width={width} height={1} fill="var(--border)" />
      <rect x={value > 0 ? half : half - w} y={2} width={w} height={height - 4} rx={2} fill={color} fillOpacity={0.75} className="transition-[x,width] duration-500 ease-(--ease-soft)" />
      <rect x={half - 0.5} y={0} width={1} height={height} fill="var(--fg-subtle)" />
    </svg>
  );
}
