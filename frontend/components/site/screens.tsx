"use client";

import Image from "next/image";
import { useState } from "react";

const SCREENS = [
  { id: "overview", label: "Overview", alt: "Log volume with deploy markers, every container as a honeycomb cell and an error heatmap", text: "Everything you run at a glance: volume, errors, deploys, and live CPU and memory." },
  { id: "live-logs", label: "Live logs", alt: "A merged live log stream of several containers", text: "All services in one stream. It stays smooth past a hundred thousand lines." },
  { id: "patterns", label: "Patterns", alt: "Log lines grouped into templates, sized by how often they occur", text: "Millions of lines fold into a few templates, so a new kind of error stands out." },
  { id: "anomalies", label: "Anomalies", alt: "A timeline of anomalies and incidents", text: "Spikes, new errors, silences, crash loops and out-of-memory kills, compared with what is normal at that hour." },
  { id: "alerts-builder", label: "Alerts", alt: "The alert rule builder with a preview over past data", text: "Write a rule as a search and see when it would have fired last week, before you save it." },
];

/** The real app, one screen at a time. */
export function Screens() {
  const [i, setI] = useState(0);
  const s = SCREENS[i]!;
  return (
    <div>
      <div className="relative aspect-[16/10] overflow-hidden rounded-xl bg-hull ring-1 ring-paper/12 sm:rounded-2xl">
        {SCREENS.map((x, n) => (
          <Image
            key={x.id}
            src={`/screenshots/${x.id}-dark.png`}
            alt={n === i ? x.alt : ""}
            aria-hidden={n !== i}
            fill
            sizes="(min-width: 1400px) 1330px, 96vw"
            className={`object-cover object-top transition-opacity duration-500 ${n === i ? "opacity-100" : "opacity-0"}`}
          />
        ))}
      </div>
      <div className="mt-6 grid gap-x-12 gap-y-4 lg:grid-cols-[1fr_26rem]">
        <div role="group" aria-label="Screens of the app" className="flex flex-wrap gap-x-7 gap-y-1">
          {SCREENS.map((x, n) => (
            <button
              key={x.id}
              aria-pressed={n === i}
              onClick={() => setI(n)}
              className={`self-start border-b-2 py-2 text-[16px] font-medium transition-colors ${n === i ? "border-honey text-paper" : "border-transparent text-dust hover:text-paper"}`}
            >
              {x.label}
            </button>
          ))}
        </div>
        <p className="text-[16px] leading-relaxed text-dust lg:min-h-[4.5rem] lg:pt-2">{s.text}</p>
      </div>
    </div>
  );
}
