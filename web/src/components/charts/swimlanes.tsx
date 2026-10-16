import { brushX } from "d3-brush";
import { scaleTime } from "d3-scale";
import { select } from "d3-selection";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Anomaly, Incident, LogEvent } from "@/lib/api/client";
import { formatDuration, formatExact } from "@/lib/format";
import { EVENT_STYLE, KIND_LABEL, SEVERITY_VAR, severityRank } from "@/lib/intel";
import { cn } from "@/lib/utils";
import { XTimeAxis } from "./axes";
import { ChartTooltip } from "./chart-tooltip";
import { useSize } from "./use-size";

interface Props {
  lanes: string[];
  anomalies: Anomaly[];
  events?: LogEvent[];
  incidents?: Incident[];
  from: number;
  to: number;
  laneHeight?: number;
  selected?: number | null;
  onSelect?: (a: Anomaly) => void;
  onIncident?: (i: Incident) => void;
  onRangeSelect?: (from: number, to: number) => void;
}

const BAND_H = 20;
const AXIS_H = 22;

type Tip = { px: number; py: number; a?: Anomaly; e?: LogEvent; i?: Incident };

function endOf(a: { ongoing: boolean; end: string; lastSeen: string }, now: number) {
  if (a.ongoing) return now;
  const e = new Date(a.end).getTime();
  return e > 0 ? e : new Date(a.lastSeen).getTime();
}

/**
 * Timeline with one lane per container. Anomalies are pills spanning their duration,
 * coloured and sized by severity; lifecycle events are ticks under them; incidents are
 * shaded columns across all lanes. Drag across the plot to zoom.
 */
