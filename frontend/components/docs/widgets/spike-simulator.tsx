"use client";

import { Activity, Shuffle } from "lucide-react";
import { useMemo, useState } from "react";

/*
 * The error-spike rule from internal/anomaly/engine.go, run in the browser on a synthetic
 * series (the hour-of-day profile is left out; it can only raise the expected value).
 */
const WARMUP = 10;
const MIN_ERRORS = 5;
const SPIKE_Z = 4;
const SPIKE_RATIO = 3;

type Sev = "medium" | "high" | "critical";

function rng(seed: number) {
  return () => {
    seed |= 0;
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function poisson(lambda: number, r: () => number): number {
  if (lambda <= 0) return 0;
  if (lambda > 40) return Math.max(0, Math.round(lambda + Math.sqrt(lambda) * Math.sqrt(-2 * Math.log(r() || 1e-9)) * Math.cos(2 * Math.PI * r())));
  const L = Math.exp(-lambda);
  let k = 0;
  let p = 1;
  do {
    k++;
    p *= r();
  } while (p > L);
  return k - 1;
}

interface Minute {
  x: number;
  mean: number;
  threshold: number;
  sev?: Sev;
  ratio?: number;
}

function simulate(series: number[]): Minute[] {
  let mean = 0;
  let v = 0;
  let n = 0;
  const update = (x: number, alpha: number) => {
    if (n >= 3) x = Math.min(x, Math.max(3 * mean + 5, mean + 3 * Math.sqrt(v))); // winsorized
    if (n === 0) {
      mean = x;
      v = 0;
    } else {
      const d = x - mean;
      mean += alpha * d;
      v = (1 - alpha) * (v + alpha * d * d);
    }
    n++;
  };
  return series.map((x, i) => {
    const exp = mean;
    const dev = Math.max(Math.sqrt(v), Math.max(1, Math.sqrt(exp)));
    const threshold = Math.max(MIN_ERRORS, SPIKE_RATIO * exp + 2, exp + SPIKE_Z * dev);
    const m: Minute = { x, mean: exp, threshold };
    let alpha = 0.05;
    if (i >= WARMUP && n >= WARMUP) {
      const z = (x - exp) / dev;
      if (x >= MIN_ERRORS && x >= SPIKE_RATIO * exp + 2 && z >= SPIKE_Z) {
        const ratio = x / Math.max(exp, 0.5);
        m.ratio = ratio;
        m.sev = ratio >= 25 && x >= 50 ? "critical" : ratio >= 8 ? "high" : "medium";
        alpha = 0.005; // keep the spike out of the baseline
      }
    }
    update(x, alpha);
    return m;
  });
}

const SEV_FILL: Record<Sev, string> = { medium: "#f0b400", high: "#ff6b4a", critical: "#b3261e" };

function Slider({ label, value, min, max, step = 1, unit, onChange }: { label: string; value: number; min: number; max: number; step?: number; unit?: string; onChange: (v: number) => void }) {
  return (
    <label className="flex flex-col gap-1">
      <span className="flex justify-between text-[12.5px] font-medium text-ink-2">
        {label}
        <span className="font-mono tabular-nums text-ink">
          {value}
          {unit}
        </span>
      </span>
      <input type="range" min={min} max={max} step={step} value={value} onChange={(e) => onChange(Number(e.target.value))} className="accent-[#5b3df5]" />
    </label>
  );
}

const MINUTES = 90;
const SPIKE_AT = 58;

export function SpikeSimulator() {
  const [normal, setNormal] = useState(4);
  const [noise, setNoise] = useState(1);
  const [spike, setSpike] = useState(20);
  const [length, setLength] = useState(4);
  const [seed, setSeed] = useState(7);

  const data = useMemo(() => {
    const r = rng(seed);
    const series = Array.from({ length: MINUTES }, (_, i) => {
      const inSpike = i >= SPIKE_AT && i < SPIKE_AT + length;
      const lambda = (inSpike ? normal * spike + 3 : normal) * (1 + (r() - 0.5) * 0.4 * noise);
      return poisson(lambda, r);
    });
    return simulate(series);
  }, [normal, noise, spike, length, seed]);

  const flagged = data.map((m, i) => ({ ...m, i })).filter((m) => m.sev);
  const first = flagged[0];
  const worst = flagged.reduce<Sev | null>((w, m) => (m.sev === "critical" || (m.sev === "high" && w !== "critical") || (!w && m.sev) ? m.sev! : w), null);
  const max = Math.max(10, ...data.map((m) => Math.max(m.x, m.threshold))) * 1.08;
  const W = 720;
  const H = 220;
  const bw = W / MINUTES;
  const y = (v: number) => H - (v / max) * H;
  const line = (f: (m: Minute) => number, from = 0) =>
    data
      .slice(from)
      .map((m, i) => `${i ? "L" : "M"}${((i + from) * bw + bw / 2).toFixed(1)},${y(f(m)).toFixed(1)}`)
      .join(" ");

  return (
    <div className="not-prose my-8 overflow-hidden rounded-3xl border border-line shadow-[0_20px_50px_rgb(25_21_54/0.07)]">
      <div className="flex flex-wrap items-center gap-2 border-b border-line bg-peach/60 px-5 py-3 text-[13px] font-semibold text-coral-ink">
        <Activity className="size-4" /> Error-spike simulator
        <span className="font-normal text-muted">· the same rule and thresholds as Tailbee, on 90 minutes of synthetic errors</span>
      </div>
      <div className="grid grid-cols-1 gap-4 p-5 sm:grid-cols-2 lg:grid-cols-4">
        <Slider label="Normal errors / min" value={normal} min={0} max={40} onChange={setNormal} />
        <Slider label="Noise" value={noise} min={0} max={4} step={0.5} unit="×" onChange={setNoise} />
        <Slider label="Spike size" value={spike} min={1} max={60} unit="×" onChange={setSpike} />
        <Slider label="Spike length" value={length} min={1} max={15} unit=" min" onChange={setLength} />
      </div>
      <div className="px-3 sm:px-5">
        <svg viewBox={`0 0 ${W} ${H + 22}`} className="h-auto w-full" role="img" aria-label="Errors per minute with Tailbee's baseline and spike threshold">
          <rect x="0" y="0" width={WARMUP * bw} height={H} fill="#f6f5fa" />
          <text x="4" y="12" fontSize="10" fill="#625e7c">
            warm-up
          </text>
          <rect x={SPIKE_AT * bw} y="0" width={length * bw} height={H} fill="#ffebe3" opacity="0.6" />
          {data.map((m, i) => (
            <rect key={i} x={i * bw + 1} y={y(m.x)} width={Math.max(1, bw - 2)} height={H - y(m.x)} rx="1.5" fill={m.sev ? SEV_FILL[m.sev] : "#b9b2e8"} />
          ))}
          <path d={line((m) => m.threshold, WARMUP)} fill="none" stroke="#ff6b4a" strokeWidth="1.5" strokeDasharray="5 4" />
          <path d={line((m) => m.mean, 1)} fill="none" stroke="#2b7340" strokeWidth="2" />
          <line x1="0" x2={W} y1={H} y2={H} stroke="#e7e5ef" />
          {[0, 30, SPIKE_AT, 89].map((t, k) => (
            <text key={t} x={t * bw + bw / 2} y={H + 15} fontSize="10" fill="#625e7c" textAnchor={k === 0 ? "start" : k === 3 ? "end" : "middle"}>
              {t - SPIKE_AT >= 0 ? `+${t - SPIKE_AT}` : t - SPIKE_AT} min
            </text>
          ))}
        </svg>
      </div>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-line px-5 py-3 text-[12.5px] text-ink-2">
        <span className="flex items-center gap-1.5">
          <span className="h-0.5 w-4 bg-[#2b7340]" /> learned baseline
        </span>
        <span className="flex items-center gap-1.5">
          <span className="h-0 w-4 border-t-[1.5px] border-dashed border-coral" /> fires above this
        </span>
        <span className="flex items-center gap-1.5">
          <span className="size-2.5 rounded-sm bg-[#f0b400]" /> medium
          <span className="ml-1 size-2.5 rounded-sm bg-coral" /> high
          <span className="ml-1 size-2.5 rounded-sm bg-[#b3261e]" /> critical
        </span>
        <button type="button" onClick={() => setSeed((s) => s + 1)} className="ml-auto inline-flex items-center gap-1.5 rounded-full border border-line px-3 py-1 font-medium hover:bg-soft">
          <Shuffle className="size-3.5" /> New noise
        </button>
      </div>
      <p className="border-t border-line bg-soft px-5 py-3 text-[14px] text-ink" aria-live="polite">
        {first ? (
          <>
            <b>Error spike</b> flagged {first.i === SPIKE_AT ? "in the spike's first minute" : first.i > SPIKE_AT ? `${first.i - SPIKE_AT} min into the spike` : `${SPIKE_AT - first.i} min before the spike (noise)`}:{" "}
            {first.x} errors against a baseline of {first.mean.toFixed(1)} ({first.ratio!.toFixed(0)}×). {flagged.length} minute{flagged.length > 1 ? "s" : ""} flagged, worst severity{" "}
            <b>{worst}</b>.
          </>
        ) : (
          <>No spike flagged. The burst stays under the threshold: it must reach at least 5 errors, 3× the baseline plus 2, and 4 standard deviations above it.</>
        )}
      </p>
    </div>
  );
}
