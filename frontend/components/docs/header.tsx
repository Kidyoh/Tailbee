"use client";

import { Menu, X } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { GITHUB_URL } from "@/lib/site";
import { GitHubIcon } from "../icons";
import { Mark } from "../logo";
import { SearchButton, SearchDialog } from "./search";
import { Sidebar } from "./sidebar";

export function DocsHeader() {
  const [open, setOpen] = useState(false);
  const path = usePathname();
  useEffect(() => setOpen(false), [path]);
  useEffect(() => {
    document.body.style.overflow = open ? "hidden" : "";
  }, [open]);
  return (
    <>
      <header className="sticky top-0 z-40 border-b border-line bg-white/85 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-[90rem] items-center gap-4 px-4 sm:px-6">
          <button type="button" className="-ml-1 flex size-9 items-center justify-center rounded-lg hover:bg-soft lg:hidden" aria-label="Open navigation" onClick={() => setOpen(true)}>
            <Menu className="size-5" />
          </button>
          <Link href="/docs" className="flex items-center gap-2">
            <Mark className="size-8" id="docs-nav" />
            <span className="text-[19px] font-semibold tracking-[-0.03em]">tailbee</span>
            <span className="rounded-full bg-lilac px-2 py-0.5 text-[12px] font-semibold text-violet-ink">docs</span>
          </Link>
          <div className="ml-6 hidden flex-1 md:block">
            <SearchButton />
          </div>
          <div className="ml-auto flex items-center gap-1.5 md:ml-0">
            <span className="md:hidden">
              <SearchButton compact />
            </span>
            <Link href="/" className="hidden rounded-full px-3 py-2 text-[14px] font-medium text-ink-2 hover:bg-soft sm:block">
              Home
            </Link>
            <a href={GITHUB_URL} aria-label="Tailbee on GitHub" className="flex size-9 items-center justify-center rounded-full text-ink-2 hover:bg-soft">
              <GitHubIcon className="size-[18px]" />
            </a>
            <Link href="/docs/quickstart" className="hidden rounded-full bg-yellow px-4 py-2 text-[13.5px] font-semibold text-ink hover:bg-yellow-2 sm:block">
              Install
            </Link>
          </div>
        </div>
      </header>
      <SearchDialog />
      {open && (
        <div className="fixed inset-0 z-50 lg:hidden" role="dialog" aria-modal="true" aria-label="Navigation">
          <div className="absolute inset-0 bg-ink/30 backdrop-blur-sm" onClick={() => setOpen(false)} />
          <div className="animate-in absolute inset-y-0 left-0 w-[min(20rem,86vw)] overflow-y-auto bg-white p-4 shadow-2xl">
            <div className="mb-5 flex items-center justify-between">
              <span className="flex items-center gap-2 font-semibold">
                <Mark className="size-7" id="docs-drawer" /> Docs
              </span>
              <button type="button" aria-label="Close navigation" className="flex size-9 items-center justify-center rounded-lg hover:bg-soft" onClick={() => setOpen(false)}>
                <X className="size-5" />
              </button>
            </div>
            <Sidebar onNavigate={() => setOpen(false)} />
          </div>
        </div>
      )}
    </>
  );
}