export function Swimlanes({ lanes, anomalies, events = [], incidents = [], from, to, laneHeight = 30, selected, onSelect, onIncident, onRangeSelect }: Props) {
  const [ref, { width }] = useSize<HTMLDivElement>();
  const brushRef = useRef<SVGGElement>(null);
  const [tip, setTip] = useState<Tip | null>(null);
  const LABEL_W = width < 520 ? 76 : 128;
  const iw = Math.max(0, width - LABEL_W - 12);
  const ih = lanes.length * laneHeight;
  const height = BAND_H + ih + AXIS_H;
  const now = Date.now();
  const x = useMemo(() => scaleTime().domain([new Date(from), new Date(to)]).range([0, iw]).clamp(true), [from, to, iw]);
  const laneIndex = useMemo(() => new Map(lanes.map((l, i) => [l, i])), [lanes]);

  useEffect(() => {
    const g = brushRef.current;
    if (!g || !onRangeSelect || iw <= 0 || ih <= 0) return;
    const b = brushX().extent([
      [0, 0],
      [iw, ih],
    ]);
    b.on("end", (ev: { selection: [number, number] | null; sourceEvent?: Event }) => {
      if (!ev.sourceEvent || !ev.selection) return;
      const [a, c] = ev.selection;
      if (c - a > 4) onRangeSelect(x.invert(a).getTime(), x.invert(c).getTime());
      select(g).call(b.move as never, null);
    });
    select(g).call(b as never);
    select(g).selectAll(".selection").attr("fill", "var(--accent)").attr("fill-opacity", 0.12).attr("stroke", "var(--accent)");
    select(g).selectAll(".overlay").attr("cursor", "crosshair");
    return () => {
      select(g).on(".brush", null);
    };
  }, [iw, ih, x, onRangeSelect]);

  const at = (e: React.PointerEvent) => {
    const r = (e.currentTarget as SVGElement).ownerSVGElement!.getBoundingClientRect();
    return { px: e.clientX - r.left, py: e.clientY - r.top };
  };

  // draw low severities first so critical pills sit on top
  const sorted = useMemo(() => [...anomalies].sort((a, b) => severityRank(a.severity) - severityRank(b.severity)), [anomalies]);

  return (
    <div ref={ref} role="figure" aria-label="Anomaly timeline by container" className="relative w-full select-none" style={{ height }} onPointerLeave={() => setTip(null)}>
      {width > 0 && (
        <svg width={width} height={height} className="block">
          {/* lane labels and stripes */}
          <g transform={`translate(0,${BAND_H})`}>
            {lanes.map((l, i) => (
              <g key={l} transform={`translate(0,${i * laneHeight})`}>
                <rect x={LABEL_W} width={iw} height={laneHeight} fill={i % 2 ? "transparent" : "var(--surface-2)"} fillOpacity={0.6} rx={4} />
                <text x={LABEL_W - 10} y={laneHeight / 2} dy="0.35em" textAnchor="end" className="fill-fg-muted font-mono text-[11.5px]">
                  {l.length > (LABEL_W < 100 ? 9 : 16) ? l.slice(0, LABEL_W < 100 ? 8 : 15) + "…" : l}
                </text>
              </g>
            ))}
          </g>
          <g transform={`translate(${LABEL_W},0)`}>
            {/* incident columns */}
            {incidents.map((inc) => {
              const x0 = x(new Date(inc.start));
              const x1 = Math.max(x0 + 3, x(new Date(endOf(inc, now))));
              if (x1 <= 0 || x0 >= iw) return null;
              const color = SEVERITY_VAR[inc.severity] ?? "var(--warn)";
              return (
                <g key={inc.id} className={onIncident ? "cursor-pointer" : undefined} onClick={() => onIncident?.(inc)} onPointerMove={(e) => setTip({ ...at(e), i: inc })}>
                  <rect x={x0} y={BAND_H - 2} width={x1 - x0} height={ih + 2} fill={color} fillOpacity={0.07} />
                  <rect x={x0} y={3} width={x1 - x0} height={BAND_H - 8} rx={4} fill={color} fillOpacity={0.22} />
                  <rect x={x0} y={3} width={2.5} height={BAND_H - 8} rx={1} fill={color} />
                  {x1 - x0 > 60 && (
                    <text x={x0 + 7} y={BAND_H / 2 + 0.5} dy="0.1em" className="text-[10px] font-medium" fill={color}>
                      {(inc.title || `Incident #${inc.id}`).slice(0, Math.floor((x1 - x0 - 10) / 5.6))}
                    </text>
                  )}
                </g>
              );
            })}
            <g transform={`translate(0,${BAND_H})`}>
              {/* brush sits under the marks so pills stay clickable */}
              <g ref={brushRef} />
              {events.map((ev) => {
                const li = laneIndex.get(ev.container);
                if (li === undefined) return null;
                const st = EVENT_STYLE[ev.kind];
                if (!st || ev.kind === "create" || ev.kind === "destroy") return null;
                const ex = x(new Date(ev.ts));
                const ey = li * laneHeight + laneHeight - 5;
                return (
                  <g key={`e${ev.id}`} transform={`translate(${ex},${ey})`} onPointerMove={(e) => setTip({ ...at(e), e: ev })}>
                    {st.shape === "diamond" ? (
                      <path d="M0,-3.5L3.5,0L0,3.5L-3.5,0Z" fill={st.color} />
                    ) : st.shape === "triangle" ? (
                      <path d="M0,-3.5L3.5,3L-3.5,3Z" fill={st.color} />
                    ) : (
                      <circle r={2.5} fill={st.color} />
                    )}
                  </g>
                );
              })}
              {sorted.map((a) => {
                const lanesFor = (a.containers ?? []).map((c) => laneIndex.get(c)).filter((v): v is number => v !== undefined);
                const color = SEVERITY_VAR[a.severity] ?? "var(--warn)";
                const x0 = x(new Date(a.start));
                const x1 = x(new Date(endOf(a, now)));
                const r = 3.5 + severityRank(a.severity) * 1.3;
                const isSel = selected === a.id;
                return lanesFor.map((li) => {
                  const cy = li * laneHeight + laneHeight / 2 - 2;
                  const w = Math.max(r * 2, x1 - x0);
                  return (
                    <g
                      key={`${a.id}-${li}`}
                      className={cn("cursor-pointer", a.status === "expected" && "opacity-40")}
                      onPointerMove={(e) => setTip({ ...at(e), a })}
                      onClick={() => onSelect?.(a)}
                    >
                      <rect
                        x={x0 - (w === r * 2 ? r : 0)}
                        y={cy - r}
                        width={w}
                        height={r * 2}
                        rx={r}
                        fill={color}
                        fillOpacity={a.ongoing ? 0.9 : 0.7}
                        stroke={isSel ? "var(--fg)" : color}
                        strokeWidth={isSel ? 2 : 1}
                        className="chart-fade"
                      />
                      {a.ongoing && <circle cx={x1} cy={cy} r={r} fill={color} className="animate-ping-soft" />}
                    </g>
                  );
                });
              })}
            </g>
            <g transform={`translate(0,${BAND_H})`}>
              <XTimeAxis x={x} height={ih} />
            </g>
          </g>
        </svg>
      )}
      {tip && (
        <ChartTooltip
          x={tip.px}
          y={tip.py}
          width={width}
          title={tip.a ? KIND_LABEL[tip.a.kind] ?? tip.a.kind : tip.e ? EVENT_STYLE[tip.e.kind]?.label ?? tip.e.kind : "Incident"}
          rows={
            tip.a
              ? [
                  { label: "Severity", value: tip.a.severity, color: SEVERITY_VAR[tip.a.severity] },
                  { label: "Started", value: formatExact(new Date(tip.a.start)) },
                  { label: "Duration", value: formatDuration(endOf(tip.a, now) - new Date(tip.a.start).getTime()) + (tip.a.ongoing ? " · ongoing" : "") },
                  ...(tip.a.baseline > 0 || tip.a.value > 0 ? [{ label: "Value / baseline", value: `${+tip.a.value.toFixed(1)} / ${+tip.a.baseline.toFixed(1)}`, muted: true }] : []),
                ]
              : tip.e
                ? [
                    { label: "Container", value: tip.e.container },
                    { label: "At", value: formatExact(new Date(tip.e.ts)) },
                    ...(tip.e.exitCode ? [{ label: "Exit code", value: tip.e.exitCode }] : []),
                  ]
                : tip.i
                  ? [
                      { label: "Severity", value: tip.i.severity, color: SEVERITY_VAR[tip.i.severity] },
                      { label: "Anomalies", value: tip.i.anomalies },
                      { label: "Duration", value: formatDuration(endOf(tip.i, now) - new Date(tip.i.start).getTime()) },
                    ]
                  : []
          }
          footer={
            tip.a ? (
              <div className="line-clamp-2 text-fg">{tip.a.title}</div>
            ) : tip.e ? (
              <div className="line-clamp-2 text-fg-muted">{tip.e.message}</div>
            ) : tip.i ? (
              <div className="line-clamp-2 text-fg">{tip.i.title}</div>
            ) : undefined
          }
        />
      )}
    </div>
  );
}
