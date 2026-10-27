"use client";

import { Menu, X } from "lucide-react";
import { useEffect, useState } from "react";
import { GITHUB_URL } from "@/lib/site";
import { GitHubIcon } from "./icons";
import { Wordmark } from "./logo";

const LINKS = [
  { href: "#features", label: "Features" },
  { href: "#product", label: "Product" },
  { href: "#how", label: "How it works" },
  { href: "#install", label: "Install" },
  { href: "#faq", label: "FAQ" },
];

export function Nav() {
  const [scrolled, setScrolled] = useState(false);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const on = () => setScrolled(window.scrollY > 8);
    on();
    window.addEventListener("scroll", on, { passive: true });
    return () => window.removeEventListener("scroll", on);
  }, []);

  return (
    <header
      className={`fixed inset-x-0 top-0 z-50 transition-[background-color,border-color,backdrop-filter] duration-300 ${
        scrolled || open ? "border-b border-line-soft bg-ink/75 backdrop-blur-xl" : "border-b border-transparent"
      }`}
    >
      <nav aria-label="Main" className="mx-auto flex h-16 max-w-6xl items-center gap-8 px-4 sm:px-6">
        <a href="#top" aria-label="Koozle home" className="rounded-lg">
          <Wordmark id="nav" />
        </a>
        <ul className="hidden items-center gap-1 md:flex">
          {LINKS.map((l) => (
            <li key={l.href}>
              <a href={l.href} className="rounded-md px-3 py-2 text-sm text-fg-muted transition-colors hover:text-fg">
                {l.label}
              </a>
            </li>
          ))}
        </ul>
        <div className="ml-auto flex items-center gap-2">
          <a
            href={GITHUB_URL}
            className="hidden items-center gap-2 rounded-lg px-3 py-2 text-sm text-fg-muted transition-colors hover:text-fg sm:inline-flex"
          >
            <GitHubIcon className="size-4" />
            GitHub
          </a>
          <a
            href="#install"
            className="hidden rounded-lg bg-fg px-3.5 py-2 text-sm font-medium text-ink transition-transform hover:-translate-y-px sm:inline-flex"
          >
            Get Koozle
          </a>
          <button
            className="inline-flex size-10 items-center justify-center rounded-lg text-fg-muted hover:text-fg md:hidden"
            aria-label={open ? "Close menu" : "Open menu"}
            aria-expanded={open}
            onClick={() => setOpen((o) => !o)}
          >
            {open ? <X className="size-5" /> : <Menu className="size-5" />}
          </button>
        </div>
      </nav>
      {open && (
        <ul className="border-t border-line-soft px-4 pb-4 pt-2 md:hidden">
          {[...LINKS, { href: GITHUB_URL, label: "GitHub" }].map((l) => (
            <li key={l.href}>
              <a href={l.href} onClick={() => setOpen(false)} className="block rounded-md px-2 py-3 text-base text-fg-muted hover:text-fg">
                {l.label}
              </a>
            </li>
          ))}
        </ul>
      )}
    </header>
  );
}
