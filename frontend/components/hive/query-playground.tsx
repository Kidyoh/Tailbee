"use client";

// Tailbee's search syntax over half an hour of sample logs, live as you type.
import { Search, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { highlights, LEVEL_COLOR, matches, parse, sampleHistory, type Line } from "./sim";

const EXAMPLES = [
  { q: "level:error", label: "Errors only" },
  { q: "container:api status:>=500", label: "API 5xx" },
  { q: '"connection" -db', label: "A phrase, not from db" },
  { q: "latency_ms:>800", label: "Slow requests" },
  { q: "level:>=warn container:worker", label: "Worker warnings" },
];

const BINS = 30;

function Highlight({ text, words }: { text: string; words: string[] }) {
  if (!words.length) return <>{text}</>;
  const re = new RegExp(`(${words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|")})`, "gi");
  return (
    <>
      {text.split(re).map((part, i) =>
        i % 2 ? (
          <mark key={i} className="rounded-sm bg-yellow/80 px-0.5 text-ink">
            {part}
          </mark>
        ) : (
          part
        ),
      )}
    </>
  );
}

export function QueryPlayground() {
  const [q, setQ] = useState("level:error");
  const [data, setData] = useState<Line[]>([]);
  const [now, setNow] = useState(0);
  useEffect(() => {
    const t = Date.now();
    setNow(t);
    setData(sampleHistory(t));
  }, []);

  const res = useMemo(() => {
    const start = performance.now();
    const { terms, error } = parse(q);
    const hits = error ? [] : data.filter((l) => matches(l, terms));
    const bins = Array.from({ length: BINS }, () => ({ all: 0, err: 0 }));
    for (const l of hits) {
      const b = Math.min(BINS - 1, Math.max(0, Math.floor(((l.ts - (now - 30 * 60_000)) / (30 * 60_000)) * BINS)));
      bins[b]!.all++;
      if (l.level === "error") bins[b]!.err++;
    }
    return { hits, bins, error, words: highlights(terms), ms: performance.now() - start };
  }, [q, data, now]);
  const max = Math.max(1, ...res.bins.map((b) => b.all));

  return (
    <div className="overflow-hidden rounded-3xl border border-line bg-white shadow-[0_24px_70px_rgb(140_100_0/0.14)]">
      <div className="border-b border-line p-4 sm:p-5">
        <label className="flex items-center gap-3 rounded-2xl border-2 border-ink/10 bg-soft px-4 py-3 transition-colors focus-within:border-violet">
          <Search className="size-5 shrink-0 text-muted" />
          <input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            spellCheck={false}
            aria-label="Search the sample logs"
            placeholder='level:error container:api "timeout"'
            className="min-w-0 flex-1 bg-transparent font-mono text-[15px] outline-none placeholder:text-muted/60"
          />
          {q && (
            <button onClick={() => setQ("")} aria-label="Clear" className="text-muted hover:text-ink">
              <X className="size-4" />
            </button>
          )}
        </label>
        <div className="mt-3 flex flex-wrap gap-2">
          {EXAMPLES.map((e) => (
            <button
              key={e.q}
              onClick={() => setQ(e.q)}
              className={`rounded-full border px-3 py-1 text-[12.5px] transition-colors ${q === e.q ? "border-violet bg-lilac text-violet-ink" : "border-line text-ink-2 hover:border-ink/30"}`}
              title={e.q}
            >
              {e.label}
            </button>
          ))}
        </div>
      </div>

      <div className="px-4 pt-4 sm:px-5">
        <div className="flex items-baseline justify-between text-[13px]">
          {res.error ? (
            <span className="text-coral-ink">{res.error}</span>
          ) : (
            <span>
              <b className="tabular-nums">{res.hits.length}</b> <span className="text-muted">of {data.length} lines · last 30 minutes</span>
            </span>
          )}
          <span className="font-mono text-[11.5px] text-muted">{res.ms < 1 ? "<1" : res.ms.toFixed(0)} ms</span>
        </div>
        <div className="mt-3 flex h-14 items-end gap-[3px]" aria-hidden>
          {res.bins.map((b, i) => (
            <div key={i} className="flex flex-1 flex-col justify-end overflow-hidden rounded-t-[3px] bg-soft" style={{ height: "100%" }}>
              <div className="w-full bg-[#ff9b80] transition-[height] duration-300" style={{ height: `${(b.err / max) * 100}%` }} />
              <div className="w-full bg-violet/70 transition-[height] duration-300" style={{ height: `${((b.all - b.err) / max) * 100}%` }} />
            </div>
          ))}
        </div>
        <div className="mt-1 flex justify-between font-mono text-[10.5px] text-muted">
          <span>30 min ago</span>
          <span>now</span>
        </div>
      </div>

      <ul className="mt-3 h-[260px] overflow-y-auto border-t border-line font-mono text-[12px]">
        {res.hits.slice(0, 60).map((l) => (
          <li key={l.id} className="flex gap-3 border-b border-line/60 px-4 py-1.5 sm:px-5">
            <span className="shrink-0 text-muted">{new Date(l.ts).toTimeString().slice(0, 8)}</span>
            <span className="w-14 shrink-0 text-violet">{l.svc}</span>
            <span className="w-10 shrink-0 uppercase" style={{ color: l.level === "warn" ? "#b07a00" : l.level === "info" ? "#2b6fd0" : LEVEL_COLOR[l.level] }}>
              {l.level}
            </span>
            <span className="min-w-0 truncate text-ink-2">
              <Highlight text={l.msg} words={res.words} />
            </span>
          </li>
        ))}
        {data.length > 0 && !res.error && res.hits.length === 0 && <li className="px-5 py-10 text-center font-sans text-muted">No lines match. Try one of the examples.</li>}
      </ul>
    </div>
  );
}
