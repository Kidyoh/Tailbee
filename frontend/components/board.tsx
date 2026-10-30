"use client";

import { ArrowRight, ArrowUpRight, Clock, Rows3 } from "lucide-react";
import { useState } from "react";

type Status = "incident" | "attention" | "healthy";

interface Box {
  name: string;
  image: string;
  tint: string;
  status: Status;
  badges: { text: string; tone: Status }[];
  rate: string;
  up: string;
  line: string;
  series: number[];
}

const BOXES: Box[] = [
  {
    name: "api",
    image: "tailbee-demo/api:2.5.0-rc.3",
    tint: "bg-peach text-coral-ink",
    status: "incident",
    badges: [
      { text: "Error spike · 78× baseline", tone: "incident" },
      { text: "New pattern", tone: "attention" },
    ],
    rate: "312 lines/min",
    up: "up 4 min",
    line: "unhandled exception: assignment to entry in nil map",
    series: [4, 5, 4, 6, 5, 4, 5, 6, 5, 4, 30, 120, 260, 312, 298, 305],
  },
  {
    name: "gateway",
    image: "nginx:1.27",
    tint: "bg-yellow-soft text-[#8a6400]",
    status: "attention",
    badges: [{ text: "5xx rate 4.1%", tone: "attention" }],
    rate: "1,940 lines/min",
    up: "up 6 days",
    line: "POST /api/orders 500 12ms",
    series: [40, 42, 39, 44, 41, 40, 43, 42, 41, 44, 52, 61, 66, 64, 63, 65],
  },
  {
    name: "worker",
    image: "tailbee-demo/worker:3.1.0",
    tint: "bg-lilac text-violet-ink",
    status: "healthy",
    badges: [{ text: "Healthy", tone: "healthy" }],
    rate: "220 lines/min",
    up: "up 6 days",
    line: "job completed send_confirmation 84ms",
    series: [20, 22, 21, 24, 22, 20, 23, 25, 22, 21, 22, 24, 23, 22, 21, 23],
  },
  {
    name: "cache",
    image: "redis:7.4",
    tint: "bg-mint text-mint-ink",
    status: "attention",
    badges: [{ text: "Memory 91% of limit", tone: "attention" }],
    rate: "36 lines/min",
    up: "up 12 days",
    line: "evicted 1,204 keys (allkeys-lru)",
    series: [4, 4, 5, 4, 5, 6, 6, 7, 8, 9, 9, 10, 12, 13, 14, 15],
  },
  {
    name: "db",
    image: "postgres:17",
    tint: "bg-sky text-sky-ink",
    status: "healthy",
    badges: [{ text: "Healthy", tone: "healthy" }],
    rate: "58 lines/min",
    up: "up 12 days",
    line: "checkpoint complete: wrote 412 buffers (2.5%)",
    series: [6, 5, 6, 7, 6, 5, 6, 6, 7, 6, 5, 6, 7, 6, 6, 5],
  },
  {
    name: "web",
    image: "tailbee-demo/web:1.8.2",
    tint: "bg-soft text-ink-2",
    status: "healthy",
    badges: [{ text: "Healthy", tone: "healthy" }],
    rate: "410 lines/min",
    up: "up 2 days",
    line: "GET / 200 3ms",
    series: [30, 34, 31, 36, 40, 38, 35, 33, 37, 41, 39, 36, 34, 38, 40, 37],
  },
];

const TABS: { id: "all" | Status; label: string }[] = [
  { id: "all", label: "All containers" },
  { id: "incident", label: "Incident" },
  { id: "attention", label: "Needs a look" },
  { id: "healthy", label: "Healthy" },
];

const TONE: Record<Status, string> = {
  incident: "bg-peach text-coral-ink ring-coral/30",
  attention: "bg-yellow-soft text-[#7a5800] ring-yellow/60",
  healthy: "bg-mint text-mint-ink ring-mint-ink/20",
};

