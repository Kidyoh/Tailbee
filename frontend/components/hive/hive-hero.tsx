"use client";

// The playable hero: a honeycomb of services. Click one to break it and watch Tailbee notice,
// connect and explain it, then resolve it.
import { BellRing, CheckCircle2, MousePointerClick, Radar, RotateCcw } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { LEVEL_COLOR, lineFor, NEIGHBOURS, rng, SERVICES, type Line } from "./sim";

type Phase = "calm" | "spike" | "incident" | "alerted";
const BREAK_EVENT = "tailbee:break";
const RESOLVE_EVENT = "tailbee:resolve";

const R = 46; // hex radius
const W = Math.sqrt(3) * R;
const ROWS = [5, 5, 4];

function hexPoints(cx: number, cy: number, r: number) {
  return Array.from({ length: 6 }, (_, i) => {
    const a = (Math.PI / 3) * i - Math.PI / 6;
    return `${(cx + r * Math.cos(a)).toFixed(1)},${(cy + r * Math.sin(a)).toFixed(1)}`;
  }).join(" ");
}

const CELLS = (() => {
  const out: { svc: string; x: number; y: number }[] = [];
  let k = 0;
  ROWS.forEach((n, row) => {
    for (let i = 0; i < n && k < SERVICES.length; i++) {
      out.push({ svc: SERVICES[k++]!, x: W * i + (row % 2 === 1 ? W / 2 : 0) + W / 2 + 4, y: row * R * 1.5 + R + 4 });
    }
  });
  return out;
})();

const COLORS = { ok: "#2fa858", busy: "#5b3df5", warn: "#f0a70a", down: "#ff6b4a" };

