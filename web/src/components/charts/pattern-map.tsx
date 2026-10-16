import { hierarchy, partition, treemap, treemapSquarify, type HierarchyRectangularNode } from "d3-hierarchy";
import { arc } from "d3-shape";
import { useMemo, useState } from "react";
import { LEVEL_VAR } from "@/components/log/level";
import type { Template } from "@/lib/api/client";
import { containerColor } from "@/lib/colors";
import { formatCompact, formatNumber, formatPercent } from "@/lib/format";
import { cn } from "@/lib/utils";
import { TemplateText } from "@/components/intel/template-text";
import { ChartTooltip } from "./chart-tooltip";
import { useSize } from "./use-size";

interface Datum {
  name: string;
  template?: Template;
  children?: Datum[];
  value?: number;
}

function buildTree(templates: Template[]): Datum {
  const by = new Map<string, Template[]>();
  for (const t of templates) {
    if (t.count <= 0) continue;
    const list = by.get(t.container) ?? [];
    list.push(t);
    by.set(t.container, list);
  }
  return {
    name: "all",
    children: [...by.entries()].map(([name, ts]) => ({ name, children: ts.map((t) => ({ name: t.text, template: t, value: t.count })) })),
  };
}

interface Props {
  templates: Template[];
  height: number;
  selected?: number | null;
  onSelect?: (t: Template) => void;
  onContainer?: (name: string) => void;
}

type Hover = { node: HierarchyRectangularNode<Datum>; px: number; py: number } | null;

function TemplateTip({ hover, width, total }: { hover: NonNullable<Hover>; width: number; total: number }) {
  const d = hover.node.data;
  const v = hover.node.value ?? 0;
  if (d.template) {
    return (
      <ChartTooltip
        x={hover.px}
        y={hover.py}
        width={width}
        title={
          <span className="flex items-center gap-1.5">
            <span className="size-2 rounded-[2px]" style={{ background: LEVEL_VAR[d.template.level] }} />
            <span className="font-mono">{d.template.container}</span> · {d.template.level}
          </span>
        }
        rows={[
          { label: "Lines", value: formatNumber(v) },
          { label: "Share", value: formatPercent(v / Math.max(1, total)), muted: true },
        ]}
        footer={<TemplateText text={d.template.text} clamp className="text-[11px] text-fg" />}
      />
    );
  }
  return (
    <ChartTooltip
      x={hover.px}
      y={hover.py}
      width={width}
      title={<span className="font-mono text-fg">{d.name}</span>}
      rows={[
        { label: "Lines", value: formatNumber(v) },
        { label: "Patterns", value: hover.node.children?.length ?? 0 },
        { label: "Share", value: formatPercent(v / Math.max(1, total)), muted: true },
      ]}
    />
  );
}

/** Squarified treemap: containers as groups, templates as tiles sized by line count. */
export function PatternTreemap({ templates, height, selected, onSelect, onContainer }: Props) {
  const [ref, { width }] = useSize<HTMLDivElement>();
  const [hover, setHover] = useState<Hover>(null);
  const root = useMemo(() => {
    if (width <= 0) return null;
    const h = hierarchy(buildTree(templates))
      .sum((d) => d.value ?? 0)
      .sort((a, b) => (b.value ?? 0) - (a.value ?? 0));
    return treemap<Datum>().tile(treemapSquarify.ratio(1.4)).size([width, height]).paddingOuter(3).paddingTop(20).paddingInner(2).round(true)(h);
  }, [templates, width, height]);
  const total = root?.value ?? 0;

  const move = (node: HierarchyRectangularNode<Datum>) => (e: React.PointerEvent) => {
    const rect = (e.currentTarget as SVGElement).ownerSVGElement!.getBoundingClientRect();
    setHover({ node, px: e.clientX - rect.left, py: e.clientY - rect.top });
  };

  return (
    <div ref={ref} role="figure" aria-label="Pattern treemap" className="relative w-full select-none" style={{ height }} onPointerLeave={() => setHover(null)}>
      {root && (
        <svg width={width} height={height} className="block">
          {root.children?.map((g) => (
            <g key={g.data.name}>
              <rect x={g.x0} y={g.y0} width={g.x1 - g.x0} height={g.y1 - g.y0} rx={6} fill="var(--surface-2)" stroke="var(--border)" className="chart-fade" />
              <rect x={g.x0 + 6} y={g.y0 + 7} width={6} height={6} rx={1.5} fill={containerColor(g.data.name)} />
              {g.x1 - g.x0 > 60 && (
                <text
                  x={g.x0 + 16}
                  y={g.y0 + 14}
                  className={cn("font-mono text-[11px] font-medium fill-fg-muted", onContainer && "cursor-pointer hover:fill-fg")}
                  onClick={() => onContainer?.(g.data.name)}
                  onPointerMove={move(g)}
                >
                  {g.data.name}
                  <tspan className="fill-fg-subtle font-sans font-normal"> · {formatCompact(g.value ?? 0)}</tspan>
                </text>
              )}
              {g.children?.map((n) => {
                const t = n.data.template!;
                const w = n.x1 - n.x0;
                const h = n.y1 - n.y0;
                const isSel = selected === t.id;
                const dim = selected != null && !isSel;
                return (
                  <g key={t.id} onPointerMove={move(n)} onClick={() => onSelect?.(t)} className={onSelect ? "cursor-pointer" : undefined}>
                    <rect
                      x={n.x0}
                      y={n.y0}
                      width={w}
                      height={h}
                      rx={3}
                      fill={LEVEL_VAR[t.level] ?? "var(--debug)"}
                      fillOpacity={dim ? 0.1 : hover?.node === n || isSel ? 0.5 : 0.24}
                      stroke={isSel ? "var(--fg)" : LEVEL_VAR[t.level]}
                      strokeOpacity={isSel ? 1 : 0.35}
                      strokeWidth={isSel ? 1.5 : 1}
                      className="chart-fade transition-[x,y,width,height] duration-500 ease-(--ease-soft)"
                    />
                    {w > 54 && h > 26 && (
                      <foreignObject x={n.x0} y={n.y0} width={w} height={h} className="pointer-events-none">
                        <div className="flex h-full flex-col overflow-hidden px-1.5 py-1 text-[10.5px] leading-[14px]">
                          <span className="line-clamp-3 text-fg" style={{ opacity: dim ? 0.4 : 0.92 }}>
                            <TemplateText text={t.text} className="text-[10.5px] leading-[15px]" />
                          </span>
                          {h > 44 && <span className="mt-auto tabular text-fg-subtle">{formatCompact(n.value ?? 0)}</span>}
                        </div>
                      </foreignObject>
                    )}
                  </g>
                );
              })}
            </g>
          ))}
        </svg>
      )}
      {hover && <TemplateTip hover={hover} width={width} total={total} />}
    </div>
  );
}

