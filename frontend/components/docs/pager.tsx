"use client";

import { ArrowLeft, ArrowRight, Pencil } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { ALL_PAGES, findPage } from "@/lib/docs/nav";
import { GITHUB_URL } from "@/lib/site";

export function Crumb() {
  const hit = findPage(usePathname());
  if (!hit) return null;
  return <p className="mb-3 text-[13px] font-semibold text-violet-ink">{hit.section.title}</p>;
}

export function Pager() {
  const hit = findPage(usePathname());
  if (!hit) return null;
  const prev = ALL_PAGES[hit.index - 1];
  const next = ALL_PAGES[hit.index + 1];
  return (
    <div className="mt-16">
      {hit.page.file && (
        <a href={`${GITHUB_URL}/edit/main/${hit.page.file}`} className="inline-flex items-center gap-1.5 text-[13.5px] text-muted hover:text-ink">
          <Pencil className="size-3.5" /> Edit this page on GitHub
        </a>
      )}
      <div className="mt-5 grid grid-cols-1 gap-3 border-t border-line pt-6 sm:grid-cols-2">
        {prev ? (
          <Link href={prev.href} className="group rounded-2xl border border-line p-4 hover:border-[#cfc6ff] hover:bg-lilac/40">
            <span className="flex items-center gap-1.5 text-[12.5px] text-muted">
              <ArrowLeft className="size-3.5 transition-transform group-hover:-translate-x-0.5" /> Previous
            </span>
            <span className="mt-1 block font-semibold text-ink">{prev.title}</span>
          </Link>
        ) : (
          <span />
        )}
        {next && (
          <Link href={next.href} className="group rounded-2xl border border-line p-4 text-right hover:border-[#cfc6ff] hover:bg-lilac/40">
            <span className="flex items-center justify-end gap-1.5 text-[12.5px] text-muted">
              Next <ArrowRight className="size-3.5 transition-transform group-hover:translate-x-0.5" />
            </span>
            <span className="mt-1 block font-semibold text-ink">{next.title}</span>
          </Link>
        )}
      </div>
    </div>
  );
}
