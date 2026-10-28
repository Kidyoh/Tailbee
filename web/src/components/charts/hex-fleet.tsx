import { scaleSqrt } from "d3-scale";
import { useMemo, useState } from "react";
import type { Container } from "@/lib/api/client";
import { formatDuration, formatRate } from "@/lib/format";
import { cn } from "@/lib/utils";
import { ChartTooltip } from "./chart-tooltip";
import { hexPath, hexSpiral, hexToPixel } from "./hex";
import { useSize } from "./use-size";

export type FleetHealth = "healthy" | "noisy" | "failing" | "incident" | "stopped";

export const FLEET_COLOR: Record<FleetHealth, string> = {
  healthy: "var(--success)",
  noisy: "var(--warn)",
  failing: "var(--error)",
  incident: "var(--critical)",
  stopped: "var(--border-strong)",
};

export const FLEET_LABEL: Record<FleetHealth, string> = {
  healthy: "Healthy",
  noisy: "Logging errors",
  failing: "Unhealthy / restarting",
  incident: "In an incident",
  stopped: "Stopped",
};

export function fleetHealth(c: Container, errors: number, inIncident: boolean): FleetHealth {
  if (c.state !== "running" && c.state !== "paused" && c.state !== "restarting") return "stopped";
  if (inIncident) return "incident";
  if (c.state === "restarting" || c.health === "unhealthy") return "failing";
  if (errors > 0) return "noisy";
  return "healthy";
}

interface Props {
  containers: Container[];
  rates: Record<string, number>;
  errors: Record<string, number>;
  pulses: Record<string, number>;
  incidentSources: Set<number>;
  height: number;
  onSelect?: (c: Container) => void;
}

const ORDER: Record<FleetHealth, number> = { incident: 0, failing: 1, noisy: 2, healthy: 3, stopped: 4 };

/**
 * Honeycomb of containers spiralling out from the centre, most troubled first. The outer
 * hex is the container's health colour; the inner hex grows with its log volume; a ring
 * pulses whenever new errors arrive on the live stream.
 */
export function HexFleet({ containers, rates, errors, pulses, incidentSources, height, onSelect }: Props) {
  const [ref, { width }] = useSize<HTMLDivElement>();
  const [hover, setHover] = useState<{ i: number; px: number; py: number } | null>(null);

  const items = useMemo(
    () =>
      containers
        .map((c) => {
          const id = String(c.sourceId);
          const h = fleetHealth(c, errors[id] ?? 0, incidentSources.has(c.sourceId));
          return { c, id, h, rate: rates[id] ?? 0, errs: errors[id] ?? 0 };
        })
        .sort((a, b) => ORDER[a.h] - ORDER[b.h] || b.rate - a.rate || a.c.name.localeCompare(b.c.name)),
    [containers, rates, errors, incidentSources],
  );

  const layout = useMemo(() => {
    const cells = hexSpiral(items.length);
    // bounds in unit-size coordinates
    let minX = 0, maxX = 0, minY = 0, maxY = 0;
    for (const { q, r } of cells) {
      const [x, y] = hexToPixel(q, r, 1);
      minX = Math.min(minX, x);
      maxX = Math.max(maxX, x);
      minY = Math.min(minY, y);
      maxY = Math.max(maxY, y);
    }
    const spanX = maxX - minX + Math.sqrt(3);
    const spanY = maxY - minY + 2;
    const size = Math.max(8, Math.min(46, (width - 16) / spanX, (height - 16) / spanY));
    const ox = width / 2 - ((minX + maxX) / 2) * size;
    const oy = height / 2 - ((minY + maxY) / 2) * size;
    return { size, pts: cells.map(({ q, r }) => hexToPixel(q, r, size)).map(([x, y]) => [x + ox, y + oy] as const) };
  }, [items.length, width, height]);

  const maxRate = Math.max(1, ...items.map((i) => i.rate));
  const showLabels = layout.size >= 30;
  const inner = scaleSqrt().domain([0, maxRate]).range([0.16, showLabels ? 0.56 : 0.76]).clamp(true);
  const s = layout.size - 2;
  const outline = hexPath(s, s * 0.14);
  const hov = hover ? items[hover.i] : undefined;

  return (
    <div ref={ref} role="figure" aria-label="Container fleet health" className="relative h-full w-full select-none" style={{ height }} onPointerLeave={() => setHover(null)}>
      {width > 0 && (
        <svg width={width} height={height} className="block">
          {items.map((it, i) => {
            const p = layout.pts[i];
            if (!p) return null;
            const color = FLEET_COLOR[it.h];
            const active = hover?.i === i;
            return (
              <g
                key={it.id}
                transform={`translate(${p[0]},${p[1]})`}
                className={cn("transition-transform duration-500 ease-(--ease-soft)", onSelect && "cursor-pointer")}
                role="button"
                tabIndex={0}
                aria-label={`${it.c.name}: ${FLEET_LABEL[it.h]}, ${formatRate(it.rate)} lines per second`}
                onPointerEnter={() => setHover({ i, px: p[0], py: p[1] - layout.size })}
                onFocus={() => setHover({ i, px: p[0], py: p[1] - layout.size })}
                onBlur={() => setHover(null)}
                onClick={() => onSelect?.(it.c)}
                onKeyDown={(e) => e.key === "Enter" && onSelect?.(it.c)}
              >
                <path d={outline} fill={color} fillOpacity={active ? 0.3 : 0.16} stroke={color} strokeOpacity={active ? 1 : 0.55} strokeWidth={active ? 1.6 : 1} className="chart-fade" />
                <path
                  d={hexPath(s * inner(it.rate), s * 0.1)}
                  transform={showLabels ? `translate(0,${-s * 0.14})` : undefined}
                  fill={color}
                  fillOpacity={it.h === "stopped" ? 0.4 : 0.85}
                  className="chart-morph"
                />
                {it.errs > 0 && <path key={pulses[it.id] ?? 0} d={outline} fill="none" stroke={color} strokeWidth={1.5} className="animate-hex-pulse" />}
                {showLabels && (
                  <text y={s * 0.66} textAnchor="middle" className="pointer-events-none fill-fg text-[10px] font-medium">
                    {it.c.name.length > 11 ? it.c.name.slice(0, 10) + "…" : it.c.name}
                  </text>
                )}
              </g>
            );
          })}
        </svg>
      )}
      {hover && hov && (
        <ChartTooltip
          x={hover.px}
          y={hover.py}
          width={width}
          title={<span className="font-mono text-fg">{hov.c.name}</span>}
          rows={[
            { label: "Status", value: FLEET_LABEL[hov.h], color: FLEET_COLOR[hov.h] },
            { label: "Log rate", value: `${formatRate(hov.rate)}/s` },
            { label: "Errors (10s)", value: hov.errs },
            { label: "Restarts", value: hov.c.restartCount },
            ...(hov.c.state === "running" && hov.c.startedAt ? [{ label: "Uptime", value: formatDuration(Date.now() - new Date(hov.c.startedAt).getTime()), muted: true }] : []),
          ]}
          footer={<span className="text-fg-subtle">Click to tail logs</span>}
        />
      )}
    </div>
  );
}
