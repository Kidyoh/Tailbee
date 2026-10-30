"use client";

import Image from "next/image";
import { useState } from "react";
import { Heading } from "./heading";

const SHOTS = [
  { id: "overview", label: "Overview", caption: "Volume with incident bands and deploy markers, the fleet honeycomb and the error heatmap." },
  { id: "incident", label: "Incident", caption: "One incident: what happened, where, the deploy before it and the lines behind it." },
  { id: "patterns", label: "Patterns", caption: "Every line clustered into a template, sized by volume, with what's new today." },
  { id: "anomalies", label: "Anomalies", caption: "Everything that left its baseline, with the value against what's normal." },
  { id: "alerts-builder", label: "Alert rules", caption: "Write a rule and see when it would have fired over the last seven days." },
  { id: "live-logs", label: "Live tail", caption: "Every container, live, with levels, fields and pause-on-scroll." },
  { id: "explore", label: "Explore", caption: "Search across all history with a histogram that follows your query." },
];

export function Product() {
  const [i, setI] = useState(0);
  const s = SHOTS[i]!;
  return (
    <section id="product" className="mx-auto max-w-6xl scroll-mt-24 px-5 pt-28 sm:px-8 sm:pt-36">
      <Heading
        title={
          <>
            The whole picture.
            <br /> In one tab.
          </>
        }
      >
        Dense where it matters, calm everywhere else. Fast on a phone, keyboard-first on a laptop. Shown here with demo data.
      </Heading>
      <div role="tablist" aria-label="Screens" className="mt-10 flex gap-1 overflow-x-auto rounded-full bg-soft p-1 text-[13.5px] [scrollbar-width:none] sm:inline-flex">
        {SHOTS.map((x, idx) => (
          <button
            key={x.id}
            role="tab"
            aria-selected={i === idx}
            onClick={() => setI(idx)}
            className={`shrink-0 rounded-full px-4 py-2 font-medium transition-colors ${i === idx ? "bg-white text-ink shadow-sm" : "text-muted hover:text-ink"}`}
          >
            {x.label}
          </button>
        ))}
      </div>
      <div className="mt-6 rounded-3xl bg-lilac p-2 sm:p-4">
        <div className="overflow-hidden rounded-2xl border border-[#d9d2ff] bg-white shadow-[0_24px_60px_rgb(74_47_214/0.14)]">
          <div className="flex items-center gap-1.5 border-b border-line px-4 py-2.5">
            <span className="size-2.5 rounded-full bg-[#ff6b4a]" />
            <span className="size-2.5 rounded-full bg-[#ffd43b]" />
            <span className="size-2.5 rounded-full bg-[#4fc36b]" />
            <span className="mx-auto rounded-md bg-soft px-3 py-0.5 font-mono text-[11.5px] text-muted">localhost:7070/{s.id === "overview" ? "" : s.id}</span>
          </div>
          <div className="relative aspect-[16/10] w-full bg-soft">
            {SHOTS.map((x, idx) => (
              <Image
                key={x.id}
                src={`/screenshots/${x.id}-light.png`}
                alt={`Tailbee ${x.label} screen`}
                fill
                sizes="(min-width: 1152px) 1100px, 100vw"
                className={`object-cover object-top transition-opacity duration-500 ${idx === i ? "opacity-100" : "opacity-0"}`}
              />
            ))}
          </div>
        </div>
      </div>
      <p className="mt-4 text-center text-[14px] text-muted" aria-live="polite">
        <span className="font-semibold text-ink">{s.label}.</span> {s.caption}
      </p>
    </section>
  );
}
