"use client";

import { Children, isValidElement, useEffect, useId, useState, type ReactNode } from "react";

const STORE = "tailbee-docs-tabs:";

/**
 * Tabs for MDX: <Tabs items={["Docker", "Compose"]}><Tab>…</Tab><Tab>…</Tab></Tabs>.
 * Tabs with the same `group` stay in sync across the page and remember the choice.
 */
export function Tabs({ items, group, children, defaultIndex = 0 }: { items: string[]; group?: string; children: ReactNode; defaultIndex?: number }) {
  const id = useId();
  const [i, setI] = useState(defaultIndex);
  useEffect(() => {
    if (!group) return;
    try {
      const saved = localStorage.getItem(STORE + group);
      const idx = saved ? items.indexOf(saved) : -1;
      if (idx >= 0) setI(idx);
    } catch {}
    const on = (e: Event) => {
      const d = (e as CustomEvent<{ group: string; label: string }>).detail;
      if (d.group === group) {
        const idx = items.indexOf(d.label);
        if (idx >= 0) setI(idx);
      }
    };
    window.addEventListener("docs-tabs", on);
    return () => window.removeEventListener("docs-tabs", on);
  }, [group, items]);
  const choose = (idx: number) => {
    setI(idx);
    if (!group) return;
    try {
      localStorage.setItem(STORE + group, items[idx]!);
    } catch {}
    window.dispatchEvent(new CustomEvent("docs-tabs", { detail: { group, label: items[idx] } }));
  };
  const panels = Children.toArray(children).filter(isValidElement);
  return (
    <div className="not-prose my-6 overflow-hidden rounded-2xl border border-line">
      <div role="tablist" className="flex gap-1 overflow-x-auto border-b border-line bg-soft px-2 pt-2 [scrollbar-width:none]">
        {items.map((label, idx) => (
          <button
            key={label}
            role="tab"
            id={`${id}-t${idx}`}
            aria-controls={`${id}-p${idx}`}
            aria-selected={i === idx}
            onClick={() => choose(idx)}
            className={`shrink-0 rounded-t-lg border-x border-t px-3.5 py-2 text-[13.5px] font-medium transition-colors ${i === idx ? "border-line bg-white text-ink" : "border-transparent text-muted hover:text-ink"}`}
            style={i === idx ? { marginBottom: -1 } : undefined}
          >
            {label}
          </button>
        ))}
      </div>
      {panels.map((p, idx) => (
        <div key={idx} role="tabpanel" id={`${id}-p${idx}`} aria-labelledby={`${id}-t${idx}`} hidden={i !== idx} className="docs-tab px-5 py-1">
          {p}
        </div>
      ))}
    </div>
  );
}

export function Tab({ children }: { children: ReactNode }) {
  return <>{children}</>;
}
