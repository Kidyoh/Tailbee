"use client";

import { AlertCircle, CheckCircle2, CircleSlash, Filter as FilterIcon, Search } from "lucide-react";
import { useMemo, useState } from "react";
import { explain, matches, parse, QueryError, termMatches, type Entry, type Level, type Mode, type Term } from "@/lib/docs/query";

const NOW = new Date("2026-10-29T14:06:00Z");
const at = (hms: string) => new Date(`2026-10-29T${hms}Z`);
const base = { project: "demo-shop", host: "demo" } as const;

const ROWS: Entry[] = [
  { ...base, ts: at("12:01:12"), container: "worker", service: "worker", image: "tailbee-demo/worker:3.1.0", stream: "stdout", level: "info", message: "job completed job=send_confirmation duration_ms=84", fields: { job: "send_confirmation", duration_ms: "84" } },
  { ...base, ts: at("13:40:02"), container: "db", service: "db", image: "postgres:17", stream: "stderr", level: "info", message: "LOG: checkpoint complete: wrote 412 buffers (2.5%)", fields: {} },
  { ...base, ts: at("13:58:40"), container: "gateway", service: "gateway", image: "nginx:1.27", stream: "stdout", level: "info", message: '172.20.0.9 - - [29/Oct/2026:13:58:40 +0000] "GET /api/products HTTP/1.1" 200 1532 "-" "Mozilla/5.0" rt=0.018 uct=0.000 request_id=4b1c9e0a', requestId: "4b1c9e0a", fields: { rt: "0.018", uct: "0.000", request_id: "4b1c9e0a" } },
  { ...base, ts: at("13:59:05"), container: "api", service: "api", image: "tailbee-demo/api:2.4.9", stream: "stdout", level: "info", message: '{"level":"info","msg":"request completed","route":"/api/cart","status":200,"duration_ms":11,"request_id":"9f2d11c4"}', requestId: "9f2d11c4", fields: { level: "info", msg: "request completed", route: "/api/cart", status: "200", duration_ms: "11", request_id: "9f2d11c4" } },
  { ...base, ts: at("14:00:31"), container: "cache", service: "cache", image: "redis:7.4", stream: "stdout", level: "warn", message: "evicted 1,204 keys (allkeys-lru), used memory 91% of maxmemory", fields: {} },
  { ...base, ts: at("14:01:44"), container: "worker", service: "worker", image: "tailbee-demo/worker:3.1.0", stream: "stdout", level: "warn", message: "job slow job=capture_payment duration_ms=1240", fields: { job: "capture_payment", duration_ms: "1240" } },
  { ...base, ts: at("14:02:11"), container: "api", service: "api", image: "tailbee-demo/api:2.5.0-rc.3", stream: "stdout", level: "info", message: "starting api version=2.5.0-rc.3 listen=:8080", fields: { version: "2.5.0-rc.3", listen: ":8080" } },
  { ...base, ts: at("14:04:31"), container: "api", service: "api", image: "tailbee-demo/api:2.5.0-rc.3", stream: "stderr", level: "error", message: '{"level":"error","msg":"unhandled exception: assignment to entry in nil map","route":"/api/orders","status":500,"request_id":"77ac03be"}', requestId: "77ac03be", templateId: 42, fields: { level: "error", msg: "unhandled exception: assignment to entry in nil map", route: "/api/orders", status: "500" } },
  { ...base, ts: at("14:04:31"), container: "gateway", service: "gateway", image: "nginx:1.27", stream: "stdout", level: "error", message: '172.20.0.9 - - [29/Oct/2026:14:04:31 +0000] "POST /api/orders HTTP/1.1" 500 87 "-" "Mozilla/5.0" rt=0.012 uct=0.000 request_id=77ac03be', requestId: "77ac03be", fields: { rt: "0.012", uct: "0.000", request_id: "77ac03be" } },
  { ...base, ts: at("14:04:58"), container: "api", service: "api", image: "tailbee-demo/api:2.5.0-rc.3", stream: "stderr", level: "error", message: '{"level":"error","msg":"unhandled exception: assignment to entry in nil map","route":"/api/orders","status":500,"request_id":"c01e9a72"}', requestId: "c01e9a72", templateId: 42, fields: { level: "error", msg: "unhandled exception: assignment to entry in nil map", route: "/api/orders", status: "500" } },
  { ...base, ts: at("14:05:03"), container: "gateway", service: "gateway", image: "nginx:1.27", stream: "stderr", level: "error", message: '2026/10/29 14:05:03 [error] 29#29: *1187 upstream timed out (110: Connection timed out) while reading response header from upstream, request: "POST /api/orders HTTP/1.1"', fields: {} },
  { ...base, ts: at("14:05:09"), container: "db", service: "db", image: "postgres:17", stream: "stderr", level: "warn", message: "LOG: process 4711 still waiting for ShareLock after 1000.112 ms", fields: {} },
  { ...base, ts: at("14:05:12"), container: "worker", service: "worker", image: "tailbee-demo/worker:3.1.0", stream: "stderr", level: "fatal", message: "panic: runtime error: invalid memory address or nil pointer dereference", fields: {} },
  { ...base, ts: at("14:05:20"), container: "gateway", service: "gateway", image: "nginx:1.27", stream: "stdout", level: "info", message: '127.0.0.1 - - [29/Oct/2026:14:05:20 +0000] "GET /healthz HTTP/1.1" 200 2 "-" "docker-healthcheck" rt=0.000 uct=0.000', fields: { rt: "0.000", uct: "0.000" } },
  { ...base, ts: at("14:05:41"), container: "cache", service: "cache", image: "redis:7.4", stream: "stdout", level: "error", message: "OOM command not allowed when used memory > 'maxmemory'", fields: {} },
  { ...base, ts: at("14:05:55"), container: "api", service: "api", image: "tailbee-demo/api:2.5.0-rc.3", stream: "stdout", level: "debug", message: "cache miss key=cart:7731 fallback=db", fields: { key: "cart:7731", fallback: "db" } },
];

