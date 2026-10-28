import type { ReactNode } from "react";

/** Testr-style section heading: a big two-line title, with the explanation set to the right. */
export function Heading({ title, children, className }: { title: ReactNode; children?: ReactNode; className?: string }) {
  return (
    <div className={`grid grid-cols-1 items-end gap-5 md:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] md:gap-12 ${className ?? ""}`}>
      <h2 className="title text-[clamp(2.3rem,5vw,3.5rem)]">{title}</h2>
      {children && <div className="max-w-md pb-1 text-[16px] leading-relaxed text-muted md:justify-self-end">{children}</div>}
    </div>
  );
}
