import { History, Search } from "lucide-react";
import { forwardRef, useEffect, useImperativeHandle, useMemo, useRef, useState } from "react";
import { create } from "zustand";
import { persist } from "zustand/middleware";
import { Kbd } from "@/components/ui/kbd";
import type { Container, FieldStat, SavedSearch } from "@/lib/api/client";
import { completionAt, KNOWN_KEYS, LEVELS, quoteValue, tokenize, type Token } from "@/lib/query-syntax";
import { cn } from "@/lib/utils";

export const useQueryHistory = create<{ items: string[]; push: (q: string) => void; clear: () => void }>()(
  persist(
    (set, get) => ({
      items: [],
      push: (q) => {
        const t = q.trim();
        if (!t) return;
        set({ items: [t, ...get().items.filter((x) => x !== t)].slice(0, 20) });
      },
      clear: () => set({ items: [] }),
    }),
    { name: "tailbee-query-history" },
  ),
);

const TOKEN_CLASS: Record<Token["kind"], string> = {
  key: "text-accent",
  value: "text-info",
  phrase: "text-success",
  regex: "text-warn",
  negate: "text-error",
  text: "text-fg",
  space: "",
  error: "text-error underline decoration-wavy decoration-error/70 underline-offset-2",
};

interface Suggestion {
  label: string;
  insert: string;
  detail?: string;
}

function suggestionsFor(value: string, caret: number, containers: Container[], fields: FieldStat[]): { items: Suggestion[]; start: number; end: number } | null {
  const ctx = completionAt(value, caret);
  if (!ctx) return null;
  const p = ctx.prefix.toLowerCase();
  let items: Suggestion[] = [];
  if (ctx.type === "key") {
    if (p.length < 1 || p.startsWith("-") || p.startsWith('"') || p.startsWith("/")) return null;
    const keys = KNOWN_KEYS.map((k) => ({ label: `${k}:`, insert: `${k}:`, detail: "filter" }));
    const fieldKeys = fields.map((f) => ({ label: `${f.name}:`, insert: `${f.name}:`, detail: `field · ${f.count}` }));
    items = [...keys, ...fieldKeys].filter((s) => s.label.toLowerCase().startsWith(p) && s.label.toLowerCase() !== `${p}:`);
  } else {
    const uniq = (xs: (string | undefined)[]) => [...new Set(xs.filter((x): x is string => !!x))].sort();
    let values: { v: string; detail?: string }[] = [];
    switch (ctx.key) {
      case "level":
        values = [...LEVELS.map((v) => ({ v })), { v: ">=warn", detail: "warn and above" }, { v: ">=error", detail: "error and above" }];
        break;
      case "container":
        values = containers.filter((c) => c.state !== "removed").map((c) => ({ v: c.name, detail: c.image }));
        break;
      case "project":
        values = uniq(containers.map((c) => c.project)).map((v) => ({ v }));
        break;
      case "service":
        values = uniq(containers.map((c) => c.service)).map((v) => ({ v }));
        break;
      case "image":
        values = uniq(containers.map((c) => c.image)).map((v) => ({ v }));
        break;
      case "host":
        values = uniq(containers.map((c) => c.host)).map((v) => ({ v }));
        break;
      case "stream":
        values = [{ v: "stdout" }, { v: "stderr" }];
        break;
      case "since":
      case "until":
        values = ["15m", "1h", "6h", "24h", "7d"].map((v) => ({ v, detail: "ago" }));
        break;
      default:
        if (ctx.key.startsWith("field:")) {
          const f = fields.find((x) => x.name === ctx.key.slice(6));
          values = (f?.top ?? []).map((t) => ({ v: t.value, detail: String(t.count) }));
        }
    }
    items = values
      .filter((x) => x.v.toLowerCase().includes(p) && x.v.toLowerCase() !== p)
      .map((x) => ({ label: x.v, insert: quoteValue(x.v), ...(x.detail ? { detail: x.detail } : {}) }));
  }
  return items.length ? { items: items.slice(0, 12), start: ctx.start, end: ctx.end } : null;
}

export interface QueryBarHandle {
  focus: () => void;
}

interface Props {
  value: string;
  onChange: (v: string) => void;
  onSubmit: (v: string) => void;
  containers: Container[];
  fields: FieldStat[];
  saved: SavedSearch[];
  /** Server-side syntax error span. */
  error?: { pos: number; end: number; message: string } | null;
}

