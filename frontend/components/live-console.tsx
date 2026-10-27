"use client";

import { Activity, Rocket, Siren } from "lucide-react";
import { useEffect, useRef, useState } from "react";

type Level = "INF" | "WRN" | "ERR" | "DBG";
interface Line {
  id: number;
  t: string;
  svc: string;
  level: Level;
  text: string;
  deploy?: boolean;
}

const SVC_COLOR: Record<string, string> = {
  gateway: "oklch(0.78 0.12 200)",
  api: "oklch(0.78 0.13 150)",
  worker: "oklch(0.8 0.12 75)",
  db: "oklch(0.76 0.12 250)",
  cache: "oklch(0.78 0.12 320)",
};
const LEVEL_CLASS: Record<Level, string> = {
  INF: "bg-info/12 text-info",
  WRN: "bg-warn/12 text-warn",
  ERR: "bg-err/15 text-err",
  DBG: "bg-debug/12 text-debug",
};

const NORMAL: [string, Level, string][] = [
  ["gateway", "INF", 'GET /api/products 200 18ms rid=4b1c9e0a'],
  ["api", "INF", '{"msg":"request completed","route":"/api/cart","status":200,"duration_ms":11.2}'],
  ["cache", "DBG", 'cache hit key="products:list" ttl=212'],
  ["worker", "INF", "job completed job=send_confirmation duration=84ms"],
  ["gateway", "INF", "POST /api/orders 201 42ms rid=9f3c2ab1"],
  ["db", "INF", "checkpoint complete: wrote 1840 buffers (6.1%)"],
  ["api", "INF", '{"msg":"request completed","route":"/api/products/:id","status":200}'],
  ["worker", "INF", "job started job=capture_payment id=job_004213"],
  ["gateway", "INF", "GET /api/users/me 200 6ms rid=77ab01ce"],
];
const BAD: [string, Level, string][] = [
  ["api", "ERR", '{"msg":"unhandled exception","error":"assignment to entry in nil map","caller":"pricing/coupon.go:88"}'],
  ["gateway", "ERR", "POST /api/cart/items 500 9ms rid=1c90d2e4"],
  ["api", "ERR", '{"msg":"unhandled exception","error":"assignment to entry in nil map","caller":"pricing/coupon.go:88"}'],
  ["api", "WRN", '{"msg":"slow request","route":"/api/orders","duration_ms":1840}'],
  ["gateway", "ERR", "POST /api/orders 500 12ms rid=52aa6f09"],
];

const START = Date.UTC(2026, 9, 27, 14, 2, 11);
function clock(ms: number) {
  const d = new Date(START + ms);
  return d.toISOString().slice(11, 19);
}

const mod = (n: number, m: number) => ((n % m) + m) % m;

/** The script: normal traffic, a deploy, errors ramp up, the incident card appears, recovery. */
function lineAt(step: number): Line {
  const s = mod(step, 46);
  const t = clock(step * 900);
  if (s === 12) return { id: step, t, svc: "api", level: "INF", text: "deploy koozle-demo/api:2.5.0-rc.3 — starting api", deploy: true };
  const bad = s > 14 && s < 34;
  const errP = bad ? (s < 18 ? 0.35 : 0.7) : 0;
  const r = Math.abs(Math.sin(step * 12.9898) * 43758.5453) % 1;
  const pick = r < errP ? BAD[mod(step, BAD.length)]! : NORMAL[mod(step, NORMAL.length)]!;
  return { id: step, t, svc: pick[0], level: pick[1], text: pick[2] };
}

function phaseAt(step: number): "normal" | "spike" | "resolved" {
  const s = mod(step, 46);
  if (s >= 19 && s < 34) return "spike";
  if (s >= 34 && s < 42) return "resolved";
  return "normal";
}

const VISIBLE = 11;
const INITIAL_STEP = 24; // server render: mid-incident, so the static frame tells the story

function linesUpTo(step: number): Line[] {
  return Array.from({ length: VISIBLE }, (_, i) => lineAt(step - VISIBLE + 1 + i));
}