const EXAMPLES = [
  'level:error container:api "nil map"',
  "level:>=warn -container:gateway",
  "status:>=500 route:/api/orders*",
  "rt:>0.015",
  "request_id:77ac03be",
  "/time(d)?\\s*out/i -healthz",
  "image:*rc* since:10m",
  "job:capture_payment duration_ms:>1000",
  "time",
];

const LEVEL_CLS: Record<Level, string> = {
  fatal: "bg-coral text-white",
  error: "bg-peach text-coral-ink",
  warn: "bg-yellow-soft text-[#7a5800]",
  info: "bg-sky text-sky-ink",
  debug: "bg-soft text-muted",
  trace: "bg-soft text-muted",
  unknown: "bg-soft text-muted",
};

const KIND_CLS: Record<Term["kind"], string> = {
  filter: "bg-lilac text-violet-ink",
  text: "bg-mint text-mint-ink",
  regex: "bg-yellow-soft text-[#7a5800]",
  time: "bg-sky text-sky-ink",
};

export function QueryPlayground() {
  const [q, setQ] = useState('level:error container:api "nil map"');
  const [mode, setMode] = useState<Mode>("history");
  const result = useMemo(() => {
    try {
      return { query: parse(q, NOW), error: null };
    } catch (e) {
      if (e instanceof QueryError) return { query: null, error: e };
      throw e;
    }
  }, [q]);
  const hits = result.query ? ROWS.filter((r) => matches(result.query!, r, mode)) : [];

  return (
    <div className="not-prose my-8 overflow-hidden rounded-3xl border border-line bg-white shadow-[0_20px_50px_rgb(25_21_54/0.07)]">
      <div className="border-b border-line bg-lilac/60 p-4 sm:p-5">
        <div className="flex items-center gap-2 text-[13px] font-semibold text-violet-ink">
          <FilterIcon className="size-4" /> Query playground
          <span className="font-normal text-muted">· {ROWS.length} demo lines, &ldquo;now&rdquo; is 14:06 UTC</span>
        </div>
        <label className="mt-3 flex items-center gap-2 rounded-xl border border-line bg-white px-3 focus-within:border-violet focus-within:ring-2 focus-within:ring-violet/15">
          <Search className="size-4 text-muted" />
          <input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            aria-label="Query"
            className="h-11 min-w-0 flex-1 bg-transparent font-mono text-[14px] text-ink outline-none focus-visible:outline-none"
          />
        </label>
        {result.error && (
          <div className="mt-2 font-mono text-[12.5px]">
            <div className="whitespace-pre text-ink-2">
              {"  "}
              {q}
            </div>
            <div className="whitespace-pre text-coral-ink">
              {"  "}
              {" ".repeat(result.error.pos)}
              {"^".repeat(Math.max(1, result.error.end - result.error.pos))}
            </div>
            <p className="mt-1 flex items-center gap-1.5 font-sans text-[13px] font-medium text-coral-ink">
              <AlertCircle className="size-4" /> {result.error.message}
            </p>
          </div>
        )}
        <div className="mt-3 flex flex-wrap gap-1.5">
          {EXAMPLES.map((ex) => (
            <button
              key={ex}
              type="button"
              onClick={() => setQ(ex)}
              className={`rounded-full border px-2.5 py-1 font-mono text-[12px] transition-colors ${q === ex ? "border-violet bg-violet text-white" : "border-line bg-white text-ink-2 hover:border-violet/50"}`}
            >
              {ex}
            </button>
          ))}
        </div>
      </div>

      {result.query && result.query.terms.length > 0 && (
        <div className="border-b border-line px-4 py-3 sm:px-5">
          <p className="text-[12px] font-semibold uppercase tracking-wide text-muted">Tailbee reads this as · every term must hold</p>
          <ul className="mt-2 flex flex-col gap-1.5">
            {result.query.terms.map((t, i) => {
              const n = ROWS.filter((r) => termMatches(t, r, mode) !== ("negate" in t && t.negate)).length;
              return (
                <li key={i} className="flex flex-wrap items-center gap-2 text-[13.5px]">
                  <code className={`rounded-md px-1.5 py-0.5 font-mono text-[12.5px] ${KIND_CLS[t.kind]}`}>{q.slice(t.span[0], t.span[1])}</code>
                  <span className="text-ink-2">{explain(t)}</span>
                  <span className="ml-auto text-[12px] tabular-nums text-muted">{n} lines</span>
                </li>
              );
            })}
          </ul>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-3 px-4 pt-3 sm:px-5">
        <span className="flex items-center gap-1.5 text-[13.5px] font-semibold text-ink">
          {hits.length ? <CheckCircle2 className="size-4 text-mint-ink" /> : <CircleSlash className="size-4 text-muted" />}
          {result.error ? "Fix the query to see matches" : `${hits.length} of ${ROWS.length} lines match`}
        </span>
        <div role="radiogroup" aria-label="Where the query runs" className="ml-auto flex rounded-full bg-soft p-0.5 text-[12px]">
          {(["history", "live"] as const).map((m) => (
            <button
              key={m}
              type="button"
              role="radio"
              aria-checked={mode === m}
              onClick={() => setMode(m)}
              className={`rounded-full px-3 py-1 font-medium ${mode === m ? "bg-white text-ink shadow-sm" : "text-muted"}`}
              title={m === "history" ? "Stored search: words match whole words (or prefixes with *)" : "Live tail: text matches anywhere in the line"}
            >
              {m === "history" ? "Search history" : "Live tail"}
            </button>
          ))}
        </div>
      </div>
      <ul className="max-h-[22rem] overflow-y-auto px-2 py-2 sm:px-3">
        {ROWS.map((r, i) => {
          const hit = !!result.query && hits.includes(r);
          return (
            <li
              key={i}
              className={`grid grid-cols-[4.2rem_3.4rem_4.6rem_minmax(0,1fr)] items-baseline gap-2 rounded-lg px-2 py-1.5 font-mono text-[12px] transition-colors ${hit ? "bg-yellow-soft/70" : ""}`}
            >
              <span className="text-muted">{r.ts.toISOString().slice(11, 19)}</span>
              <span className={`rounded px-1 text-center text-[10.5px] font-bold uppercase ${hit ? LEVEL_CLS[r.level] : "bg-soft text-muted"}`}>{r.level}</span>
              <span className={`truncate ${hit ? "font-semibold text-ink" : "text-muted"}`}>{r.container}</span>
              <span className={`truncate ${hit ? "text-ink" : "text-muted line-through decoration-muted/40"}`} title={r.message}>
                {r.message}
              </span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
