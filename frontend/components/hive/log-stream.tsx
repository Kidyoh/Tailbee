"use client";

// A live tail of the simulated shop: pause it, filter by level and service. Breaking a cell in
// the hero floods it with that service's errors.
import { Pause, Play } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { BREAK_EVENT, RESOLVE_EVENT } from "./hive-hero";
import { LEVEL_COLOR, lineFor, rng, SERVICES, type Level, type Line } from "./sim";

const MAX = 80;
const SHOWN_SERVICES = SERVICES.slice(0, 7);
const LEVEL_FILTERS: { value: "all" | "warn" | "error"; label: string }[] = [
  { value: "all", label: "All" },
  { value: "warn", label: "Warnings +" },
  { value: "error", label: "Errors" },
];
const RANK: Record<Level, number> = { debug: 0, info: 1, warn: 2, error: 3 };

function clock(ts: number) {
  const d = new Date(ts);
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}:${String(d.getSeconds()).padStart(2, "0")}.${String(d.getMilliseconds()).padStart(3, "0")}`;
}

export function LogStream() {
  const [lines, setLines] = useState<Line[]>([]);
  const [paused, setPaused] = useState(false);
  const [level, setLevel] = useState<"all" | "warn" | "error">("all");
  const [only, setOnly] = useState<string | null>(null);
  const [broken, setBroken] = useState<string | null>(null);
  const [rate, setRate] = useState(0);
  const pausedRef = useRef(false);
  const brokenRef = useRef<string | null>(null);
  const id = useRef(0);
  const visible = useRef(true);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    pausedRef.current = paused;
  }, [paused]);

  // Follow the hero: a broken service floods the stream with errors until resolved.
  useEffect(() => {
    const onBreak = (e: Event) => {
      const svc = (e as CustomEvent<{ svc: string }>).detail.svc;
      brokenRef.current = svc;
      setBroken(svc);
    };
    const onResolve = () => {
      brokenRef.current = null;
      setBroken(null);
    };
    window.addEventListener(BREAK_EVENT, onBreak);
    window.addEventListener(RESOLVE_EVENT, onResolve);
    return () => {
      window.removeEventListener(BREAK_EVENT, onBreak);
      window.removeEventListener(RESOLVE_EVENT, onResolve);
    };
  }, []);

  // Only stream while on screen.
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const io = new IntersectionObserver(([e]) => (visible.current = !!e?.isIntersecting));
    io.observe(el);
    return () => io.disconnect();
  }, []);

  useEffect(() => {
    const r = rng(7);
    let count = 0;
    const t = window.setInterval(() => {
      if (pausedRef.current || !visible.current) return;
      const b = brokenRef.current;
      const n = b ? 3 : 1;
      const batch: Line[] = [];
      for (let i = 0; i < n; i++) {
        const svc = b && r() < 0.7 ? b : SHOWN_SERVICES[Math.floor(r() * SHOWN_SERVICES.length)]!;
        batch.push({ id: id.current++, ts: Date.now(), ...lineFor(svc, r, svc === b) });
      }
      count += n;
      setLines((prev) => [...batch, ...prev].slice(0, MAX));
    }, 220);
    const m = window.setInterval(() => {
      setRate(count);
      count = 0;
    }, 1000);
    return () => {
      window.clearInterval(t);
      window.clearInterval(m);
    };
  }, []);

  const shown = useMemo(
    () => lines.filter((l) => (only ? l.svc === only : true) && (level === "all" || RANK[l.level] >= (level === "warn" ? 2 : 3))).slice(0, 16),
    [lines, only, level],
  );

  return (
    <div ref={box} className="overflow-hidden rounded-3xl border border-white/10 bg-[#0f0d1a] shadow-[0_40px_100px_rgb(25_21_54/0.5)]">
      <div className="flex flex-wrap items-center gap-2 border-b border-white/10 px-4 py-3">
        <button
          onClick={() => setPaused((p) => !p)}
          className="inline-flex items-center gap-1.5 rounded-full bg-white/10 px-3 py-1 text-[12.5px] font-medium text-white hover:bg-white/15"
          aria-pressed={paused}
        >
          {paused ? <Play className="size-3.5" /> : <Pause className="size-3.5" />}
          {paused ? "Resume" : "Pause"}
        </button>
        <div role="radiogroup" aria-label="Level" className="flex rounded-full bg-white/5 p-0.5">
          {LEVEL_FILTERS.map((f) => (
            <button
              key={f.value}
              role="radio"
              aria-checked={level === f.value}
              onClick={() => setLevel(f.value)}
              className={`rounded-full px-2.5 py-0.5 text-[12px] transition-colors ${level === f.value ? "bg-yellow font-semibold text-ink" : "text-white/60 hover:text-white"}`}
            >
              {f.label}
            </button>
          ))}
        </div>
        <span className="ml-auto flex items-center gap-1.5 font-mono text-[11.5px] text-white/50">
          <span className={`size-1.5 rounded-full ${paused ? "bg-white/30" : "bg-[#8fe3a6] motion-safe:animate-pulse"}`} />
          {paused ? "paused" : `${rate} lines/s`}
          {broken && <span className="ml-2 rounded-full bg-[#ff6b4a]/20 px-2 py-0.5 text-[#ff9b80]">{broken} is failing</span>}
        </span>
      </div>
      <div className="flex flex-wrap gap-1.5 border-b border-white/5 px-4 py-2.5">
        {SHOWN_SERVICES.map((s) => (
          <button
            key={s}
            onClick={() => setOnly((o) => (o === s ? null : s))}
            aria-pressed={only === s}
            className={`rounded-md px-2 py-0.5 font-mono text-[11.5px] transition-colors ${only === s ? "bg-[#b9a8ff] text-ink" : s === broken ? "bg-[#ff6b4a]/25 text-[#ffb3a0]" : "bg-white/5 text-white/60 hover:text-white"}`}
          >
            {s}
          </button>
        ))}
      </div>
      <div className="h-[368px] overflow-hidden px-4 py-2 font-mono text-[12px] leading-[22px]" aria-live="off">
        {shown.length === 0 && <p className="py-10 text-center text-white/40">Nothing matches yet…</p>}
        {shown.map((l, i) => (
          <div key={l.id} className={`flex gap-3 whitespace-nowrap ${i === 0 && !paused ? "motion-safe:animate-[log-in_.3s_ease-out]" : ""}`}>
            <span className="text-white/30">{clock(l.ts)}</span>
            <span className="w-16 shrink-0 text-[#b9a8ff]">{l.svc}</span>
            <span className="w-11 shrink-0 uppercase" style={{ color: LEVEL_COLOR[l.level] }}>
              {l.level}
            </span>
            <span className={`truncate ${l.level === "error" ? "text-[#ffc2b3]" : "text-white/75"}`}>{l.msg}</span>
          </div>
        ))}
      </div>
      <style>{`@keyframes log-in{from{opacity:0;transform:translateY(-6px)}to{opacity:1;transform:none}}`}</style>
    </div>
  );
}
