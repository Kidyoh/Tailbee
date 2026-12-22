"use client";

// What Tailbee prints for each way of using it, replayed line by line.
import { useEffect, useRef, useState } from "react";

type Out = { t: string; tone?: "bee" | "bad" | "dim" };
const WAYS: { id: string; label: string; cmd: string; out: Out[]; note: string }[] = [
  {
    id: "run",
    label: "Any command",
    cmd: "tailbee run npm run dev",
    out: [
      { t: "⬢ shop-dev is in Tailbee: http://127.0.0.1:7070/open?code=…", tone: "bee" },
      { t: "listening on :3000" },
      { t: "GET /cart 200 12ms" },
      { t: "TypeError: cart is undefined", tone: "bad" },
      { t: "    at checkout (server.js:12:5)", tone: "bad" },
      { t: "⬢ shop-dev exited with code 1. What happened: http://127.0.0.1:7070/open?code=…", tone: "bee" },
    ],
    note: "Your app runs exactly as before. The link opens its logs already signed in, and they are still there after a crash.",
  },
  {
    id: "all",
    label: "Docker and PM2",
    cmd: "tailbee",
    out: [
      { t: "⬢ Tailbee", tone: "bee" },
      { t: "" },
      { t: "Open      http://127.0.0.1:7070" },
      { t: "Docker    6 containers" },
      { t: "PM2       2 apps" },
      { t: "Ctrl+C stops Tailbee", tone: "dim" },
    ],
    note: "Every container and PM2 app on the machine is found by itself, with restarts and crashes as events.",
  },
  {
    id: "files",
    label: "Log files",
    cmd: "tailbee follow '/var/log/nginx/*.log'",
    out: [
      { t: "⬢ following 2 files in Tailbee: http://127.0.0.1:7070/open?code=…", tone: "bee" },
      { t: 'nginx-access │ "GET /api/cart HTTP/1.1" 200 1647' },
      { t: 'nginx-access │ "POST /api/orders HTTP/1.1" 502 157' },
      { t: "nginx-error │ connect() failed (111: Connection refused)", tone: "bad" },
    ],
    note: "Like tail -f with a memory. New files are picked up and rotation is handled.",
  },
  {
    id: "server",
    label: "A server",
    cmd: "sudo tailbee setup",
    out: [
      { t: "Three questions: admin password, your domain, how it runs", tone: "dim" },
      { t: "✔ logs.example.com points here" },
      { t: "✔ Tailbee is running" },
      { t: "✔ HTTPS works: certificate issued for logs.example.com" },
    ],
    note: "Add more servers or a Kubernetes cluster with one line each. They dial out, so there are no ports to open.",
  },
];
const TONE = { bee: "text-honey", bad: "text-ember", dim: "text-dust" };

export function RunDemo() {
  const [way, setWay] = useState(WAYS[0]!);
  const [typed, setTyped] = useState(way.cmd.length);
  const [lines, setLines] = useState(way.out.length);
  const box = useRef<HTMLDivElement>(null);
  const [seen, setSeen] = useState(false);

  useEffect(() => {
    const o = new IntersectionObserver(([e]) => e!.isIntersecting && (setSeen(true), o.disconnect()), { threshold: 0.5 });
    o.observe(box.current!);
    return () => o.disconnect();
  }, []);

  useEffect(() => {
    if (!seen || matchMedia("(prefers-reduced-motion: reduce)").matches) {
      setTyped(way.cmd.length);
      setLines(way.out.length);
      return;
    }
    // By the clock, not by counting steps, so a busy page skips ahead instead of lagging.
    const typing = 250 + way.cmd.length * 34;
    let at = typing;
    const due = way.out.map((o) => (at += o.tone === "bad" ? 750 : 300));
    const start = performance.now();
    setTyped(0);
    setLines(0);
    const t = setInterval(() => {
      const ms = performance.now() - start;
      setTyped(Math.min(way.cmd.length, Math.max(0, Math.floor((ms - 250) / 34))));
      setLines(due.filter((d) => d <= ms).length);
      if (ms > at) clearInterval(t);
    }, 34);
    return () => clearInterval(t);
  }, [way, seen]);

  return (
    <div ref={box}>
      <div role="group" aria-label="What to collect logs from" className="flex flex-wrap gap-x-7 gap-y-1">
        {WAYS.map((w) => (
          <button
            key={w.id}
            aria-pressed={w.id === way.id}
            onClick={() => setWay(w)}
            className={`border-b-2 py-2 text-[16px] font-medium transition-colors ${w.id === way.id ? "border-honey text-paper" : "border-transparent text-dust hover:text-paper"}`}
          >
            {w.label}
          </button>
        ))}
      </div>
      <div className="mt-5 min-h-[17.5rem] overflow-x-auto rounded-2xl bg-hull p-5 font-mono text-[13.5px] leading-7 ring-1 ring-paper/10 sm:p-7 sm:text-[14.5px]">
        <p className="whitespace-pre text-paper">
          <span className="select-none text-dust">~/shop $ </span>
          {way.cmd.slice(0, typed)}
          {typed < way.cmd.length && <span className="ml-px inline-block h-[1.1em] w-[0.55em] translate-y-[0.2em] bg-honey" />}
        </p>
        {way.out.slice(0, lines).map((o, i) => (
          <p key={i} className={`min-h-7 whitespace-pre ${o.tone ? TONE[o.tone] : "text-paper/80"}`}>
            {o.t}
          </p>
        ))}
      </div>
      <p className="mt-5 max-w-[38rem] text-[16.5px] leading-relaxed text-dust">{way.note}</p>
    </div>
  );
}
