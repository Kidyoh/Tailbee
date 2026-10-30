"use client";

import { ArrowDown, ArrowRight } from "lucide-react";
import { useState } from "react";

const NODES = {
  docker: { title: "Docker socket", text: "Tailbee follows Docker's event stream and attaches a reader to every container as it starts, resuming from a checkpoint after a restart. It only makes read calls." },
  demo: { title: "Demo simulator", text: "Generates a five-service shop's logs and container events, including one scripted incident per period. Off unless you enable demo mode." },
  ingest: { title: "Ingest pipeline", text: "Strips ANSI codes, parses JSON and logfmt fields, detects the level and a request ID, then writes lines in batches. Readers apply backpressure: they lag, never drop." },
  templates: { title: "Template miner", text: "A Drain-style miner per container and level clusters every line into a template as it arrives, masking numbers, IPs, UUIDs and IDs." },
  anomaly: { title: "Anomaly engine", text: "Works on per-minute aggregates in event time: learned baselines per container and template catch spikes, new patterns, silence, restart loops, OOM kills and crashes." },
  incidents: { title: "Incidents & alerts", text: "Anomalies close together become one incident with a timeline. The alert manager evaluates query rules every 30 s and sends notifications with cooldowns and grouping." },
  store: { title: "SQLite store", text: "One file per UTC day (logs plus a full-text index) and meta.db for sources, rollups, templates, anomalies, incidents, alert rules and accounts. Pure Go, no CGO." },
  hub: { title: "Live hub", text: "Fans new lines out to live-tail subscribers over Server-Sent Events. A slow browser is told how many lines it missed; they stay searchable." },
  api: { title: "REST API + web UI", text: "Everything the UI does is a REST endpoint under /api/v1 with an OpenAPI description, plus SSE streams. The React UI is embedded in the binary." },
} as const;
type Id = keyof typeof NODES;

function Node({ id, sel, onSel, tint }: { id: Id; sel: Id; onSel: (id: Id) => void; tint: string }) {
  return (
    <button
      type="button"
      onClick={() => onSel(id)}
      onMouseEnter={() => onSel(id)}
      aria-pressed={sel === id}
      className={`w-full rounded-xl border px-3 py-2.5 text-left text-[13.5px] font-semibold transition-all ${sel === id ? "border-violet bg-white text-ink shadow-[0_6px_20px_rgb(91_61_245/0.18)] ring-2 ring-violet/20" : `border-line text-ink-2 ${tint} hover:border-violet/40`}`}
    >
      {NODES[id].title}
    </button>
  );
}

const Arrow = () => (
  <span className="flex items-center justify-center text-muted">
    <ArrowDown className="size-4 md:hidden" />
    <ArrowRight className="hidden size-4 md:block" />
  </span>
);

export function Architecture() {
  const [sel, setSel] = useState<Id>("ingest");
  return (
    <div className="not-prose my-8 rounded-3xl border border-line bg-soft/60 p-4 sm:p-6">
      <div className="grid grid-cols-1 items-center gap-2 md:grid-cols-[1fr_auto_1.1fr_auto_1fr]">
        <div className="flex flex-col gap-2">
          <Node id="docker" sel={sel} onSel={setSel} tint="bg-sky" />
          <Node id="demo" sel={sel} onSel={setSel} tint="bg-sky" />
        </div>
        <Arrow />
        <div className="flex flex-col gap-2 rounded-2xl border border-dashed border-[#cfc6ff] p-2">
          <Node id="ingest" sel={sel} onSel={setSel} tint="bg-lilac" />
          <div className="grid grid-cols-2 gap-2">
            <Node id="templates" sel={sel} onSel={setSel} tint="bg-lilac" />
            <Node id="anomaly" sel={sel} onSel={setSel} tint="bg-lilac" />
          </div>
          <Node id="incidents" sel={sel} onSel={setSel} tint="bg-peach" />
        </div>
        <Arrow />
        <div className="flex flex-col gap-2">
          <Node id="store" sel={sel} onSel={setSel} tint="bg-mint" />
          <Node id="hub" sel={sel} onSel={setSel} tint="bg-mint" />
          <Node id="api" sel={sel} onSel={setSel} tint="bg-yellow-soft" />
        </div>
      </div>
      <div className="mt-4 rounded-2xl bg-white p-4" aria-live="polite">
        <p className="text-[14.5px] font-semibold text-ink">{NODES[sel].title}</p>
        <p className="mt-1 text-[14px] leading-relaxed text-ink-2">{NODES[sel].text}</p>
      </div>
    </div>
  );
}
