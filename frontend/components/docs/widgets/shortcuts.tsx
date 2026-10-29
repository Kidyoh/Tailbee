"use client";

import { useEffect, useRef, useState } from "react";

const SHORTCUTS: { keys: string[]; label: string; seq?: boolean }[] = [
  { keys: ["Mod", "K"], label: "Command palette" },
  { keys: ["/"], label: "Focus search" },
  { keys: ["G", "O"], label: "Go to overview", seq: true },
  { keys: ["G", "L"], label: "Go to live logs", seq: true },
  { keys: ["G", "E"], label: "Go to explore", seq: true },
  { keys: ["G", "P"], label: "Go to patterns", seq: true },
  { keys: ["G", "A"], label: "Go to anomalies", seq: true },
  { keys: ["G", "R"], label: "Go to alert rules", seq: true },
  { keys: ["["], label: "Toggle sidebar" },
  { keys: ["T"], label: "Toggle theme" },
  { keys: ["Space"], label: "Pause / resume live tail" },
  { keys: ["End"], label: "Jump to live" },
  { keys: ["?"], label: "Show the shortcut sheet" },
];

/** The shortcut sheet; try the keys on this page and the matching row lights up. */
export function Shortcuts() {
  const [mac, setMac] = useState(true);
  const [hit, setHit] = useState<string | null>(null);
  const pendingG = useRef(0);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    setMac(/Mac|iPhone|iPad/.test(navigator.platform));
    const flash = (label: string) => {
      setHit(label);
      setTimeout(() => setHit((h) => (h === label ? null : h)), 900);
    };
    const on = (e: KeyboardEvent) => {
      if (!box.current?.matches(":hover") && document.activeElement !== box.current) return;
      const k = e.key.length === 1 ? e.key.toUpperCase() : e.key;
      if (k === "K" && (e.metaKey || e.ctrlKey)) return; // leave ⌘K to the docs search
      if (Date.now() - pendingG.current < 1200) {
        const s = SHORTCUTS.find((x) => x.seq && x.keys[1] === k);
        pendingG.current = 0;
        if (s) {
          e.preventDefault();
          flash(s.label);
          return;
        }
      }
      if (k === "G") {
        pendingG.current = Date.now();
        return;
      }
      const name = k === " " ? "Space" : k;
      const s = SHORTCUTS.find((x) => !x.seq && x.keys.length === 1 && x.keys[0] === name);
      if (s) {
        e.preventDefault();
        flash(s.label);
      }
    };
    window.addEventListener("keydown", on);
    return () => window.removeEventListener("keydown", on);
  }, []);
  return (
    <div ref={box} tabIndex={0} className="not-prose my-6 rounded-2xl border border-line p-2 outline-none focus-visible:ring-2 focus-visible:ring-violet/30">
      <p className="px-3 pb-2 pt-1 text-[12.5px] text-muted">Hover here (or focus it) and press a shortcut to try it.</p>
      <ul className="divide-y divide-line">
        {SHORTCUTS.map((s) => (
          <li key={s.label} className={`flex items-center justify-between rounded-lg px-3 py-2 text-[14px] transition-colors ${hit === s.label ? "bg-yellow-soft" : ""}`}>
            <span className="text-ink-2">{s.label}</span>
            <span className="flex items-center gap-1">
              {s.keys.map((k, i) => (
                <span key={i} className="flex items-center gap-1">
                  {s.seq && i > 0 && <span className="text-[11px] text-muted">then</span>}
                  <kbd className={`inline-flex min-w-7 items-center justify-center rounded-md border border-b-2 px-1.5 py-0.5 font-mono text-[12px] font-semibold ${hit === s.label ? "border-[#e0b400] bg-yellow text-ink" : "border-line bg-white text-ink"}`}>
                    {k === "Mod" ? (mac ? "⌘" : "Ctrl") : k}
                  </kbd>
                </span>
              ))}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}
