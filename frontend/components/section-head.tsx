import type { ReactNode } from "react";

/** Newspaper section banner: page number, section name between rules, and a title. */
export function SectionHead({ id, page, name, title, deck }: { id: string; page: string; name: string; title: ReactNode; deck?: ReactNode }) {
  return (
    <header id={id} className="scroll-mt-20">
      <div className="rule-thick flex items-center justify-between pt-2 font-sans text-[11px] uppercase tracking-[0.16em] text-ink-muted">
        <span className="font-semibold text-ink">{name}</span>
        <span>Page {page}</span>
      </div>
      <h2 className="mt-5 max-w-4xl font-display text-[2.6rem] leading-[0.95] tracking-[-0.015em] sm:text-[4rem]">{title}</h2>
      {deck && <p className="mt-4 max-w-3xl font-serif text-lg italic leading-snug text-ink-2 sm:text-xl">{deck}</p>}
    </header>
  );
}
