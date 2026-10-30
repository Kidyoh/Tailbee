"use client";

import { ArrowUpRight } from "lucide-react";
import { useEffect, useState } from "react";
import { GITHUB_URL } from "@/lib/site";
import { GitHubIcon } from "./icons";
import { LINKS } from "./links";
import { Mark } from "./logo";

/** The nav sits inside the hero card; once the hero scrolls away a floating pill takes over. */
export function Nav() {
  const [floating, setFloating] = useState(false);
  useEffect(() => {
    const on = () => setFloating(window.scrollY > 560);
    on();
    window.addEventListener("scroll", on, { passive: true });
    return () => window.removeEventListener("scroll", on);
  }, []);
  return (
    <>
      <header className="absolute inset-x-0 top-0 z-20 flex items-center justify-between gap-4 px-5 py-4 sm:px-7">
        <a href="#top" className="flex items-center gap-2 text-white" aria-label="Tailbee home">
          <Mark className="size-8 drop-shadow-sm" id="nav" />
          <span className="text-[20px] font-semibold tracking-[-0.03em]">tailbee</span>
        </a>
        <nav aria-label="Main" className="hidden items-center gap-7 text-[14px] font-medium text-white/95 lg:flex">
          {LINKS.map((l) => (
            <a key={l.href} href={l.href} className="hover:text-white hover:underline hover:underline-offset-4">
              {l.label}
            </a>
          ))}
        </nav>
        <div className="flex items-center gap-2">
          <a href={GITHUB_URL} aria-label="Tailbee on GitHub" className="hidden size-9 items-center justify-center rounded-full bg-white/90 text-ink shadow-sm hover:bg-white sm:inline-flex">
            <GitHubIcon className="size-4" />
          </a>
          <a href="#install" className="inline-flex items-center gap-1.5 rounded-full bg-white px-4 py-2 text-[13.5px] font-semibold text-ink shadow-sm hover:bg-yellow-soft">
            Install <ArrowUpRight className="size-3.5" />
          </a>
        </div>
      </header>
      <div
        className={`fixed inset-x-0 top-3 z-50 flex justify-center px-3 transition-all duration-300 ${floating ? "translate-y-0 opacity-100" : "pointer-events-none -translate-y-4 opacity-0"}`}
        {...(floating ? {} : { inert: true })}
      >
        <div className="flex w-full max-w-4xl items-center justify-between gap-4 rounded-full border border-line bg-white/90 py-1.5 pl-3 pr-1.5 shadow-[0_8px_30px_rgb(25_21_54/0.08)] backdrop-blur">
          <a href="#top" className="flex items-center gap-2" aria-label="Back to top">
            <Mark className="size-7" id="nav-f" />
            <span className="text-[17px] font-semibold tracking-[-0.03em]">tailbee</span>
          </a>
          <nav aria-label="Sections" className="hidden items-center gap-6 text-[13.5px] font-medium text-ink-2 md:flex">
            {LINKS.map((l) => (
              <a key={l.href} href={l.href} className="hover:text-ink">
                {l.label}
              </a>
            ))}
          </nav>
          <a href="#install" className="rounded-full bg-yellow px-4 py-2 text-[13.5px] font-semibold text-ink hover:bg-yellow-2">
            Install Tailbee
          </a>
        </div>
      </div>
    </>
  );
}
