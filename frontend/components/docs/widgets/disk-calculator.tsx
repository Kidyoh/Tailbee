"use client";

import { HardDrive } from "lucide-react";
import { useState } from "react";

const BYTES_PER_LINE = 400;
const fmt = (b: number) => (b >= 1e12 ? `${(b / 1e12).toFixed(1)} TB` : b >= 1e9 ? `${(b / 1e9).toFixed(b >= 1e10 ? 0 : 1)} GB` : `${Math.max(1, Math.round(b / 1e6))} MB`);

export function DiskCalculator() {
  const [rate, setRate] = useState(50);
  const [days, setDays] = useState(7);
  const [cap, setCap] = useState(5);
  const perDay = rate * 86400 * BYTES_PER_LINE;
  const need = perDay * days;
  const capDays = (cap * 1e9) / perDay;
  return (
    <div className="not-prose my-8 overflow-hidden rounded-3xl border border-line shadow-[0_20px_50px_rgb(25_21_54/0.07)]">
      <div className="flex items-center gap-2 border-b border-line bg-yellow-soft px-5 py-3 text-[13px] font-semibold text-[#7a5800]">
        <HardDrive className="size-4" /> Disk calculator <span className="font-normal text-muted">· about {BYTES_PER_LINE} bytes per line, search index included</span>
      </div>
      <div className="grid grid-cols-1 gap-5 p-5 sm:grid-cols-3">
        <label className="flex flex-col gap-1 text-[12.5px] font-medium text-ink-2">
          <span className="flex justify-between">
            Lines per second, whole host <b className="font-mono text-ink">{rate}</b>
          </span>
          <input type="range" min={1} max={2000} value={rate} onChange={(e) => setRate(Number(e.target.value))} className="accent-[#5b3df5]" />
        </label>
        <label className="flex flex-col gap-1 text-[12.5px] font-medium text-ink-2">
          <span className="flex justify-between">
            Keep for <b className="font-mono text-ink">{days}d</b>
          </span>
          <input type="range" min={1} max={90} value={days} onChange={(e) => setDays(Number(e.target.value))} className="accent-[#5b3df5]" />
        </label>
        <label className="flex flex-col gap-1 text-[12.5px] font-medium text-ink-2">
          <span className="flex justify-between">
            Disk cap <b className="font-mono text-ink">{cap} GB</b>
          </span>
          <input type="range" min={1} max={200} value={cap} onChange={(e) => setCap(Number(e.target.value))} className="accent-[#5b3df5]" />
        </label>
      </div>
      <div className="grid grid-cols-1 gap-px border-t border-line bg-line sm:grid-cols-3">
        <div className="bg-white px-5 py-4">
          <p className="text-[12.5px] text-muted">Per day</p>
          <p className="text-[22px] font-semibold tracking-tight text-ink">{fmt(perDay)}</p>
          <p className="text-[12px] text-muted">{(rate * 86400).toLocaleString("en-US")} lines</p>
        </div>
        <div className="bg-white px-5 py-4">
          <p className="text-[12.5px] text-muted">Needed for {days} days</p>
          <p className="text-[22px] font-semibold tracking-tight text-ink">{fmt(need)}</p>
          <p className={`text-[12px] ${need > cap * 1e9 ? "font-semibold text-coral-ink" : "text-mint-ink"}`}>{need > cap * 1e9 ? "more than the cap: the cap wins" : "fits under the cap"}</p>
        </div>
        <div className="bg-white px-5 py-4">
          <p className="text-[12.5px] text-muted">The cap holds about</p>
          <p className="text-[22px] font-semibold tracking-tight text-ink">{capDays >= 1 ? `${capDays.toFixed(capDays < 10 ? 1 : 0)} days` : `${(capDays * 24).toFixed(1)} hours`}</p>
          <p className="font-mono text-[12px] text-muted">
            TAILBEE_RETENTION={days}d TAILBEE_RETENTION_SIZE={cap}GB
          </p>
        </div>
      </div>
    </div>
  );
}
