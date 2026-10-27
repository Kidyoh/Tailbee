"use client";

import { Moon, Sun } from "lucide-react";
import Image from "next/image";
import { useState } from "react";

const SHOTS = [
  { id: "overview", label: "Overview", caption: "KPIs, volume with incident bands and deploy markers, fleet honeycomb and error heatmap." },
  { id: "anomalies", label: "Anomalies", caption: "One lane per container; incidents group the anomalies that happened together." },
  { id: "incident", label: "Incident", caption: "What happened, how it spread, the timeline of events, and the lines that matter." },
  { id: "patterns", label: "Patterns", caption: "Every line clustered into templates, sized by volume, coloured by level." },
  { id: "alerts-builder", label: "Alerts", caption: "The rule builder replays seven days so you know how often it would fire." },
  { id: "explore", label: "Explore", caption: "Search with a brushable histogram and field distributions you can click to filter." },
  { id: "live-logs", label: "Live tail", caption: "Every container, live, with levels, JSON and request IDs that link services." },
] as const;

export function Showcase() {
  const [active, setActive] = useState<(typeof SHOTS)[number]["id"]>("overview");
  const [theme, setTheme] = useState<"dark" | "light">("dark");
  const shot = SHOTS.find((s) => s.id === active)!;

  return (
    <div>
      <div className="flex flex-wrap items-center gap-3">
        <div role="tablist" aria-label="Product screens" className="flex flex-wrap gap-1 rounded-xl border border-line-soft bg-ink-2/70 p-1">
          {SHOTS.map((s) => (
            <button
              key={s.id}
              role="tab"
              aria-selected={active === s.id}
              aria-controls="showcase-panel"
              onClick={() => setActive(s.id)}
              className={`rounded-lg px-3 py-1.5 text-sm transition-colors ${active === s.id ? "bg-ink-3 text-fg shadow-sm" : "text-fg-muted hover:text-fg"}`}
            >
              {s.label}
            </button>
          ))}
        </div>
        <button
          onClick={() => setTheme((t) => (t === "dark" ? "light" : "dark"))}
          className="ml-auto inline-flex items-center gap-2 rounded-lg border border-line-soft px-3 py-1.5 text-sm text-fg-muted transition-colors hover:text-fg"
          aria-label={`Show the ${theme === "dark" ? "light" : "dark"} theme`}
        >
          {theme === "dark" ? <Sun className="size-4" /> : <Moon className="size-4" />}
          {theme === "dark" ? "Light" : "Dark"} theme
        </button>
      </div>

      <div id="showcase-panel" role="tabpanel" aria-label={shot.label}>
      <figure className="mt-6">
        <div className="ring-gradient overflow-hidden rounded-2xl bg-ink-2 shadow-[0_50px_140px_-50px_oklch(0.47_0.23_284/0.8)]">
          <div className="flex items-center gap-3 border-b border-line-soft px-4 py-2.5">
            <span className="flex gap-1.5" aria-hidden>
              <span className="size-2.5 rounded-full bg-line" />
              <span className="size-2.5 rounded-full bg-line" />
              <span className="size-2.5 rounded-full bg-line" />
            </span>
            <span className="mx-auto rounded-md bg-ink-3 px-12 py-1 font-mono text-[11px] text-fg-subtle">localhost:7070</span>
          </div>
          <div className="relative aspect-[16/10] w-full">
            {SHOTS.map((s) =>
              (["dark", "light"] as const).map((t) => (
                <Image
                  key={`${s.id}-${t}`}
                  src={`/screenshots/${s.id}-${t}.png`}
                  alt={`Koozle ${s.label} screen, ${t} theme`}
                  fill
                  sizes="(min-width: 1152px) 1104px, 100vw"
                  className={`object-cover object-top transition-opacity duration-500 ${s.id === active && t === theme ? "opacity-100" : "opacity-0"}`}
                  priority={s.id === "overview" && t === "dark"}
                  loading={s.id === "overview" && t === "dark" ? "eager" : "lazy"}
                />
              )),
            )}
          </div>
        </div>
        <figcaption className="mt-4 text-center text-sm text-fg-subtle">{shot.caption}</figcaption>
      </figure>
      </div>
    </div>
  );
}