/** Two-ring sunburst: containers inside, their templates outside, coloured by level. */
export function PatternSunburst({ templates, height, selected, onSelect, onContainer }: Props) {
  const [ref, { width }] = useSize<HTMLDivElement>();
  const [hover, setHover] = useState<Hover>(null);
  const radius = Math.max(40, Math.min(width, height) / 2 - 6);
  const root = useMemo(() => {
    const h = hierarchy(buildTree(templates))
      .sum((d) => d.value ?? 0)
      .sort((a, b) => (b.value ?? 0) - (a.value ?? 0));
    return partition<Datum>().size([2 * Math.PI, 3])(h);
  }, [templates]);
  const total = root.value ?? 0;
  // inner ring: containers; outer ring: their templates
  const rIn = (d: number) => (d === 1 ? radius * 0.34 : radius * 0.6);
  const rOut = (d: number) => (d === 1 ? radius * 0.58 : radius);
  const gen = arc<HierarchyRectangularNode<Datum>>()
    .startAngle((d) => d.x0)
    .endAngle((d) => d.x1)
    .padAngle((d) => Math.min((d.x1 - d.x0) / 2, 0.006))
    .padRadius(radius)
    .innerRadius((d) => rIn(d.depth))
    .outerRadius((d) => rOut(d.depth))
    .cornerRadius(3);

  const center = hover?.node.data;
  const nodes = root.descendants().filter((d) => d.depth > 0 && d.x1 - d.x0 > 0.002);

  return (
    <div ref={ref} role="figure" aria-label="Pattern sunburst" className="relative w-full select-none" style={{ height }} onPointerLeave={() => setHover(null)}>
      {width > 0 && (
        <svg width={width} height={height} className="block">
          <g transform={`translate(${width / 2},${height / 2})`}>
            {nodes.map((n) => {
              const t = n.data.template;
              const color = t ? (LEVEL_VAR[t.level] ?? "var(--debug)") : containerColor(n.data.name);
              const isSel = t && selected === t.id;
              const dim = selected != null && t && !isSel;
              return (
                <path
                  key={t ? `t${t.id}` : `c${n.data.name}`}
                  d={gen(n) ?? ""}
                  fill={color}
                  fillOpacity={dim ? 0.15 : hover?.node === n || isSel ? 0.95 : t ? 0.55 : 0.75}
                  stroke={isSel ? "var(--fg)" : "var(--surface-1)"}
                  strokeWidth={isSel ? 1.5 : 1}
                  className="chart-fade cursor-pointer"
                  onPointerMove={(e) => {
                    const rect = (e.currentTarget as SVGElement).ownerSVGElement!.getBoundingClientRect();
                    setHover({ node: n, px: e.clientX - rect.left, py: e.clientY - rect.top });
                  }}
                  onClick={() => (t ? onSelect?.(t) : onContainer?.(n.data.name))}
                />
              );
            })}
            <circle r={radius * 0.32} fill="var(--surface-2)" />
            <text textAnchor="middle" dy="-0.2em" className="fill-fg text-xl font-semibold tabular">
              {formatCompact(hover ? (hover.node.value ?? 0) : total)}
            </text>
            <text textAnchor="middle" dy="1.3em" className="fill-fg-subtle text-[11px]">
              {center ? (center.template ? `${formatPercent((hover?.node.value ?? 0) / Math.max(1, total))} of lines` : center.name.slice(0, 16)) : "lines"}
            </text>
          </g>
        </svg>
      )}
      {hover && <TemplateTip hover={hover} width={width} total={total} />}
    </div>
  );
}
