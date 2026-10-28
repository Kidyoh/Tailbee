"use client";

import { useEffect, useState } from "react";
import { GITHUB_URL } from "@/lib/site";
import { Mark } from "./logo";

export const SECTIONS = [
  { href: "#front", label: "Front page" },
  { href: "#inside", label: "Inside" },
  { href: "#plates", label: "Plates" },
  { href: "#chronicle", label: "Chronicle" },
  { href: "#ratings", label: "Ratings" },
  { href: "#classifieds", label: "Classifieds" },
  { href: "#letters", label: "Letters" },
];

function useUtc() {
  const [now, setNow] = useState<Date | null>(null);
  useEffect(() => {
    setNow(new Date());
    const id = setInterval(() => setNow(new Date()), 1000);
    return () => clearInterval(id);
  }, []);
  return now;
}

export function Masthead({ version }: { version: string | null }) {
  const now = useUtc();
  const [compact, setCompact] = useState(false);
  useEffect(() => {
    const on = () => setCompact(window.scrollY > 260);
    on();
    window.addEventListener("scroll", on, { passive: true });
    return () => window.removeEventListener("scroll", on);
  }, []);
  const date = now
    ? now.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long", year: "numeric", timeZone: "UTC" })
    : "Self-hosted edition";
  const time = now ? now.toISOString().slice(11, 19) + " UTC" : "";

  return (
    <>
      {/* condensed bar once the masthead scrolls away */}
      <div
        className={`fixed inset-x-0 top-0 z-50 border-b border-ink bg-paper/95 backdrop-blur-sm transition-transform duration-300 ${
          compact ? "translate-y-0" : "-translate-y-full"
        }`}
        aria-hidden={!compact}
      >
        <div className="mx-auto flex h-14 max-w-7xl items-center gap-6 px-4 sm:px-8">
          <a href="#top" className="flex items-center gap-2" tabIndex={compact ? 0 : -1}>
            <Mark className="size-6" id="bar" />
            <span className="font-display text-2xl leading-none">The Koozle Report</span>
          </a>
          <nav className="hidden flex-1 justify-center gap-5 lg:flex" aria-label="Sections">
            {SECTIONS.slice(1).map((s) => (
              <a key={s.href} href={s.href} tabIndex={compact ? 0 : -1} className="kicker text-ink-muted hover:text-ink">
                {s.label}
              </a>
            ))}
          </nav>
          <a href="#classifieds" tabIndex={compact ? 0 : -1} className="ml-auto bg-ink px-3.5 py-2 font-sans text-sm font-medium text-paper hover:bg-coral lg:ml-0">
            Get Koozle
          </a>
        </div>
      </div>

      <header id="top" className="mx-auto max-w-7xl px-4 pt-5 sm:px-8">
        <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 border-b border-ink pb-2 font-sans text-[11.5px] text-ink-muted">
          <span>Vol. II · No. {version ?? "2.1"}</span>
          <span className="hidden sm:inline">{date}</span>
          <span className="font-mono tabular-nums" suppressHydrationWarning>
            {time || "Late edition"}
          </span>
          <span>Free · 20 MB · Printed on your own server</span>
        </div>
        <div className="relative flex flex-col items-center py-6 text-center sm:py-8">
          <span className="absolute left-0 top-1/2 hidden -translate-y-1/2 border border-ink px-3 py-2 text-left font-sans text-[10.5px] uppercase leading-tight tracking-[0.12em] lg:block">
            Weather on prod
            <br />
            <span className="font-display text-xl normal-case tracking-normal">Calm, one spike</span>
          </span>
          <a href="#top" className="flex items-center gap-3 sm:gap-5" aria-label="The Koozle Report, home">
            <Mark className="size-10 sm:size-16" id="masthead" />
            <span className="font-display text-[2.9rem] leading-[0.9] tracking-[-0.01em] sm:text-[5.6rem] lg:text-[7.2rem]">The Koozle Report</span>
          </a>
          <p className="mt-3 font-serif text-[15px] italic text-ink-2 sm:text-lg">“All the logs that are fit to grep.”</p>
          <span className="absolute right-0 top-1/2 hidden -translate-y-1/2 border border-ink px-3 py-2 text-right font-sans text-[10.5px] uppercase leading-tight tracking-[0.12em] lg:block">
            Late edition
            <br />
            <span className="font-display text-xl normal-case tracking-normal">Docker · Self-hosted</span>
          </span>
        </div>
        <nav aria-label="Sections" className="rule-double border-b border-ink">
          <ul className="flex flex-wrap items-center justify-center gap-x-6 gap-y-1 py-2.5">
            {SECTIONS.map((s) => (
              <li key={s.href}>
                <a href={s.href} className="kicker text-ink-2 underline-offset-4 hover:text-coral-ink hover:underline">
                  {s.label}
                </a>
              </li>
            ))}
            <li>
              <a href={GITHUB_URL} className="kicker text-ink-2 underline-offset-4 hover:text-coral-ink hover:underline">
                Source ↗
              </a>
            </li>
          </ul>
        </nav>
      </header>
    </>
  );
}
