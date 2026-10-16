import { arc, pie } from "d3-shape";
import { useMemo, useState } from "react";
import { formatNumber } from "@/lib/format";

export interface Slice {
  key: string;
  label: string;
  value: number;
  color: string;
}

/** Donut with a legend; the centre shows the hovered slice or the total. */
export function Donut({ slices, size = 132, label, onSelect }: { slices: Slice[]; size?: number; label: string; onSelect?: (key: string) => void }) {
  const [hover, setHover] = useState<string | null>(null);
  const arcs = useMemo(
    () =>
      pie<Slice>()
        .value((d) => d.value)
        .sort(null)
        .padAngle(0.025)(slices.filter((s) => s.value > 0)),
    [slices],
  );
  const r = size / 2;
  const gen = arc<(typeof arcs)[number]>().innerRadius(r * 0.64).outerRadius(r).cornerRadius(3);
  const genHover = arc<(typeof arcs)[number]>().innerRadius(r * 0.62).outerRadius(r + 3).cornerRadius(3);
  const total = slices.reduce((a, s) => a + s.value, 0);
  const hv = slices.find((s) => s.key === hover);
  return (
    <div className="flex items-center gap-5">
      <svg width={size + 6} height={size + 6} role="img" aria-label={label} className="shrink-0">
        <g transform={`translate(${r + 3},${r + 3})`}>
          {total === 0 && <circle r={r * 0.82} fill="none" stroke="var(--surface-3)" strokeWidth={r * 0.36} />}
          {arcs.map((a) => (
            <path
              key={a.data.key}
              d={(hover === a.data.key ? genHover(a) : gen(a)) ?? ""}
              fill={a.data.color}
              fillOpacity={hover && hover !== a.data.key ? 0.35 : 0.9}
              className="chart-morph chart-fade cursor-pointer"
              onPointerEnter={() => setHover(a.data.key)}
              onPointerLeave={() => setHover(null)}
              onClick={() => onSelect?.(a.data.key)}
            />
          ))}
          <text textAnchor="middle" dy="-0.1em" className="fill-fg text-xl font-semibold tabular">
            {formatNumber(hv ? hv.value : total)}
          </text>
          <text textAnchor="middle" dy="1.35em" className="fill-fg-subtle text-[10.5px]">
            {hv ? hv.label : "total"}
          </text>
        </g>
      </svg>
      <ul className="flex min-w-0 flex-1 flex-col gap-1 text-xs">
        {slices.map((s) => (
          <li key={s.key}>
            <button
              className="flex w-full items-center gap-2 rounded px-1 py-0.5 text-left hover:bg-surface-2"
              onPointerEnter={() => setHover(s.key)}
              onPointerLeave={() => setHover(null)}
              onClick={() => onSelect?.(s.key)}
            >
              <span className="size-2 shrink-0 rounded-[2px]" style={{ background: s.color }} />
              <span className="flex-1 truncate text-fg-muted">{s.label}</span>
              <span className="tabular font-medium">{formatNumber(s.value)}</span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
