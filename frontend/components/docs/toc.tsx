"use client";

import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

interface Item {
  id: string;
  text: string;
  depth: number;
}

/** "On this page": built from the rendered article's h2/h3, with scroll-spy. */
export function Toc() {
  const path = usePathname();
  const [items, setItems] = useState<Item[]>([]);
  const [active, setActive] = useState("");
  useEffect(() => {
    const hs = Array.from(document.querySelectorAll<HTMLElement>("#docs-article h2[id], #docs-article h3[id]"));
    setItems(hs.map((h) => ({ id: h.id, text: h.textContent ?? "", depth: h.tagName === "H3" ? 3 : 2 })));
    const io = new IntersectionObserver(
      (entries) => {
        const visible = entries.filter((e) => e.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);
        if (visible[0]) setActive(visible[0].target.id);
      },
      { rootMargin: "-80px 0px -65% 0px" },
    );
    hs.forEach((h) => io.observe(h));
    return () => io.disconnect();
  }, [path]);
  if (items.length < 2) return null;
  return (
    <nav aria-label="On this page" className="text-[13.5px]">
      <p className="mb-3 text-[11.5px] font-semibold uppercase tracking-[0.08em] text-muted">On this page</p>
      <ul className="flex flex-col gap-1 border-l border-line">
        {items.map((it) => (
          <li key={it.id}>
            <a
              href={`#${it.id}`}
              className={`-ml-px block border-l-2 py-1 transition-colors ${it.depth === 3 ? "pl-6" : "pl-3"} ${active === it.id ? "border-violet font-medium text-violet-ink" : "border-transparent text-muted hover:text-ink"}`}
            >
              {it.text}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}
