"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { DOCS } from "@/lib/docs/nav";

export function Sidebar({ onNavigate }: { onNavigate?: () => void }) {
  const path = usePathname().replace(/\/$/, "") || "/docs";
  return (
    <nav aria-label="Docs" className="flex flex-col gap-7 pb-10 text-[14px]">
      {DOCS.map((s) => (
        <div key={s.title}>
          <p className="mb-2 px-3 text-[11.5px] font-semibold uppercase tracking-[0.08em] text-muted">{s.title}</p>
          <ul className="flex flex-col gap-0.5">
            {s.pages.map((p) => {
              const active = p.href === path;
              return (
                <li key={p.href}>
                  <Link
                    href={p.href}
                    onClick={onNavigate}
                    aria-current={active ? "page" : undefined}
                    className={`block rounded-lg px-3 py-1.5 transition-colors ${active ? "bg-lilac font-semibold text-violet-ink" : "text-ink-2 hover:bg-soft hover:text-ink"}`}
                  >
                    {p.title}
                  </Link>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </nav>
  );
}
