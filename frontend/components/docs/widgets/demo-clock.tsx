"use client";

import { useEffect, useState } from "react";

// demo.ScenarioAt and demo.PhaseAt with the default 10-minute period: a pure function of
// Unix time, so every demo instance plays the same scenario at the same moment.
const PERIOD = 600;
const SCENARIOS = [
  { name: "Cascade", tint: "bg-peach text-coral-ink", text: "An api deploy exhausts the database pool, every service fails and the worker crash-loops." },
  { name: "Bad deploy", tint: "bg-yellow-soft text-[#7a5800]", text: "api 2.5.0-rc returns 500s (\"assignment to entry in nil map\") until it is rolled back." },
  { name: "Memory leak", tint: "bg-lilac text-violet-ink", text: "The worker's heap grows until it is OOM-killed once and restarts (exit 137)." },
  { name: "Cache storm", tint: "bg-sky text-sky-ink", text: "The cache hits maxmemory, lookups fail over to the database, then it recovers." },
];
const PHASES = [
  { name: "normal", from: 0, to: 430, cls: "bg-mint" },
  { name: "latency", from: 430, to: 490, cls: "bg-yellow" },
  { name: "errors", from: 490, to: 540, cls: "bg-coral" },
  { name: "restart loop", from: 540, to: 600, cls: "bg-[#b3261e]" },
];

export function DemoClock() {
  const [now, setNow] = useState<number | null>(null);
  useEffect(() => {
    setNow(Date.now() / 1000);
    const t = setInterval(() => setNow(Date.now() / 1000), 1000);
    return () => clearInterval(t);
  }, []);
  const t = now ?? 0;
  const cycle = Math.floor(t / PERIOD);
  const off = t - cycle * PERIOD;
  const sc = SCENARIOS[cycle % 4]!;
  const phase = PHASES.find((p) => off >= p.from && off < p.to) ?? PHASES[0]!;
  const fmt = (s: number) => new Date(s * 1000).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  return (
    <div className="not-prose my-8 overflow-hidden rounded-3xl border border-line shadow-[0_20px_50px_rgb(25_21_54/0.07)]">
      <div className="flex flex-wrap items-center gap-2 border-b border-line px-5 py-3 text-[13px]">
        <span className="size-2 animate-pulse-dot rounded-full bg-coral" />
        <span className="font-semibold text-ink">Right now on every demo instance</span>
        <span className="text-muted">· your local time</span>
      </div>
      <div className="p-5">
        {now === null ? (
          <p className="text-[14px] text-muted">Loading the clock…</p>
        ) : (
          <>
            <div className="flex flex-wrap items-baseline gap-3">
              <span className={`rounded-full px-3 py-1 text-[13px] font-semibold ${sc.tint}`}>{sc.name}</span>
              <span className="text-[14px] text-ink-2">
                phase <b className="text-ink">{phase.name}</b>
                {phase.name === "normal" ? `, incident starts at ${fmt(cycle * PERIOD + 430)}` : ""}
              </span>
            </div>
            <p className="mt-2 text-[14.5px] text-ink-2">{sc.text}</p>
            <div className="relative mt-5 flex h-3 overflow-hidden rounded-full">
              {PHASES.map((p) => (
                <span key={p.name} className={`${p.cls} h-full opacity-80`} style={{ width: `${((p.to - p.from) / PERIOD) * 100}%` }} />
              ))}
              <span className="absolute inset-y-[-3px] w-1 rounded-full bg-ink shadow" style={{ left: `calc(${(off / PERIOD) * 100}% - 2px)` }} />
            </div>
            <div className="mt-1.5 flex justify-between text-[11.5px] text-muted">
              <span>{fmt(cycle * PERIOD)}</span>
              <span>{fmt(cycle * PERIOD + 430)} incident</span>
              <span>{fmt((cycle + 1) * PERIOD)}</span>
            </div>
            <ul className="mt-5 grid grid-cols-1 gap-2 sm:grid-cols-3">
              {[1, 2, 3].map((k) => {
                const s = SCENARIOS[(cycle + k) % 4]!;
                return (
                  <li key={k} className="rounded-xl border border-line px-3 py-2 text-[13px]">
                    <span className="text-muted">{fmt((cycle + k) * PERIOD + 430)}</span> <span className="font-semibold text-ink">{s.name}</span>
                  </li>
                );
              })}
            </ul>
          </>
        )}
      </div>
    </div>
  );
}