export function LiveConsole() {
  const [step, setStep] = useState(INITIAL_STEP);
  const [lines, setLines] = useState<Line[]>(() => linesUpTo(INITIAL_STEP));
  const reduced = useRef(false);

  useEffect(() => {
    reduced.current = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (reduced.current) return;
    let s = 0; // restart the script from calm traffic once the page is interactive
    setLines(linesUpTo(s));
    setStep(s);
    const id = setInterval(() => {
      s += 1;
      setStep(s);
      setLines((prev) => [...prev.slice(1), lineAt(s)]);
    }, 750);
    return () => clearInterval(id);
  }, []);

  const phase = phaseAt(step);
  const errs = lines.filter((l) => l.level === "ERR").length;
  const bars = Array.from({ length: 28 }, (_, i) => {
    const st = step - 27 + i;
    const p = phaseAt(st);
    const s = mod(st, 46);
    return p === "spike" ? 0.55 + 0.4 * Math.abs(Math.sin(st)) : s > 14 && s < 19 ? 0.3 : 0.06 + 0.06 * Math.abs(Math.sin(st * 3.1));
  });

  return (
    <div className="ring-gradient relative rounded-2xl bg-ink-2/90 shadow-[0_40px_120px_-40px_oklch(0.47_0.23_284/0.7)] backdrop-blur">
      <div className="flex items-center gap-3 border-b border-line-soft px-4 py-3">
        <span className="flex gap-1.5" aria-hidden>
          <span className="size-2.5 rounded-full bg-line" />
          <span className="size-2.5 rounded-full bg-line" />
          <span className="size-2.5 rounded-full bg-line" />
        </span>
        <span className="flex items-center gap-2 text-xs text-fg-muted">
          <span className="relative flex size-2">
            <span className="absolute inset-0 animate-pulse-ring rounded-full bg-ok" />
            <span className="relative size-2 rounded-full bg-ok" />
          </span>
          Live · 5 containers
        </span>
        <span className="ml-auto hidden items-center gap-1.5 font-mono text-[11px] text-fg-subtle sm:flex">
          <Activity className="size-3.5" />
          {phase === "spike" ? "412" : "38"} lines/s
        </span>
      </div>

      <div className="relative h-[19.5rem] overflow-hidden px-2 py-2 font-mono text-[11.5px] leading-[1.7rem] sm:text-xs" aria-label="Simulated live log stream" role="log">
        {lines.map((l) => (
          <div
            key={l.id}
            className={`flex items-center gap-2.5 rounded-md px-2 ${l.level === "ERR" ? "bg-err/[0.07]" : ""} ${l.deploy ? "bg-violet/10" : ""} animate-[rise_400ms_var(--ease-soft)_both]`}
          >
            <span className="shrink-0 text-fg-subtle/80">{l.t}</span>
            <span className="w-14 shrink-0 truncate font-medium" style={{ color: SVC_COLOR[l.svc] }}>
              {l.svc}
            </span>
            {l.deploy ? (
              <span className="inline-flex h-4 shrink-0 items-center gap-1 rounded px-1 text-[10px] font-semibold text-violet-bright">
                <Rocket className="size-3" />
              </span>
            ) : (
              <span className={`inline-flex h-4 w-8 shrink-0 items-center justify-center rounded text-[10px] font-semibold ${LEVEL_CLASS[l.level]}`}>{l.level}</span>
            )}
            <span className={`truncate ${l.level === "ERR" ? "text-fg" : l.deploy ? "text-violet-bright" : "text-fg-muted"}`}>{l.text}</span>
          </div>
        ))}
        <div className="pointer-events-none absolute inset-x-0 top-0 h-10 bg-gradient-to-b from-ink-2 to-transparent" />
      </div>

      <div className="flex items-end gap-[3px] border-t border-line-soft px-4 pb-3 pt-3" aria-hidden>
        {bars.map((h, i) => (
          <span
            key={i}
            className={`flex-1 rounded-sm transition-[height,background-color] duration-500 ${h > 0.4 ? "bg-err/80" : h > 0.2 ? "bg-warn/70" : "bg-violet/40"}`}
            style={{ height: `${Math.round(6 + h * 34)}px` }}
          />
        ))}
      </div>

      {/* incident card */}
      <div
        className={`absolute -bottom-8 right-3 w-[17rem] rounded-xl border border-line bg-ink-3/95 p-3.5 shadow-2xl backdrop-blur-xl transition-all duration-500 ease-(--ease-soft) sm:-right-10 sm:w-[19rem] ${
          phase === "normal" ? "pointer-events-none translate-y-3 opacity-0" : "translate-y-0 opacity-100"
        }`}
        aria-live="polite"
      >
        <div className="flex items-center gap-2 text-xs">
          <span className={`flex size-6 items-center justify-center rounded-md ${phase === "resolved" ? "bg-ok/15 text-ok" : "bg-err/15 text-err"}`}>
            <Siren className="size-3.5" />
          </span>
          <span className="font-medium text-fg">{phase === "resolved" ? "Incident resolved" : "Incident opened"}</span>
          <span className={`ml-auto rounded-full px-2 py-0.5 text-[10px] font-medium ${phase === "resolved" ? "bg-ok/15 text-ok" : "bg-err/15 text-err"}`}>
            {phase === "resolved" ? "Rolled back" : "High"}
          </span>
        </div>
        <p className="mt-2 text-[13px] font-medium leading-snug text-fg">Error spike in api · gateway affected</p>
        <p className="mt-1 text-xs leading-relaxed text-fg-muted">
          {Math.max(errs * 28, 96)} errors/min vs ~4 baseline. Started 2 min after deploy <span className="font-mono text-violet-bright">api:2.5.0-rc.3</span>.
        </p>
        <p className="mt-2 flex items-center gap-1.5 text-[11px] text-fg-subtle">
          <span className="size-1.5 rounded-full bg-coral" />
          <span className="shrink-0 whitespace-nowrap">New pattern:</span> <span className="truncate font-mono">“assignment to entry in nil map”</span>
        </p>
      </div>
    </div>
  );
}