function Spark({ data, status }: { data: number[]; status: Status }) {
  const max = Math.max(...data);
  const pts = data.map((v, i) => `${(i / (data.length - 1)) * 100},${30 - (v / max) * 26}`);
  const stroke = status === "incident" ? "#ff6b4a" : status === "attention" ? "#e0a800" : "#7b6cf0";
  return (
    <svg viewBox="0 0 100 32" preserveAspectRatio="none" className="h-9 w-full" aria-hidden>
      <polygon points={`0,32 ${pts.join(" ")} 100,32`} fill={stroke} opacity="0.12" />
      <polyline points={pts.join(" ")} fill="none" stroke={stroke} strokeWidth="1.6" vectorEffect="non-scaling-stroke" strokeLinejoin="round" />
    </svg>
  );
}

export function Board() {
  const [tab, setTab] = useState<(typeof TABS)[number]["id"]>("all");
  const shown = BOXES.filter((b) => tab === "all" || b.status === tab);
  return (
    <section className="mx-auto max-w-6xl px-5 pt-20 sm:px-8 sm:pt-24">
      <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
        <div>
          <h2 className="title text-[clamp(2rem,4vw,2.6rem)]">Your containers, at a glance.</h2>
          <p className="mt-2 text-[15.5px] text-muted">Every container on the host, discovered on its own. This is a demo host, right now.</p>
        </div>
        <a href="#product" className="inline-flex items-center gap-1.5 text-[14px] font-semibold text-ink hover:underline hover:underline-offset-4">
          See the product <ArrowUpRight className="size-4" />
        </a>
      </div>
      <div role="tablist" aria-label="Filter containers" className="mt-6 inline-flex flex-wrap gap-1 rounded-xl bg-soft p-1 text-[13.5px]">
        {TABS.map((t) => (
          <button
            key={t.id}
            role="tab"
            aria-selected={tab === t.id}
            onClick={() => setTab(t.id)}
            className={`rounded-lg px-3 py-1.5 font-medium transition-colors ${tab === t.id ? "bg-white text-ink shadow-sm" : "text-muted hover:text-ink"}`}
          >
            {t.label}
          </button>
        ))}
      </div>
      <ul className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {shown.map((b) => (
          <li key={b.name} className="group flex min-w-0 flex-col rounded-2xl border border-line bg-white p-5 transition-shadow hover:shadow-[0_10px_30px_rgb(25_21_54/0.07)]">
            <div className="flex items-center gap-3">
              <span className={`flex size-10 items-center justify-center rounded-xl font-mono text-[13px] font-bold ${b.tint}`}>{b.name.slice(0, 2)}</span>
              <span className="min-w-0">
                <span className="flex items-center gap-2 text-[15px] font-semibold">
                  {b.name}
                  {b.status === "incident" && <span className="size-2 animate-pulse-dot rounded-full bg-coral" role="img" aria-label="ongoing incident" />}
                </span>
                <span className="block truncate font-mono text-[12px] text-muted">{b.image}</span>
              </span>
            </div>
            <div className="mt-4 flex flex-wrap gap-1.5">
              {b.badges.map((x) => (
                <span key={x.text} className={`rounded-md px-2 py-0.5 text-[12px] font-medium ring-1 ring-inset ${TONE[x.tone]}`}>
                  {x.text}
                </span>
              ))}
            </div>
            <div className="mt-4">
              <Spark data={b.series} status={b.status} />
            </div>
            <p className="mt-3 truncate rounded-lg bg-soft px-3 py-2 font-mono text-[12px] text-ink-2" title={b.line}>
              {b.line}
            </p>
            <div className="mt-4 flex items-center gap-4 border-t border-line pt-3 text-[12.5px] text-muted">
              <span className="flex items-center gap-1.5">
                <Rows3 className="size-3.5" /> {b.rate}
              </span>
              <span className="flex items-center gap-1.5">
                <Clock className="size-3.5" /> {b.up}
              </span>
              <ArrowRight className="ml-auto size-4 text-ink-2 transition-transform group-hover:translate-x-0.5" />
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}
