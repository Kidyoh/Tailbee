"use client";

import Image from "next/image";
import { useState } from "react";
import { SectionHead } from "./section-head";

const PLATES = [
  { id: "overview", title: "The overview", caption: "Volume with incident bands and deploy markers, the fleet honeycomb and the error heatmap." },
  { id: "incident", title: "An incident", caption: "What happened, how it spread, the order of events and the lines that matter." },
  { id: "anomalies", title: "Anomalies", caption: "One lane per container; anomalies that happened together become one incident." },
  { id: "patterns", title: "Patterns", caption: "Every line clustered into templates, sized by volume, coloured by level." },
  { id: "alerts-builder", title: "The rule builder", caption: "A draft rule replayed over seven days before it can page anyone." },
  { id: "explore", title: "Explore", caption: "Search with a brushable histogram and field distributions to click." },
  { id: "live-logs", title: "Live tail", caption: "Every container, live, with levels, JSON and request IDs that link services." },
] as const;

const ROMAN = ["I", "II", "III", "IV", "V", "VI", "VII"];

export function Plates() {
  const [i, setI] = useState(0);
  const [edition, setEdition] = useState<"light" | "dark">("light");
  const plate = PLATES[i]!;
  return (
    <section className="mx-auto max-w-7xl px-4 pt-20 sm:px-8">
      <SectionHead
        id="plates"
        page="B1"
        name="Photography"
        title={
          <>
            The product, <em>photographed</em> in the middle of an incident.
          </>
        }
        deck="Seven plates from a demo server. Dense where it matters, calm everywhere else — in a day and a night edition."
      />
      <div className="mt-10 grid grid-cols-1 gap-8 lg:grid-cols-[13rem_minmax(0,1fr)]">
        <div className="flex flex-col gap-4">
          <div role="tablist" aria-label="Plates" className="grid grid-cols-2 gap-x-4 sm:grid-cols-4 lg:grid-cols-1">
            {PLATES.map((p, idx) => (
                <button
                  key={p.id}
                  role="tab"
                  aria-selected={i === idx}
                  onClick={() => setI(idx)}
                  className={`flex w-full items-baseline gap-3 border-b border-ink/25 py-2 text-left transition-colors ${i === idx ? "text-ink" : "text-ink-muted hover:text-ink"}`}
                >
                  <span className={`w-8 font-display text-xl ${i === idx ? "text-coral-ink" : ""}`}>{ROMAN[idx]}.</span>
                  <span className={`font-serif text-[15px] ${i === idx ? "italic" : ""}`}>{p.title}</span>
                </button>
            ))}
          </div>
          <div className="flex border border-ink font-sans text-[12px]" role="group" aria-label="Edition">
            {(["light", "dark"] as const).map((e) => (
              <button
                key={e}
                aria-pressed={edition === e}
                onClick={() => setEdition(e)}
                className={`flex-1 py-2 uppercase tracking-[0.12em] ${edition === e ? "bg-ink text-paper" : "hover:bg-paper-2"}`}
              >
                {e === "light" ? "Day edition" : "Night edition"}
              </button>
            ))}
          </div>
        </div>
        <figure aria-label={`Plate ${ROMAN[i]}`}>
          <div className="relative border border-ink bg-paper-2 p-2 shadow-[8px_8px_0_rgb(23_20_15/0.9)] sm:p-3">
            <div className="relative aspect-[16/10] w-full overflow-hidden border border-ink/60 bg-paper-3">
              {PLATES.map((p, idx) =>
                (["light", "dark"] as const).map((e) => (
                  <Image
                    key={`${p.id}-${e}`}
                    src={`/screenshots/${p.id}-${e}.png`}
                    alt={`Koozle — ${p.title} (${e === "light" ? "day" : "night"} edition)`}
                    fill
                    sizes="(min-width: 1280px) 960px, 100vw"
                    className={`object-cover object-top transition-opacity duration-500 ${idx === i && e === edition ? "opacity-100" : "opacity-0"}`}
                    loading={idx === 0 && e === "light" ? "eager" : "lazy"}
                  />
                )),
              )}
            </div>
          </div>
          <figcaption className="mt-4 font-serif text-[15px] text-ink-2">
            <span className="font-sans text-[12px] font-semibold uppercase tracking-[0.14em] text-ink">Plate {ROMAN[i]}.</span> {plate.title}. {plate.caption}
          </figcaption>
        </figure>
      </div>
    </section>
  );
}