/** Search input with syntax highlighting, autocomplete and history. */
export const QueryBar = forwardRef<QueryBarHandle, Props>(function QueryBar({ value, onChange, onSubmit, containers, fields, saved, error }, ref) {
  const input = useRef<HTMLInputElement>(null);
  const overlay = useRef<HTMLDivElement>(null);
  const [caret, setCaret] = useState(0);
  const [focused, setFocused] = useState(false);
  const [active, setActive] = useState(0);
  const [dismissed, setDismissed] = useState(false);
  const history = useQueryHistory((s) => s.items);

  useImperativeHandle(ref, () => ({ focus: () => input.current?.focus() }), []);

  const tokens = useMemo(() => tokenize(value), [value]);
  const completion = useMemo(
    () => (focused && !dismissed && value ? suggestionsFor(value, caret, containers, fields) : null),
    [focused, dismissed, value, caret, containers, fields],
  );
  const showHistory = focused && !dismissed && !value && (history.length > 0 || saved.length > 0);
  const historyItems: Suggestion[] = useMemo(
    () => [
      ...saved.map((s) => ({ label: s.query, insert: s.query, detail: s.name })),
      ...history.filter((h) => !saved.some((s) => s.query === h)).map((h) => ({ label: h, insert: h, detail: "recent" })),
    ].slice(0, 12),
    [saved, history],
  );
  const list = completion?.items ?? (showHistory ? historyItems : []);

  useEffect(() => setActive(0), [completion?.start, completion?.items.length, showHistory]);

  const syncScroll = () => {
    if (overlay.current && input.current) overlay.current.style.transform = `translateX(${-input.current.scrollLeft}px)`;
  };

  const accept = (s: Suggestion) => {
    if (completion) {
      const next = value.slice(0, completion.start) + s.insert + value.slice(completion.end);
      const pos = completion.start + s.insert.length;
      const needsSpace = !s.insert.endsWith(":") && next[pos] !== " ";
      const final = needsSpace ? next.slice(0, pos) + " " + next.slice(pos) : next;
      onChange(final);
      requestAnimationFrame(() => {
        const c = pos + (needsSpace ? 1 : 0);
        input.current?.setSelectionRange(c, c);
        setCaret(c);
        syncScroll();
      });
    } else {
      onChange(s.insert);
      onSubmit(s.insert);
      setDismissed(true);
    }
  };

  const errorRange = error && error.end > error.pos ? error : null;

  return (
    <div className="relative">
      <div
        className={cn(
          "relative flex h-10 items-center overflow-hidden rounded-lg border bg-surface-1 transition-colors",
          focused ? "border-accent ring-2 ring-ring/30" : "border-border hover:border-border-strong",
          errorRange && "border-error/60",
        )}
      >
        <Search className="pointer-events-none absolute left-3 size-4 text-fg-subtle" />
        <div className="pointer-events-none absolute inset-y-0 left-9 right-20 overflow-hidden">
          <div ref={overlay} aria-hidden className="flex h-full items-center whitespace-pre font-mono text-[13px]">
            {tokens.map((t, i) => {
              const inError = errorRange && t.start < errorRange.end && t.end > errorRange.pos;
              return (
                <span key={i} className={cn(TOKEN_CLASS[t.kind], inError && "underline decoration-wavy decoration-error underline-offset-2")}>
                  {t.text}
                </span>
              );
            })}
          </div>
        </div>
        <input
          ref={input}
          value={value}
          spellCheck={false}
          autoComplete="off"
          aria-label="Search query"
          aria-autocomplete="list"
          aria-expanded={list.length > 0}
          aria-controls="query-suggestions"
          aria-invalid={!!errorRange}
          placeholder='level:error container:api "timeout" -healthz since:2h'
          onChange={(e) => {
            onChange(e.target.value);
            setCaret(e.target.selectionStart ?? e.target.value.length);
            setDismissed(false);
            syncScroll();
          }}
          onSelect={(e) => {
            setCaret(e.currentTarget.selectionStart ?? 0);
            syncScroll();
          }}
          onScroll={syncScroll}
          onFocus={() => {
            setFocused(true);
            setDismissed(false);
          }}
          onBlur={() => setTimeout(() => setFocused(false), 120)}
          onKeyDown={(e) => {
            if (list.length > 0 && !dismissed) {
              if (e.key === "ArrowDown") {
                e.preventDefault();
                setActive((a) => (a + 1) % list.length);
                return;
              }
              if (e.key === "ArrowUp") {
                e.preventDefault();
                setActive((a) => (a - 1 + list.length) % list.length);
                return;
              }
              if (e.key === "Tab" || (e.key === "Enter" && completion)) {
                e.preventDefault();
                accept(list[active]!);
                return;
              }
              if (e.key === "Escape") {
                e.preventDefault();
                setDismissed(true);
                return;
              }
            }
            if (e.key === "Enter") {
              e.preventDefault();
              setDismissed(true);
              onSubmit(value);
            }
            if (e.key === "Escape") input.current?.blur();
          }}
          className="h-full w-full bg-transparent pl-9 pr-20 font-mono text-[13px] text-transparent caret-fg selection:bg-accent-soft selection:text-transparent placeholder:font-sans placeholder:text-sm placeholder:text-fg-subtle focus:outline-none"
        />
        <div className="pointer-events-none absolute right-3 flex items-center gap-1">
          {!focused ? <Kbd>/</Kbd> : <Kbd>↵</Kbd>}
        </div>
      </div>
      {errorRange && <p className="mt-1 text-xs text-error">{errorRange.message}</p>}
      {list.length > 0 && !dismissed && (
        <ul
          id="query-suggestions"
          role="listbox"
          className="absolute left-0 right-0 top-11 z-30 max-h-80 overflow-y-auto rounded-lg border border-border bg-surface-1 p-1 shadow-pop animate-fade-in"
        >
          {!completion && (
            <li className="flex items-center gap-1.5 px-2 pb-1 pt-1 text-2xs font-medium uppercase tracking-wider text-fg-subtle">
              <History className="size-3" /> Saved & recent
            </li>
          )}
          {list.map((s, i) => (
            <li
              key={`${s.label}-${i}`}
              role="option"
              aria-selected={i === active}
              onMouseDown={(e) => {
                e.preventDefault();
                accept(s);
              }}
              onMouseEnter={() => setActive(i)}
              className={cn("flex h-8 cursor-default items-center gap-3 rounded-md px-2 font-mono text-xs", i === active && "bg-surface-2")}
            >
              <span className="min-w-0 flex-1 truncate">{s.label}</span>
              {s.detail && <span className="max-w-[40%] shrink-0 truncate font-sans text-fg-subtle">{s.detail}</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
});