export function HiveHero() {
  const [broken, setBroken] = useState<string | null>(null);
  const [phase, setPhase] = useState<Phase>("calm");
  const [lines, setLines] = useState<Line[]>([]);
  const [errors, setErrors] = useState(0);
  const [touched, setTouched] = useState(false);
  const timers = useRef<number[]>([]);
  const seq = useRef(0);
  const reduced = useRef(false);

  const clear = () => {
    timers.current.forEach((t) => window.clearTimeout(t));
    timers.current = [];
  };
  const later = (ms: number, fn: () => void) => timers.current.push(window.setTimeout(fn, reduced.current ? Math.min(ms, 150) : ms));

  const resolve = useCallback(() => {
    clear();
    setBroken(null);
    setPhase("calm");
    setLines([]);
    setErrors(0);
    window.dispatchEvent(new CustomEvent(RESOLVE_EVENT));
  }, []);

  const breakIt = useCallback((svc: string) => {
    clear();
    setBroken(svc);
    setPhase("spike");
    setErrors(0);
    setLines([]);
    window.dispatchEvent(new CustomEvent(BREAK_EVENT, { detail: { svc } }));
    const r = rng(svc.length * 97 + seq.current++);
    // Errors pour in for a moment...
    for (let i = 0; i < 6; i++) {
      later(180 * i, () => {
        const l = { id: Date.now() + i, ts: Date.now(), ...lineFor(svc, r, true) };
        setLines((prev) => [l, ...prev].slice(0, 4));
        setErrors((e) => e + 7 + Math.floor(r() * 12));
      });
    }
    // ...then Tailbee groups them into an incident and sends the alert.
    later(1400, () => setPhase("incident"));
    later(2600, () => setPhase("alerted"));
  }, []);

  // A hint for visitors who haven't clicked yet: it plays itself every few seconds.
  useEffect(() => {
    reduced.current = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (touched) return;
    const order = ["api", "db", "cache", "worker"];
    let i = 0;
    const tick = () => {
      breakIt(order[i++ % order.length]!);
      later(6500, resolve);
    };
    const start = window.setTimeout(tick, 2200);
    const loop = window.setInterval(tick, 9000);
    // Stop the autoplay only: a click has just started its own incident.
    return () => {
      window.clearTimeout(start);
      window.clearInterval(loop);
    };
  }, [touched, breakIt, resolve]);
  useEffect(() => clear, []);

  const affected = broken ? NEIGHBOURS[broken] ?? [] : [];
  const stateOf = (svc: string): keyof typeof COLORS => {
    if (svc === broken) return "down";
    if (phase !== "spike" && affected.includes(svc)) return "warn";
    if (svc === "db" || svc === "cdn") return "busy";
    return "ok";
  };
  const click = (svc: string) => {
    setTouched(true);
    if (svc === broken) resolve();
    else breakIt(svc);
  };

  return (
    <div className="relative">
      <svg viewBox={`0 0 ${W * 5.5 + 8} ${R * 3 + R * 2 + 8}`} className="w-full overflow-visible drop-shadow-[0_24px_40px_rgb(140_90_0/0.25)]" role="group" aria-label="Services in the hive. Click one to break it.">
        {CELLS.map(({ svc, x, y }) => {
          const st = stateOf(svc);
          const c = COLORS[st];
          return (
            <g
              key={svc}
              role="button"
              tabIndex={0}
              aria-label={svc === broken ? `${svc} is down: resolve it` : `Break ${svc}`}
              aria-pressed={svc === broken}
              onClick={() => click(svc)}
              onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && (e.preventDefault(), click(svc))}
              className="group cursor-pointer outline-none"
            >
              {st === "down" && (
                <polygon points={hexPoints(x, y, R - 3)} fill={c} opacity={0.4} className="origin-center [transform-box:fill-box] motion-safe:animate-[hive-ping_1.4s_ease-out_infinite]" />
              )}
              <polygon
                points={hexPoints(x, y, R - 3)}
                fill={st === "down" ? "#fff1ec" : "#fffaf0"}
                stroke={c}
                strokeWidth={3.5}
                className="transition-[stroke,fill] duration-300 group-hover:fill-white group-focus-visible:stroke-[6]"
              />
              <polygon
                points={hexPoints(x, y - 7, (R - 3) * (st === "busy" ? 0.5 : st === "down" ? 0.46 : 0.38))}
                fill={c}
                className="origin-center transition-[fill] duration-300 [transform-box:fill-box] group-hover:scale-110 motion-safe:transition-transform"
              />
              <text x={x} y={y + 24} textAnchor="middle" className="pointer-events-none select-none fill-[#5a4a1e] font-mono text-[10px] font-medium">
                {svc}
              </text>
            </g>
          );
        })}
      </svg>
      <style>{`@keyframes hive-ping{0%{transform:scale(1);opacity:.45}100%{transform:scale(1.35);opacity:0}}`}</style>

      <div className="relative mx-auto -mt-1 w-[min(380px,96%)]" aria-live="polite">
        {phase === "calm" ? (
          <div className="flex items-center justify-center gap-2 rounded-2xl bg-white/80 px-4 py-3 text-[13.5px] font-medium text-ink/80 shadow-[0_12px_30px_rgb(120_80_0/0.18)] backdrop-blur">
            <MousePointerClick className="size-4 text-coral motion-safe:animate-bounce" />
            Click any cell to break it. Watch Tailbee catch it.
          </div>
        ) : (
          <div className="overflow-hidden rounded-2xl bg-white shadow-[0_20px_50px_rgb(120_80_0/0.28)]">
            {phase === "spike" ? (
              <div className="bg-[#14121f] px-3.5 py-3 font-mono text-[11.5px] leading-5">
                <div className="mb-1 flex items-center justify-between text-[10.5px] uppercase tracking-wider text-white/40">
                  <span>{broken} · live</span>
                  <span className="text-[#ff9b80]">{errors} errors/min</span>
                </div>
                {lines.map((l) => (
                  <div key={l.id} className="truncate text-white/80">
                    <span style={{ color: LEVEL_COLOR[l.level] }} className="mr-2 uppercase">
                      {l.level}
                    </span>
                    {l.msg}
                  </div>
                ))}
              </div>
            ) : (
              <div className="p-3.5">
                <p className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-coral-ink">
                  <Radar className="size-3.5" /> Incident · high
                </p>
                <p className="mt-1 text-[14.5px] font-semibold">
                  Error spike in {broken} · {affected.length + 1} services affected
                </p>
                <p className="text-[12.5px] text-muted">
                  Started 40 s after <span className="font-mono">deploy {broken} 2.5.0</span>. {affected.slice(0, 2).join(" and ")} are seeing timeouts.
                </p>
                <div className="mt-3 flex items-center gap-2">
                  {phase === "alerted" ? (
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-mint px-2.5 py-1 text-[12px] font-medium text-mint-ink">
                      <BellRing className="size-3.5" /> Alert sent to #on-call
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-soft px-2.5 py-1 text-[12px] text-muted">Correlating…</span>
                  )}
                  <button
                    onClick={() => {
                      setTouched(true);
                      resolve();
                    }}
                    className="ml-auto inline-flex items-center gap-1.5 rounded-full bg-ink px-3 py-1 text-[12.5px] font-semibold text-white hover:bg-ink-2"
                  >
                    {phase === "alerted" ? <CheckCircle2 className="size-3.5" /> : <RotateCcw className="size-3.5" />}
                    Resolve
                  </button>
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

export { BREAK_EVENT, RESOLVE_EVENT };
