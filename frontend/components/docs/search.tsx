"use client";

import { CornerDownLeft, FileText, Hash, Search as SearchIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { SearchEntry } from "@/lib/docs/search-index";

let cache: Promise<SearchEntry[]> | null = null;
const load = () => (cache ??= fetch("/docs/search.json").then((r) => r.json() as Promise<SearchEntry[]>));

/** Ranks by how many terms match (all of them first), then by where they match. */
function score(e: SearchEntry, terms: string[]): number {
  const h = e.heading.toLowerCase();
  const pg = e.page.toLowerCase();
  const t = e.text.toLowerCase();
  let s = 0;
  let hits = 0;
  for (const term of terms) {
    if (h.includes(term)) s += h.startsWith(term) ? 12 : 8;
    else if (pg.includes(term)) s += 5;
    else if (t.includes(term)) s += 2;
    else continue;
    hits++;
  }
  if (!hits || (terms.length > 1 && hits * 2 < terms.length)) return 0;
  return hits * 100 + s;
}

function snippet(text: string, terms: string[]): string {
  const lower = text.toLowerCase();
  const found = terms.map((t) => lower.indexOf(t)).filter((i) => i >= 0);
  const at = found.length ? Math.min(...found) : 0;
  const start = Math.max(0, at - 50);
  return (start > 0 ? "…" : "") + text.slice(start, start + 150) + (start + 150 < text.length ? "…" : "");
}

function Mark({ text, terms }: { text: string; terms: string[] }) {
  if (!terms.length) return <>{text}</>;
  const re = new RegExp(`(${terms.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|")})`, "gi");
  return (
    <>
      {text.split(re).map((part, i) =>
        i % 2 ? (
          <mark key={i} className="rounded bg-yellow/60 px-0.5 text-ink">
            {part}
          </mark>
        ) : (
          part
        ),
      )}
    </>
  );
}

const OPEN = "docs-search-open";

/** A button that opens the docs search (the dialog itself is mounted once, by SearchDialog). */
export function SearchButton({ compact = false }: { compact?: boolean }) {
  const [mac, setMac] = useState(true);
  useEffect(() => setMac(/Mac|iPhone|iPad/.test(navigator.platform)), []);
  return (
    <button
      type="button"
      onClick={() => window.dispatchEvent(new Event(OPEN))}
      className={`flex items-center gap-2 rounded-full border border-line bg-soft text-[13.5px] text-muted transition-colors hover:border-[#cfc6ff] hover:text-ink ${compact ? "size-9 justify-center" : "h-9 w-full max-w-xs px-3.5"}`}
      {...(compact ? { "aria-label": "Search docs" } : {})}
    >
      <SearchIcon className="size-4 shrink-0" />
      {!compact && (
        <>
          <span className="flex-1 text-left">Search docs…</span>
          <kbd className="rounded border border-line bg-white px-1.5 font-mono text-[11px]">{mac ? "⌘" : "Ctrl"} K</kbd>
        </>
      )}
    </button>
  );
}

/** ⌘K / Ctrl-K (or /) docs search over every page section and API endpoint. */
export function SearchDialog() {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const [index, setIndex] = useState<SearchEntry[]>([]);
  const [sel, setSel] = useState(0);
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const typing = e.target instanceof HTMLElement && (e.target.isContentEditable || /INPUT|TEXTAREA|SELECT/.test(e.target.tagName));
      if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing)) {
        e.preventDefault();
        setOpen(true);
      }
    };
    const show = () => setOpen(true);
    window.addEventListener("keydown", on);
    window.addEventListener(OPEN, show);
    return () => {
      window.removeEventListener("keydown", on);
      window.removeEventListener(OPEN, show);
    };
  }, []);

  useEffect(() => {
    if (!open) return;
    void load().then(setIndex);
    setTimeout(() => input.current?.focus(), 10);
  }, [open]);

  const terms = useMemo(() => q.toLowerCase().split(/\s+/).filter(Boolean), [q]);
  const results = useMemo(() => {
    if (!terms.length) return [];
    return index
      .map((e) => ({ e, s: score(e, terms) }))
      .filter((r) => r.s > 0)
      .sort((a, b) => b.s - a.s)
      .slice(0, 12)
      .map((r) => r.e);
  }, [index, terms]);
  useEffect(() => setSel(0), [q]);

  const go = useCallback(
    (e: SearchEntry) => {
      setOpen(false);
      setQ("");
      router.push(e.href);
    },
    [router],
  );

  return (
    <>
      {open && (
        <div className="fixed inset-0 z-[60] flex items-start justify-center bg-ink/30 px-3 pt-[12vh] backdrop-blur-sm" onMouseDown={() => setOpen(false)}>
          <div
            role="dialog"
            aria-modal="true"
            aria-label="Search docs"
            className="animate-in w-full max-w-xl overflow-hidden rounded-2xl border border-line bg-white shadow-[0_30px_80px_rgb(25_21_54/0.25)]"
            onMouseDown={(e) => e.stopPropagation()}
          >
            <div className="flex items-center gap-3 border-b border-line px-4">
              <SearchIcon className="size-5 text-muted" />
              <input
                ref={input}
                value={q}
                onChange={(e) => setQ(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Escape") setOpen(false);
                  else if (e.key === "ArrowDown") {
                    e.preventDefault();
                    setSel((s) => Math.min(results.length - 1, s + 1));
                  } else if (e.key === "ArrowUp") {
                    e.preventDefault();
                    setSel((s) => Math.max(0, s - 1));
                  } else if (e.key === "Enter" && results[sel]) go(results[sel]);
                }}
                placeholder="Search the docs: retention, webhook, level:…"
                className="h-14 flex-1 bg-transparent text-[16px] text-ink outline-none placeholder:text-muted"
                aria-label="Search query"
              />
              <kbd className="rounded border border-line px-1.5 font-mono text-[11px] text-muted">Esc</kbd>
            </div>
            <ul className="max-h-[55vh] overflow-y-auto p-2" role="listbox">
              {terms.length === 0 && <li className="px-3 py-8 text-center text-[14px] text-muted">Type to search every page and API endpoint.</li>}
              {terms.length > 0 && results.length === 0 && <li className="px-3 py-8 text-center text-[14px] text-muted">Nothing found for &ldquo;{q}&rdquo;.</li>}
              {results.map((r, i) => (
                <li key={r.href + i} role="option" aria-selected={i === sel}>
                  <button
                    type="button"
                    onMouseEnter={() => setSel(i)}
                    onClick={() => go(r)}
                    className={`flex w-full items-start gap-3 rounded-xl px-3 py-2.5 text-left ${i === sel ? "bg-lilac" : ""}`}
                  >
                    {r.heading ? <Hash className="mt-0.5 size-4 shrink-0 text-violet-ink" /> : <FileText className="mt-0.5 size-4 shrink-0 text-violet-ink" />}
                    <span className="min-w-0 flex-1">
                      <span className="block text-[14.5px] font-semibold text-ink">
                        <Mark text={r.heading || r.page} terms={terms} />
                      </span>
                      <span className="block text-[12px] text-muted">{r.heading ? r.page : "Page"}</span>
                      {r.text && (
                        <span className="mt-0.5 line-clamp-2 block text-[13px] text-ink-2">
                          <Mark text={snippet(r.text, terms)} terms={terms} />
                        </span>
                      )}
                    </span>
                    {i === sel && <CornerDownLeft className="mt-1 size-4 shrink-0 text-muted" />}
                  </button>
                </li>
              ))}
            </ul>
          </div>
        </div>
      )}
    </>
  );
}
